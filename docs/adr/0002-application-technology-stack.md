# ADR-0002: Application technology stack

- **Status:** In Progress
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0001](0001-adopt-adr-process.md)

## Context

The product is a Windows desktop interview assistant. It must capture system output and microphone audio concurrently, process audio reliably without routing continuous PCM through the UI, display live transcription and suggested answers, and remain maintainable as speech and LLM providers evolve.

The project needs a practical initial stack for a Windows-first MVP, with clear boundaries between native audio capture, application logic, and the frontend.

## Options considered

1. **Wails v3 with Go and Vue 3.** Provides a native Go application with a web-based UI, Go-to-frontend bindings/events, and access to Windows APIs from the backend. The team has selected this direction for the MVP.
2. **Electron with a Node.js backend.** Has a mature desktop ecosystem, but would introduce a different runtime and backend direction from the selected Go-based audio engine.
3. **A fully native Windows UI.** Offers direct platform integration, but would require a different UI technology and development approach.

## Decision

Use the following technology stack for the Windows MVP:

| Area | Selected technology |
| --- | --- |
| Desktop framework | Wails v3.0.0 |
| Backend and native integration | Go 1.27.5 |
| Frontend framework | Vue 3 |
| Frontend language | TypeScript |
| Vue API style | Composition API |
| Frontend state | Pinia |
| Styling | Tailwind CSS |
| Windows integration | Windows 10/11 and WebView2 |
| System audio capture | WASAPI Loopback |
| Microphone capture | WASAPI Capture |
| Speech recognition | Streaming Speech-to-Text API, behind a provider boundary |
| Answer generation | LLM API, behind a provider boundary |
| Local persistence | SQLite |
| Backend/frontend communication | Wails bindings and events |

Wails v3 requires Go 1.26 or newer; the project pins Go 1.27.5 as its toolchain baseline. The Go version is declared in `go.mod`.

Audio capture and audio stream management belong in Go. System audio and microphone input remain separate streams. The frontend is responsible for presentation and user interaction, not continuous PCM transport or native audio capture.

The application follows a Modular Monolith approach. Concrete STT and LLM providers must be replaceable behind application-owned interfaces.

Other dependency versions are pinned in their respective manifests and should be upgraded deliberately, with compatibility checks and tests.

## Consequences

### Positive
- Native Windows audio integration stays in the Go backend.
- The frontend can evolve independently of audio capture and provider implementations.
- Separate audio streams make diagnostics and source attribution easier.
- Provider boundaries reduce coupling to a particular STT or LLM vendor.
- A precise Go toolchain baseline makes local and CI builds more reproducible.

### Negative / trade-offs
- Windows-specific audio code requires platform-specific implementation and testing.
- Wails v3 and WebView2 introduce framework/runtime compatibility considerations.
- The project requires Go 1.27.5 to build with the declared toolchain baseline.
- Streaming STT and LLM integrations require careful handling of latency, cancellation, reconnects, and credentials.

### Follow-up
- Validate simultaneous WASAPI Loopback and WASAPI Capture in a focused technical spike.
- Select and document concrete provider APIs in implementation-specific decisions when those choices are made.
- Keep API secrets out of source code and desktop bundles; evaluate a backend/API gateway for production distribution.
- Do not persist raw audio by default. Make any recording behavior explicit and transparent.

## Implementation

- [x] Create the Wails v3 + Go 1.27.5 + Vue 3 + TypeScript application scaffold.
- [ ] Implement and validate concurrent system-audio and microphone capture.
- [ ] Add provider interfaces and streaming STT integration.
- [ ] Add LLM integration and local profile/context persistence.

## Acceptance criteria

- [ ] The application builds and launches on a supported Windows 10/11 environment using Go 1.27.5.
- [ ] System audio and microphone can be captured concurrently as separate streams.
- [ ] Audio capture and stream management run in Go, not in the Vue frontend.
- [ ] STT and LLM provider implementations are isolated behind replaceable interfaces.
- [ ] No API secret is embedded in the frontend bundle or committed source.

## Verification

The initial scaffold has been added on branch `feat/wails-vue-scaffold`: Wails v3 application entry point, a Go health-check service and unit test, Vue 3 + TypeScript + Pinia + Tailwind CSS frontend, typed binding generation, and Windows development/build tasks. Go 1.27.5 is the declared toolchain baseline. The Go test and Windows build/launch have not yet been executed in a Windows environment. Acceptance criteria remain unchecked until those checks are performed.
