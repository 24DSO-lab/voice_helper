# ADR-0012: Store provider settings locally and API keys in Windows Credential Manager

- **Status:** Accepted
- **Date:** 2026-12-14
- **Deciders:** Project maintainers
- **Related:** [ADR-0007](0007-deepgram-nova3-multilingual.md), [ADR-0010](0010-openai-compatible-llm-api.md), [ADR-0011](0011-local-candidate-profile.md)

## Context

The MVP currently reads Deepgram and OpenAI-compatible LLM configuration from Go process environment variables. This keeps secrets out of the frontend, but makes routine provider setup inconvenient and provides no in-app way to inspect or update non-secret settings.

Provider configuration must remain backend-owned. API keys must never be returned to Vue, stored in the candidate profile database, written to logs, or packaged into the application. The LLM provider is constructed during startup and Deepgram sessions are created when transcription starts.

## Options considered

1. **Keep environment variables only.** Secure from frontend exposure, but inconvenient for normal desktop use.
2. **Store all settings in SQLite or JSON.** Simple, but API keys would be stored beside profile data unless a separate encryption design were added.
3. **Store non-secret settings in a local JSON file and credentials in Windows Credential Manager.** Keeps configuration straightforward while delegating secret protection to the operating system.
4. **Build a custom encrypted secret store.** Adds cryptographic and key-management responsibilities the application should not own.

## Decision

Use a small provider-settings module. Persist non-secret settings in `%LOCALAPPDATA%/Voice Helper/settings.json`. Store Deepgram and LLM API keys separately in Windows Credential Manager through a Go keyring adapter. Keep environment-variable configuration as a backwards-compatible fallback when saved settings are absent.

Expose only non-secret settings and boolean credential-presence indicators through Wails bindings. API keys are write-only from the frontend: blank inputs preserve existing credentials, and explicit clear actions delete them. Apply saved configuration on application startup. Saving settings or credentials requires an application restart; do not hot-swap active transcription or generation sessions in this slice.

Deepgram remains Nova-3 with Russian language and system-audio-only streaming. The initial UI exposes its endpointing interval, not arbitrary model/language changes. The LLM remains OpenAI Chat Completions-compatible.

## Consequences

### Positive
- Users can configure providers without PowerShell.
- API keys are protected by the OS credential store and never need to be read back by Vue.
- Existing environment-based setups continue to work as a fallback.
- Restart-only application avoids unsafe mutation of active provider sessions.

### Negative / trade-offs
- The keyring depends on the current Windows user profile and credential store availability.
- Non-secret settings are stored as local JSON and are not encrypted by the application.
- Changes are not applied until the application restarts.

### Follow-up
- Add validation and tests for settings persistence and provider configuration.
- Consider a provider connection-test action separately; it must not transmit interview content.

## Implementation

- [ ] Add persistent non-secret provider settings and keyring-backed credential storage.
- [ ] Add Wails methods to read status, save settings/credentials, and clear credentials without returning secrets.
- [ ] Add Russian-language provider settings UI with restart notice and data-flow disclosure.
- [ ] Document migration/fallback behavior and credential storage.

## Acceptance criteria

- [ ] No API key is returned by any Wails method or exposed to frontend bindings.
- [ ] API keys are stored only in the OS credential store, never in SQLite, JSON, logs, or repository files.
- [ ] Blank secret fields preserve stored keys; explicit clear actions remove them.
- [ ] Existing environment variables continue to work when saved settings are absent.
- [ ] LLM and Deepgram continue to use their existing explicit transmission controls.
- [ ] Settings validation rejects invalid endpoints and generation bounds before persistence.

## Verification

Not yet verified. CI and Windows desktop testing are required.
