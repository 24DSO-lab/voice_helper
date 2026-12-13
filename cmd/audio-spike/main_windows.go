//go:build windows

package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/24dso-lab/voice_helper/internal/audiolevel"
	"github.com/gen2brain/wasapi"
)

const (
	sampleRate  = 48000
	chunkFrames = 480
)

type streamEvent struct {
	name   string
	rms    float64
	peak   float64
	frames int64
	err    error
}

type streamStats struct {
	rms       float64
	peak      float64
	frames    int64
	failed    bool
	lastError error
}

func main() {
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
		os.Exit(2)
	}

	log.Println("Audio capture spike: no audio is written to disk or sent over the network.")
	printDevices()

	systemStream, err := wasapi.OpenLoopback(renderDevice, wasapi.Config{
		Rate: sampleRate, Channels: 2, Format: wasapi.F32, Buffer: 50 * time.Millisecond,
	})
	if err != nil {
		log.Fatalf("open system loopback: %v", err)
	}
	defer systemStream.Close()

	micStream, err := wasapi.OpenCapture(micDevice, wasapi.Config{
		Rate: sampleRate, Channels: 1, Format: wasapi.F32, Buffer: 50 * time.Millisecond,
	})
	if err != nil {
		log.Fatalf("open microphone capture: %v", err)
	}
	defer micStream.Close()

	printStreamConfig("system", systemStream)
	printStreamConfig("microphone", micStream)

	watcher, watchErr := wasapi.WatchDevices()
	if watchErr != nil {
		log.Printf("device notifications unavailable: %v", watchErr)
	} else {
		defer watcher.Close()
	}

	signalContext, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	ctx, cancel := context.WithCancel(signalContext)
	defer cancel()

	if duration > 0 {
		var timeoutCancel context.CancelFunc
		ctx, timeoutCancel = context.WithTimeout(ctx, duration)
		defer timeoutCancel()
	}

	events := make(chan streamEvent, 16)
	var readers sync.WaitGroup
	readers.Add(2)
	go readStream(ctx, &readers, "system", systemStream, 2, events)
	go readStream(ctx, &readers, "microphone", micStream, 1, events)

	stats := map[string]*streamStats{
		"system":     {},
		"microphone": {},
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
			if event.err != nil {
				state.failed = true
				state.lastError = event.err
				activeReaders--
				log.Printf("%s stream failed: %v", event.name, event.err)
				if activeReaders == 0 {
					cancel()
				}
				continue
			}

			state.rms = event.rms
			state.peak = event.peak
			state.frames += event.frames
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
	if err := systemStream.Close(); err != nil {
		log.Printf("close system stream: %v", err)
	}
	if err := micStream.Close(); err != nil {
		log.Printf("close microphone stream: %v", err)
	}
	readers.Wait()
	printLevels(stats)

	if stats["system"].failed || stats["microphone"].failed {
		os.Exit(1)
	}
	log.Println("capture test completed without stream errors")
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

func readStream(
	ctx context.Context,
	readers *sync.WaitGroup,
	name string,
	stream *wasapi.Stream,
	channels int,
	events chan<- streamEvent,
) {
	defer readers.Done()

	buffer := make([]byte, chunkFrames*channels*4)
	for {
		n, err := stream.Read(buffer)
		if n > 0 {
			rms, peak, samples := audiolevel.Float32(buffer[:n])
			event := streamEvent{
				name: name, rms: rms, peak: peak,
				frames: int64(samples / channels),
			}
			select {
			case events <- event:
			case <-ctx.Done():
				return
			}
		}

		if err != nil {
			if ctx.Err() == nil {
				select {
				case events <- streamEvent{name: name, err: err}:
				case <-ctx.Done():
				}
			}
			return
		}
	}
}

func printLevels(stats map[string]*streamStats) {
	for _, name := range []string{"system", "microphone"} {
		state := stats[name]
		if state.failed {
			log.Printf("%-10s FAILED: %v (frames=%d)", name, state.lastError, state.frames)
			continue
		}
		log.Printf("%-10s RMS=%0.4f peak=%0.4f frames=%d", name, state.rms, state.peak, state.frames)
	}
	fmt.Println()
}
