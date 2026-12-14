# Voice Helper

Windows desktop assistant for interview sessions. The application is designed to capture system audio and microphone input separately, transcribe speech, detect interviewer questions, and show concise candidate-facing suggestions.

The candidate remains in control of what to say.

## Current implementation

- Wails v3 desktop application with Go backend.
- Vue 3 + TypeScript frontend using Composition API, Pinia, and Tailwind CSS v4.
- Generated, type-safe Wails service bindings.
- Go-owned Audio Engine with separate WASAPI Loopback and WASAPI Capture pipelines.
- Independent stream recovery after endpoint invalidation or temporary absence.
- Bounded, source-specific Go PCM frame queues.
- Go-owned Deepgram Flux STT Multilingual v2 streaming session for system audio only, with Russian language hint and model-native turn detection.
- Explicit STT start/stop controls, provisional/final turn transcript display, and bounded 80 ms PCM frames; microphone PCM remains local.
- Wails lifecycle integration, separate signal meters, and provider/transmission status events.

Deepgram Flux STT Multilingual (`flux-general-multi`) provides model-native conversational turn detection through the `/v2/listen` WebSocket API. The current integration uses `language_hint=ru`, 16 kHz mono linear16 PCM, and 80 ms audio frames. Flux `Update` events carry cumulative transcript snapshots. The application analyzes these snapshots early instead of waiting for `EndOfTurn`; the first analysis is delayed briefly and subsequent snapshots are coalesced while one LLM request is active. `EndOfTurn` finalizes the turn. `EagerEndOfTurn` is treated as another snapshot, not as permission to commit speculative output. Flux turn detection does not identify speakers. Flux turn detection does not identify speakers; the application does not claim that a system-audio turn is certainly the interviewer. Audio is not written to disk. System audio is sent to Deepgram only after the user explicitly starts the interview; microphone audio is never sent. Configure the Deepgram API key in Provider Settings; it is stored in Windows Credential Manager. The legacy `DEEPGRAM_API_KEY` process environment variable remains supported as a fallback. The UI exposes the maximum end-of-turn timeout.

When an OpenAI-compatible provider is configured, LLM hints can be enabled with the interview start action. Cumulative text snapshots of the current Flux turn are sent for semantic detection before the turn ends. Only one LLM request runs at a time; while it runs, newer snapshots are coalesced, and additional candidate-directed questions are processed sequentially with previously answered questions excluded. Each request decides whether the snapshot contains an unanswered candidate question and, if so, extracts it and generates a concise Russian hint. Requests include bounded recent dialogue and bounded resume/vacancy text (if a profile has been saved). Raw audio, microphone audio, and the full transcript archive are never sent to the LLM. OpenAI-compatible SSE deltas are parsed so only answer text is streamed to the workspace; classification markers are never displayed. New turns cancel stale in-flight generations, and stopping transcription cancels the active request. Providers without streaming support use a single-completion fallback. Hints must not invent candidate experience.

## Candidate profile

The profile editor stores one resume and one target vacancy as text in `%LOCALAPPDATA%\Voice Helper\profile.db` using SQLite. Text can be pasted or imported from plain-text `.txt` files (maximum 100 KB per field). PDF and DOCX extraction are not supported yet. The local database is not encrypted by the application; access is governed by the current Windows user account. The profile is not sent to any provider while LLM hints are disabled. When hints are enabled, up to 6,000 runes of resume text and 4,000 runes of vacancy text may be included with each current-turn transcript snapshot sent for semantic detection. The profile can be cleared from the UI.

The Deepgram and OpenAI-compatible LLM providers can be configured in the in-app Provider Settings panel. Non-secret values are stored in `%LOCALAPPDATA%\\Voice Helper\\settings.json`; API keys are stored separately in Windows Credential Manager and are never returned to the frontend. Blank key fields preserve existing credentials. Use the explicit remove-key actions to delete a saved credential. Configuration changes take effect after restarting the application.

The LLM settings include:
- API base URL and model identifier.
- Optional API key (not required by some local endpoints).
- Request timeout, maximum output tokens, and temperature.
- An explicit opt-in for plain HTTP on loopback-only local endpoints.

The legacy Go process environment variables remain supported when no saved setting overrides them:
- `LLM_BASE_URL` and `LLM_MODEL` configure the compatible endpoint and model.
- `LLM_API_KEY` is optional for local endpoints and stays in the Go process.
- `LLM_TIMEOUT`, `LLM_MAX_TOKENS`, and `LLM_TEMPERATURE` are optional generation settings.
- `LLM_ALLOW_INSECURE_LOCAL_HTTP=true` permits plain HTTP only for loopback hosts such as `localhost`.
- `DEEPGRAM_API_KEY` supplies the Deepgram key when no key is saved in Windows Credential Manager.

Example PowerShell setup for the current process (replace placeholders; do not commit real credentials):

```powershell
$env:DEEPGRAM_API_KEY = "your-deepgram-api-key"

$env:LLM_BASE_URL = "https://your-provider.example/v1"
$env:LLM_MODEL = "your-model"
$env:LLM_API_KEY = "your-api-key"
$env:LLM_TIMEOUT = "30s"
$env:LLM_MAX_TOKENS = "256"
```

The application displays provider/model status and provides an explicit enable/disable control for LLM hints. While disabled, no interview text or profile data is sent. When enabled, cumulative text snapshots of the current Flux turn and bounded saved profile context are transmitted for semantic detection and hint generation; the API key remains in Go and is never exposed to frontend bindings. The WASAPI v0.1.1 dependency remains an evaluation candidate pending further review and integrated physical soak testing.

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
- Raw audio is not persisted. The transcription coordinator sends only system-audio frames to Deepgram when explicitly enabled.
- Continuous PCM stays in Go and is not passed through Vue/WebView.
- Capture starts only after explicit user action; participant authorization is handled outside the application.
- External STT/LLM providers are isolated behind application-owned interfaces.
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
