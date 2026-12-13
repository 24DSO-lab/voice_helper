# Voice Helper

Windows desktop assistant for interview sessions. The application is designed to capture system audio and microphone input separately, transcribe speech, detect interviewer questions, and show concise candidate-facing suggestions.

The candidate remains in control of what to say.

## Current scaffold

- Wails v3 desktop application with Go backend.
- Vue 3 + TypeScript frontend using Composition API.
- Pinia for frontend state.
- Tailwind CSS v4 through the Vite plugin.
- Generated, type-safe Wails service bindings.
- A small backend health check to verify frontend/backend communication.

Audio capture, transcription, question detection, LLM suggestions, and persistence are not implemented yet. No audio is captured, stored, or sent anywhere by this scaffold.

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
- Raw audio is not persisted by default.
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

The Windows CI workflow runs these checks and builds the Wails desktop application on a Windows runner. On its first run, it also publishes the generated `go.sum` and `frontend/package-lock.json` as a short-lived artifact so they can be reviewed and committed.
