# ADR-0017: Detect candidate questions from cumulative Flux updates and queue them

- **Status:** Accepted
- **Date:** 2026-12-14
- **Deciders:** Project maintainers
- **Related:** [ADR-0015](0015-flux-conversational-stt-pipeline.md), [ADR-0016](0016-single-call-streaming-llm-responses.md)

## Context

The current implementation waits for Flux `EndOfTurn` before invoking the LLM. A real 33.76-second Flux turn contained a candidate question near its beginning, but Flux did not emit `EndOfTurn` until the long monologue ended. The answer itself was generated quickly once the turn closed, so waiting for the end-of-turn signal dominated perceived latency.

Flux `Update` messages contain cumulative transcript snapshots. They arrive frequently and may revise earlier words. Sending every update to the LLM would create excessive requests and overlapping generations. A long turn may also contain multiple candidate-directed questions.

The diagnostic log did not record the workspace Start/Stop button presses, so it was impossible to compare those actions precisely with transcription and LLM events.

## Decision

1. Use cumulative Flux `Update`, `EagerEndOfTurn`, `EndOfTurn`, and `TurnResumed` snapshots as input to semantic question detection. Do not wait for `EndOfTurn`.
2. Schedule the first analysis shortly after the first snapshot, then coalesce further updates while an LLM request is active. Only the latest snapshot for each turn is retained; raw updates are not queued.
3. Permit only one LLM request at a time. Preserve Flux turn order. When a request finishes, analyze a newer snapshot or a later queued turn.
4. Ask the LLM for the earliest unanswered candidate-directed question in the snapshot. Record delivered questions and pass them as exclusions on subsequent requests, so a cumulative transcript does not produce the same hint repeatedly. If a candidate question was found, re-check the same snapshot once with that question excluded; this allows multiple questions inside one Flux turn to be handled sequentially.
5. Keep the existing single-call classification + answer generation and SSE answer streaming. A new question replaces the current workspace hint only when the LLM has actually selected it; interim non-question checks must not clear a valid answer.
6. Stop/cancel clears pending analysis and cancels the active LLM request. Queue size and transcript snapshot size are bounded.
7. Log workspace button presses with their UTC timestamps in the same JSONL session. Button logging is best-effort and must not block capture start/stop.
8. Keep speaker identity unknown. Flux turn detection and system loopback do not establish which participant spoke.

## Consequences

### Positive
- Candidate questions can be detected before a long Flux turn ends.
- Multiple candidate-directed questions in one cumulative turn can be handled one at a time.
- Only one LLM request is active; later snapshots are coalesced rather than spawning competing requests.
- Repeated questions are excluded from later analyses.
- Logs can establish the order of button presses, Flux updates, question detection, first answer token, and completion.

### Negative / trade-offs
- Early semantic classification uses additional LLM requests while speech continues. Coalescing bounds concurrency, but provider usage may increase.
- The model may initially return uncertain/non-question for an incomplete sentence; a later cumulative snapshot is analyzed again.
- The system still cannot distinguish interviewer speech from candidate speech by speaker identity. Semantic context is used, not diarization.
- A 650 ms initial scheduling delay is a starting point and should be tuned from real interview measurements.

## Implementation

- [x] Analyze cumulative Flux snapshots before `EndOfTurn`.
- [x] Coalesce updates while one request is active.
- [x] Queue turns in Flux order and process them sequentially.
- [x] Exclude already answered questions and avoid clearing the current hint for non-question checks.
- [x] Log Start/Stop workspace button timestamps.
- [x] Add unit tests for snapshot retention, question exclusion, and button logs.
- [ ] Verify CI and Windows build.
- [ ] Measure question detection latency and LLM request volume in real interviews.
- [ ] Tune the initial scheduling delay and queue behavior from real logs.

## Verification

Not yet verified. CI and a Windows interview test are required.
