# ADR-0015: Use Flux conversational STT and a single streaming response pipeline

- **Status:** In Progress
- **Date:** 2026-12-14
- **Deciders:** Project maintainers
- **Related:** [ADR-0006](0006-go-streaming-transcription-pipeline.md), [ADR-0007](0007-deepgram-nova3-multilingual.md), [ADR-0008](0008-system-audio-only-stt.md), [ADR-0010](0010-openai-compatible-llm-api.md), [ADR-0013](0013-llm-semantic-question-classification.md), [ADR-0014](0014-local-diagnostic-session-logging.md)

## Context

The first transcription implementation used Deepgram Nova-3 and application-side endpointing. It produced interim and finalized segments, but the application had to assemble utterances and decide when speech had ended. Real interview speech can be continuous, so a speech boundary may be delayed or absent. The application then ran a semantic LLM classification request and a separate answer-generation request. This added serial latency and made failures in either stage leave the workspace empty.

The product's core workflow is intentionally small: capture system audio, transcribe the conversation, identify turns that require a candidate response, generate a concise grounded suggestion, and display it quickly. The Go/Wails/Vue architecture and stable WASAPI capture must remain unchanged.

Deepgram Flux STT provides turn-based streaming on `/v2/listen`, with model-integrated turn events. Flux Multilingual supports Russian and mixed-language speech. It uses `TurnInfo` events such as `Update`, `EagerEndOfTurn`, `TurnResumed`, and `EndOfTurn`, rather than the Nova `Results`/`speech_final` contract.

## Options considered

1. **Keep Nova-3 and improve application-side endpointing.** Preserves the existing adapter, but retains responsibility for timing and segmentation in our application.
2. **Use Flux STT for model-native turn detection.** Adds a new WebSocket protocol and turn lifecycle, but aligns the speech pipeline with conversational use.
3. **Use the full Deepgram Voice Agent API.** Offers a managed listen/think/speak pipeline, but couples STT, LLM and potentially TTS to Deepgram and is designed to speak back. Our app needs text-only suggestions and an interchangeable OpenAI-compatible LLM.
4. **Keep two LLM calls (classification then answer).** Simple, but adds a full provider round trip before answer generation.
5. **Use one LLM call for semantic selection and answer generation.** Reduces serial latency and provider calls, but requires a constrained prompt and robust response parser.

## Decision

Use Deepgram Flux STT Multilingual as the default conversational transcription model while retaining Go-owned WASAPI capture and PCM conversion.

### Flux connection

- Connect to `wss://api.deepgram.com/v2/listen`.
- Use `model=flux-general-multi` and `language_hint=ru`; do not send Nova's `language=ru`.
- Send raw mono `linear16` audio at 16 kHz.
- Batch converted PCM into 80 ms WebSocket frames (2,560 bytes).
- Treat Flux `TurnInfo` as the source of turn state. `EndOfTurn` is the authoritative completed turn; `Update` is provisional.
- Use `eot_threshold` and `eot_timeout_ms`. Keep eager mode disabled until speculative LLM generation, cancellation, and response commitment are implemented and tested.

### Single LLM response pipeline

Replace the serial classifier-plus-hint flow with one provider-neutral LLM request for each eligible completed turn. The prompt must decide whether the turn requires a candidate response and, only if it does, extract the relevant question and produce a concise Russian answer. A non-question, candidate response, rhetorical question, or uncertain turn must produce an explicit no-hint result. The request may include bounded recent system-audio dialogue and bounded resume/vacancy context, but no raw audio, microphone audio, or full transcript archive.

Use the existing OpenAI-compatible provider boundary. Add optional streaming support without breaking non-streaming providers. Display only parsed answer text, not protocol markers or partial classification metadata. Preserve the candidate-profile grounding and anti-fabrication rules.

### Eager response optimization

After the single-call streaming path is stable, enable Flux `eager_eot_threshold`:
- `EagerEndOfTurn`: begin a speculative LLM response and buffer its visible answer.
- `TurnResumed`: cancel the speculative request and discard its buffered output.
- `EndOfTurn`: confirm the same transcript and release the buffered/ongoing answer to the workspace.
- If no eager event occurred, start the response on `EndOfTurn`.

