//go:build windows

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"time"

	"github.com/24dso-lab/voice_helper/internal/audiolevel"
	"github.com/gen2brain/wasapi"
)

const (
	sampleRate       = 48000
	chunkFrames      = 480
	initialRetryDelay = 500 * time.Millisecond
	maxRetryDelay     = 5 * time.Second
)

type streamEvent struct {
	name     string
	status   string
	rms      float64
	peak     float64
	frames   int64
	err      error
	terminal bool
}

type streamStats struct {
	status    string
	rms       float64
	peak      float64
	frames    int64
	failed    bool
	lastError error
}

func main() {
	os.Exit(run())
}

func run() int {
	var (
		renderDevice string
		micDevice    string
		duration     time.Duration
	)

	flag.StringVar(&renderDevice, "render-device", "", "WASAPI render endpoint ID (default: Windows default)")
	flag.StringVar(&micDevice, "mic-device", "", "WASAPI capture endpoint ID (default: Windows default)")
	flag.DurationVar(&duration, "duration", 15*time.Minute, "Test duration; use 0 to run until Ctrl+C")
	flag.Parse()

	if flag.NArg() != 0 {
		flag.Usage()
		return 2
	}

	log.Println("Audio capture spike: no audio is written to disk or sent over the network.")
	printDevices()

	watcher, watchErr := wasapi.WatchDevices()
	if watchErr != nil {
		log.Printf("device notifications unavailable: %v", watchErr)
	} else {
		defer watcher.Close()
	}

	signalContext, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stopSignals()

	ctx, cancel := context.WithCancel(signalContext)
	defer cancel()

	if duration > 0 {
		var timeoutCancel context.CancelFunc
		ctx, timeoutCancel = context.WithTimeout(ctx, duration)
		defer timeoutCancel()
	}

	events := make(chan streamEvent, 64)
	var readers sync.WaitGroup
	readers.Add(2)
	go runStream(ctx, &readers, "system", renderDevice, 2, events)
	go runStream(ctx, &readers, "microphone", micDevice, 1, events)

	stats := map[string]*streamStats{
		"system":     {status: "starting"},
		"microphone": {status: "starting"},
	}
	activeReaders := 2
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	var deviceEvents <-chan wasapi.DeviceEvent
	if watcher != nil {
		deviceEvents = watcher.C
	}

	log.Printf("capture started; duration=%s; press Ctrl+C to stop", duration)
	for activeReaders > 0 {
		select {
		case <-ctx.Done():
			activeReaders = 0
		case event := <-events:
			state := stats[event.name]
			if event.status != "" {
				state.status = event.status
				if event.status == "active" {
					state.lastError = nil
				}
			}
			if event.err != nil {
				state.lastError = event.err
			}
			if event.terminal {
				state.failed = true
				state.status = "failed"
				activeReaders--
				log.Printf("%s stream stopped: %v", event.name, event.err)
				if activeReaders == 0 {
					cancel()
				}
				continue
			}
			if event.status == "" && event.err == nil {
				state.rms = event.rms
				state.peak = event.peak
				state.frames += event.frames
			}
		case event, ok := <-deviceEvents:
			if !ok {
				deviceEvents = nil
				continue
			}
			log.Printf("audio device event: kind=%s flow=%s id=%q state=%s", event.Kind, event.Flow, event.ID, event.State)
		case <-ticker.C:
			printLevels(stats)
		}
	}

	cancel()
	readers.Wait()
	printLevels(stats)

	if stats["system"].failed || stats["microphone"].failed {
		return 1
	}
	log.Println("capture test completed without stream errors")
	return 0
}

func printDevices() {
	for _, flow := range []wasapi.Flow{wasapi.Render, wasapi.Capture} {
		defaultDevice, defaultErr := wasapi.DefaultDevice(flow, wasapi.Console)
		devices, err := wasapi.Devices(flow, wasapi.StateActive)
		if err != nil {
			log.Printf("enumerate %s devices: %v", flow, err)
			continue
		}

		log.Printf("%s endpoints:", flow)
		for _, device := range devices {
			marker := " "
			if defaultErr == nil && device.ID == defaultDevice.ID {
				marker = "*"
			}
			log.Printf("  %s %s (%s) id=%q", marker, device.Name, device.State, device.ID)
		}
		if defaultErr != nil {
			log.Printf("  default endpoint unavailable: %v", defaultErr)
		}
	}
}

