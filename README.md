# Voice Helper

Windows desktop assistant for interview sessions. The application is designed to capture system audio and microphone input separately, transcribe speech, detect interviewer questions, and show concise candidate-facing suggestions.

The candidate remains in control of what to say.

## Current implementation

- Wails v3 desktop application with Go backend.
- Vue 3 + TypeScript frontend using Composition API, Pinia, and Tailwind CSS v4.
- Generated, type-safe Wails service bindings.
- Go-owned Audio Engine with separate WASAPI Loopback and WASAPI Capture pipelines.
- Independent stream recovery after endpoint invalidation or temporary absence.
- Bounded, source-specific Go PCM frame queues for future STT integration.
- Wails lifecycle integration, explicit start/stop controls, participant-consent confirmation, and separate signal meters.

Streaming transcription, question detection, LLM suggestions, and persistence are not implemented. The current Audio Engine does not write audio to disk or send it over the network. The WASAPI v0.1.1 dependency remains an evaluation candidate pending further review and integrated physical soak testing.

## Requirements

- Windows 10/11.
- Go 1.27.5.
- Node.js 26.13.1 (npm 11.20.0 is bundled with this release).
- WebView2 Runtime (normally present on Windows 10/11).

## Development setup

Install Go 1.27.5 from the official downloads page: https://go.dev/dl/

Install Node.js 26.13.1 from the official downloads page: https://nodejs.org/en/download/

Install the Wails v3 CLI:

```powershell
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0
```

Check the local environment:

```powershell
go version
node --version
npm --version
wails3 doctor
```

Install frontend dependencies from the repository root:

```powershell
cd frontend
npm ci
cd ..
```

Start the application in development mode from the repository root:

```powershell
wails3 dev
```

The development configuration starts the Vite server, generates Go-to-TypeScript bindings, builds the frontend and launches the desktop application.

Create a production build:

```powershell
wails3 build
```

## Architecture notes

- Native audio capture belongs in Go, not in the WebView.
- System audio (WASAPI Loopback) and microphone (WASAPI Capture) must remain independent streams.
- Raw audio is not persisted or transmitted by the current Audio Engine.
- Continuous PCM stays in Go and is not passed through Vue/WebView.
- Capture starts only after explicit user action and participant-consent confirmation.
- External STT/LLM providers will be isolated behind application-owned interfaces.
- See [Architecture Decision Records](docs/adr/README.md) for accepted project decisions.

## Verification

Run Go unit tests:

```powershell
go test ./...
```

Frontend type-checking and build:

```powershell
cd frontend
npm ci
npm run typecheck
npm run build
```

The Windows CI workflow runs these checks and builds the Wails desktop application on a Windows runner. Physical Windows testing is still required for actual device capture, reconnect, and sustained operation. See [Audio Engine notes](docs/audio-engine.md) and [ADR-0005](docs/adr/0005-go-audio-engine-lifecycle.md). On its first run, it also publishes the generated `go.sum` and `frontend/package-lock.json` as a short-lived artifact so they can be reviewed and committed.