The application must deduplicate by Flux turn index and ensure a confirmed turn triggers at most one LLM request. Speculative requests may increase provider usage; thresholds must be tuned from diagnostic evidence.

### Source identity and privacy

Continue sending only system-audio PCM to Deepgram. Keep microphone capture local and separate. Flux turn detection does not prove who spoke and must not be presented as speaker diarization. System-audio origin is provenance, not verified interviewer identity.

The user must explicitly start the interview workflow before audio is transmitted. The UI and diagnostics must disclose that system audio is sent to Deepgram and that completed transcript text plus bounded profile/context may be sent to the configured LLM when hints are enabled. Do not log API keys, auth headers, raw PCM, or full candidate profile content.

## Consequences

### Positive
- Turn boundaries are determined by a model designed for conversational speech rather than only a fixed silence endpoint.
- Russian and English technical terms can be handled in a single multilingual session.
- The LLM no longer needs a separate classification round trip before generating a useful answer.
- Eager generation can overlap LLM work with the final part of the speaker's turn.
- Existing WASAPI, Go service boundaries, provider configuration, and Vue UI remain.

### Negative / trade-offs
- Flux uses a new WebSocket endpoint and message schema; the Nova parser cannot be reused as-is.
- 80 ms audio batching adds bounded buffering and must not cause unbounded queue growth.
- Eager generation can be cancelled after spending provider tokens and may increase cost.
- One-call classification and answer generation depends on prompt compliance and robust response parsing.
- Flux turn detection is not speaker diarization; system audio may still contain non-interviewer speech.
- Deepgram transcription is billed separately from the LLM provider.

## Implementation

- [x] Add a Flux v2 WebSocket adapter using `flux-general-multi` and Russian language hint.
- [x] Parse Flux `TurnInfo` events and classify only confirmed `EndOfTurn` turns in the initial integration.
- [x] Batch PCM into 80 ms frames and flush the remainder safely on stream stop.
- [x] Migrate the UI's end-of-turn setting and legacy Nova timeout values to a valid Flux timeout.
- [ ] Add end-to-end tests for Flux event lifecycle and repeated turn IDs.
- [x] Replace separate semantic classification and hint generation with one provider-neutral request (details in ADR-0016).
- [x] Add optional SSE streaming to the OpenAI-compatible provider and stream answer deltas to the workspace (details in ADR-0016).
- [ ] Enable eager generation only after speculative cancellation and confirmation behavior are covered by tests.
- [ ] Add turn-level and token-level latency diagnostics.
- [ ] Evaluate Russian DevOps interviews for transcription accuracy, question precision/recall, latency, and cost.

## Acceptance criteria

- [ ] No Nova `/v1/listen` parameters or `speech_final` assumptions remain in the Flux path.
- [ ] Audio is sent only after explicit user start, in bounded 80 ms mono linear16 chunks.
- [ ] Flux `Update` events update provisional transcript; `EndOfTurn` commits one completed turn.
- [ ] `TurnResumed` cancels speculative generation and no stale answer is shown.
- [ ] Each confirmed candidate-directed question triggers at most one LLM request.
- [ ] A non-question or uncertain turn never displays an answer as an interview question.
- [ ] Answer text can be displayed incrementally without exposing protocol markers.
- [ ] A newer turn cancels or supersedes stale generation safely.
- [ ] Resume and vacancy remain bounded and are never logged in plaintext.
- [ ] The microphone stream is never sent to Deepgram or the LLM.
- [ ] Speaker identity is never presented as verified based only on system-audio origin or turn detection.

## References

- Deepgram Flux quickstart: https://developers.deepgram.com/docs/flux/quickstart
- Flux turn-based API reference: https://developers.deepgram.com/reference/speech-to-text/listen-flux
- Flux eager end-of-turn optimization: https://developers.deepgram.com/docs/flux/voice-agent-eager-eot
- Flux Multilingual language support: https://developers.deepgram.com/docs/models-languages-overview

## Verification

Flux transport and confirmed-turn integration are under review. The one-call streaming and eager-generation stages are not implemented yet. Do not treat the new pipeline as verified until CI and representative Windows interview tests pass.
