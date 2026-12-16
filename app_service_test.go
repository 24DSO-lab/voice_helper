package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/24dso-lab/voice_helper/internal/audio"
	"github.com/24dso-lab/voice_helper/internal/diagnostics"
	"github.com/24dso-lab/voice_helper/internal/llm"
	"github.com/24dso-lab/voice_helper/internal/profile"
	"github.com/24dso-lab/voice_helper/internal/storage"
	"github.com/24dso-lab/voice_helper/internal/transcription"
)

func TestAppServiceGetRuntimeStatus(t *testing.T) {
	service := &AppService{}

	if got := service.GetRuntimeStatus(); got != "ready" {
		t.Fatalf("GetRuntimeStatus() = %q, want %q", got, "ready")
	}
}

func TestAppServiceGetAudioStatusBeforeCapture(t *testing.T) {
	service := &AppService{}
	status := service.GetAudioStatus()

	if status.Running {
		t.Fatal("audio engine must not run before explicit user start")
	}
	if status.System.State != string(audio.StateStopped) {
		t.Fatalf("system state = %q, want %q", status.System.State, audio.StateStopped)
	}
	if status.Microphone.State != string(audio.StateStopped) {
		t.Fatalf("microphone state = %q, want %q", status.Microphone.State, audio.StateStopped)
	}
}

func TestAudioStatusConversion(t *testing.T) {
	snapshot := audio.Snapshot{
		Running: true,
		System: audio.StreamStatus{
			Source: audio.SourceSystem, State: audio.StateActive,
			SampleRate: 48000, Channels: 2, Format: "f32",
			BufferMillis: 50, RMS: 0.25, Peak: 0.5, Frames: 48000,
		},
		Microphone: audio.StreamStatus{
			Source: audio.SourceMicrophone, State: audio.StateReconnecting,
			LastError: "device invalidated",
		},
	}

	got := audioStatusFromSnapshot(snapshot)
	if !got.Running {
		t.Fatal("Running = false, want true")
	}
	if got.System.SampleRate != 48000 || got.System.Channels != 2 || got.System.Frames != 48000 {
		t.Fatalf("unexpected system status: %+v", got.System)
	}
	if got.Microphone.State != string(audio.StateReconnecting) || got.Microphone.LastError != "device invalidated" {
		t.Fatalf("unexpected microphone status: %+v", got.Microphone)
	}
}

func TestStartAudioCaptureRequiresStartedService(t *testing.T) {
	service := &AppService{}
	if err := service.StartAudioCapture(); err == nil || err.Error() != "audio service has not started" {
		t.Fatalf("StartAudioCapture() error = %v, want service-not-started error", err)
	}
}

type blockingHintProvider struct {
	calls chan []llm.Message
	contexts chan context.Context
}

func (p *blockingHintProvider) Complete(ctx context.Context, messages []llm.Message) (string, error) {
	p.calls <- messages
	p.contexts <- ctx
	<-ctx.Done()
	return "", ctx.Err()
}

func newLLMTestService(provider llm.Provider) *AppService {
	return &AppService{
		ctx: context.Background(),
		llmProvider: provider,
		llmStatus: LLMStatus{
			State: "disabled", Provider: "test", Model: "test-model",
		},
	}
}

func TestLLMGenerationRequiresExplicitEnable(t *testing.T) {
	provider := &blockingHintProvider{
		calls: make(chan []llm.Message, 1),
		contexts: make(chan context.Context, 1),
	}
	service := newLLMTestService(provider)

	service.handleCompletedTurn("Как работает Go?", nil)
	select {
	case <-provider.calls:
		t.Fatal("provider called while LLM generation is disabled")
	case <-time.After(30 * time.Millisecond):
	}

	if err := service.EnableLLMGeneration(); err != nil {
		t.Fatalf("EnableLLMGeneration() error = %v", err)
	}
	if status := service.GetLLMStatus(); !status.Enabled || !status.TransmissionEnabled {
		t.Fatalf("LLM status after enabling = %+v", status)
	}
	service.handleCompletedTurn("Как работает Go?", nil)
	select {
	case messages := <-provider.calls:
		if len(messages) != 2 || !strings.Contains(messages[1].Content, "Как работает Go?") {
			t.Fatalf("unexpected prompt: %+v", messages)
		}
	case <-time.After(time.Second):
		t.Fatal("provider was not called after explicit enable")
	}
	_ = service.DisableLLMGeneration()
}