func openAudioStream(name, deviceID string) (*wasapi.Stream, error) {
	config := wasapi.Config{
		Rate: sampleRate, Channels: 1, Format: wasapi.F32, Buffer: 50 * time.Millisecond,
	}
	if name == "system" {
		config.Channels = 2
		stream, err := wasapi.OpenLoopback(deviceID, config)
		return stream, err
	}

	stream, err := wasapi.OpenCapture(deviceID, config)
	return stream, err
}

func runStream(
	ctx context.Context,
	readers *sync.WaitGroup,
	name string,
	deviceID string,
	channels int,
	events chan<- streamEvent,
) {
	defer readers.Done()

	retryDelay := initialRetryDelay
	for {
		if ctx.Err() != nil {
			return
		}

		stream, err := openAudioStream(name, deviceID)
		if err != nil {
			if !isRecoverableDeviceError(err) {
				sendStreamEvent(ctx, events, streamEvent{
					name: name, status: "failed", err: err, terminal: true,
				})
				return
			}

			log.Printf("%s stream unavailable; retrying in %s: %v", name, retryDelay, err)
			sendStreamEvent(ctx, events, streamEvent{name: name, status: "reconnecting", err: err})
			if !waitForRetry(ctx, retryDelay) {
				return
			}
			retryDelay = nextRetryDelay(retryDelay)
			continue
		}

		printStreamConfig(name, stream)
		sendStreamEvent(ctx, events, streamEvent{name: name, status: "active"})
		err = readStream(ctx, name, stream, channels, events)
		closeErr := stream.Close()

		if ctx.Err() != nil {
			return
		}

		if errors.Is(err, wasapi.ErrDeviceInvalidated) || errors.Is(err, wasapi.ErrNotFound) {
			log.Printf("%s device was invalidated; reopening in %s: %v", name, retryDelay, err)
			sendStreamEvent(ctx, events, streamEvent{name: name, status: "reconnecting", err: err})
			if !waitForRetry(ctx, retryDelay) {
				return
			}
			retryDelay = nextRetryDelay(retryDelay)
			continue
		}

		if err == nil {
			err = closeErr
		}
		if err != nil {
			sendStreamEvent(ctx, events, streamEvent{
				name: name, status: "failed", err: err, terminal: true,
			})
			return
		}

		retryDelay = initialRetryDelay
	}
}

func readStream(
	ctx context.Context,
	name string,
	stream *wasapi.Stream,
	channels int,
	events chan<- streamEvent,
) error {
	buffer := make([]byte, chunkFrames*channels*4)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		n, err := stream.Read(buffer)
		if n > 0 {
			rms, peak, samples := audiolevel.Float32(buffer[:n])
			event := streamEvent{
				name: name, rms: rms, peak: peak,
				frames: int64(samples / channels),
			}
			if !sendStreamEvent(ctx, events, event) {
				return ctx.Err()
			}
		}
		if err != nil {
			return err
		}
	}
}

func sendStreamEvent(ctx context.Context, events chan<- streamEvent, event streamEvent) bool {
	select {
	case events <- event:
		return true
	case <-ctx.Done():
		return false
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

func nextRetryDelay(current time.Duration) time.Duration {
	if current <= 0 {
		return initialRetryDelay
	}
	if current >= maxRetryDelay/2 {
		return maxRetryDelay
	}
	return current * 2
}

func printStreamConfig(name string, stream *wasapi.Stream) {
	config := stream.Config()
	latency, latencyErr := stream.Latency()
	if latencyErr != nil {
		log.Printf("%s stream: %d Hz, %d ch, %s, buffer=%s; latency unavailable: %v",
			name, config.Rate, config.Channels, config.Format, config.Buffer, latencyErr)
		return
	}
	log.Printf("%s stream: %d Hz, %d ch, %s, buffer=%s, endpoint-latency=%s",
		name, config.Rate, config.Channels, config.Format, config.Buffer, latency)
}

func printLevels(stats map[string]*streamStats) {
	for _, name := range []string{"system", "microphone"} {
		state := stats[name]
		if state.failed {
			log.Printf("%-10s FAILED: %v (frames=%d)", name, state.lastError, state.frames)
			continue
		}
		if state.status == "reconnecting" {
			log.Printf("%-10s RECONNECTING: %v (frames=%d)", name, state.lastError, state.frames)
			continue
		}
		log.Printf("%-10s %-12s RMS=%0.4f peak=%0.4f frames=%d",
			name, state.status, state.rms, state.peak, state.frames)
	}
	fmt.Println()
}
