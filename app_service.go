package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/24dso-lab/voice_helper/internal/audio"
	"github.com/24dso-lab/voice_helper/internal/llm"
	"github.com/24dso-lab/voice_helper/internal/questiondetector"
	"github.com/24dso-lab/voice_helper/internal/transcription"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppService exposes application operations to the Wails frontend.
// Native audio capture and transcription PCM remain inside Go.
type AppService struct {
	mu sync.RWMutex
	app *application.App
	ctx context.Context
	engine audio.Engine
	starting bool
	transcription *transcription.SystemSession
	transcriptionStarting bool
	transcriptionState string
	transcriptionError string
	llmProvider llm.Provider
	llmStatus LLMStatus
}

type AudioStreamStatus struct {
	Source string
	State string
	SampleRate int
	Channels int
	Format string
	BufferMillis int
	RMS float64
	Peak float64
	Frames int64
	DroppedFrames int64
	LastError string
}

type AudioStatus struct {
	Running bool
	System AudioStreamStatus
	Microphone AudioStreamStatus
}

type TranscriptionStatus struct {
	State string `json:"state"`
	Provider string `json:"provider"`
	Source string `json:"source"`
	Error string `json:"error,omitempty"`
}

type TranscriptEvent struct {
	Source string `json:"source"`
	Text string `json:"text"`
	IsFinal bool `json:"isFinal"`
	SpeechFinal bool `json:"speechFinal"`
	Start float64 `json:"start"`
	Duration float64 `json:"duration"`
}

type QuestionEvent struct {
	Source string `json:"source"`
	Text string `json:"text"`
	Reason string `json:"reason"`
}

type LLMStatus struct {
	State string `json:"state"`
	Provider string `json:"provider"`
	Model string `json:"model,omitempty"`
	BaseURL string `json:"baseUrl,omitempty"`
	TransmissionEnabled bool `json:"transmissionEnabled"`
	Error string `json:"error,omitempty"`
}

func (s *AppService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	s.ctx = ctx
	if s.transcriptionState == "" {
		s.transcriptionState = "stopped"
	}
	s.mu.Unlock()

	s.loadLLMConfiguration()
	return nil
}

func (s *AppService) loadLLMConfiguration() {
	config, configured, err := llm.LoadOpenAICompatibleConfig(os.Getenv)
	if err != nil {
		s.mu.Lock()
		s.llmProvider = nil
		s.llmStatus = LLMStatus{
			State: "invalid", Provider: "OpenAI-compatible",
			TransmissionEnabled: false, Error: err.Error(),
		}
		s.mu.Unlock()
		return
	}
	if !configured {
		s.mu.Lock()
		s.llmProvider = nil
		s.llmStatus = LLMStatus{
			State: "unconfigured", Provider: "OpenAI-compatible",
			TransmissionEnabled: false,
		}
		s.mu.Unlock()
		return
	}

	provider, err := llm.NewOpenAICompatibleProvider(config)
	if err != nil {
		s.mu.Lock()
		s.llmProvider = nil
		s.llmStatus = LLMStatus{
			State: "invalid", Provider: "OpenAI-compatible", Model: config.Model,
			BaseURL: config.BaseURL, TransmissionEnabled: false, Error: err.Error(),
		}
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	s.llmProvider = provider
	s.llmStatus = LLMStatus{
		State: "configured", Provider: "OpenAI-compatible", Model: config.Model,
		BaseURL: config.BaseURL, TransmissionEnabled: false,
	}
	s.mu.Unlock()
}

// GetLLMStatus reports non-secret provider configuration. It never returns
// the API key and does not enable or initiate external LLM requests.
func (s *AppService) GetLLMStatus() LLMStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.llmStatus
}

func (s *AppService) ServiceShutdown() error {
	return s.StopAudioCapture()
}

func (s *AppService) GetRuntimeStatus() string { return "ready" }

func (s *AppService) GetAudioStatus() AudioStatus {
	s.mu.RLock()
	engine := s.engine
	s.mu.RUnlock()
	if engine == nil {
		return audioStatusFromSnapshot(audio.InitialSnapshot())
	}
	return audioStatusFromSnapshot(engine.Snapshot())
}

func (s *AppService) GetTranscriptionStatus() TranscriptionStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.transcriptionStatusLocked()
}

func (s *AppService) transcriptionStatusLocked() TranscriptionStatus {
	return TranscriptionStatus{State:s.transcriptionState, Provider:"Deepgram Nova-3", Source:"system", Error:s.transcriptionError}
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
	if err := s.StopTranscription(); err != nil {
		return err
	}
	s.mu.RLock()
	engine := s.engine
	s.mu.RUnlock()
	if engine == nil {
		return nil
	}
	return engine.Stop()
}

