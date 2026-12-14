package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/24dso-lab/voice_helper/internal/audio"
	"github.com/24dso-lab/voice_helper/internal/diagnostics"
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
	classificationCancel context.CancelFunc
	classificationGeneration uint64
	classificationLastRequest time.Time
	diagnosticLogger *diagnostics.Logger
	diagnosticLogPath string
	diagnosticLogError string
	diagnosticSystemAudioState string
	diagnosticMicrophoneState string
	diagnosticSystemAudioError string
	diagnosticMicrophoneError string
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

type DiagnosticLogStatus struct {
	Active bool `json:"active"`
	Path string `json:"path,omitempty"`
	Error string `json:"error,omitempty"`
}

// GetDiagnosticLogStatus exposes the current local diagnostic log location.
func (s *AppService) GetDiagnosticLogStatus() DiagnosticLogStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return DiagnosticLogStatus{
		Active: s.diagnosticLogger != nil,
		Path: s.diagnosticLogPath,
		Error: s.diagnosticLogError,
	}
}

func (s *AppService) startDiagnosticLog(fields map[string]any) {
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if localAppData == "" {
		s.mu.Lock()
		s.diagnosticLogError = "LOCALAPPDATA is unavailable; diagnostic log was not created"
		s.mu.Unlock()
		return
	}
	logger, err := diagnostics.New(filepath.Join(localAppData, "Voice Helper", "logs"))
	if err != nil {
		s.mu.Lock()
		s.diagnosticLogError = err.Error()
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	if s.diagnosticLogger != nil {
		s.mu.Unlock()
		_ = logger.Close()
		return
	}
	s.diagnosticLogger = logger
	s.diagnosticLogPath = logger.Path()
	s.diagnosticLogError = ""
	s.mu.Unlock()
	s.recordDiagnostic("transcription_started", fields)
}

func (s *AppService) recordDiagnostic(event string, fields map[string]any) {
	s.mu.RLock()
	logger := s.diagnosticLogger
	s.mu.RUnlock()
	if logger == nil {
		return
	}
	if err := logger.Record(event, fields); err != nil {
		s.mu.Lock()
		s.diagnosticLogError = err.Error()
		s.mu.Unlock()
	}
}

func (s *AppService) stopDiagnosticLog(reason string) {
	s.mu.Lock()
	logger := s.diagnosticLogger
	s.diagnosticLogger = nil
	s.mu.Unlock()
	if logger != nil {
		s.mu.Lock()
		s.diagnosticLogPath = logger.Path()
		s.mu.Unlock()
	}
	if logger == nil {
		return
	}
	_ = logger.Record("transcription_stopped", map[string]any{"reason": reason})
	if err := logger.Close(); err != nil {
		s.mu.Lock()
		s.diagnosticLogError = err.Error()
		s.mu.Unlock()
	}
}

func diagnosticMessages(messages []llm.Message, candidate profile.Profile) []map[string]string {
	result := make([]map[string]string, 0, len(messages))
	resume := diagnosticProfileText(candidate.ResumeText, 6000)
	vacancy := diagnosticProfileText(candidate.VacancyText, 4000)
	for _, message := range messages {
		content := message.Content
		if resume != "" {
			section := "РЕЗЮМЕ:\n" + resume + "\n"
			redacted := fmt.Sprintf("РЕЗЮМЕ:\n[РЕЗЮМЕ СКРЫТО В ЛОГЕ: %d символов]\n", len([]rune(strings.TrimSpace(candidate.ResumeText))))
			content = strings.Replace(content, section, redacted, 1)
		}
		if vacancy != "" {
			section := "ВАКАНСИЯ (требования роли, не подтверждение опыта кандидата):\n" + vacancy + "\n"
			redacted := fmt.Sprintf("ВАКАНСИЯ (требования роли, не подтверждение опыта кандидата):\n[ВАКАНСИЯ СКРЫТА В ЛОГЕ: %d символов]\n", len([]rune(strings.TrimSpace(candidate.VacancyText))))
			content = strings.Replace(content, section, redacted, 1)
		}
		result = append(result, map[string]string{"role": message.Role, "content": content})
	}
	return result
}

func diagnosticProfileText(value string, limit int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > limit {
		return string(runes[:limit]) + "\n[текст сокращён до установленного лимита]"
	}
	return value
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
		err := errors.New("LLM provider is not configured")
		s.recordDiagnostic("llm_enable_failed", map[string]any{"reason": err.Error()})
		return err
	}
	if s.ctx == nil {
		s.mu.Unlock()
		err := errors.New("application service has not started")
		s.recordDiagnostic("llm_enable_failed", map[string]any{"reason": err.Error()})
		return err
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
	status := s.llmStatus
	s.mu.Unlock()
	s.recordDiagnostic("llm_enabled", map[string]any{"provider": status.Provider, "model": status.Model})
	s.publishLLMStatus()
	return nil
}

// DisableLLMGeneration prevents future requests and cancels any in-flight generation.
func (s *AppService) DisableLLMGeneration() error {
	s.mu.Lock()
	s.llmEnabled = false
	s.llmGeneration++
	cancel := s.llmCancel
	classificationCancel := s.classificationCancel
	s.llmCancel = nil
	s.classificationCancel = nil
	s.classificationGeneration++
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
	if classificationCancel != nil {
		classificationCancel()
	}
	s.recordDiagnostic("llm_disabled", map[string]any{"request_cancelled": cancel != nil})
	s.publishLLMStatus()
	return nil
}

const llmRequestInterval = 3 * time.Second

const classificationRequestInterval = 1500 * time.Millisecond
const classificationTimeout = 15 * time.Second
func (s *AppService) classifyStableSegment(utterance string, recent []string) {
	s.mu.Lock()
	if !s.llmEnabled || s.llmProvider == nil || s.ctx == nil {
		reason := "llm_disabled"
		if s.llmEnabled && s.llmProvider == nil { reason = "provider_unavailable" }
		s.mu.Unlock()
		s.recordDiagnostic("question_classification_skipped", map[string]any{"reason": reason, "utterance": utterance})
		return
	}
	now := time.Now()
	if !s.classificationLastRequest.IsZero() && now.Sub(s.classificationLastRequest) < classificationRequestInterval {
		remaining := classificationRequestInterval - now.Sub(s.classificationLastRequest)
		s.mu.Unlock()
		s.recordDiagnostic("question_classification_skipped", map[string]any{"reason":"rate_limited","retry_after_ms":remaining.Milliseconds(),"utterance":utterance})
		return
	}
	oldCancel := s.classificationCancel
	s.classificationGeneration++
	generation := s.classificationGeneration
	ctx, cancel := context.WithTimeout(s.ctx, classificationTimeout)
	s.classificationCancel = cancel
	s.classificationLastRequest = now
	provider := s.llmProvider
	status := s.llmStatus
	s.llmStatus.State = "classifying"
	s.llmStatus.Error = ""
	s.mu.Unlock()
	if oldCancel != nil { oldCancel() }
	s.publishLLMStatus()
	s.recordDiagnostic("question_classification_request_prepared", map[string]any{
		"generation":generation,"provider":status.Provider,"model":status.Model,
		"utterance":utterance,"input_kind":"stable_final_segment","recent_context":recent,"context_segments":len(recent),
	})
	s.recordDiagnostic("question_classification_request_started", map[string]any{
		"generation":generation,"provider":status.Provider,"model":status.Model,
		"utterance":utterance,"input_kind":"stable_final_segment","context_segments":len(recent),
	})
	go func() {
		started := time.Now()
		result, err := llm.ClassifyInterviewUtterance(ctx, provider, utterance, recent)
		cancel()
		s.mu.Lock()
		current := generation == s.classificationGeneration && s.llmEnabled
		if generation == s.classificationGeneration { s.classificationCancel = nil }
		app := s.app
		if current && err != nil {
			s.llmStatus.State = "error"
			s.llmStatus.Error = "Не удалось определить тип реплики"
			if strings.Contains(err.Error(), "empty completion") {
				s.llmStatus.Error = "LLM-провайдер вернул пустой ответ классификатора"
			}
		} else if current && s.llmStatus.State == "classifying" { s.llmStatus.State = "enabled" }
		statusAfter := s.llmStatus
		s.mu.Unlock()
		if app != nil { app.Event.Emit("llm:status",statusAfter) }
		fields := map[string]any{"generation":generation,"duration_ms":time.Since(started).Milliseconds(),"success":err==nil}
		if err != nil { fields["error"] = err.Error() } else {
			fields["classification"] = result.Kind
			fields["question"] = result.Question
		}
		s.recordDiagnostic("question_classification_finished",fields)
		if !current {
			s.recordDiagnostic("question_classification_ignored",map[string]any{"generation":generation,"reason":"stale_or_disabled"})
			return
		}
		if err != nil {
			s.recordDiagnostic("question_classification_failed",map[string]any{"generation":generation,"error":err.Error()})
			return
		}
		s.recordDiagnostic("question_detection",map[string]any{
			"detected":result.Kind==llm.ClassificationCandidateQuestion,
			"reason":result.Kind,"text":utterance,"question":result.Question,"detector":"llm_semantic_classifier",
		})
		if result.Kind != llm.ClassificationCandidateQuestion { return }
		event := QuestionEvent{Source:"system",Text:result.Question,Reason:"llm_semantic_classifier"}
		s.recordDiagnostic("question_event_emitted",map[string]any{"text":event.Text,"reason":event.Reason})
		if app != nil { app.Event.Emit("question:detected",event) }
		s.handleDetectedQuestion(event)
	}()
}


func (s *AppService) handleDetectedQuestion(question QuestionEvent) {
	s.mu.Lock()
	if !s.llmEnabled {
		s.mu.Unlock()
		s.recordDiagnostic("llm_hint_skipped", map[string]any{"reason": "llm_disabled", "question": question.Text})
		return
	}
	if s.llmProvider == nil {
		s.mu.Unlock()
		s.recordDiagnostic("llm_hint_skipped", map[string]any{"reason": "provider_unavailable", "question": question.Text})
		return
	}
	if s.ctx == nil {
		s.mu.Unlock()
		s.recordDiagnostic("llm_hint_skipped", map[string]any{"reason": "application_context_unavailable", "question": question.Text})
		return
	}
	now := time.Now()
	if !s.llmLastRequest.IsZero() && now.Sub(s.llmLastRequest) < llmRequestInterval {
		remaining := llmRequestInterval - now.Sub(s.llmLastRequest)
		s.mu.Unlock()
		s.recordDiagnostic("llm_hint_skipped", map[string]any{"reason": "rate_limited", "retry_after_ms": remaining.Milliseconds(), "question": question.Text})
		return
	}
	oldCancel := s.llmCancel
	oldGeneration := s.llmGeneration
	s.llmGeneration++
	generation := s.llmGeneration
	ctx, cancel := context.WithCancel(s.ctx)
	s.llmCancel = cancel
	s.llmLastRequest = now
	provider := s.llmProvider
	status := s.llmStatus
	s.llmStatus.State = "generating"
	s.llmStatus.Error = ""
	s.mu.Unlock()
	if oldCancel != nil {
		oldCancel()
		s.recordDiagnostic("llm_hint_cancelled", map[string]any{"generation": oldGeneration, "reason": "superseded_by_new_question"})
	}
	s.publishLLMStatus()

	candidate := s.candidateProfileForHints()
	messages, err := llm.BuildHintMessages(question.Text, candidate)
	if err != nil {
		s.recordDiagnostic("llm_hint_request_rejected", map[string]any{"generation": generation, "reason": err.Error(), "question": question.Text})
		s.finishLLMGeneration(generation, question.Text, "", err)
		return
	}
	requestBytes, _ := json.Marshal(messages)
	s.recordDiagnostic("llm_hint_request_prepared", map[string]any{
		"generation": generation,
		"provider": status.Provider,
		"model": status.Model,
		"question": question.Text,
		"messages": diagnosticMessages(messages, candidate),
		"messages_bytes": len(requestBytes),
		"resume_context_chars": len([]rune(strings.TrimSpace(candidate.ResumeText))),
		"vacancy_context_chars": len([]rune(strings.TrimSpace(candidate.VacancyText))),
	})
	go func() {
		started := time.Now()
		s.recordDiagnostic("llm_hint_request_started", map[string]any{"generation": generation})
		hint, requestErr := provider.Complete(ctx, messages)
		fields := map[string]any{
			"generation": generation,
			"duration_ms": time.Since(started).Milliseconds(),
			"success": requestErr == nil,
			"response": hint,
		}
		if requestErr != nil {
			fields["error"] = requestErr.Error()
		}
		s.recordDiagnostic("llm_hint_request_finished", fields)
		s.finishLLMGeneration(generation, question.Text, hint, requestErr)
	}()
}

func (s *AppService) finishLLMGeneration(generation uint64, question, hint string, err error) {
	s.mu.Lock()
	if generation != s.llmGeneration || !s.llmEnabled {
		s.mu.Unlock()
		s.recordDiagnostic("llm_hint_result_ignored", map[string]any{"generation": generation, "reason": "stale_or_disabled"})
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
		s.recordDiagnostic("llm_hint_delivered", map[string]any{"question": question, "response_chars": len([]rune(hint))})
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
	return TranscriptionStatus{State:s.transcriptionState, Provider:"Deepgram Flux STT", Source:"system", Error:s.transcriptionError}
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
	eotTimeout, _ := strconv.Atoi(os.Getenv("DEEPGRAM_ENDPOINTING"))
	if eotTimeout < 500 || eotTimeout > 60000 {
		eotTimeout = 5000
	}
	snapshot := engine.Snapshot()
	s.startDiagnosticLog(map[string]any{
		"stt_provider": "Deepgram Flux STT",
		"source": "system",
		"eot_timeout_ms": eotTimeout,
		"system_sample_rate": snapshot.System.SampleRate,
		"system_channels": snapshot.System.Channels,
		"system_format": snapshot.System.Format,
		"system_buffer_ms": snapshot.System.BufferMillis,
		"system_state": snapshot.System.State,
		"microphone_state": snapshot.Microphone.State,
		"microphone_sample_rate": snapshot.Microphone.SampleRate,
		"microphone_channels": snapshot.Microphone.Channels,
		"microphone_is_local_only": true,
	})
	session := transcription.NewSystemSession(systemFrames, transcription.DeepgramConfig{
		APIKey: providersettings.DeepgramAPIKey(),
		EOTTimeoutMillis: eotTimeout,
	}, func(result transcription.TranscriptResult) {
		s.recordDiagnostic("flux_turn_event", map[string]any{
			"event": result.Event,
			"turn_index": result.TurnIndex,
			"transcript": result.Text,
			"start_seconds": result.Start,
			"duration_seconds": result.Duration,
			"end_of_turn_confidence": result.Confidence,
			"end_of_turn_trigger": result.Trigger,
			"speaker_identity": "unknown",
		})
		s.mu.RLock()
		app := s.app
		s.mu.RUnlock()
		if app != nil && result.Text != "" {
			app.Event.Emit("transcription:result", TranscriptEvent{
				Source:"system", Text:result.Text, IsFinal:result.IsFinal,
				SpeechFinal:result.SpeechFinal, Start:result.Start, Duration:result.Duration,
			})
		}
		if result.Event != "EndOfTurn" {
			return
		}
		segment, recent, stable := detector.AddFinalSegment(result.Text, result.IsFinal, result.Start)
		if stable {
			s.recordDiagnostic("transcript_segment_ready_for_classification", map[string]any{
				"text": segment,
				"start_seconds": result.Start,
				"duration_seconds": result.Duration,
				"speech_final": result.SpeechFinal,
				"recent_context_segments": len(recent),
			})
			s.classifyStableSegment(segment, recent)
		}
		assembled, complete := detector.AddDetailed(result.Text, result.IsFinal, result.SpeechFinal)
		if complete && assembled.Text != "" {
			s.recordDiagnostic("utterance_completed", map[string]any{
				"text": assembled.Text,
				"segment_count": assembled.SegmentCount,
				"duplicate": assembled.Duplicate,
				"speaker_identity": "unknown",
			})
		}
	}, func(state, message string) {
		fields := map[string]any{"state": state}
		if message != "" {
			fields["error"] = message
		}
		s.recordDiagnostic("transcription_state", fields)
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
		s.recordDiagnostic("transcription_start_failed", map[string]any{"error": err.Error()})
		s.mu.Lock()
		if s.transcription == session {
			s.transcription = nil
		}
		s.transcriptionStarting = false
		s.transcriptionState = "failed"
		s.transcriptionError = err.Error()
		s.mu.Unlock()
		s.publishTranscriptionStatus()
		s.stopDiagnosticLog("start_failed")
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
		s.stopDiagnosticLog("stopped")
		return nil
	}
	s.transcriptionState = "stopping"
	s.mu.Unlock()
	s.recordDiagnostic("transcription_stop_requested", nil)
	s.publishTranscriptionStatus()
	session.Stop()
	s.stopDiagnosticLog("stopped")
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
	systemState := string(snapshot.System.State)
	microphoneState := string(snapshot.Microphone.State)
	s.mu.Lock()
	app := s.app
	logActive := s.diagnosticLogger != nil
	audioStateChanged := logActive && (
		systemState != s.diagnosticSystemAudioState ||
		microphoneState != s.diagnosticMicrophoneState ||
		snapshot.System.LastError != s.diagnosticSystemAudioError ||
		snapshot.Microphone.LastError != s.diagnosticMicrophoneError)
	if logActive {
		s.diagnosticSystemAudioState = systemState
		s.diagnosticMicrophoneState = microphoneState
		s.diagnosticSystemAudioError = snapshot.System.LastError
		s.diagnosticMicrophoneError = snapshot.Microphone.LastError
	}
	s.mu.Unlock()
	if audioStateChanged {
		s.recordDiagnostic("audio_stream_state", map[string]any{
			"system_state": systemState,
			"system_error": snapshot.System.LastError,
			"system_dropped_frames": snapshot.System.DroppedFrames,
			"microphone_state": microphoneState,
			"microphone_error": snapshot.Microphone.LastError,
			"microphone_dropped_frames": snapshot.Microphone.DroppedFrames,
			"microphone_audio_sent_to_stt": false,
		})
	}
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