func TestLLMGenerationCancelsStaleTurnWhenNewTurnArrives(t *testing.T) {
	provider := &blockingHintProvider{
		calls: make(chan []llm.Message, 2),
		contexts: make(chan context.Context, 2),
	}
	service := newLLMTestService(provider)
	if err := service.EnableLLMGeneration(); err != nil {
		t.Fatalf("EnableLLMGeneration() error = %v", err)
	}

	service.handleCompletedTurn("Первый вопрос?", nil)
	firstCtx := <-provider.contexts
	<-provider.calls

	service.handleCompletedTurn("Следующий вопрос?", nil)

	select {
	case <-firstCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("stale request was not canceled")
	}
	select {
	case messages := <-provider.calls:
		if !strings.Contains(messages[1].Content, "Следующий вопрос?") {
			t.Fatalf("latest request contains unexpected question: %+v", messages)
		}
	case <-time.After(time.Second):
		t.Fatal("latest request was not started")
	}

	secondCtx := <-provider.contexts
	_ = service.DisableLLMGeneration()
	select {
	case <-secondCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("disabling LLM did not cancel the active request")
	}
	if status := service.GetLLMStatus(); status.Enabled || status.TransmissionEnabled {
		t.Fatalf("LLM status after disabling = %+v", status)
	}
}

func TestEnableLLMGenerationRequiresConfiguredProvider(t *testing.T) {
	service := newLLMTestService(nil)
	if err := service.EnableLLMGeneration(); err == nil {
		t.Fatal("EnableLLMGeneration() error = nil, want configuration error")
	}
}

func TestAppServiceCandidateProfileCRUD(t *testing.T) {
	db, err := storage.OpenSQLite(filepath.Join(t.TempDir(), "profile.db"))
	if err != nil {
		t.Fatalf("open profile database: %v", err)
	}
	defer db.Close()

	store, err := profile.NewSQLiteStore(db)
	if err != nil {
		t.Fatalf("create profile store: %v", err)
	}
	service := &AppService{profileDB: db, profileStore: store}
	want := CandidateProfile{
		ResumeText: "Go, PostgreSQL, разработка API",
		VacancyText: "Backend-разработчик",
	}
	if err := service.SaveCandidateProfile(want); err != nil {
		t.Fatalf("save candidate profile: %v", err)
	}
	got, err := service.GetCandidateProfile()
	if err != nil {
		t.Fatalf("get candidate profile: %v", err)
	}
	if got.ResumeText != want.ResumeText || got.VacancyText != want.VacancyText {
		t.Fatalf("unexpected candidate profile: %+v", got)
	}
	if err := service.ClearCandidateProfile(); err != nil {
		t.Fatalf("clear candidate profile: %v", err)
	}
	got, err = service.GetCandidateProfile()
	if err != nil {
		t.Fatalf("get cleared candidate profile: %v", err)
	}
	if got.ResumeText != "" || got.VacancyText != "" {
		t.Fatalf("candidate profile should be empty after clear: %+v", got)
	}
}


func TestDiagnosticMessagesRedactCandidateProfile(t *testing.T) {
	candidate := profile.Profile{
		ResumeText: "Мой секретный опыт работы",
		VacancyText: "Внутреннее описание вакансии",
	}
	messages, err := llm.BuildHintMessages("Вопрос?", candidate)
	if err != nil {
		t.Fatalf("BuildHintMessages() error = %v", err)
	}
	logged := diagnosticMessages(messages, candidate)
	if len(logged) != 2 {
		t.Fatalf("logged messages = %d, want 2", len(logged))
	}
	content := logged[1]["content"]
	if strings.Contains(content, candidate.ResumeText) || strings.Contains(content, candidate.VacancyText) {
		t.Fatalf("candidate profile leaked into diagnostic messages: %q", content)
	}
	if !strings.Contains(content, "РЕЗЮМЕ СКРЫТО В ЛОГЕ") || !strings.Contains(content, "ВАКАНСИЯ СКРЫТА В ЛОГЕ") {
		t.Fatalf("redaction markers are missing: %q", content)
	}
	if !strings.Contains(content, "Вопрос?") {
		t.Fatalf("question was removed from diagnostic request: %q", content)
	}
}

func TestDiagnosticLogStatusBeforeSession(t *testing.T) {
	service := &AppService{}
	status := service.GetDiagnosticLogStatus()
	if status.Active || status.Path != "" || status.Error != "" {
		t.Fatalf("unexpected initial diagnostic status: %+v", status)
	}
}