// StartTranscription explicitly enables cloud STT. Only system-audio frames
// are provided to the transcription session; microphone frames stay local.
func (s *AppService) StartTranscription() error {
	s.mu.Lock()
	if s.transcriptionStarting || s.transcription != nil {
		s.mu.Unlock()
		return errors.New("transcription is already starting or active")
	}
	engine := s.engine
	ctx := s.ctx
	if engine == nil || !engine.Snapshot().Running || engine.Snapshot().System.State != audio.StateActive {
		s.mu.Unlock()
		return errors.New("start system audio capture before transcription")
	}
	if ctx == nil {
		s.mu.Unlock()
		return errors.New("audio service has not started")
	}
	s.transcriptionStarting = true
	s.transcriptionState = "connecting"
	s.transcriptionError = ""
	s.mu.Unlock()

	systemFrames := engine.SystemFrames()
	// Discard audio buffered before the explicit STT action. This prevents
	// pre-enable conversation audio from being sent when the queue is drained.
	for draining := true; draining; {
		select {
		case _, ok := <-systemFrames:
			if !ok {
				s.mu.Lock()
				s.transcriptionStarting = false
				s.transcriptionState = "failed"
				s.transcriptionError = "system audio stream is closed"
				s.mu.Unlock()
				s.publishTranscriptionStatus()
				return errors.New("system audio stream is closed")
			}
		default:
			draining = false
		}
	}

	detector := questiondetector.New()
	session := transcription.NewSystemSession(systemFrames, transcription.DeepgramConfig{
		APIKey: os.Getenv("DEEPGRAM_API_KEY"),
	}, func(result transcription.TranscriptResult) {
		s.mu.RLock()
		app := s.app
		s.mu.RUnlock()
		if app != nil {
			app.Event.Emit("transcription:result", TranscriptEvent{
				Source:"system", Text:result.Text, IsFinal:result.IsFinal,
				SpeechFinal:result.SpeechFinal, Start:result.Start, Duration:result.Duration,
			})
			if question, ok := detector.Add(result.Text, result.IsFinal, result.SpeechFinal); ok {
				app.Event.Emit("question:detected", QuestionEvent{
					Source:"system", Text:question.Text, Reason:question.Reason,
				})
			}
		}
	}, func(state, message string) {
		s.mu.Lock()
		s.transcriptionState = state
		s.transcriptionError = message
		if state == "failed" || state == "stopped" {
			s.transcription = nil
			s.transcriptionStarting = false
		}
		s.mu.Unlock()
		s.publishTranscriptionStatus()
	})

	s.mu.Lock()
	s.transcription = session
	s.mu.Unlock()
	if err := session.Start(ctx); err != nil {
		s.mu.Lock()
		if s.transcription == session {
			s.transcription = nil
		}
		s.transcriptionStarting = false
		s.transcriptionState = "failed"
		s.transcriptionError = err.Error()
		s.mu.Unlock()
		s.publishTranscriptionStatus()
		return err
	}
	s.mu.Lock()
	s.transcriptionStarting = false
	s.mu.Unlock()
	s.publishTranscriptionStatus()
	return nil
}

func (s *AppService) StopTranscription() error {
	s.mu.Lock()
	session := s.transcription
	s.transcription = nil
	s.transcriptionStarting = false
	if session == nil {
		s.transcriptionState = "stopped"
		s.transcriptionError = ""
		s.mu.Unlock()
		s.publishTranscriptionStatus()
		return nil
	}
	s.transcriptionState = "stopping"
	s.mu.Unlock()
	s.publishTranscriptionStatus()
	session.Stop()
	return nil
}

func (s *AppService) publishTranscriptionStatus() {
	s.mu.RLock()
	app := s.app
	status := s.transcriptionStatusLocked()
	s.mu.RUnlock()
	if app != nil {
		app.Event.Emit("transcription:status", status)
	}
}

func (s *AppService) publishAudioStatus(snapshot audio.Snapshot) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app != nil {
		app.Event.Emit("audio:status", audioStatusFromSnapshot(snapshot))
	}
}

func audioStatusFromSnapshot(snapshot audio.Snapshot) AudioStatus {
	return AudioStatus{
		Running:snapshot.Running,
		System:audioStreamStatusFromSnapshot(snapshot.System),
		Microphone:audioStreamStatusFromSnapshot(snapshot.Microphone),
	}
}

func audioStreamStatusFromSnapshot(status audio.StreamStatus) AudioStreamStatus {
	return AudioStreamStatus{
		Source:string(status.Source), State:string(status.State), SampleRate:status.SampleRate,
		Channels:status.Channels, Format:status.Format, BufferMillis:status.BufferMillis,
		RMS:status.RMS, Peak:status.Peak, Frames:status.Frames,
		DroppedFrames:status.DroppedFrames, LastError:status.LastError,
	}
}
