# ADR-0020: Defer silence-based Flux stabilization

- **Status:** Accepted
- **Date:** 2026-12-15
- **Deciders:** Project maintainers
- **Related:** [ADR-0017](0017-early-flux-question-detection-and-queue.md), [ADR-0019](0019-flux-question-stabilization.md)

## Context

The first attempt to stabilize Flux snapshots used longer quiet windows and cancelled active LLM analysis whenever the cumulative transcript changed. Real-world testing showed a severe regression: after one question was recognized, subsequent questions were no longer handled reliably.

## Decision

Roll back the ADR-0019 implementation and restore the previous Flux question scheduling intervals. Do not retry silence-based stabilization by cancelling the active global LLM generation on every transcript update.

A future implementation must:
- preserve queue progress across Flux turn boundaries;
- distinguish an updated snapshot from a new question without discarding the active queue item;
- keep one active LLM request and avoid stale answer publication through request-local state, not by invalidating unrelated generations;
- be validated against a real diagnostic session before changing default timing.

## Consequences

- Question detection returns to the previous latency and queue behavior.
- Premature answers during pauses are not fully solved yet.
- Further work is deferred until diagnostic logs identify exactly where subsequent questions stop progressing.

## Implementation

- [x] Revert the ADR-0019 scheduling and cancellation behavior.
- [x] Remove frontend handling for discarded generations.
- [x] Remove regression tests tied to the reverted behavior.
- [ ] Verify CI and test on Windows.
- [ ] Inspect a diagnostic session showing the one-question-only regression.

## Verification

Not yet verified. CI and a Windows interview test are required.
