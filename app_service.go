package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/24dso-lab/voice_helper/internal/audio"
	"github.com/24dso-lab/voice_helper/internal/llm"
	"github.com/24dso-lab/voice_helper/internal/profile"
	"github.com/24dso-lab/voice_helper/internal/providersettings"
	"github.com/24dso-lab/voice_helper/internal/questiondetector"
	"github.com/24dso-lab/voice_helper/internal/storage"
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
	llmEnabled bool
	llmCancel context.CancelFunc
	llmGeneration uint64
	llmLastRequest time.Time
	profileDB *sql.DB
	profileStore *profile.SQLiteStore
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
	Enabled bool `json:"enabled"`
	Provider string `json:"provider"`
	Model string `json:"model,omitempty"`
	TransmissionEnabled bool `json:"transmissionEnabled"`
	Error string `json:"error,omitempty"`
}

type LLMHintEvent struct {
	Question string `json:"question"`
	Text string `json:"text"`
}

type CandidateProfile struct {
	ResumeText string `json:"resumeText"`
	VacancyText string `json:"vacancyText"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

func (s *AppService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	s.ctx = ctx
	if s.transcriptionState == "" {
		s.transcriptionState = "stopped"
	}
	s.mu.Unlock()

	if err := providersettings.ApplyToEnvironment(); err != nil {
		return fmt.Errorf("load provider settings: %w", err)
	}
	s.loadLLMConfiguration()
	s.initializeProfileStorage()
	return nil
}


func (s *AppService) initializeProfileStorage() {
	// Keep candidate data under LocalAppData rather than the roaming profile.
	configDir := os.Getenv("LOCALAPPDATA")
	if configDir == "" {
		return
	}
	databasePath := filepath.Join(configDir, "Voice Helper", "profile.db")
	db, err := storage.OpenSQLite(databasePath)
	if err != nil {
		return
	}
	store, err := profile.NewSQLiteStore(db)
	if err != nil {
		_ = db.Close()
		return
	}
	s.mu.Lock()
	s.profileDB = db
	s.profileStore = store
	s.mu.Unlock()
}

// GetCandidateProfile returns the locally stored resume and vacancy text.
func (s *AppService) GetCandidateProfile() (CandidateProfile, error) {
	s.mu.RLock()
	store := s.profileStore
	s.mu.RUnlock()
	if store == nil {
		return CandidateProfile{}, errors.New("profile storage is unavailable")
	}
	candidate, err := store.Get()
	if err != nil {
		return CandidateProfile{}, err
	}
	return CandidateProfile{
		ResumeText: candidate.ResumeText,
		VacancyText: candidate.VacancyText,
		UpdatedAt: candidate.UpdatedAt,
	}, nil
}

// SaveCandidateProfile stores the candidate-provided resume and vacancy text locally.
func (s *AppService) SaveCandidateProfile(candidate CandidateProfile) error {
	profileData := profile.Profile{
		ResumeText: candidate.ResumeText,
		VacancyText: candidate.VacancyText,
	}
	if err := profileData.Validate(); err != nil {
		return err
	}
	s.mu.RLock()
	store := s.profileStore
	s.mu.RUnlock()
	if store == nil {
		return errors.New("profile storage is unavailable")
	}
	return store.Save(profileData)
}

// ClearCandidateProfile deletes the locally stored candidate profile.
func (s *AppService) ClearCandidateProfile() error {
	s.mu.RLock()
	store := s.profileStore
	s.mu.RUnlock()
	if store == nil {
		return errors.New("profile storage is unavailable")
	}
	return store.Clear()
}

func (s *AppService) candidateProfileForHints() profile.Profile {
	s.mu.RLock()
	store := s.profileStore
	s.mu.RUnlock()
	if store == nil {
		return profile.Profile{}
	}
	candidate, err := store.Get()
	if err != nil {
		return profile.Profile{}
	}
	return candidate
}

func (s *AppService) loadLLMConfiguration() {
	config, configured, err := llm.LoadOpenAICompatibleConfig(os.Getenv)
	config.APIKey = providersettings.LLMAPIKey()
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
			TransmissionEnabled: false, Error: err.Error(),
		}
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	s.llmProvider = provider
	s.llmStatus = LLMStatus{
		State: "disabled", Provider: "OpenAI-compatible", Model: config.Model,
		Enabled: false, TransmissionEnabled: false,
	}
	s.mu.Unlock()
}

// GetLLMStatus reports non-secret provider and generation state.
func (s *AppService) GetLLMStatus() LLMStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.llmStatus
}

// EnableLLMGeneration explicitly permits detected questions to be sent to the configured provider.
func (s *AppService) EnableLLMGeneration() error {
	s.mu.Lock()
	if s.llmProvider == nil {
		s.mu.Unlock()
		return errors.New("LLM provider is not configured")
	}
	if s.ctx == nil {
		s.mu.Unlock()
		return errors.New("application service has not started")
	}
	if s.llmEnabled {
		s.mu.Unlock()
		return nil
	}
	s.llmEnabled = true
	s.llmStatus.Enabled = true
	s.llmStatus.State = "enabled"
	s.llmStatus.TransmissionEnabled = true
	s.llmStatus.Error = ""
	s.mu.Unlock()
	s.publishLLMStatus()
	return nil
}

// DisableLLMGeneration prevents future requests and cancels any in-flight generation.
func (s *AppService) DisableLLMGeneration() error {
	s.mu.Lock()
	s.llmEnabled = false
	s.llmGeneration++
	cancel := s.llmCancel
	s.llmCancel = nil
	s.llmStatus.Enabled = false
	s.llmStatus.TransmissionEnabled = false
	s.llmStatus.Error = ""
	if s.llmProvider != nil {
		s.llmStatus.State = "disabled"
	}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.publishLLMStatus()
	return nil
}

const llmRequestInterval = 3 * time.Second

func (s *AppService) handleDetectedQuestion(question QuestionEvent) {
	s.mu.Lock()
	if !s.llmEnabled || s.llmProvider == nil || s.ctx == nil {
		s.mu.Unlock()
		return
	}
	now := time.Now()
	if !s.llmLastRequest.IsZero() && now.Sub(s.llmLastRequest) < llmRequestInterval {
		s.mu.Unlock()
		return
	}
	if s.llmCancel != nil {
		s.llmCancel()
	}
	s.llmGeneration++
	generation := s.llmGeneration
	ctx, cancel := context.WithCancel(s.ctx)
	s.llmCancel = cancel
	s.llmLastRequest = now
	provider := s.llmProvider
	s.llmStatus.State = "generating"
	s.llmStatus.Error = ""
	s.mu.Unlock()
	s.publishLLMStatus()

	messages, err := llm.BuildHintMessages(question.Text, s.candidateProfileForHints())
	if err != nil {
		s.finishLLMGeneration(generation, question.Text, "", err)
		return
	}
	go func() {
		hint, err := provider.Complete(ctx, messages)
		s.finishLLMGeneration(generation, question.Text, hint, err)
	}()
}

func (s *AppService) finishLLMGeneration(generation uint64, question, hint string, err error) {
	s.mu.Lock()
	if generation != s.llmGeneration || !s.llmEnabled {
		s.mu.Unlock()
		return
	}
	if s.llmCancel != nil {
		s.llmCancel()
		s.llmCancel = nil
	}
	s.llmStatus.State = "enabled"
	s.llmStatus.Error = ""
	if err != nil && !errors.Is(err, context.Canceled) {
		s.llmStatus.State = "error"
		s.llmStatus.Error = "Не удалось получить подсказку от LLM"
	}
	app := s.app
	status := s.llmStatus
	s.mu.Unlock()
	if app != nil && err == nil {
		app.Event.Emit("llm:hint", LLMHintEvent{Question: question, Text: hint})
	}
	if app != nil {
		app.Event.Emit("llm:status", status)
	}
}

func (s *AppService) publishLLMStatus() {
	s.mu.RLock()
	app := s.app
	status := s.llmStatus
	s.mu.RUnlock()
	if app != nil {
		app.Event.Emit("llm:status", status)
	}
}


func (s *AppService) ServiceShutdown() error {
	_ = s.DisableLLMGeneration()
	err := s.StopAudioCapture()
	s.mu.Lock()
	db := s.profileDB
	s.profileDB = nil
	s.profileStore = nil
	s.mu.Unlock()
	if db != nil {
		if closeErr := db.Close(); err == nil {
			err = closeErr
		}
	}
	return err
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
	endpointing, _ := strconv.Atoi(os.Getenv("DEEPGRAM_ENDPOINTING"))
	session := transcription.NewSystemSession(systemFrames, transcription.DeepgramConfig{
		APIKey: providersettings.DeepgramAPIKey(),
		Endpointing: endpointing,
	}, func(result transcription.TranscriptResult) {
		s.mu.RLock()
		app := s.app
		s.mu.RUnlock()
		if app != nil {
			app.Event.Emit("transcription:result", TranscriptEvent{
				Source:"system", Text:result.Text, IsFinal:result.IsFinal,
				SpeechFinal:result.SpeechFinal, Start:result.Start, Duration:result.Duration,
			})
		}
		if question, ok := detector.Add(result.Text, result.IsFinal, result.SpeechFinal); ok {
			event := QuestionEvent{Source: "system", Text: question.Text, Reason: question.Reason}
			if app != nil {
				app.Event.Emit("question:detected", event)
			}
			s.handleDetectedQuestion(event)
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
		if state == "failed" || state == "stopped" {
			_ = s.DisableLLMGeneration()
		}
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
	_ = s.DisableLLMGeneration()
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
