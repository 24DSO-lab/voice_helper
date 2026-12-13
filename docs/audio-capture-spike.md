# Concurrent WASAPI capture spike

This command-line spike evaluates two independent Windows audio streams before the production audio engine is integrated into Wails.

## What it tests

- System output through WASAPI Loopback.
- The default or selected microphone through WASAPI Capture.
- Concurrent reads in separate goroutines.
- Independent format metadata, RMS/peak levels, frame counters, errors, and device-change notifications.
- Independent stream recovery after a device is invalidated or temporarily unavailable.
- Cancellation and stream cleanup on Ctrl+C or after the configured duration.

The spike requests 48 kHz float32 PCM: stereo for system output and mono for the microphone. WASAPI shared mode may convert the requested format to the endpoint's mix format. The actual stream configuration is printed whenever a stream is opened.

**The command does not write audio to disk, transmit it, or retain PCM after processing each meter window.**

## Run on Windows

From the repository root, with Go 1.27.5 installed:

```powershell
go run ./cmd/audio-spike
```

The default run lasts 15 minutes. Stop earlier with Ctrl+C. To run for a different duration:

```powershell
go run ./cmd/audio-spike -duration 30m
go run ./cmd/audio-spike -duration 0
```

The command prints active render and capture endpoints. To select a specific endpoint, copy its ID from the listing:

```powershell
go run ./cmd/audio-spike -render-device "<render-endpoint-id>" -mic-device "<capture-endpoint-id>"
```

## Recovery behavior

Each stream is supervised independently. If opening or reading a device reports `wasapi.ErrDeviceInvalidated` or `wasapi.ErrNotFound`, that stream is closed and reopened. Retry delay starts at 500 ms, doubles after each unsuccessful attempt, and is capped at 5 seconds. The other stream continues running.

Device notifications are still logged for diagnostics. Reopening uses the configured endpoint ID; when the ID is empty, WASAPI resolves the current Windows default endpoint on each open attempt. Non-device errors are reported as terminal for that stream.

This is deliberately a small spike-level recovery loop, not yet the production Audio Engine. It does not implement a user-facing device selector, sophisticated default-device migration policy, or recovery telemetry in the Wails UI.

## Baseline verification

1. Confirm both endpoints are listed and the intended defaults are marked.
2. Start the command and confirm both streams report their negotiated format.
3. Play system audio and speak into the microphone separately; verify that the corresponding meter responds independently.
4. Run for at least 10–15 minutes and check that frame counters continue increasing without unexplained stalls or errors.
5. Stop with Ctrl+C and confirm the process exits promptly; run it again to verify restart.
6. Disconnect a device during a run. Confirm its stream enters `RECONNECTING` while the other stream continues.
7. Reconnect the same device. Confirm its stream returns to `active`, its frame counter resumes increasing, and no second stream was interrupted.

A successful CI build verifies compilation and unit tests only. Physical Windows 10/11 testing is required to validate real endpoint recovery and sustained capture.

## Current evaluation candidate

The spike uses `github.com/gen2brain/wasapi` v0.1.1 as an evaluation candidate. It is pure Go, has no CGo or third-party module dependencies, and exposes separate capture and loopback streams. It is a newly published pre-v1 library, so this experiment does **not** make it the production dependency. Its lifecycle, device invalidation, format negotiation, recovery behavior, and sustained operation must be validated on supported Windows systems before that decision is made.
