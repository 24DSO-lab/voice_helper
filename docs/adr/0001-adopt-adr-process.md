# ADR-0001: Adopt ADRs as the architecture decision and implementation tracking process

- **Status:** Accepted
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [AGENTS.md](../../AGENTS.md)

## Context

The project is at an early stage and its architecture, technology choices, and implementation plan need to remain understandable across development sessions and contributors, including AI coding agents.

Recording decisions only in chat, commit messages, or issue discussions makes it difficult to recover why a choice was made, which alternatives were considered, and whether the resulting work has actually been verified. A lightweight, version-controlled decision log is needed without turning routine implementation into excessive documentation.

## Options considered

1. **Architecture Decision Records (ADRs).** A small Markdown document for each significant decision, reviewed and versioned with the code. This preserves rationale and history while keeping the process lightweight.
2. **One continuously edited architecture document.** Easier to start, but historical decisions and the reasons for changes can become difficult to distinguish.
3. **Issues and pull requests only.** Useful for execution and review, but not a durable, coherent index of architectural rationale.

## Decision

Adopt lightweight, numbered ADRs in `docs/adr/` as the canonical record for significant architecture and technology decisions.

Each ADR records context, options considered, the decision, consequences, implementation tasks, acceptance criteria, and verification evidence. Use the status lifecycle documented in [docs/adr/README.md](README.md).

Accepted ADRs are not silently rewritten when decisions change. Record a new ADR referencing the previous one and mark the previous record as superseded. Pull requests that implement or materially change an accepted decision should reference the relevant ADR.

Routine code-level choices do not require a new ADR unless they materially affect architecture, security, privacy, technology direction, or long-term maintenance.

## Consequences

### Positive
- Architectural rationale is reviewable and versioned alongside the code.
- Contributors and AI agents can discover current decisions and implementation progress.
- Changes to accepted decisions retain an auditable history.
- Acceptance criteria and verification evidence distinguish implemented work from work that has merely been planned.

### Negative / trade-offs
- Significant decisions require a small amount of documentation and review.
- ADR status and implementation checklists must be maintained to remain trustworthy.

### Follow-up
- Apply this process to future significant architectural decisions.
- Keep the ADR index in [docs/adr/README.md](README.md) current.
- Reference relevant ADRs in implementation pull requests.

## Implementation

- [x] Add ADR directory conventions, status lifecycle, index, and template.
- [x] Record adoption of the ADR process.
- [x] Add the current agreed technology stack as an ADR.
- [x] Require ADR-aware workflow in `AGENTS.md`.

## Acceptance criteria

- [x] A contributor can find the ADR process and template from `docs/adr/README.md`.
- [x] The first accepted ADR explains why and how the project uses ADRs.
- [x] Repository agent instructions explain when ADRs are required and how to update them.

## Verification

Documentation consistency was reviewed as part of this change. Automated tests and application builds are not applicable to this documentation-only change.
