# ADR-0014: Write local structured diagnostic logs for transcription sessions

- **Status:** In Progress
- **Date:** 2026-12-14
- **Deciders:** Project maintainers
- **Related:** [ADR-0006](0006-go-streaming-transcription-pipeline.md), [ADR-0008](0008-system-audio-only-stt.md), [ADR-0010](0010-openai-compatible-llm-api.md), [ADR-0013](0013-llm-semantic-question-classification.md)

## Context

When a transcript is visible in Diagnostics but no question or hint appears in the workspace, the current application provides too little evidence to identify which stage failed. Transcript fragment assembly, question detection, LLM request gating, provider errors, and response delivery are not observable as one correlated timeline.

Testing requires a shareable log that records when text was captured, how finalized segments were assembled, what the detector decided, whether an LLM request was sent, what sanitized prompt was sent, what the provider returned, and how long each step took.

The log must not become an audio recording or a second copy of the candidate's full profile.

## Options considered

1. **Rely on UI screenshots and manual reproduction.** Minimal implementation, but it cannot reveal hidden request gating, exact event ordering, or provider errors.
2. **Write structured local JSON Lines logs.** Provides timestamped, machine-readable event sequences that can be shared for debugging. It stores transcript text locally and therefore requires clear disclosure and careful redaction.
3. **Send telemetry to a remote service.** Could simplify centralized analysis but introduces a new external data recipient and is unnecessary for this internal debugging workflow.

## Decision

Write one JSON Lines file for each active transcription session under the user's LocalAppData directory, in Voice Helper/logs. Start logging when transcription starts and close the file when transcription stops or the application shuts down.

Record:
- timestamp, session ID, and monotonically increasing event sequence;
- every Deepgram transcript result, including partial/final and speech-boundary flags, transcript text, and provider-relative start/duration;
- audio stream state transitions and errors (without logging signal samples or PCM);
- every completed assembled utterance, segment count, duplicate status, and detector decision/reason;
- whether a question event was emitted and why LLM hint generation was or was not invoked;
- LLM enable/disable, request start, provider/model, sanitized messages, request size, response text, success/error, and elapsed time;
- transcription state transitions and errors.

Privacy and safety constraints:
- Never record raw audio/PCM, microphone audio, API keys, authorization headers, or other credentials.
- Transcript text and LLM responses are recorded locally because they are required to diagnose this pipeline.
- The exact question and system prompt are visible in the log. Candidate resume and vacancy contents are redacted from logged LLM messages; only their character counts are retained.
- Do not log provider URLs or headers that may contain secrets.
- The UI must disclose that transcript fragments and LLM responses are written to a local file and show the current file path and logging state.
- Logging failure must not stop audio capture or transcription; surface the logging error in Diagnostics.

The log is created only alongside the explicitly started transcription session. It is not uploaded or transmitted by the application.

## Consequences

### Positive
- A missing hint can be traced to transcript assembly, detector rejection, disabled/unavailable LLM, rate limiting, provider failure, or response handling.
- Timestamps and event sequence numbers make timing and ordering explicit.
- Logs can be shared for debugging without exposing the candidate resume or vacancy contents.
- The same event model can later capture semantic classifier request/result events without changing the log format.

### Negative / trade-offs
- Transcript text and model responses are sensitive conversation data stored locally until the user deletes the files.
- Logs consume disk space in proportion to transcription activity.
- Profile contents are intentionally not fully visible in logs, so a prompt can be inspected but not reconstructed byte-for-byte when profile context is included.
- Logging adds small synchronous file-write overhead to transcript callbacks.

### Follow-up
- Add user-accessible log retention/deletion controls if logs become a regular product feature.
- Consider a maximum session log size and retention policy before broad distribution.
- Extend the event model with semantic classifier events when ADR-0013 is implemented.

## Implementation

- [x] Add a JSON Lines session logger with timestamps, sequence numbers, and bounded text fields.
- [x] Log transcript fragments, assembled utterances, detector decisions, LLM request/response, and errors.
- [x] Redact candidate resume/vacancy contents from logged prompts.
- [x] Show log state, disclosure, and file path in Diagnostics.
- [ ] Verify Go tests, frontend typecheck/build, and Windows desktop build in CI.

## Acceptance criteria

- [x] A log file is created when transcription starts and closed when it stops.
- [x] Each record contains a UTC timestamp, session ID, sequence, and event type.
- [x] A completed utterance rejected by the detector is still recorded, with the reason and explicit indication that LLM was not invoked.
- [x] LLM request start, sanitized messages, response/error, and elapsed time are recorded.
- [x] Raw audio, PCM, microphone audio, API keys, and resume/vacancy contents are not written to the log.
- [x] Logging failure does not block transcription.
- [x] The Diagnostics UI displays the active state and log path.

## Verification

Pending CI and manual testing with a real interview session.