func TestDiagnosticMessagesRedactTruncatedCandidateProfile(t *testing.T) {
	resume := strings.Repeat("R", 6100)
	vacancy := strings.Repeat("V", 4100)
	candidate := profile.Profile{ResumeText: resume, VacancyText: vacancy}
	messages, err := llm.BuildHintMessages("Вопрос?", candidate)
	if err != nil {
		t.Fatalf("BuildHintMessages() error = %v", err)
	}
	logged := diagnosticMessages(messages, candidate)
	content := logged[1]["content"]
	if strings.Contains(content, strings.Repeat("R", 100)) || strings.Contains(content, strings.Repeat("V", 100)) {
		t.Fatal("truncated candidate profile leaked into diagnostic messages")
	}
	if !strings.Contains(content, "РЕЗЮМЕ СКРЫТО В ЛОГЕ: 6100 символов") {
		t.Fatalf("resume redaction marker missing: %q", content)
	}
	if !strings.Contains(content, "ВАКАНСИЯ СКРЫТА В ЛОГЕ: 4100 символов") {
		t.Fatalf("vacancy redaction marker missing: %q", content)
	}
}


func TestPublishAudioStatusLogsOnlyStateTransitions(t *testing.T) {
	logger, err := diagnostics.New(t.TempDir())
	if err != nil {
		t.Fatalf("create diagnostic logger: %v", err)
	}
	service := &AppService{diagnosticLogger: logger}
	active := audio.Snapshot{
		Running: true,
		System: audio.StreamStatus{State: audio.StateActive, SampleRate: 48000, Channels: 2},
		Microphone: audio.StreamStatus{State: audio.StateActive, SampleRate: 48000, Channels: 1},
	}
	service.publishAudioStatus(active)
	service.publishAudioStatus(active)

	failed := active
	failed.System.State = audio.StateFailed
	failed.System.LastError = "device disconnected"
	service.publishAudioStatus(failed)
	service.stopDiagnosticLog("test")

	data, err := os.ReadFile(logger.Path())
	if err != nil {
		t.Fatalf("read diagnostic log: %v", err)
	}
	if got := strings.Count(string(data), `"event":"audio_stream_state"`); got != 2 {
		t.Fatalf("audio_stream_state events = %d, want 2", got)
	}
	if !strings.Contains(string(data), "device disconnected") {
		t.Fatal("audio stream error was not recorded")
	}
}

type blockingClassifierProvider struct {
	calls chan []llm.Message
	contexts chan context.Context
}

func (p *blockingClassifierProvider) Complete(ctx context.Context, messages []llm.Message) (string, error) {
	p.calls <- messages
	p.contexts <- ctx
	<-ctx.Done()
	return "", ctx.Err()
}

func TestSingleCallInterviewPipelineRunsOnlyWhenLLMEnabledAndCancelsOnDisable(t *testing.T) {
	provider := &blockingClassifierProvider{calls: make(chan []llm.Message, 1), contexts: make(chan context.Context, 1)}
	service := newLLMTestService(provider)
	service.handleCompletedTurn("Твоя задача рассказать, как запрос попадёт в приложение.", nil)
	select {
	case <-provider.calls:
		t.Fatal("classifier called while LLM is disabled")
	case <-time.After(30 * time.Millisecond):
	}
	if err := service.EnableLLMGeneration(); err != nil {
		t.Fatalf("EnableLLMGeneration() error = %v", err)
	}
	service.handleCompletedTurn("Твоя задача рассказать, как запрос попадёт в приложение.", nil)
	var request []llm.Message
	select {
	case request = <-provider.calls:
	case <-time.After(time.Second):
		t.Fatal("single-call provider was not called after explicit enable")
	}
	if len(request) != 2 || !strings.Contains(request[1].Content, "Твоя задача рассказать") {
		t.Fatalf("unexpected single-call interview prompt: %+v", request)
	}
	ctx := <-provider.contexts
	_ = service.DisableLLMGeneration()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("disabling LLM did not cancel semantic classification")
	}
}

