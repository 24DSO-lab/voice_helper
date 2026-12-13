# ADR-0004: Capture system audio and microphone as independent Go-managed streams

- **Status:** Accepted
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0002](0002-application-technology-stack.md), [ADR-0003](0003-modular-monolith-architecture.md)

## Context

The product must hear both sides of an interview:
- audio rendered by Windows applications, representing remote participants and other system output;
- audio from the local microphone, representing the candidate.

The two sources have different device selection, format, availability, and failure modes. Combining them at the capture boundary would make diagnostics and source attribution harder. Capturing audio in the WebView would also move native device management and continuous PCM transport into the UI layer.

The highest-risk early technical requirement is reliable simultaneous capture on Windows, including correct startup, shutdown, cancellation, device changes, and sustained operation.

## Options considered

1. **Two independent WASAPI capture sessions managed by Go.** Use WASAPI Loopback for system-rendered audio and WASAPI Capture for microphone input. Keep streams distinct through capture and expose controlled events/frames to backend consumers.
2. **Capture and mix both sources into one stream immediately.** Simpler downstream input, but loses source identity and makes independent diagnosis and device recovery more difficult.
3. **Capture audio in the frontend.** Avoids some backend bindings, but puts native capture and continuous PCM handling in the WebView and is inconsistent with the selected application architecture.

## Decision

Implement audio capture in the Go backend using two independent capture pipelines:

- System output is captured through WASAPI Loopback.
- The selected microphone is captured through WASAPI Capture.
- Each pipeline has its own device selection, format metadata, lifecycle, error reporting, and signal-level measurement.
- Keep source identity attached to audio frames/events. Do not mix the two sources inside the capture layer.
- Downstream transcription may consume the streams independently or combine them in a later, explicit processing stage if a concrete STT requirement justifies it.
- Do not send continuous raw PCM through Vue/WebView. The frontend receives only control state, diagnostics, and presentation-ready information through Wails bindings/events.
- Audio capture must support explicit start/stop, cancellation, cleanup, and recoverable errors. It must not block the UI thread.
- Do not persist raw audio by default. Any recording feature must be an explicit user choice with clear notification and retention/deletion behavior.

The exact Go library or direct Windows API binding, supported sample formats, resampling strategy, and buffering policy are implementation choices that must be validated in a Windows technical spike. This ADR intentionally does not select an unverified library.

## Consequences

### Positive
- The two sources can be diagnosed and monitored independently.
- Source identity remains available for later speaker/source reasoning.
- Native capture and device lifecycle stay outside the frontend.
- Capture failures can be reported and recovered per source where supported.

### Negative / trade-offs
- Two concurrent capture sessions increase lifecycle and concurrency complexity.
- Different devices may expose different sample rates, channel layouts, and sample formats; conversion may be required before STT.
- WASAPI behavior and device changes require testing on real Windows 10/11 environments.

### Follow-up
- Build a minimal Windows-only capture spike before implementing STT or complex LLM orchestration.
- Record device format metadata and measure levels independently for both sources.
- Test startup/shutdown/restart, missing devices, access failures, device changes, cancellation, and sustained capture.
- Decide on the capture library and PCM conversion only after comparing real behavior and maintenance status on supported Windows versions.
- Do not proceed to complex AI features until simultaneous capture is stable.

## Implementation

- [ ] Select and document a maintained Go/WASAPI integration after a focused technical evaluation.
- [ ] Implement separate system-loopback and microphone capture pipelines.
- [ ] Implement per-stream start/stop, cancellation, error reporting, and cleanup.
- [ ] Expose separate capture status and signal-level diagnostics to the frontend.
- [ ] Validate concurrent capture in a 10–15 minute baseline test, followed by a longer soak test before declaring the audio engine stable.

## Acceptance criteria

- [ ] Both sources can be captured simultaneously on supported Windows 10/11 systems.
- [ ] Each stream preserves its source identity and reports its format.
- [ ] Starting, stopping, and restarting capture does not leak resources or leave orphaned goroutines.
- [ ] A failure or missing device on one source is reported clearly and does not silently masquerade as valid audio from the other source.
- [ ] UI remains responsive while capture is running.
- [ ] Separate signal levels can be observed for system audio and microphone.
- [ ] No raw audio is persisted unless the user explicitly enables recording.
- [ ] Sustained concurrent capture passes the agreed soak test without unexplained termination, resource growth, or persistent stream stalls.

## Verification

This is an accepted architectural direction, not a claim that audio capture has been implemented. The repository currently has no application code, and no Windows capture tests have been run. The selected library, detailed format handling, and soak-test evidence remain open implementation work.
