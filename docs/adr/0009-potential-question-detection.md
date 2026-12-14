# ADR-0009: Detect potential interview questions from finalized system-audio utterances

- **Status:** Superseded
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0006](0006-go-streaming-transcription-pipeline.md), [ADR-0008](0008-system-audio-only-stt.md), [ADR-0013](0013-llm-semantic-question-classification.md)

## Context

The MVP needs to highlight likely interviewer questions from the system-audio transcript. Deepgram emits interim hypotheses and may split one utterance into multiple finalized segments. Running detection on every partial result would create unstable and duplicate alerts. System audio can also contain other remote voices or non-interviewer speech, so source information alone does not prove speaker identity.

## Options considered

1. **Run an LLM on every transcript event.** Flexible, but adds latency, cost, privacy exposure, and unstable results on incomplete text.
2. **Use deterministic heuristics on every transcript fragment.** Cheap, but partial fragments and segmented utterances produce false positives and duplicate alerts.
3. **Assemble finalized segments and apply simple heuristics.** Predictable, testable, inexpensive, and sufficient for an initial detector; it will miss some indirect questions.

## Decision

Implement a Go-only deterministic detector that:
- ignores interim transcript hypotheses;
- assembles finalized Deepgram segments until the speech boundary (speech_final);
- recognizes explicit question punctuation, common Russian interrogative openings and interview prompts;
- suppresses an immediately repeated identical utterance;
- emits a **potential question** event, never a claim that the interviewer definitely spoke it.

No LLM call or transcript persistence is introduced in this stage. Russian is the only supported language in this MVP stage, including the Deepgram STT request (language=ru).

## Consequences

### Positive
- No additional provider cost or external data transfer.
- Stable, unit-testable behavior independent of audio devices and network.
- The frontend can distinguish detected questions from the full transcript.

### Negative / trade-offs
- Heuristics will miss indirect or unusually phrased questions and can flag non-interviewer system-audio speech.
- Language coverage is intentionally limited to Russian. Deepgram is configured for Russian; English-only utterances are not in scope and are ignored by the question detector, including those ending in a question mark.

### Follow-up
- Evaluate precision/recall against real interview transcripts after STT has been physically validated.
- Consider context-aware classification only if deterministic detection proves insufficient.

## Implementation

- [x] Add a pure Go detector and utterance assembler.
- [x] Process only finalized Deepgram segments and wait for speech_final.
- [x] Publish potential-question events from the transcription callback.
- [x] Display detected questions separately from the transcript.
- [ ] Validate with real Russian interview audio.

## Acceptance criteria

- [x] Interim results never trigger question events.
- [x] Multi-segment utterances are assembled before detection.
- [x] Common Russian question forms and interview prompts are recognized; English-only utterances are ignored.
- [x] Consecutive duplicate utterances are suppressed.
- [x] UI wording describes detections as potential questions, not confirmed interviewer speech.
- [ ] Physical STT validation confirms useful behavior and acceptable false-positive rate.

## Verification

Unit tests are included for segment assembly, interim filtering, Russian patterns, ordinary statements, and duplicate suppression. CI verification is pending.
