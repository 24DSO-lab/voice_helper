# ADR-0019: Stabilize Flux snapshots before publishing interview answers

- **Status:** Superseded
- **Date:** 2026-12-14
- **Deciders:** Project maintainers
- **Related:** [ADR-0016](0016-single-call-streaming-llm-responses.md), [ADR-0017](0017-early-flux-question-detection-and-queue.md)

## Context

Flux emits cumulative transcript snapshots while a person is speaking. The early-question pipeline currently starts its first LLM analysis after 650 ms and follow-up analysis after 300 ms. A brief pause, cough, hesitation, or stutter can therefore make an incomplete clause look like a complete question. The LLM may begin streaming an answer before the speaker resumes and completes the thought.

## Decision

1. Debounce transcript snapshots. Any new snapshot replaces the pending analysis deadline instead of leaving the original timer in place.
2. Use a conservative 1.8-second quiet window for ordinary `Update`, `EagerEndOfTurn`, and `TurnResumed` snapshots. Flux `EndOfTurn` uses a shorter 500 ms settle window because Flux has already applied endpointing.
3. If the cumulative text changes while an LLM request for the same Flux turn is active, cancel and invalidate that request. A `TurnResumed` event also invalidates the active result even if the text is unchanged.
4. Discard any in-progress workspace answer card belonging to an invalidated generation. The latest cumulative snapshot is then analyzed after the quiet window.
5. Keep the existing single-request queue and Flux turn ordering. Do not start parallel LLM requests.

## Consequences

### Positive
- Short pauses and transcript revisions are less likely to trigger premature answers.
- Stale streamed answers are cancelled and removed when Flux reports that the same turn continued.
- Repeated updates reset the quiet timer, so analysis uses the latest cumulative snapshot.

### Negative / trade-offs
- Answers appear later; normal snapshots wait 1.8 seconds before analysis.
- A pause longer than the quiet window can still be mistaken for a completed question. No silence-based strategy can perfectly distinguish a long hesitation from the end of a question.
- If an answer was already fully published before the speaker resumes, later continuation cannot always be known in advance. The next iteration may add a separate answer-commit delay if real interview logs show this is still frequent.

## Implementation

- [x] Debounce Flux snapshots and increase the quiet window.
- [x] Cancel and invalidate active analysis when the same turn continues.
- [x] Discard invalidated in-progress answer cards.
- [x] Add regression tests for snapshot changes, `TurnResumed`, and debounce reset.
- [ ] Verify CI, race tests, and Windows build.
- [ ] Validate with real speech containing coughs, stutters, and mid-question pauses.

## Verification

Not yet verified. CI and a Windows interview test are required.


## Superseded

The implementation was rolled back after real-world testing showed a severe regression: only the first question was handled reliably and subsequent questions stopped being surfaced. The next design must preserve queue progress and must not invalidate the global LLM generation for every transcript revision. See ADR-0020.
