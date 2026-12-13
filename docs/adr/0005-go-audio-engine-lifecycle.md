# ADR-0005: Introduce a Go-owned Audio Engine with bounded source-specific PCM delivery

- **Status:** In Progress
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0003](0003-modular-monolith-architecture.md), [ADR-0004](0004-wasapi-audio-capture-architecture.md), [Audio Engine implementation notes](../audio-engine.md)

## Context

The WASAPI spike has demonstrated simultaneous system-loopback and microphone capture, sustained operation, clean stop/restart, and recovery after a USB endpoint is disconnected and reconnected. The CLI experiment is not an application architecture: it owns its own process lifecycle, writes diagnostics to a terminal, and has no reusable Go-side frame contract or Wails service boundary.

The next step is to make capture a reusable backend capability without moving native audio work or continuous PCM into the WebView. The engine must be explicitly started by the user, stop cleanly with the application, isolate failures per source, and provide bounded handoff to future streaming STT consumers.

## Options considered

1. **Move the spike loop directly into AppService.** Small initial diff, but combines Wails lifecycle, native device handling, buffering, and signal metering in one service.
2. **Add a focused `internal/audio` module and keep AppService as an adapter.** Separates device lifecycle and PCM delivery from UI bindings while avoiding a premature package hierarchy.
3. **Introduce a separate audio process/service.** Adds IPC, deployment, and lifecycle complexity without a demonstrated requirement for the single-user desktop MVP.

## Decision

Introduce one Go-owned `internal/audio` module behind a small application-owned engine contract.

- Keep system loopback and microphone as separate supervised pipelines.
- Start capture only after an explicit user action; do not start a microphone automatically during application startup.
- Bind the engine lifetime to the Wails application context and stop/wait for all workers during service shutdown.
- Preserve source identity, negotiated sample rate, channel count, capture timestamp, and PCM bytes in Go-side frames.
- Provide separate bounded frame queues for each source. Frame delivery must be non-blocking so a slow future STT consumer cannot stall WASAPI reads. Count dropped frames for diagnostics.
- Send only status, format, signal levels, counters, and errors to the frontend through Wails bindings/events. Never send continuous PCM through Vue/WebView.
- Do not persist audio or transmit it externally.
- Keep the WASAPI implementation behind the `internal/audio` boundary. The v0.1.1 candidate used by the spike may be used for the initial implementation, but it is not considered a final long-term dependency choice until maintenance review and longer physical soak testing are complete.

The frontend must clearly communicate the capture behavior and require an explicit confirmation that participants have been informed and the necessary consent has been obtained.

## Consequences

### Positive
- Native device access and PCM processing remain in Go.
- Wails service methods remain small and testable.
- Each source can recover independently and expose its own diagnostics.
- Bounded queues protect the capture workers from slow downstream consumers.
- A future STT module can consume Go frames without changing the capture boundary or exposing PCM to the UI.

### Negative / trade-offs
- The engine must manage goroutines, cancellation, frame ownership, bounded queues, and WASAPI resources carefully.
- Until STT is connected, frame queues have no consumer and will intentionally drop frames after their bounded capacity fills.
- Device selection and a full default-device migration policy are not part of this first implementation.
- The current WASAPI package is pre-v1 and remains subject to further evaluation.

## Implementation

- [x] Add shared engine contracts, source/status/frame types, default configuration, and retry policy.
- [x] Add the Windows WASAPI adapter with independent stream supervisors and bounded PCM queues.
- [x] Make cancellation close blocked WASAPI reads and wait for worker cleanup.
- [x] Expose start/stop/status methods through the Wails AppService lifecycle.
- [x] Publish status updates through Wails events; keep PCM in Go.
- [x] Add explicit capture controls, participant-consent confirmation, and separate signal meters to the UI.
- [x] Document the engine's lifecycle, data flow, recovery, privacy, and current limitations.
- [ ] Pass Windows CI for the complete implementation.
- [ ] Verify desktop launch, start/stop/restart, meters, and application shutdown on physical Windows hardware.
- [ ] Repeat USB endpoint unplug/reconnect against the integrated engine.
- [ ] Run a sustained production-engine soak test and review resource usage.
- [ ] Complete the WASAPI dependency maintenance/API review before treating it as the long-term production dependency.

## Acceptance criteria

- [ ] Capture starts only after explicit user action and consent confirmation.
- [ ] System and microphone capture remain independent and expose negotiated formats and separate signal levels.
- [ ] A failure or reconnect of one stream does not interrupt the other.
- [ ] Stop and application shutdown release WASAPI resources and all worker goroutines promptly.
- [ ] PCM remains inside Go and is delivered to future consumers through bounded source-specific channels.
- [ ] A slow or absent downstream consumer cannot block audio capture indefinitely or cause unbounded memory growth.
- [ ] The frontend remains responsive and receives no raw PCM.
- [ ] No audio is written to disk or sent over the network.
- [ ] Physical Windows verification confirms the integrated engine's behavior.

## Verification

Implementation is present in the feature branch, but Windows CI and physical Windows verification are pending. The separate CLI spike's physical test evidence is recorded in ADR-0004; it does not substitute for testing the integrated Wails Audio Engine.

The WASAPI v0.1.1 package remains an implementation candidate. No final long-term dependency approval is claimed.
