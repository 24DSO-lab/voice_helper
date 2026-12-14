# ADR-0013: Use LLM semantic classification for interview-question detection

- **Status:** Superseded by [ADR-0015](0015-flux-conversational-stt-pipeline.md)
- **Date:** 2026-12-14
- **Deciders:** Project maintainers
- **Related:** [ADR-0006](0006-go-streaming-transcription-pipeline.md), [ADR-0008](0008-system-audio-only-stt.md), [ADR-0009](0009-potential-question-detection.md), [ADR-0010](0010-openai-compatible-llm-api.md), [ADR-0012](0012-provider-settings-and-credentials.md)

## Context

An earlier detector prototype used deterministic Russian-language rules such as terminal question punctuation, interrogative words near the beginning of an utterance, and a small set of interview-prompt openings. These rules were brittle for natural speech and have been removed from the production decision path. Real spoken questions often contain lead-ins, multiple sentences, indirect phrasing, or missing punctuation. A growing phrase list cannot reliably distinguish a question from a statement that merely contains similar words.

The application needs to identify whether stable portions of spoken dialogue contain a question requiring a response from the candidate, using meaning and surrounding dialogue. Waiting for a complete speech boundary can add several seconds or never happen during continuous speech. The decision must remain independent of any specific LLM vendor and must not claim certainty about speaker identity based only on the system-audio source.

The pipeline receives stable Deepgram final segments before the speech boundary (`speech_final`). The application has a provider-neutral OpenAI-compatible LLM interface. The classifier reuses that provider boundary while remaining a separate logical stage from hint generation.

## Options considered

1. **Expand deterministic rules.** Low latency and no additional provider calls, but brittle for natural speech, indirect questions, and varied phrasing. Maintaining a growing phrase list does not solve semantic ambiguity.
2. **Use an LLM as the semantic classifier.** Understands stable transcript segments and bounded dialogue context, but adds latency, provider cost, and external transmission of transcript text. Requires strict request limits, cancellation, structured output validation, and explicit user enablement.
3. **Hybrid rules plus LLM fallback.** Can reduce provider calls, but the rules still decide which utterances reach semantic classification and can silently miss exactly the cases the classifier is intended to recover.
4. **Defer semantic detection.** Avoids immediate cost and privacy changes but leaves the core reliability problem unresolved.

## Decision

Use an LLM as the sole mechanism that decides whether a stable transcript segment, interpreted with prior dialogue context, contains an interview question requiring a candidate response. Do not use keyword, phrase, punctuation, or other lexical heuristics to accept or reject a question.

Keep deterministic processing only for transcript mechanics and request safety:
- ignore interim Deepgram hypotheses;
- submit each stable Deepgram final segment immediately, without waiting for the speech boundary (speech_final);
- maintain a bounded rolling context of recent stable system-audio segments;
- assemble full utterances at speech_final for diagnostics and history;
- suppress duplicate segments and completed utterances;
- bound request size and frequency, apply timeouts, and cancel stale work.

For each stable final segment, call the configured provider-neutral LLM classifier when LLM hints are explicitly enabled by the user. The classifier receives the current stable segment and up to five prior stable segments as context. LLM generation is enabled before STT starts to avoid losing the first segment to a startup race. It does not receive raw audio, microphone audio, the candidate profile, or the full transcript archive.

The classifier must return a small structured result that distinguishes at least:
- a question requiring a candidate response;
- a question or remark not requiring a candidate response;
- a non-question utterance;
- an uncertain classification.

It must preserve the original utterance as the source of truth and identify the relevant question meaning without inventing or rewriting what was said. Only a clear candidate-response classification may trigger hint generation. Uncertain results and classifier failures must not fall back to lexical heuristics or trigger a hint.

Question classification and candidate-hint generation remain separate logical stages. The existing hint generator runs only after classification succeeds and continues to apply the profile-grounding and anti-fabrication rules from ADR-0010 and the candidate-profile decision.

System-audio provenance may be included as technical context, but it is not proof of speaker identity. The classifier may infer that a question is addressed to the candidate from wording and dialogue context, but the application must not present inferred speaker identity as a verified fact.

LLM classification is covered by the same explicit user enablement as LLM hints. Before enabling it, the UI must clearly disclose that finalized system-audio transcript text and a bounded recent dialogue context are sent to the configured LLM provider for classification. No raw audio, microphone stream, or full transcript archive is sent to the classifier. When LLM functionality is disabled or unavailable, audio capture and transcription may continue, but semantic question detection and LLM hints are unavailable and the UI must make that state clear.

## Consequences

### Positive
- Detection is based on utterance meaning and dialogue context rather than a fixed vocabulary.
- Multi-sentence prompts and questions without question punctuation can be classified.
- The classifier can distinguish a candidate-directed question from a rhetorical question, an observation, or a statement.
- The existing provider-neutral LLM interface is reused; no vendor SDK or new external service is required.
- The classifier can be tested independently from hint generation using representative dialogue examples.

### Negative / trade-offs
- Every stable final segment may incur an LLM request while the feature is enabled, increasing latency, token usage, and provider cost.
- Finalized transcript text and bounded recent dialogue context are transmitted to the configured provider, which requires explicit enablement and clear UI disclosure.
- Classification quality depends on the configured model and provider. Structured output must be validated, and malformed or uncertain results must fail closed.
- The system-audio stream may contain speech other than the interviewer; semantic classification cannot prove speaker identity without a separate diarization capability.

### Follow-up
- Implement a provider-neutral question-classifier interface and an OpenAI-compatible structured-output prompt.
- Integrate classification on stable final segments before full utterance assembly completes, and before hint generation.
- Add bounded dialogue context, deduplication, request throttling, cancellation, and visible error/unavailable states.
- Add unit tests with a fake classifier and provider-level tests for valid, malformed, uncertain, and failed classifications.
- Evaluate precision, recall, latency, and token usage against representative Russian interview dialogues before considering the detector verified.

## Implementation

- [x] Add a semantic classifier interface and structured result model.
- [x] Implement the classifier using the existing OpenAI-compatible provider.
- [x] Replace lexical question decisions with LLM classification of stable final segments.
- [x] Pass bounded recent dialogue context and preserve the original utterance.
- [x] Keep classification and hint generation as separate stages; trigger hints only for candidate-response questions.
- [ ] Update user-facing disclosure and unavailable/error states.
- [x] Add classifier unit tests; orchestration and end-to-end dialogue evaluation remain.

## Acceptance criteria

- [ ] No lexical keyword, phrase, or punctuation rule decides whether an utterance is a question.
- [ ] Each stable, deduplicated final segment is classified when LLM functionality is enabled; interim hypotheses never trigger classification.
- [ ] The classifier receives the current stable segment and bounded recent segment context, not raw audio, microphone audio, profile data, or the full transcript archive.
- [ ] Only a validated classification that clearly requires a candidate response triggers hint generation.
- [ ] Uncertain results, malformed responses, timeouts, and provider errors do not fall back to heuristics or trigger hints.
- [ ] Duplicate and stale requests are suppressed or cancelled, and request size/frequency are bounded.
- [ ] The UI discloses transcript/context transmission and clearly indicates when semantic detection is disabled or unavailable.
- [ ] Speaker identity is never presented as verified based solely on system-audio origin or model inference.

## Verification

The incremental implementation is under review. CI and representative real-dialogue evaluation are still required; do not treat the classifier as verified until those checks pass.
