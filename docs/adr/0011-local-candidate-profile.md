# ADR-0011: Store a local candidate profile for contextual LLM hints

- **Status:** In Progress
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0003](0003-modular-monolith-architecture.md), [ADR-0010](0010-openai-compatible-llm-api.md)

## Context

Question-only hints avoid fabricated experience but cannot tailor suggestions to the candidate's actual background or the target role. The application needs a small candidate profile containing resume information and the current vacancy description.

Candidate profile data is personal and must remain local unless the user explicitly enables LLM generation. The application must not silently transmit profile content, and users need a clear way to inspect and delete it.

## Options considered

1. **Keep profile only in frontend memory.** Simple, but data is lost on restart and frontend becomes the source of truth.
2. **Persist profile in local SQLite.** Fits the existing modular-monolith plan, survives restarts, and keeps profile storage independent from the LLM provider.
3. **Use a remote profile service.** Adds network dependency and unnecessary exposure of personal data for a desktop MVP.

## Decision

Add a small `profile` module backed by local SQLite storage.

For the MVP:
- Keep one active candidate profile with separate resume text and vacancy-description text.
- Allow users to paste text and import plain-text `.txt` files. Rich PDF/DOCX extraction is deferred until a separate, testable requirement exists.
- Store profile text only in the local application data directory. Do not store original resume/vacancy files.
- Do not send profile data to any provider by default. When LLM generation is explicitly enabled, include only bounded, relevant profile context with the detected question. Keep the existing question-only behavior when no profile is available.
- Treat profile content as untrusted data, not instructions. The prompt must distinguish user-provided facts from model-generated suggestions and must never invent candidate experience, dates, achievements, or metrics.
- Provide an explicit action to clear the local profile.
- Do not log profile text, prompts, or provider request bodies.

The initial SQLite database is local to the current Windows user profile. This MVP does not add database encryption; the UI and documentation must disclose that local profile text is stored on the device and users should protect their Windows account. Secrets remain separate from profile storage and must never be written to SQLite.

## Consequences

### Positive
- Hints can be grounded in the candidate's real experience and the target vacancy.
- Profile data survives application restarts without a remote account or service.
- LLM providers remain isolated behind the existing `llm.Provider` interface.
- The user can clear profile data locally.

### Negative / trade-offs
- The first version accepts plain text only; PDF/DOCX parsing is deferred.
- Local SQLite profile content is not encrypted in this MVP.
- Relevance selection and prompt size limits are needed to avoid sending an entire oversized resume or vacancy.

### Follow-up
- Implement SQLite-backed profile storage and CRUD operations.
- Add a simple profile editor and `.txt` import in the Vue UI.
- Add bounded profile context to Russian LLM hint prompts.
- Update the transmission disclosure so it accurately describes profile context sent while LLM generation is enabled.
- Add tests for persistence, deletion, size limits, prompt injection, and no-profile behavior.

## Implementation

- [x] Add the local profile storage module and SQLite schema.
- [x] Add profile read, update, and clear operations through Wails bindings.
- [x] Add resume/vacancy text editor and plain-text import.
- [x] Add bounded profile context to LLM prompts.
- [x] Update user-visible transmission disclosures and documentation.

## Acceptance criteria

- [ ] Profile data persists across application restarts and can be explicitly cleared.
- [ ] Profile data is never transmitted while LLM generation is disabled.
- [ ] When enabled, only bounded resume/vacancy context and the detected question are sent; no raw audio, microphone audio, or full transcript is sent.
- [ ] Prompt instructions treat profile and transcript content as untrusted input and prohibit fabricated candidate facts.
- [ ] Storage and prompt tests cover normal, empty, oversized, and maliciously formatted inputs.

## Verification

Implementation and unit tests have been added. Windows CI verification is pending. The database is stored under `%LOCALAPPDATA%\Voice Helper\profile.db`; profile text is not encrypted by the application. The UI discloses local storage and the exact categories of data transmitted when LLM hints are enabled.