func TestFluxSnapshotQueueRetainsLatestTurnWhileLLMIsBusy(t *testing.T) {
	provider := &blockingHintProvider{calls:make(chan []llm.Message, 2), contexts:make(chan context.Context, 2)}
	service := newLLMTestService(provider)
	if err := service.EnableLLMGeneration(); err != nil { t.Fatal(err) }

	service.updateFluxTurnSnapshot(transcription.TranscriptResult{
		Event:"Update", TurnIndex:0, Text:"Что такое Kubernetes?",
	}, nil)
	service.mu.Lock()
	if service.fluxAnalysisTimer != nil { service.fluxAnalysisTimer.Stop(); service.fluxAnalysisTimer = nil }
	service.fluxAnalysisActive = true
	service.fluxActiveTurnIndex = 0
	service.fluxActiveSnapshot = "Что такое Kubernetes?"
	service.mu.Unlock()

	latest := "Что такое Kubernetes? И из каких компонентов состоит кластер?"
	service.updateFluxTurnSnapshot(transcription.TranscriptResult{
		Event:"Update", TurnIndex:0, Text:latest,
	}, nil)
	service.updateFluxTurnSnapshot(transcription.TranscriptResult{
		Event:"Update", TurnIndex:1, Text:"Что такое Pod?",
	}, nil)

	service.mu.RLock()
	firstText := service.fluxTurns[0].text
	secondText := service.fluxTurns[1].text
	order := append([]int(nil), service.fluxTurnOrder...)
	service.mu.RUnlock()
	if firstText != latest {
		t.Fatalf("latest cumulative snapshot = %q, want %q", firstText, latest)
	}
	if secondText != "Что такое Pod?" {
		t.Fatalf("queued next turn = %q, want second turn text", secondText)
	}
	if len(order) != 2 || order[0] != 0 || order[1] != 1 {
		t.Fatalf("turn order = %v, want [0 1]", order)
	}
	_ = service.DisableLLMGeneration()
}

func TestRecordInterviewButtonActionWritesExactTimestamps(t *testing.T) {
	oldValue, existed := os.LookupEnv("LOCALAPPDATA")
	if err := os.Setenv("LOCALAPPDATA", t.TempDir()); err != nil { t.Fatal(err) }
	defer func() {
		if existed { _ = os.Setenv("LOCALAPPDATA", oldValue) } else { _ = os.Unsetenv("LOCALAPPDATA") }
	}()

	service := &AppService{}
	startedAt := "2026-12-14T07:15:12.345Z"
	stoppedAt := "2026-12-14T07:15:48.901Z"
	if err := service.RecordInterviewButtonAction("start", startedAt); err != nil { t.Fatal(err) }
	if err := service.RecordInterviewButtonAction("stop", stoppedAt); err != nil { t.Fatal(err) }
	path := service.GetDiagnosticLogStatus().Path
	if path == "" { t.Fatal("diagnostic log path is empty") }
	service.stopDiagnosticLog("test")

	data, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	log := string(data)
	for _, expected := range []string{
		"interview_start_button_pressed", "interview_stop_button_pressed",
		startedAt, stoppedAt, "workspace_button",
	} {
		if !strings.Contains(log, expected) { t.Errorf("diagnostic log does not contain %q", expected) }
	}
}



func TestFluxSnapshotChangeCancelsAndInvalidatesActiveAnalysis(t *testing.T) {
	provider := &blockingHintProvider{calls: make(chan []llm.Message, 1), contexts: make(chan context.Context, 1)}
	service := newLLMTestService(provider)
	if err := service.EnableLLMGeneration(); err != nil { t.Fatal(err) }

	ctx, cancel := context.WithCancel(context.Background())
	service.mu.Lock()
	service.fluxTurns = map[int]*fluxTurnSnapshot{
		0: {index: 0, text: "Что такое Ingress?", lastAttemptText: "Что такое Ingress?"},
	}
	service.fluxTurnOrder = []int{0}
	service.fluxAnalysisActive = true
	service.fluxActiveTurnIndex = 0
	service.fluxActiveSnapshot = "Что такое Ingress?"
	service.llmGeneration = 7
	service.llmCancel = cancel
	service.mu.Unlock()

	service.updateFluxTurnSnapshot(transcription.TranscriptResult{
		Event: "Update", TurnIndex: 0, Text: "Что такое Ingress и для чего он нужен?",
	}, nil)

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("active LLM request was not cancelled after the transcript changed")
	}
	service.mu.RLock()
	defer service.mu.RUnlock()
	if service.llmGeneration != 8 { t.Fatalf("generation = %d, want 8", service.llmGeneration) }
	if service.llmCancel != nil { t.Fatal("cancel function should be cleared after invalidation") }
	if got := service.fluxTurns[0].text; got != "Что такое Ingress и для чего он нужен?" {
		t.Fatalf("latest snapshot = %q", got)
	}
	if !service.fluxAnalysisActive { t.Fatal("queue should remain occupied until the cancelled request finishes") }
}

