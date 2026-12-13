# Audio Engine

The production capture boundary lives in `internal/audio`. It owns Windows device access and keeps system loopback and microphone capture independent.

## Lifecycle

- Capture starts only after the user presses **Начать захват** and confirms that participants have been informed and the required consent has been obtained.
- `AppService` passes the Wails application context to the engine.
- `Engine.Start` starts one supervisor per source; `Engine.Stop` cancels both and waits for workers and WASAPI resources to close.
- Application shutdown invokes `ServiceShutdown`, which stops the engine.
- An engine instance is single-use. The service creates a fresh instance after a previous capture session has stopped.

## Audio flow

- System output: WASAPI Loopback, requested as 48 kHz float32 stereo.
- Microphone: WASAPI Capture, requested as 48 kHz float32 mono.
- WASAPI's negotiated stream configuration is checked and used for frame sizing and metadata.
- Each source has a separate bounded Go frame channel. A frame carries source, sample rate, channel count, capture timestamp, and owned PCM bytes.
- Frame delivery is non-blocking. If a downstream consumer cannot keep up, the newest frame is dropped and a counter is incremented; the capture reader is not stalled by STT or other consumers.
- PCM never crosses the Wails boundary. The frontend receives only status, format, counters, RMS, peak, and errors.

The frame queues are intentionally bounded (64 read windows per source by default). Until a downstream consumer such as streaming STT is connected, queued frames will eventually be dropped; this does not stop capture or the signal meter.

## Recovery

Each stream retries independently after `wasapi.ErrDeviceInvalidated` or `wasapi.ErrNotFound`. Retry delay starts at 500 ms, doubles, and is capped at 5 seconds. Non-device errors are terminal for that stream and are exposed in its status. The other stream continues.

The current implementation uses the same WASAPI v0.1.1 candidate that passed the physical capture and reconnect spike. It remains behind the `internal/audio` boundary and is not yet a final long-term dependency decision; the dependency decision and soak-test evidence remain open.

## Privacy

The engine does not write PCM to disk or send it to a network service. Capture is explicit and requires an in-app participant-consent confirmation. The UI displays only diagnostics and never receives raw PCM.

## Current limitations

- Device selection is currently Windows-default only; a device picker is not implemented.
- Device changes are recovered when the active stream reports invalidation or a missing endpoint. A full device-selection/default-migration policy remains future work.
- The production engine still requires physical Windows verification for start/stop/restart, unplug/reconnect, and a sustained run.
- Streaming STT is not connected. PCM frame channels are ready for a Go-side consumer, not for transport through Vue.
