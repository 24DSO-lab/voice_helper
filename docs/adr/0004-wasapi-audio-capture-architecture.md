# ADR-0004: Capture system audio and microphone as independent Go-managed streams

- **Status:** In Progress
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

## Follow-up

- Build a minimal Windows-only capture spike before implementing STT or complex LLM orchestration.
- Record device format metadata and measure levels independently for both sources.
- Test startup/shutdown/restart, missing devices, access failures, device changes, cancellation, and sustained capture.
- Decide on the capture library and PCM conversion only after comparing real behavior and maintenance status on supported Windows versions.
- Do not proceed to complex AI features until simultaneous capture is stable.

## Implementation

- [ ] Select and document a maintained Go/WASAPI integration after a focused technical evaluation.
- [x] Implement separate system-loopback and microphone capture pipelines in the production Audio Engine (integrated code; physical verification pending).
- [x] Implement per-stream start/stop, cancellation, error reporting, and cleanup in the production Audio Engine (integrated code; physical verification pending).
- [x] Expose separate capture status and signal-level diagnostics to the frontend (integrated code; physical verification pending).
- [x] Build a Windows-only concurrent capture spike and report independent format metadata and signal levels.
- [x] Verify simultaneous capture, manual stop/restart, and a 15-minute baseline on physical Windows hardware (evidence below).
- [x] Add independent retry/reopen behavior to the spike for device-invalidated and temporarily missing endpoints.
- [x] Verify automatic device recovery on physical Windows hardware after the retry implementation (USB headset unplug/replug; microphone resumed and system audio remained active).
- [ ] Validate concurrent capture in a longer soak test before declaring the production audio engine stable.

## Acceptance criteria

- [ ] Both sources can be captured simultaneously on supported Windows 10/11 systems through the production Audio Engine.
- [ ] Each stream preserves its source identity and reports its format.
- [ ] Starting, stopping, and restarting capture does not leak resources or leave orphaned goroutines.
- [ ] A failure or missing device on one source is reported clearly and does not silently masquerade as valid audio from the other source.
- [ ] UI remains responsive while capture is running.
- [ ] Separate signal levels can be observed for system audio and microphone.
- [ ] No raw audio is persisted unless the user explicitly enables recording.
- [ ] Sustained concurrent capture passes the agreed soak test without unexplained termination, resource growth, or persistent stream stalls.
- [ ] A disconnected endpoint can be reopened without interrupting the independent stream, and capture resumes after the endpoint returns.

## Verification

Physical Windows test evidence reported on 2026-12-13:

- Both WASAPI streams opened concurrently at 48 kHz float32 (system: stereo; microphone: mono).
- Independent RMS/peak meters responded to their respective sources and both frame counters advanced.
- A 15-minute run completed with `capture test completed without stream errors`.
- Several manual stop/restart runs completed successfully.
- During a USB headset disconnect, Windows device notifications reported the endpoint removal and subsequent reappearance. The system stream continued, while the microphone returned `AUDCLNT_E_DEVICE_INVALIDATED` and did not recover automatically in the original spike.

A follow-up change adds independent retry/reopen handling with bounded exponential backoff (500 ms to 5 s) for `wasapi.ErrDeviceInvalidated` and `wasapi.ErrNotFound`. The Windows CI workflow completed successfully for the recovery branch. A repeat physical USB headset unplug/reconnect test on that branch confirmed that the microphone entered `RECONNECTING`, retried while the endpoint was absent, reopened after Windows reported it active, and resumed increasing its frame counter. The independent system stream remained active throughout.

The production integration is now implemented in the stacked Audio Engine feature branch under ADR-0005. It wraps the tested WASAPI candidate behind `internal/audio`, adds bounded Go-side PCM frame queues, Wails lifecycle/status integration, and explicit UI controls. Windows CI and physical verification of the integrated Wails application are pending. The spike results do not constitute verification of this integrated engine, and they do not approve the pre-v1 WASAPI library as the final long-term dependency.
