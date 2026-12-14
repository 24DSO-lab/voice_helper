# ADR-0016: Combine interview-turn classification and answer generation in one streaming LLM request

- **Status:** In Progress
- **Date:** 2026-12-14
- **Deciders:** Project maintainers
- **Related:** [ADR-0010](0010-openai-compatible-llm-api.md), [ADR-0013](0013-llm-semantic-question-classification.md), [ADR-0015](0015-flux-conversational-stt-pipeline.md)

## Context

The previous implementation made two serial LLM requests for every candidate-directed question: first semantic classification, then answer generation. This added a complete provider round trip before the answer could begin. It also meant a classifier failure prevented any hint from being generated.

Flux now provides confirmed conversational turns. The application can submit each completed turn once and ask the LLM to decide whether it needs a candidate response and, if so, produce the answer in the same generation. The workspace should show only answer text as it arrives, not classification protocol or partial JSON.

## Options considered

1. **Keep separate classification and answer requests.** Clear separation, but adds serial latency and a second failure point.
2. **One non-streaming request.** Removes the classification round trip but still waits for the full answer before displaying it.
3. **One streaming request with a small text protocol.** Removes the serial request and allows the Go backend to parse the decision/question headers while streaming only answer text. This requires a strict prompt and parser tests.
4. **Full Deepgram Voice Agent.** Couples transcription and LLM orchestration to Deepgram and is unnecessary for a text-only suggestion workflow.

## Decision

Use one provider-neutral LLM request for each confirmed Flux `EndOfTurn`. The request classifies the completed turn and, only for `candidate_question`, extracts the relevant question and generates a concise Russian answer.

The provider interface remains backward-compatible:
- `Provider.Complete` remains required.
- An optional `StreamCompleter` capability streams deltas for providers that support OpenAI-compatible SSE.
- Providers without streaming support use one `Complete` call as a fallback.

The model response uses a strict text protocol:
- `CLASSIFICATION: candidate_question|other_question|statement|uncertain`
- For candidate questions only: `QUESTION: <verbatim question>`
- For candidate questions only: `ANSWER: <concise Russian answer>`

The Go backend parses protocol headers and forwards only answer deltas to the UI. Classification markers are never shown. New confirmed turns cancel stale in-flight requests. Each turn supersedes the previous workspace question and answer so stale output is not presented as current.

Use bounded recent dialogue and the existing bounded resume/vacancy context. Preserve the anti-fabrication rules. Do not send audio, microphone data, or the full transcript archive to the LLM.

## Consequences

### Positive
- Removes one complete LLM round trip from the critical path.
- Displays answer text incrementally for SSE-capable providers.
- Keeps the LLM provider interchangeable and preserves non-streaming compatibility.
- New turns cancel stale generations and clear the previous workspace result.
- Classification and answer generation share the same conversational context.

### Negative / trade-offs
- The prompt and response parser form a small protocol that must be tested against different OpenAI-compatible providers.
- Some providers may not implement SSE correctly; they fall back only if they do not expose the streaming capability, not when a streaming endpoint is misconfigured.
- Streaming may expose a partial answer before the provider finishes; an error must remain visible and stale generations must never continue updating the UI.
- A single model call is still responsible for distinguishing interviewer prompts from candidate speech; Flux turn detection does not identify speakers.

## Implementation

- [x] Add an optional provider-neutral streaming capability.
- [x] Add OpenAI-compatible SSE Chat Completions support with bounded response size and context cancellation.
- [x] Build one bounded prompt for semantic selection and answer generation.
- [x] Parse the classification/question protocol and stream only answer deltas.
- [x] Replace serial classifier and hint requests with one request per confirmed Flux turn.
- [x] Cancel stale generations and reset the workspace question/answer for each new turn.
- [x] Add unit tests for protocol parsing, streaming/fallback behavior, SSE requests, and cancellation.
- [ ] Verify CI, Windows build, and representative provider compatibility.
- [ ] Measure time from Flux `EndOfTurn` to first visible answer token and full answer completion.
- [ ] After this path is stable, implement speculative generation from Flux `EagerEndOfTurn` and cancel/discard on `TurnResumed`.

## Acceptance criteria

- [ ] One confirmed Flux turn causes at most one LLM request.
- [ ] Non-question turns do not produce a visible answer.
- [ ] Candidate-directed questions produce a concise Russian answer grounded in available profile facts.
- [ ] SSE-capable providers stream answer text to the workspace without exposing protocol headers.
- [ ] Non-streaming providers still work through one completion request.
- [ ] New turns cancel old requests and stale deltas are ignored.
- [ ] Disabling LLM or stopping the interview cancels the active request.
- [ ] No raw audio, microphone audio, or full transcript archive is sent to the LLM.
- [ ] No API keys, auth headers, or plaintext resume/vacancy text enter diagnostic logs.

## Verification

Not yet verified. Windows CI and an actual interview test are required before marking this ADR implemented or verified.