func TestFluxTurnResumedInvalidatesActiveAnalysisWithoutTextChange(t *testing.T) {
	provider := &blockingHintProvider{calls: make(chan []llm.Message, 1), contexts: make(chan context.Context, 1)}
	service := newLLMTestService(provider)
	if err := service.EnableLLMGeneration(); err != nil { t.Fatal(err) }

	ctx, cancel := context.WithCancel(context.Background())
	service.mu.Lock()
	service.fluxTurns = map[int]*fluxTurnSnapshot{
		0: {index: 0, text: "Что такое Ingress?", lastAttemptText: "Что такое Ingress?"},
	}
	service.fluxTurnOrder = []int{0}
	service.fluxAnalysisActive = true
	service.fluxActiveTurnIndex = 0
	service.fluxActiveSnapshot = "Что такое Ingress?"
	service.llmGeneration = 11
	service.llmCancel = cancel
	service.mu.Unlock()

	service.updateFluxTurnSnapshot(transcription.TranscriptResult{
		Event: "TurnResumed", TurnIndex: 0, Text: "Что такое Ingress?",
	}, nil)

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("TurnResumed did not cancel the active LLM request")
	}
	service.mu.RLock()
	defer service.mu.RUnlock()
	if service.llmGeneration != 12 { t.Fatalf("generation = %d, want 12", service.llmGeneration) }
	if !service.fluxTurns[0].needsNextQuestion { t.Fatal("resumed turn should be scheduled for re-analysis") }
}

func TestFluxSnapshotDebouncesRepeatedUpdates(t *testing.T) {
	provider := &blockingHintProvider{calls: make(chan []llm.Message, 1), contexts: make(chan context.Context, 1)}
	service := newLLMTestService(provider)
	if err := service.EnableLLMGeneration(); err != nil { t.Fatal(err) }
	defer service.DisableLLMGeneration()

	service.updateFluxTurnSnapshot(transcription.TranscriptResult{
		Event: "Update", TurnIndex: 0, Text: "Что такое Ingress?",
	}, nil)
	service.mu.RLock()
	firstTimer := service.fluxAnalysisTimer
	service.mu.RUnlock()
	if firstTimer == nil { t.Fatal("initial analysis timer was not scheduled") }

	service.updateFluxTurnSnapshot(transcription.TranscriptResult{
		Event: "Update", TurnIndex: 0, Text: "Что такое Ingress и для чего он нужен?",
	}, nil)
	service.mu.RLock()
	secondTimer := service.fluxAnalysisTimer
	service.mu.RUnlock()
	if secondTimer == nil || secondTimer == firstTimer {
		t.Fatal("new transcript snapshot should replace the previous debounce timer")
	}
}


func TestFluxInvalidatedResultIsNotMarkedAsProcessed(t *testing.T) {
	provider := &blockingHintProvider{calls: make(chan []llm.Message, 1), contexts: make(chan context.Context, 1)}
	service := newLLMTestService(provider)
	if err := service.EnableLLMGeneration(); err != nil { t.Fatal(err) }
	defer service.DisableLLMGeneration()

	service.mu.Lock()
	service.fluxTurns = map[int]*fluxTurnSnapshot{
		0: {index: 0, text: "Что такое Ingress?", lastAttemptText: "Что такое Ingress?", revision: 3},
	}
	service.fluxTurnOrder = []int{0}
	service.fluxAnalysisActive = true
	service.fluxActiveTurnIndex = 0
	service.fluxActiveSnapshot = "Что такое Ingress?"
	service.fluxActiveRevision = 3
	service.mu.Unlock()

	service.updateFluxTurnSnapshot(transcription.TranscriptResult{
		Event: "Update", TurnIndex: 0, Text: "Что такое Ingress и для чего он нужен?",
	}, nil)
	service.finishFluxTurnAnalysis(0, "Что такое Ingress?", llm.InterviewResponse{
		Classification: llm.ClassificationCandidateQuestion,
		Question: "Что такое Ingress?",
		Answer: "Устаревший ответ",
	}, nil)

	service.mu.RLock()
	processed := len(service.fluxTurns[0].processedQuestions)
	service.mu.RUnlock()
	if processed != 0 {
		t.Fatalf("invalidated question was marked processed %d times", processed)
	}
}

