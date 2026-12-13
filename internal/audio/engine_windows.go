//go:build windows

package audio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/24dso-lab/voice_helper/internal/audiolevel"
	"github.com/gen2brain/wasapi"
)

const meterInterval = 250 * time.Millisecond

type wasapiEngine struct {
	config   Config
	onUpdate func(Snapshot)

	mu       sync.RWMutex
	snapshot Snapshot
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	started  bool
	stopOnce sync.Once

	systemFrames     chan Frame
	microphoneFrames chan Frame
}

func NewEngine(config Config, onUpdate func(Snapshot)) (Engine, error) {
	config = config.normalized()
	return &wasapiEngine{
		config:           config,
		onUpdate:         onUpdate,
		snapshot:         InitialSnapshot(),
		done:             make(chan struct{}),
		systemFrames:     make(chan Frame, config.FrameQueueDepth),
		microphoneFrames: make(chan Frame, config.FrameQueueDepth),
	}, nil
}

func (e *wasapiEngine) Start(parent context.Context) error {
	if parent == nil {
		parent = context.Background()
	}

	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return ErrEngineAlreadyStarted
	}
	e.started = true
	ctx, cancel := context.WithCancel(parent)
	e.ctx, e.cancel = ctx, cancel
	e.snapshot.Running = true
	e.snapshot.System.State = StateStarting
	e.snapshot.Microphone.State = StateStarting
	e.mu.Unlock()
	e.publish()

	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		e.runStream(ctx, SourceSystem, "", 2)
	}()
	go func() {
		defer workers.Done()
		e.runStream(ctx, SourceMicrophone, "", 1)
	}()

	workersDone := make(chan struct{})
	go func() {
		workers.Wait()
		close(workersDone)
	}()

	go func() {
		select {
		case <-ctx.Done():
		case <-workersDone:
			cancel()
		}
		workers.Wait()
		e.mu.Lock()
		e.snapshot.Running = false
		if e.snapshot.System.State != StateFailed {
			e.snapshot.System.State = StateStopped
		}
		if e.snapshot.Microphone.State != StateFailed {
			e.snapshot.Microphone.State = StateStopped
		}
		e.mu.Unlock()
		e.publish()
		e.stopOnce.Do(func() {
			close(e.systemFrames)
			close(e.microphoneFrames)
		})
		close(e.done)
	}()

	return nil
}

func (e *wasapiEngine) Stop() error {
	e.mu.RLock()
	cancel := e.cancel
	started := e.started
	e.mu.RUnlock()
	if !started {
		return nil
	}
	if cancel != nil {
		cancel()
	}
	<-e.done
	return nil
}

func (e *wasapiEngine) Snapshot() Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.snapshot
}

func (e *wasapiEngine) SystemFrames() <-chan Frame {
	return e.systemFrames
}

func (e *wasapiEngine) MicrophoneFrames() <-chan Frame {
	return e.microphoneFrames
}

func (e *wasapiEngine) runStream(ctx context.Context, source Source, deviceID string, requestedChannels int) {
	retryDelay := e.config.InitialRetryDelay

	for ctx.Err() == nil {
		e.updateStream(source, func(status *StreamStatus) {
			if status.State != StateReconnecting {
				status.State = StateStarting
			}
		})

		stream, err := e.openStream(source, deviceID, requestedChannels)
		if err != nil {
			if !isRecoverableDeviceError(err) {
				e.updateStream(source, func(status *StreamStatus) {
					status.State = StateFailed
					status.LastError = err.Error()
				})
				return
			}
			e.updateStream(source, func(status *StreamStatus) {
				status.State = StateReconnecting
				status.RMS = 0
				status.Peak = 0
				status.LastError = err.Error()
			})
			if !waitForRetry(ctx, retryDelay) {
				return
			}
			retryDelay = NextRetryDelay(retryDelay, e.config.InitialRetryDelay, e.config.MaxRetryDelay)
			continue
		}

		streamConfig := stream.Config()
		if streamConfig.Format != wasapi.F32 || streamConfig.Channels <= 0 || streamConfig.Rate <= 0 {
			_ = stream.Close()
			err := fmt.Errorf("unsupported negotiated WASAPI format: %s, %d Hz, %d channels", streamConfig.Format, streamConfig.Rate, streamConfig.Channels)
			e.updateStream(source, func(status *StreamStatus) {
				status.State = StateFailed
				status.LastError = err.Error()
			})
			return
		}

		e.updateStream(source, func(status *StreamStatus) {
			status.State = StateActive
			status.RMS = 0
			status.Peak = 0
			status.SampleRate = streamConfig.Rate
			status.Channels = streamConfig.Channels
			status.Format = streamConfig.Format.String()
			status.BufferMillis = int(streamConfig.Buffer / time.Millisecond)
			status.LastError = ""
		})

		err = e.readWithCancellation(ctx, source, stream, streamConfig.Rate, streamConfig.Channels)
		closeErr := stream.Close()
		if ctx.Err() != nil {
			return
		}

		if isRecoverableDeviceError(err) {
			e.updateStream(source, func(status *StreamStatus) {
				status.State = StateReconnecting
				status.RMS = 0
				status.Peak = 0
				status.LastError = err.Error()
			})
			if !waitForRetry(ctx, retryDelay) {
				return
			}
			retryDelay = NextRetryDelay(retryDelay, e.config.InitialRetryDelay, e.config.MaxRetryDelay)
			continue
		}

		if err == nil {
			err = closeErr
		}
		if err != nil {
			e.updateStream(source, func(status *StreamStatus) {
				status.State = StateFailed
				status.LastError = err.Error()
			})
			return
		}

		retryDelay = e.config.InitialRetryDelay
	}
}

