# ADR-0008: Transcribe system audio only in the MVP

- **Status:** In Progress
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0004](0004-wasapi-audio-capture-architecture.md), [ADR-0005](0005-go-audio-engine-lifecycle.md), [ADR-0006](0006-go-streaming-transcription-pipeline.md), [ADR-0007](0007-deepgram-nova3-multilingual.md)

## Context

The Audio Engine captures two independent sources:

- System audio (WASAPI Loopback), which primarily contains the interviewer's speech.
- Microphone audio (WASAPI Capture), which contains the candidate's speech.

The first MVP transcription workflow is intended to identify interviewer questions and provide the candidate with concise suggestions. Transcribing the candidate's microphone in parallel is not required for that workflow. Sending both sources to the cloud would increase provider usage and transmit additional personal audio without a current product requirement.

ADR-0007 originally proposed an independent Deepgram session for each source. This ADR narrows that stream-topology decision for the MVP; the choice of Deepgram Nova-3 Multilingual as the provider remains unchanged.

## Options considered

1. **Transcribe both sources independently.** Preserves speaker-source separation and enables candidate-answer analysis, but doubles the number of provider streams and sends candidate audio without an MVP need.
2. **Transcribe system audio only.** Directly supports interviewer-question detection, reduces cloud usage and data disclosure, and keeps the microphone available locally.
3. **Mix both sources into one stream.** Loses reliable source attribution and makes interviewer-question detection less dependable.

## Decision

For the MVP, send **system audio only** to Deepgram.

- Keep system audio and microphone capture as separate Go-owned Audio Engine streams.
- Convert and stream only system-audio frames to one Deepgram session.
- Keep microphone capture local to the Go process for signal level, device state, and diagnostics. Do not send microphone PCM to Deepgram or another external service.
- Do not mix the sources.
- Keep STT disabled until the user explicitly enables it. When enabled, clearly indicate that system audio is being transmitted to Deepgram.
- Preserve the microphone stream interface so candidate-answer analysis can be considered later as a separate, explicit product decision.

This ADR supersedes ADR-0007 only where it specifies two simultaneous provider sessions / transmission of both sources. Provider selection and audio format settings in ADR-0007 remain in effect for the system-audio session.

## Consequences

### Positive

- The MVP transcribes the source most relevant to interviewer-question detection.
- Only one provider stream is used, reducing transcription usage and cost.
- Candidate microphone audio remains on-device and is not unnecessarily disclosed to the cloud.
- Separate capture streams remain available for future functionality without coupling capture to STT.

### Negative / trade-offs

- The transcript will not contain the candidate's spoken answers.
- Features that need candidate-answer context will require a later decision and may require a separate opt-in transcription mode.
- System audio may contain more than the interviewer's voice (for example, notification sounds or other remote participants); downstream logic must not assume every transcript segment is certainly spoken by the interviewer.

## Implementation

- [x] Add a Go coordinator that consumes only system-audio frames and connects them to the Deepgram adapter.
- [x] Leave microphone capture and local signal diagnostics unchanged.
- [x] Ensure microphone frames are never passed to a cloud STT provider; add a source-filtering unit test.
- [x] Expose explicit STT enable/disable controls, transcript events, and transmission status to the UI.
- [x] Document that Deepgram receives system audio only.

## Acceptance criteria

- [ ] Exactly one Deepgram session is created for the system-audio source in the MVP.
- [ ] No microphone PCM is sent to Deepgram or any external service.
- [ ] Audio capture continues if the Deepgram connection fails.
- [ ] Disabling STT or stopping capture cancels the provider session and stops transmission promptly.
- [ ] The UI clearly indicates when system audio is being transmitted.
- [ ] Tests verify source filtering so microphone frames cannot enter the provider send path.

## Verification

Coordinator, explicit Go service controls, frontend status/transcript display, and source-filtering test have been added on the implementation branch. CI and runtime verification are pending.
