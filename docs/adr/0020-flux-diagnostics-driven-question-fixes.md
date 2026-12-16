# ADR-0020: Fix Flux question detection found in real session logs

- **Status:** In Progress
- **Date:** 2026-12-16
- **Deciders:** Project maintainers
- **Related:** [ADR-0016](0016-single-call-streaming-llm-responses.md), [ADR-0017](0017-early-flux-question-detection-and-queue.md), [ADR-0019](0019-flux-question-stabilization.md)

## Context

A 309-second diagnostic session (11 Flux turns, 11 LLM requests) showed:

- Flux sends `Update` about every 250 ms even when the transcript is unchanged. The ADR-0019 quiet window was restarted by every event, so it never elapsed: all 11 analyses started 500 ms after `EndOfTurn`, and early detection never ran.
- Four requests ended with "extracted question is not present in the current turn" and the UI showed "Не удалось обработать речевой ход". In three of them the current fragment was the candidate's own speech and the question the model extracted was in the previous-context block. Rejecting it was correct, but it was reported as a provider failure.
- The strict `strings.Contains` check also rejects a correct question when the model changes case, punctuation or "ё/е".
- Already-answered questions were deduplicated by exact normalized text, so a truncated question and its later, longer form count as two questions.
- The previous-context block was written newest-first.
- The raw model output was not logged, so rejected requests could not be diagnosed.

A second session (42 requests, 28 turns, 522 s) showed that answers were slow because of queueing, not model latency (median first token 0.75 s): the median time from the end of a turn to the displayed question was 13.6 s, up to 49 s. Text changes arrive about 2.4 times per second, so a single global quiet window almost never elapsed (22 gaps of 1.8 s or more in 522 s). A pending follow-up pass for an older turn waited 82 s while the next turn was being spoken. Only 1 of 14 follow-up passes found another question, and 61 s of 87 s of LLM time went to requests that produced no answer. Several of these were rejected only after the model had written a full answer (up to 9.9 s).

## Decision

1. Restart the quiet window only when the snapshot text changes or the event is not `Update`.
2. Validate the extracted question against the current turn with a normalized (case, punctuation, ё/е insensitive) token comparison.
3. Treat a question that is not in the current turn as `statement` with a rejection reason, not as a provider error. Malformed protocol output remains an error.
4. Treat a question as already processed if it equals, extends, or is a truncation of a processed question (`SameQuestion`).
5. Write the context block oldest-first and tell the model that `QUESTION` must quote the current fragment only and that the candidate's own speech is not a question to the candidate.
6. Log `reject_reason` and, for rejected or failed requests, the raw model output.
7. Keep the quiet window per turn (`notBefore`) and arm one timer for the earliest pending turn, so changes in the current turn do not postpone older turns.
8. Run the follow-up pass only if at least four tokens follow the answered question, and after 400 ms instead of 1.2 s.
9. Abort the streaming request as soon as the extracted question is rejected.

## Consequences

### Positive
- Early analysis actually runs on pauses inside long turns.
- The false error message disappears for correctly rejected questions.
- A growing transcript no longer yields several answers to one question.

### Negative / trade-offs
- With the quiet window working, a pause longer than 1.8 s inside a question can again trigger analysis of an incomplete sentence. Containment-based deduplication stops duplicate answers but not the first early one.
- A longer question that merely extends an answered one is suppressed instead of re-answered.
- Raw model output for rejected requests is written to the local diagnostic log.

### Follow-up
- Analyze only completed sentences (`CommittedPrefix`) until `EndOfTurn`, and invalidate active analysis only when that prefix changes.
- Analyze only text after the last processed question in long turns.
- Investigate system-audio routing: sessions contained the candidate's own speech, and Flux merged both voices into turns of 40-100 seconds.

## Implementation

- [x] Timer restarts only on text change or non-`Update` events.
- [x] Normalized containment check and out-of-turn handling.
- [x] `SameQuestion` deduplication.
- [x] Chronological context and prompt clarification.
- [x] Raw output and reject reason in the diagnostic log.
- [x] Per-turn quiet window, conditional follow-up pass, early abort of rejected streams.
- [ ] Completed-sentence gating and tail-only analysis.

## Acceptance criteria

- [ ] No "Не удалось обработать речевой ход" for questions rejected as not in the current turn.
- [ ] Analyses start before `EndOfTurn` in turns longer than the quiet window.
- [ ] A truncated and an extended form of one question produce one answer.
- [ ] Median time from the end of a turn to the displayed question is below 4 s in a conversation with short turns.

## Verification

`internal/llm` tests pass locally; the Windows CI run and a real interview session are pending.
