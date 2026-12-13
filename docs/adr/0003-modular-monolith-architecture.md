# ADR-0003: Use a modular monolith for application architecture

- **Status:** Accepted
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0002](0002-application-technology-stack.md)

## Context

The application combines Windows-specific audio capture, streaming transcription, interview-session state, question detection, LLM-based suggestions, candidate profile data, configuration, and local persistence.

These capabilities have different responsibilities and lifecycles, but the MVP is a single-user desktop application. Introducing distributed services would add deployment, communication, observability, and failure-handling costs before there is a demonstrated need.

At the same time, placing all behavior in a single undifferentiated package would make provider replacement, testing, and future changes unnecessarily risky.

## Options considered

1. **Modular monolith.** One desktop application and deployment unit with clear internal module boundaries. This keeps operational complexity low while supporting independent testing and provider replacement.
2. **Microservices.** Strong deployment isolation, but introduces network boundaries and operational overhead that are not justified for the current desktop MVP.
3. **Unstructured monolith.** Initially simple, but tends to couple unrelated responsibilities and makes later changes harder to reason about.

## Decision

Use a Modular Monolith. Keep one application process and deployment unit, with internal modules organized around product responsibilities.

The initial responsibility areas are:

| Module | Responsibility |
| --- | --- |
| `audio` | Native audio device discovery, capture, stream lifecycle, and audio frame delivery |
| `transcription` | Streaming STT provider integration and transcript assembly |
| `interview` | Interview session lifecycle and conversation state |
| `questiondetector` | Candidate question detection and deduplication |
| `llm` | LLM provider integration and suggestion generation |
| `profile` | Candidate resume and vacancy context |
| `storage` | SQLite persistence and data lifecycle |
| `config` | Application configuration and secret/configuration access |

These are responsibility boundaries, not a requirement to create a package for every name immediately. Adapt the concrete folder and package structure to the actual scaffold. Do not introduce empty packages or abstractions before there is behavior that needs them.

Dependencies should point toward application-owned contracts where practical. In particular, concrete STT and LLM vendors must not become dependencies of question detection or interview state. The frontend communicates with application services through Wails bindings/events and must not own native audio capture.

Avoid circular dependencies. Keep cross-module interfaces small and introduce them when a real boundary or test seam requires them. Do not split the application into separate processes or services without a new ADR supported by measurable requirements.

## Consequences

### Positive
- The MVP remains straightforward to build, run, and distribute.
- Responsibilities can be tested independently without distributed infrastructure.
- STT and LLM providers can be replaced without spreading vendor-specific types through the application.
- Audio capture remains isolated from UI and AI orchestration.

### Negative / trade-offs
- Module boundaries must be maintained through code review and tests; Go package boundaries alone do not guarantee good architecture.
- A modular monolith still requires careful lifecycle and concurrency management, especially for audio streams and streaming sessions.

### Follow-up
- Establish the concrete package layout when the application scaffold exists.
- Add tests for important module contracts and lifecycle behavior as modules are implemented.
- Revisit process boundaries only if profiling, reliability, deployment, or scaling requirements demonstrate a real need.

## Implementation

- [ ] Create the initial application structure using responsibility boundaries appropriate to the scaffold.
- [ ] Keep provider-specific STT and LLM code behind application-owned interfaces.
- [ ] Add tests that protect important module contracts and prevent circular dependencies where practical.

## Acceptance criteria

- [ ] The application remains one desktop deployment unit for the MVP.
- [ ] Audio capture, transcription, interview state, question detection, LLM integration, profile, storage, and configuration responsibilities are not collapsed into one package.
- [ ] Concrete STT/LLM provider types do not leak into unrelated application modules.
- [ ] No microservice or secondary backend process is introduced without a documented decision.

## Verification

This ADR records the agreed architecture direction. The repository currently has no application scaffold to inspect, so concrete package boundaries and dependency rules remain to be verified during implementation. No code-level verification is claimed.