func TestFluxQuestionQueueStartsOnlyOneLLMRequestAtATime(t *testing.T) {
	provider := &blockingHintProvider{calls:make(chan []llm.Message, 2), contexts:make(chan context.Context, 2)}
	service := newLLMTestService(provider)
	if err := service.EnableLLMGeneration(); err != nil { t.Fatal(err) }
	service.updateFluxTurnSnapshot(transcription.TranscriptResult{Event:"Update", TurnIndex:0, Text:"Первый вопрос?"}, nil)
	service.updateFluxTurnSnapshot(transcription.TranscriptResult{Event:"Update", TurnIndex:1, Text:"Второй вопрос?"}, nil)
	service.mu.Lock()
	if service.fluxAnalysisTimer != nil { service.fluxAnalysisTimer.Stop(); service.fluxAnalysisTimer = nil }
	service.mu.Unlock()

	service.processNextFluxTurn()
	firstContext := <-provider.contexts
	firstMessages := <-provider.calls
	if !strings.Contains(firstMessages[1].Content, "Первый вопрос?") {
		t.Fatalf("first request was not the oldest turn: %+v", firstMessages)
	}
	service.processNextFluxTurn()
	select {
	case messages := <-provider.calls:
		t.Fatalf("second LLM request started while first was active: %+v", messages)
	case <-time.After(50 * time.Millisecond):
	}
	_ = service.DisableLLMGeneration()
	select {
	case <-firstContext.Done():
	case <-time.After(time.Second):
		t.Fatal("stopping LLM did not cancel the active queued request")
	}
}


func TestFluxQuestionQueueAdvancesToNextTurnAfterCurrentTurnIsExhausted(t *testing.T) {
	provider := &blockingHintProvider{calls:make(chan []llm.Message, 2), contexts:make(chan context.Context, 2)}
	service := newLLMTestService(provider)
	if err := service.EnableLLMGeneration(); err != nil { t.Fatal(err) }

	service.mu.Lock()
	service.fluxTurns = map[int]*fluxTurnSnapshot{
		0: {index:0, text:"Первый вопрос?", lastAttemptText:"Первый вопрос?"},
		1: {index:1, text:"Второй вопрос?"},
	}
	service.fluxTurnOrder = []int{0, 1}
	service.fluxAnalysisActive = true
	service.fluxActiveTurnIndex = 0
	service.fluxActiveSnapshot = "Первый вопрос?"
	service.mu.Unlock()

	service.finishFluxTurnAnalysis(0, "Первый вопрос?", llm.InterviewResponse{
		Classification:llm.ClassificationOtherQuestion,
	}, nil)

	service.mu.Lock()
	if service.fluxAnalysisTimer != nil { service.fluxAnalysisTimer.Stop(); service.fluxAnalysisTimer = nil }
	service.mu.Unlock()
	service.processNextFluxTurn()

	messages := <-provider.calls
	if !strings.Contains(messages[1].Content, "Второй вопрос?") {
		t.Fatalf("queue did not advance to the next turn: %+v", messages)
	}
	ctx := <-provider.contexts
	_ = service.DisableLLMGeneration()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("stopping LLM did not cancel the second queued request")
	}
}

func TestFluxUnchangedUpdateDoesNotRestartDebounceTimer(t *testing.T) {
	provider := &blockingHintProvider{calls: make(chan []llm.Message, 1), contexts: make(chan context.Context, 1)}
	service := newLLMTestService(provider)
	if err := service.EnableLLMGeneration(); err != nil { t.Fatal(err) }
	defer service.DisableLLMGeneration()

	update := transcription.TranscriptResult{Event: "Update", TurnIndex: 0, Text: "Что такое Ingress?"}
	service.updateFluxTurnSnapshot(update, nil)
	service.mu.RLock()
	first := service.fluxAnalysisTimer
	service.mu.RUnlock()
	if first == nil { t.Fatal("initial analysis timer was not scheduled") }

	// Flux repeats Update about every 250 ms with the same text.
	service.updateFluxTurnSnapshot(update, nil)
	service.mu.RLock()
	second := service.fluxAnalysisTimer
	service.mu.RUnlock()
	if second != first { t.Fatal("an Update with unchanged text must not restart the quiet window") }

	service.updateFluxTurnSnapshot(transcription.TranscriptResult{Event: "EndOfTurn", TurnIndex: 0, Text: "Что такое Ingress?"}, nil)
	service.mu.RLock()
	third := service.fluxAnalysisTimer
	service.mu.RUnlock()
	if third == nil || third == first { t.Fatal("EndOfTurn must restart the timer with the shorter settle delay") }
}
