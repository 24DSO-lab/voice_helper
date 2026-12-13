# Audio Engine 60-minute soak test

## Purpose

Verify the integrated Wails Audio Engine on physical Windows 10/11 hardware under a sustained concurrent capture session. This is a manual hardware test; CI and the earlier CLI spike do not replace it.

## Safety and privacy

- Obtain the required consent and notify all participants before starting capture.
- The test does not require recording or saving audio. Do not enable external recording tools.
- PCM remains in the Go process. The UI displays diagnostics only.
- Use non-sensitive test audio where practical.

## Preconditions

- Use the integrated Audio Engine build from `feat/production-audio-engine` (or a descendant containing the same implementation).
- Connect the intended microphone/headset and confirm Windows recognizes it.
- Close unrelated audio-heavy applications where practical; do not change Windows audio devices during the baseline run.
- Open Task Manager and locate the `voice_helper.exe` process. In Details, enable or note Memory (active private working set) and CPU. Record baseline values before capture.

## Procedure

1. Launch the application and confirm both streams are stopped.
2. Confirm participants have been informed and the required consent has been obtained; check the consent box.
3. Start capture. Verify both streams reach **Работает** and report their negotiated formats.
4. Generate audible system output for a few seconds and speak into the microphone. Verify that the corresponding meter responds independently.
5. Start the 60-minute timer after both streams are active. Keep capture running; do not stop/restart or unplug devices during this baseline interval.
6. At approximately 5, 15, 30, and 60 minutes, record:
   - system and microphone states;
   - each stream's frame counter and dropped-frame counter (if exposed);
   - RMS/peak response after a short system sound and a short microphone test;
   - `voice_helper.exe` memory and CPU from Task Manager;
   - any UI freeze, error, unexpected state change, or device notification.
7. At 60 minutes, verify both streams are still active and both meters still respond independently.
8. Press **Остановить**. Confirm both streams reach stopped and the UI remains responsive.
9. Start capture once more, verify both streams become active, then stop it again. This checks cleanup after the long session.

## Interpreting counters

At 48 kHz, one hour of uninterrupted capture corresponds to approximately **172,800,000 audio sample frames per stream** (system stereo and microphone mono are counted per channel frame, not per individual sample).

The engine currently has no STT consumer. Each source queue is bounded to 64 PCM frames; once full, the engine intentionally drops newly produced frames rather than blocking capture or growing memory. Therefore, a rising `DroppedFrames` counter is expected in this build and is **not by itself evidence of a WASAPI capture failure**. The `Frames` counter should continue increasing while a stream is active. The queue's bounded behavior should keep memory from growing with session duration.

## Pass criteria

- Both streams remain active for the full 60 minutes, except for no unexplained transitions.
- Both counters continue increasing throughout the run.
- System and microphone meters respond to their own test signals near the end of the run.
- No unexplained capture errors, UI hangs, process crash, or loss of one stream.
- Process memory reaches a stable plateau; there is no sustained monotonic growth attributable to the capture session.
- Stop completes, both streams become stopped, and a subsequent start/stop cycle succeeds.
- No audio file is created and no audio is transmitted by the application.

## Evidence to attach to ADR-0005

Record Windows version, audio device model/connection, build commit, test start/end time, observations at each checkpoint, and memory/CPU values. Attach screenshots at start, 30 minutes, and 60 minutes. Do not attach recordings or sensitive conversation content.

A failed criterion should be recorded with the timestamp, stream state, error text, frame counters, and relevant process metrics. Do not mark the soak test complete until the evidence has been reviewed.


## Result (reported 2026-12-13)

The user reported that the 60-minute run completed normally ("все норм") with no issues observed. The test is recorded as passed at a qualitative level. Detailed checkpoint readings, screenshots, exact process memory/CPU values, Windows build, device model, and tested commit SHA were not supplied; no numeric performance or memory-stability claim is made. Application shutdown while capture is active remains a separate outstanding check.
