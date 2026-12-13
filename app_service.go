package main

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/24dso-lab/voice_helper/internal/audio"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppService exposes application operations to the Wails frontend.
// Native audio capture remains inside the Go audio module.
type AppService struct {
	mu       sync.RWMutex
	app      *application.App
	ctx      context.Context
	engine   audio.Engine
	starting bool
}

type AudioStreamStatus struct {
	Source        string  `json:"source"`
	State         string  `json:"state"`
	SampleRate    int     `json:"sampleRate"`
	Channels      int     `json:"channels"`
	Format        string  `json:"format"`
	BufferMillis  int     `json:"bufferMillis"`
	RMS           float64 `json:"rms"`
	Peak          float64 `json:"peak"`
	Frames        int64   `json:"frames"`
	DroppedFrames int64   `json:"droppedFrames"`
	LastError     string  `json:"lastError,omitempty"`
}

type AudioStatus struct {
	Running    bool              `json:"running"`
	System     AudioStreamStatus `json:"system"`
	Microphone AudioStreamStatus `json:"microphone"`
}

func (s *AppService) SetApplication(app *application.App) {
	s.mu.Lock()
	s.app = app
	s.mu.Unlock()
}

func (s *AppService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	return nil
}

func (s *AppService) ServiceShutdown() error {
	return s.StopAudioCapture()
}

func (s *AppService) GetRuntimeStatus() string {
	return "ready"
}

func (s *AppService) GetAudioStatus() AudioStatus {
	s.mu.RLock()
	engine := s.engine
	s.mu.RUnlock()
	if engine == nil {
		return audioStatusFromSnapshot(audio.InitialSnapshot())
	}
	return audioStatusFromSnapshot(engine.Snapshot())
}

func (s *AppService) StartAudioCapture() error {
	s.mu.Lock()
	if s.starting {
		s.mu.Unlock()
		return errors.New("audio capture is starting")
	}
	if s.engine != nil && s.engine.Snapshot().Running {
		s.mu.Unlock()
		return nil
	}
	ctx := s.ctx
	if ctx == nil {
		s.mu.Unlock()
		return errors.New("audio service has not started")
	}
	s.starting = true
	s.mu.Unlock()

	engine, err := audio.NewEngine(audio.DefaultConfig(), s.publishAudioStatus)
	if err != nil {
		s.mu.Lock()
		s.starting = false
		s.mu.Unlock()
		return fmt.Errorf("create audio engine: %w", err)
	}

	s.mu.Lock()
	s.engine = engine
	s.mu.Unlock()

	if err := engine.Start(ctx); err != nil {
		s.mu.Lock()
		s.starting = false
		s.mu.Unlock()
		return fmt.Errorf("start audio engine: %w", err)
	}

	s.mu.Lock()
	s.starting = false
	s.mu.Unlock()
	return nil
}

func (s *AppService) StopAudioCapture() error {
	s.mu.RLock()
	engine := s.engine
	s.mu.RUnlock()
	if engine == nil {
		return nil
	}
	return engine.Stop()
}

func (s *AppService) publishAudioStatus(snapshot audio.Snapshot) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app == nil {
		return
	}
	app.Event.Emit("audio:status", audioStatusFromSnapshot(snapshot))
}

func audioStatusFromSnapshot(snapshot audio.Snapshot) AudioStatus {
	return AudioStatus{
		Running:    snapshot.Running,
		System:     audioStreamStatusFromSnapshot(snapshot.System),
		Microphone: audioStreamStatusFromSnapshot(snapshot.Microphone),
	}
}

func audioStreamStatusFromSnapshot(status audio.StreamStatus) AudioStreamStatus {
	return AudioStreamStatus{
		Source:        string(status.Source),
		State:         string(status.State),
		SampleRate:    status.SampleRate,
		Channels:      status.Channels,
		Format:        status.Format,
		BufferMillis:  status.BufferMillis,
		RMS:           status.RMS,
		Peak:          status.Peak,
		Frames:        status.Frames,
		DroppedFrames: status.DroppedFrames,
		LastError:     status.LastError,
	}
}
