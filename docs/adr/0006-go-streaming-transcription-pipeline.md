# ADR-0006: Add a Go-owned streaming transcription pipeline

- **Status:** Proposed
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0003](0003-modular-monolith-architecture.md), [ADR-0004](0004-wasapi-audio-capture-architecture.md), [ADR-0005](0005-go-audio-engine-lifecycle.md), [Audio Engine notes](../audio-engine.md)

## Context

The production Audio Engine now captures system output and microphone input as independent Go-owned streams. It exposes bounded PCM frame channels and status diagnostics; the frontend never receives PCM. The user has reported that the integrated engine completed a 60-minute run without observed issues.

The next MVP capability is live transcription. It must consume the existing Go frame channels without changing the capture lifecycle, preserve the origin of each utterance, distinguish provisional text from committed text, and avoid sending every partial update to downstream question detection or LLM generation.

The current capture frames contain float32 PCM at the negotiated WASAPI rate (currently observed as 48 kHz), with two channels for system audio and one for microphone. A provider may require a different sample format, channel layout, or sample rate.

## Goals

- Consume system and microphone PCM entirely in Go.
- Preserve source identity through normalization, provider sessions, and transcript events.
- Support partial and final transcript events as distinct types.
- Assemble meaningful utterances from provider segments before exposing final text to question detection.
- Bound buffers, apply backpressure/drop policy explicitly, and cancel network sessions promptly when capture stops.
- Keep provider-specific protocol, authentication, and audio-format requirements behind an application-owned interface.
- Never persist raw audio or transcripts by default.
- Keep API credentials out of the frontend, source control, logs, and desktop bundle.

## Options considered

1. **Provider-specific code inside AppService.** Small initial diff, but mixes Wails bindings, audio conversion, WebSocket protocol, provider errors, and transcript lifecycle.
2. **A focused `internal/transcription` module with a provider interface.** Keeps PCM consumption, normalization, utterance assembly, and provider transport in Go while allowing the application to swap providers.
3. **Send PCM from Vue/WebView to a hosted transcription service.** Rejected because it moves continuous audio through the UI and violates the established audio boundary.

## Proposed decision

Add a focused `internal/transcription` module and keep the provider behind a small Go interface. The module will:

- Start one independent transcription session per audio source; do not mix system and microphone audio in the capture layer.
- Consume `audio.Engine.SystemFrames()` and `audio.Engine.MicrophoneFrames()` directly in Go.
- Normalize frames to the selected provider's required PCM format and rate in a bounded processing path. Keep conversion out of the WASAPI adapter.
- Expose provider-neutral events containing source, session/utterance identity, event kind (`partial` or `final`), text, and timestamps.
- Treat partial text as replaceable UI state. Only committed/final utterances enter transcript history and become eligible for question detection.
- Preserve final utterance ordering within each source. Do not assume events from two independent source sessions arrive in global chronological order; use capture timestamps and explicit ordering policy when combining them for display.
- Cancel and close provider sessions when capture stops, on context cancellation, or after a terminal provider error. A failed transcription session must not stop audio capture.
- Use bounded outbound queues and report dropped audio/connection errors; never block WASAPI reads on network I/O.
- Keep credentials in Go-side configuration/OS-protected storage. Never expose them to Vue or log them.
- Make external transmission explicit in product copy/settings before audio is sent to the provider. Participant notices and permissions are handled outside the application for this internally authorized deployment; do not add a runtime consent prompt. The current local-only privacy statement must be updated before enabling cloud STT.

No provider has been selected in this ADR. The first adapter requires a separate provider decision and a representative Russian/English quality and latency evaluation before production use.

## Consequences

### Positive
- Capture remains independent from provider availability and latency.
- Provider-specific audio formats and WebSocket protocols stay isolated.
- Partial transcript churn does not trigger downstream AI work.
- Separate source streams preserve useful interview context without guessing speaker identity.

### Negative / trade-offs
- Two provider sessions may increase network usage and transcription cost.
- Format conversion, reconnect behavior, turn/utterance assembly, and source-specific error states add complexity.
- Cloud transcription transmits interview audio outside the device and requires clear disclosure, credential handling, and privacy review. Participant authorization is managed outside the application.
- A provider may not expose speaker identity or globally ordered events across separate sessions.

## Implementation plan

- [ ] Select the first provider and document API, language, latency, cost, data-retention, and credential requirements.
- [ ] Define provider-neutral session, audio input, and transcript event contracts.
- [ ] Implement bounded float32-to-provider-PCM conversion and channel/rate normalization with unit tests.
- [ ] Implement one transcription worker/session per source, with cancellation and bounded queues.
- [ ] Add partial/final transcript state to the Go service and Wails events; never send PCM to the frontend.
- [ ] Add transcript display with clear source labels and provisional/final styling.
- [ ] Add tests for partial replacement, finalization, ordering, cancellation, provider failure, and queue saturation.
- [ ] Verify on physical Windows hardware with Russian and English speech, overlapping sources, silence, and long sessions.
- [ ] Measure end-to-end latency and transcription quality before connecting question detection.

## Acceptance criteria

- [ ] Both audio sources can be transcribed concurrently without mixing their source identity.
- [ ] PCM remains in Go from WASAPI through the provider transport.
- [ ] Partial events update provisional text; final events are committed once and are not duplicated.
- [ ] Question detection is triggered only from committed utterances, not every partial delta.
- [ ] STT/network failures do not stop either WASAPI capture stream.
- [ ] Stop/cancellation closes both provider sessions and their workers promptly.
- [ ] All queues are bounded; slow network/provider consumers cannot block audio capture or grow memory without bound.
- [ ] No raw audio or transcript is persisted by default.
- [ ] External audio transmission is clearly disclosed; organizational participant authorization is managed outside the application.
- [ ] API credentials never enter the frontend, logs, source control, or desktop bundle.

## Verification

Not implemented. Provider selection, cloud-data disclosure, credential storage, code, tests, and physical evaluation remain pending.
