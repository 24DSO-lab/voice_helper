# Architecture Decision Records

This directory contains the project's durable architecture decisions and their implementation/verification status.

## Principles

- Create an ADR for a significant decision that affects architecture, technology, security, privacy, data, or long-term maintenance.
- Keep one ADR focused on one decision. Do not create an ADR for every routine implementation detail.
- Write the context and alternatives before recording the decision. Explain important consequences and trade-offs.
- Accepted ADRs are immutable historical records. If a decision changes, create a new ADR that links to the previous one; mark the previous ADR as `Superseded`.
- Link relevant ADRs from pull requests and implementation notes.
- Update implementation checkboxes and verification evidence only after the work has actually been completed or checked.
- An ADR may be accepted before implementation is complete. Its status must make that distinction clear.
- Prefer concise, actionable records over speculative technical specifications.

## Status lifecycle

Use one of these statuses:

| Status | Meaning |
| --- | --- |
| Proposed | Under discussion; not yet approved. |
| Accepted | Decision approved; implementation may not have started. |
| In Progress | Implementation is underway. |
| Implemented | Planned implementation is complete, but verification may remain. |
| Verified | Implementation and its acceptance criteria have been checked. |
| Superseded | Replaced by a later ADR. |
| Rejected | Considered and explicitly not selected. |

Status describes the current state of the decision and its implementation. Use the Implementation and Verification sections to show concrete progress and evidence.

## Numbering and filenames

- Use monotonically increasing four-digit numbers: `0001`, `0002`, and so on.
- Use lowercase kebab-case filenames: `NNNN-short-decision-title.md`.
- Do not reuse numbers, including for rejected or superseded decisions.
- Add new ADRs to the index below in numerical order.

## Index

| ADR | Decision | Status |
| --- | --- | --- |
| [0001](0001-adopt-adr-process.md) | Adopt ADRs as the architecture decision and implementation tracking process | Accepted |
| [0002](0002-application-technology-stack.md) | Application technology stack | In Progress |
| [0003](0003-modular-monolith-architecture.md) | Use a modular monolith for application architecture | Accepted |
| [0004](0004-wasapi-audio-capture-architecture.md) | Capture system audio and microphone as independent Go-managed streams | In Progress |
| [0005](0005-go-audio-engine-lifecycle.md) | Introduce a Go-owned Audio Engine with bounded source-specific PCM delivery | In Progress |
| [0006](0006-go-streaming-transcription-pipeline.md) | Add a Go-owned streaming transcription pipeline | In Progress |
| [0007](0007-deepgram-nova3-multilingual.md) | Select Deepgram Nova-3 Multilingual for the first streaming STT adapter | Superseded by ADR-0015 |
| [0008](0008-system-audio-only-stt.md) | Transcribe system audio only in the MVP; keep microphone audio local | In Progress |
| [0009](0009-potential-question-detection.md) | Detect potential questions from finalized system-audio utterances | Superseded by ADR-0013 |
| [0010](0010-openai-compatible-llm-api.md) | Use an OpenAI-compatible Chat Completions API for interchangeable LLM providers | In Progress |
| [0011](0011-local-candidate-profile.md) | Store a local candidate profile for contextual LLM hints | In Progress |
| [0012](0012-provider-settings-and-credentials.md) | Store provider settings locally and API keys in Windows Credential Manager | Accepted |
| [0013](0013-llm-semantic-question-classification.md) | Use LLM semantic classification for interview-question detection | Superseded by ADR-0015 |
| [0014](0014-local-diagnostic-session-logging.md) | Write local structured diagnostic logs for transcription sessions | In Progress |
| [0015](0015-flux-conversational-stt-pipeline.md) | Use Flux conversational STT and a single streaming response pipeline | In Progress |
| [0016](0016-single-call-streaming-llm-responses.md) | Combine turn classification and answer generation in one streaming LLM request | In Progress |
| [0017](0017-early-flux-question-detection-and-queue.md) | Detect questions from cumulative Flux updates and queue them sequentially | Accepted |
| [0018](0018-screen-capture-protection.md) | Exclude the application window from supported screen-capture paths using Wails content protection | In Progress |
| [0019](0019-flux-question-stabilization.md) | Stabilize Flux transcript snapshots before classifying and publishing interview answers | Superseded by ADR-0020 |
| [0020](0020-defer-flux-stabilization.md) | Defer silence-based stabilization until it can preserve question-queue progress | Accepted |

## ADR template

Copy this template when creating a new record:

```markdown
# ADR-NNNN: Short decision title

- **Status:** Proposed
- **Date:** YYYY-MM-DD
- **Deciders:** Project maintainers
- **Related:** Links to related ADRs, issues, or pull requests

## Context

What problem or decision needs to be addressed? Include relevant constraints.

## Options considered

1. **Option A** — benefits and drawbacks.
2. **Option B** — benefits and drawbacks.
3. **Do nothing / defer** — consequences, where relevant.

## Decision

State the selected option clearly and explain why.

## Consequences

### Positive
- ...

### Negative / trade-offs
- ...

### Follow-up
- ...

## Implementation

- [ ] Concrete implementation task.

## Acceptance criteria

- [ ] Observable condition that must hold.

## Verification

Not yet verified. Add commands, test results, links, or other evidence after checking.
```
