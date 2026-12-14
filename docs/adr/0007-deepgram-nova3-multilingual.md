# ADR-0007: Select Deepgram Nova-3 Multilingual for the first streaming STT adapter

- **Status:** Superseded by [ADR-0015](0015-flux-conversational-stt-pipeline.md)
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0005](0005-go-audio-engine-lifecycle.md), [ADR-0006](0006-go-streaming-transcription-pipeline.md)

## Context

The MVP needs real-time Russian interview transcription from the selected Go-owned system-audio stream. The first provider should support streaming, provisional and finalized transcript segments, multilingual speech, and a straightforward Go WebSocket integration.

## Decision

Select **Deepgram Nova-3 Multilingual** as the first provider adapter.

Use the streaming /v1/listen WebSocket endpoint with:

- model=nova-3
- language=ru
- encoding=linear16
- sample_rate=16000
- channels=1
- interim_results=true
- endpointing=400 (initial tuning value; validate with real interview speech)
- punctuate=true

The two Audio Engine sources remain separate and use independent provider sessions. Each source is converted in Go to mono, signed 16-bit little-endian PCM at 16 kHz. System stereo is downmixed in Go; microphone mono is resampled as needed. Do not combine the two streams into a single multi-channel provider request in the first implementation.

Use the Nova-3 monolingual Russian model with language=ru. The product MVP is Russian-only; do not auto-detect or transcribe other languages. Revisit this decision only when the product explicitly adds another language.

Deepgram streaming results distinguish is_final (a finalized segment) from speech_final (the end of an utterance). Append finalized segments to a per-source utterance buffer; publish a committed utterance when the provider marks the speech endpoint. Partial results replace the current provisional text and must not be sent to question detection.

## Privacy and credentials

- Cloud STT transmits both selected audio streams to Deepgram. The UI and documentation must clearly disclose this external processing. This internal deployment assumes participant authorization is obtained outside the application; do not add a runtime consent confirmation.
- Do not persist audio or transcripts by default.
- Never put the Deepgram API key in Vue, frontend environment variables, source control, logs, or the packaged executable.
- The development integration must read the key from a Go process environment variable (for example, DEEPGRAM_API_KEY) and fail closed with a clear status when it is absent. A production credential-provisioning/OS-protected storage design is a separate follow-up; a key embedded in a desktop client is not an acceptable production distribution model.
- Provide an explicit STT enable/disable control and a clear indication while audio is being sent to the provider.

## Consequences

### Positive
- The monolingual Russian model is tuned for the product's current language scope.
- Streaming interim and final results fit the provisional/final transcript model in ADR-0006.
- Independent source sessions preserve system/microphone provenance.

### Negative / trade-offs
- The feature requires internet access and incurs usage charges for both simultaneous streams.
- Audio leaves the device; the application must clearly disclose active transmission. Participant authorization is managed outside the application.
- Provider endpointing and Russian transcription quality must be validated on actual interview audio.
- The desktop development environment needs a securely supplied API key. Environment variables are for local development only, not a production secret-distribution solution.

## Implementation plan
- [ ] Add provider-neutral transcription contracts and a Deepgram WebSocket adapter in Go.
- [ ] Convert WASAPI float32 PCM to mono linear16 at 16 kHz with bounded buffers and tests.
- [ ] Start one independently cancellable Deepgram session for each source.
- [ ] Parse interim, finalized-segment, and speech-endpoint events; assemble per-source utterances.
- [ ] Expose text/status events through Wails; never expose PCM or credentials to Vue.
- [ ] Add cloud-STT disclosure and active-transmission status in the UI (without a runtime consent prompt).
- [ ] Add configuration validation, bounded reconnect/backoff, and provider error reporting.
- [ ] Test with Russian speech, English-only negative samples, silence, disconnects, and long sessions.
- [ ] Document local development key setup and production credential limitations.

## Acceptance criteria
- [ ] Audio from each source is streamed independently and is never mixed in the capture layer.
- [ ] PCM conversion is correct, bounded, and covered by unit tests.
- [ ] Interim updates are replaceable; final segments are assembled and utterances committed once.
- [ ] Provider failure or network loss never stops the Audio Engine.
- [ ] Stop/cancellation closes both WebSocket sessions promptly.
- [ ] No audio or transcript is persisted by default.
- [ ] External transmission is off until the user explicitly enables STT; the UI clearly indicates when audio is being sent. Participant authorization is managed outside the application.
- [ ] No API key is present in frontend assets, source control, logs, or the packaged application.

## References
- Deepgram Nova-3 multilingual language prompting: https://developers.deepgram.com/docs/nova-3-language-prompting
- Deepgram interim results and endpointing: https://developers.deepgram.com/docs/understand-endpointing-interim-results
- Deepgram streaming API reference: https://developers.deepgram.com/reference/speech-to-text/listen-streaming
- Deepgram audio encoding: https://developers.deepgram.com/docs/encoding

## Verification

Provider selected by project maintainer. Adapter implementation and physical Windows verification are pending.