func (e *wasapiEngine) openStream(source Source, deviceID string, channels int) (*wasapi.Stream, error) {
	config := wasapi.Config{
		Rate: e.config.SampleRate, Channels: channels,
		Format: wasapi.F32, Buffer: e.config.BufferDuration,
	}
	if source == SourceSystem {
		return wasapi.OpenLoopback(deviceID, config)
	}
	return wasapi.OpenCapture(deviceID, config)
}

func (e *wasapiEngine) readWithCancellation(ctx context.Context, source Source, stream *wasapi.Stream, sampleRate, channels int) error {
	readResult := make(chan error, 1)
	go func() {
		readResult <- e.readStream(ctx, source, stream, sampleRate, channels)
	}()

	select {
	case err := <-readResult:
		return err
	case <-ctx.Done():
		// Close interrupts a blocked WASAPI Read. The stream's Close method is
		// explicitly concurrency-safe and makes the blocked Read return.
		_ = stream.Close()
		return <-readResult
	}
}

func (e *wasapiEngine) readStream(ctx context.Context, source Source, stream *wasapi.Stream, sampleRate, channels int) error {
	windowFrames := sampleRate * int(e.config.ReadWindow) / int(time.Second)
	if windowFrames < 1 {
		windowFrames = 1
	}
	buffer := make([]byte, windowFrames*channels*4)

	previous := e.Snapshot().Microphone
	if source == SourceSystem {
		previous = e.Snapshot().System
	}
	frames := previous.Frames
	droppedFrames := previous.DroppedFrames
	var sumSquares float64
	var measuredSamples int
	var peak float64
	lastMeter := time.Now()

	publishMeter := func() {
		averageRMS := 0.0
		if measuredSamples > 0 {
			averageRMS = math.Sqrt(sumSquares / float64(measuredSamples))
		}
		currentFrames, currentDropped, currentPeak := frames, droppedFrames, peak
		e.updateStream(source, func(status *StreamStatus) {
			status.RMS = averageRMS
			status.Peak = currentPeak
			status.Frames = currentFrames
			status.DroppedFrames = currentDropped
		})
		sumSquares = 0
		measuredSamples = 0
		peak = 0
	}
	defer publishMeter()

	for ctx.Err() == nil {
		n, err := stream.Read(buffer)
		if n > 0 {
			rms, chunkPeak, samples := audiolevel.Float32(buffer[:n])
			if samples > 0 {
				sumSquares += rms * rms * float64(samples)
				measuredSamples += samples
				peak = math.Max(peak, chunkPeak)
				chunkFrames := int64(samples / channels)
				frames += chunkFrames

				if !e.sendFrame(source, sampleRate, channels, buffer[:n]) {
					droppedFrames += chunkFrames
				}
			}
		}
		if err != nil {
			return err
		}

		if time.Since(lastMeter) >= meterInterval {
			publishMeter()
			lastMeter = time.Now()
		}
	}

	return ctx.Err()
}

func (e *wasapiEngine) sendFrame(source Source, sampleRate, channels int, pcm []byte) bool {
	var frames chan Frame
	if source == SourceSystem {
		frames = e.systemFrames
	} else {
		frames = e.microphoneFrames
	}

	// Avoid allocating a PCM copy when the bounded queue is already full.
	// Each source has exactly one producer, so a non-full queue cannot become
	// fuller between this check and the non-blocking send.
	if len(frames) == cap(frames) {
		return false
	}

	frame := Frame{
		Source: source, SampleRate: sampleRate, Channels: channels,
		CapturedAt: time.Now(), Data: append([]byte(nil), pcm...),
	}
	select {
	case frames <- frame:
		return true
	default:
		return false
	}
}

func (e *wasapiEngine) updateStream(source Source, update func(*StreamStatus)) {
	e.mu.Lock()
	status := &e.snapshot.Microphone
	if source == SourceSystem {
		status = &e.snapshot.System
	}
	update(status)
	e.mu.Unlock()
	e.publish()
}

func (e *wasapiEngine) publish() {
	if e.onUpdate != nil {
		e.onUpdate(e.Snapshot())
	}
}

func isRecoverableDeviceError(err error) bool {
	return errors.Is(err, wasapi.ErrDeviceInvalidated) || errors.Is(err, wasapi.ErrNotFound)
}

func waitForRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
