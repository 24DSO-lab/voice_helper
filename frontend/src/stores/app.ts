import { defineStore } from "pinia";
import { ref } from "vue";
import { AppService } from "../../bindings/github.com/24dso-lab/voice_helper";

export interface AudioStreamStatus {
  source: "system" | "microphone" | string;
  state: "stopped" | "starting" | "active" | "reconnecting" | "failed" | string;
  sampleRate: number;
  channels: number;
  format: string;
  bufferMillis: number;
  rms: number;
  peak: number;
  frames: number;
  droppedFrames: number;
  lastError?: string;
}

export interface AudioStatus {
  running: boolean;
  system: AudioStreamStatus;
  microphone: AudioStreamStatus;
}

export interface LLMStatus {
  state: "unconfigured" | "disabled" | "enabled" | "generating" | "error" | "invalid" | string;
  provider: string;
  model?: string;
  enabled: boolean;
  transmissionEnabled: boolean;
  error?: string;
}

export interface TranscriptionStatus {
  state: "stopped" | "connecting" | "active" | "stopping" | "failed" | string;
  provider: string;
  source: "system" | string;
  error?: string;
}

export interface TranscriptEvent {
  source: "system" | string;
  text: string;
  isFinal: boolean;
  speechFinal: boolean;
  start: number;
  duration: number;
}

export interface QuestionEvent {
  source: "system" | string;
  text: string;
  reason: string;
}

export interface CandidateProfile {
  resumeText: string;
  vacancyText: string;
  updatedAt?: string;
}

export interface LLMHintEvent {
  generation: number;
  question?: string;
  text?: string;
  reset?: boolean;
  done?: boolean;
  discard?: boolean;
}

export interface DiagnosticLogStatus {
  active: boolean;
  path?: string;
  error?: string;
}

export interface ProviderSettings {
  deepgramEndpointing: number;
  deepgramAPIKeyConfigured: boolean;
  llmBaseUrl: string;
  llmModel: string;
  llmTimeout: string;
  llmMaxTokens: number;
  llmTemperature: number;
  llmAllowInsecureLocalHttp: boolean;
  llmApiKeyConfigured: boolean;
}

export interface ProviderSettingsInput {
  deepgramEndpointing: number;
  deepgramApiKey: string;
  llmBaseUrl: string;
  llmModel: string;
  llmTimeout: string;
  llmMaxTokens: number;
  llmTemperature: number;
  llmAllowInsecureLocalHttp: boolean;
  llmApiKey: string;
}


interface BackendAudioStreamStatus {
  Source: string;
  State: string;
  SampleRate: number;
  Channels: number;
  Format: string;
  BufferMillis: number;
  RMS: number;
  Peak: number;
  Frames: number;
  DroppedFrames: number;
  LastError?: string;
}

interface BackendAudioStatus {
  Running: boolean;
  System: BackendAudioStreamStatus;
  Microphone: BackendAudioStreamStatus;
}

function normalizeStream(stream: BackendAudioStreamStatus): AudioStreamStatus {
  return {
    source: stream.Source,
    state: stream.State,
    sampleRate: stream.SampleRate,
    channels: stream.Channels,
    format: stream.Format,
    bufferMillis: stream.BufferMillis,
    rms: stream.RMS,
    peak: stream.Peak,
    frames: stream.Frames,
    droppedFrames: stream.DroppedFrames,
    lastError: stream.LastError,
  };
}

function normalizeAudioStatus(status: BackendAudioStatus): AudioStatus {
  return {
    running: status.Running,
    system: normalizeStream(status.System),
    microphone: normalizeStream(status.Microphone),
  };
}

function emptyStream(source: AudioStreamStatus["source"]): AudioStreamStatus {
  return {
    source,
    state: "stopped",
    sampleRate: 0,
    channels: 0,
    format: "",
    bufferMillis: 0,
    rms: 0,
    peak: 0,
    frames: 0,
    droppedFrames: 0,
  };
}

function emptyAudioStatus(): AudioStatus {
  return {
    running: false,
    system: emptyStream("system"),
    microphone: emptyStream("microphone"),
  };
}

export const useAppStore = defineStore("app", () => {
  const backendState = ref<"checking" | "connected" | "error">("checking");
  const backendMessage = ref("Проверяем связь с Go...");
  const isChecking = ref(false);
  const audioStatus = ref<AudioStatus>(emptyAudioStatus());
  const isStartingAudio = ref(false);
  const isStoppingAudio = ref(false);
  const audioError = ref("");
  const llmStatus = ref<LLMStatus>({
    state: "unconfigured", provider: "OpenAI-compatible", enabled: false, transmissionEnabled: false,
  });
  const transcriptionStatus = ref<TranscriptionStatus>({
    state: "stopped", provider: "Deepgram Flux STT", source: "system",
  });
  const transcript = ref<TranscriptEvent[]>([]);
  const detectedQuestions = ref<QuestionEvent[]>([]);
  const llmHints = ref<LLMHintEvent[]>([]);
  const candidateProfile = ref<CandidateProfile>({ resumeText: "", vacancyText: "" });
  const isLoadingProfile = ref(false);
  const isSavingProfile = ref(false);
  const profileError = ref("");
  const isTogglingLLM = ref(false);
  const llmError = ref("");
  const providerSettings = ref<ProviderSettings>({
    deepgramEndpointing: 5000, deepgramAPIKeyConfigured: false,
    llmBaseUrl: "", llmModel: "", llmTimeout: "30s", llmMaxTokens: 1024,
    llmTemperature: 0.2, llmAllowInsecureLocalHttp: false, llmApiKeyConfigured: false,
  });
  const deepgramAPIKeyInput = ref("");
  const llmAPIKeyInput = ref("");
  const isLoadingProviderSettings = ref(false);
  const isSavingProviderSettings = ref(false);
  const providerSettingsError = ref("");
  const providerSettingsSaved = ref(false);
  const isStartingTranscription = ref(false);
  const isStoppingTranscription = ref(false);
  const transcriptionError = ref("");
  const isInterviewStarting = ref(false);
  const isInterviewStopping = ref(false);
  const interviewError = ref("");
  const interviewRunning = ref(false);
  const diagnosticLogStatus = ref<DiagnosticLogStatus>({ active: false });
  const screenCaptureProtectionEnabled = ref(false);
  const isSavingScreenCaptureProtection = ref(false);
  const screenCaptureProtectionError = ref("");


  async function refreshDiagnosticLogStatus(): Promise<void> {
    try {
      diagnosticLogStatus.value = await AppService.GetDiagnosticLogStatus() as unknown as DiagnosticLogStatus;
    } catch (error) {
      diagnosticLogStatus.value = {
        active: false,
        error: error instanceof Error ? error.message : "Не удалось получить состояние журнала",
      };
    }
  }

  async function refreshCandidateProfile(): Promise<void> {
    isLoadingProfile.value = true;
    profileError.value = "";
    try {
      candidateProfile.value = await AppService.GetCandidateProfile() as unknown as CandidateProfile;
    } catch (error) {
      profileError.value = error instanceof Error ? error.message : "Не удалось загрузить профиль";
    } finally {
      isLoadingProfile.value = false;
    }
  }

  async function saveCandidateProfile(): Promise<void> {
    isSavingProfile.value = true;
    profileError.value = "";
    try {
      await AppService.SaveCandidateProfile(candidateProfile.value);
      await refreshCandidateProfile();
    } catch (error) {
      profileError.value = error instanceof Error ? error.message : "Не удалось сохранить профиль";
    } finally {
      isSavingProfile.value = false;
    }
  }

  async function clearCandidateProfile(): Promise<void> {
    isSavingProfile.value = true;
    profileError.value = "";
    try {
      await AppService.ClearCandidateProfile();
      candidateProfile.value = { resumeText: "", vacancyText: "" };
    } catch (error) {
      profileError.value = error instanceof Error ? error.message : "Не удалось удалить профиль";
    } finally {
      isSavingProfile.value = false;
    }
  }

  async function checkBackend(): Promise<void> {
    isChecking.value = true;

    try {
      const status = await AppService.GetRuntimeStatus();
      backendState.value = "connected";
      backendMessage.value =
        status === "ready" ? "Связь с Go установлена" : status;
    } catch (error) {
      backendState.value = "error";
      backendMessage.value =
        error instanceof Error ? error.message : "Не удалось связаться с backend";
    } finally {
      isChecking.value = false;
    }
  }

  async function refreshAudioStatus(): Promise<void> {
    try {
      audioStatus.value = normalizeAudioStatus(await AppService.GetAudioStatus() as unknown as BackendAudioStatus);
    } catch (error) {
      audioError.value =
        error instanceof Error ? error.message : "Не удалось получить состояние аудио";
    }
  }

  function updateAudioStatus(payload: AudioStatus | BackendAudioStatus): void {
    const status = "Running" in payload ? normalizeAudioStatus(payload) : payload;
    audioStatus.value = status;
    if (status.running) {
      audioError.value = "";
    }
  }

  async function refreshTranscriptionStatus(): Promise<void> {
    try {
      transcriptionStatus.value = await AppService.GetTranscriptionStatus() as unknown as TranscriptionStatus;
      transcriptionError.value = transcriptionStatus.value.error ?? "";
    } catch (error) {
      transcriptionError.value = error instanceof Error ? error.message : "Не удалось получить состояние транскрипции";
    }
  }

  async function refreshScreenCaptureProtection(): Promise<void> {
    screenCaptureProtectionError.value = "";
    try {
      const service = AppService as unknown as { GetScreenCaptureProtection: () => Promise<boolean> };
      screenCaptureProtectionEnabled.value = await service.GetScreenCaptureProtection();
    } catch (error) {
      screenCaptureProtectionError.value = error instanceof Error ? error.message : "Не удалось загрузить настройку защиты окна";
    }
  }

  async function setScreenCaptureProtection(enabled: boolean): Promise<void> {
    if (isSavingScreenCaptureProtection.value) return;
    isSavingScreenCaptureProtection.value = true;
    screenCaptureProtectionError.value = "";
    try {
      const service = AppService as unknown as { SetScreenCaptureProtection: (enabled: boolean) => Promise<void> };
      await service.SetScreenCaptureProtection(enabled);
      screenCaptureProtectionEnabled.value = enabled;
    } catch (error) {
      screenCaptureProtectionError.value = error instanceof Error ? error.message : "Не удалось изменить настройку защиты окна";
    } finally {
      isSavingScreenCaptureProtection.value = false;
    }
  }

  async function refreshProviderSettings(): Promise<void> {
    isLoadingProviderSettings.value = true;
    providerSettingsError.value = "";
    try {
      providerSettings.value = await AppService.GetProviderSettings() as unknown as ProviderSettings;
    } catch (error) {
      providerSettingsError.value = error instanceof Error ? error.message : "Не удалось загрузить настройки провайдеров";
    } finally {
      isLoadingProviderSettings.value = false;
    }
  }

  async function saveProviderSettings(): Promise<void> {
    isSavingProviderSettings.value = true;
    providerSettingsError.value = "";
    providerSettingsSaved.value = false;
    try {
      const input: ProviderSettingsInput = {
        ...providerSettings.value,
        deepgramApiKey: deepgramAPIKeyInput.value,
        llmApiKey: llmAPIKeyInput.value,
      };
      await AppService.SaveProviderSettings(input);
      deepgramAPIKeyInput.value = "";
      llmAPIKeyInput.value = "";
      providerSettingsSaved.value = true;
      await refreshProviderSettings();
    } catch (error) {
      providerSettingsError.value = error instanceof Error ? error.message : "Не удалось сохранить настройки";
    } finally {
      isSavingProviderSettings.value = false;
    }
  }

  async function clearProviderCredential(provider: "deepgram" | "llm"): Promise<void> {
    providerSettingsError.value = "";
    try {
      await AppService.ClearProviderCredential(provider);
      await refreshProviderSettings();
    } catch (error) {
      providerSettingsError.value = error instanceof Error ? error.message : "Не удалось удалить ключ";
    }
  }

  async function refreshLLMStatus(): Promise<void> {
    try {
      llmStatus.value = await AppService.GetLLMStatus() as unknown as LLMStatus;
      llmError.value = llmStatus.value.error ?? "";
    } catch (error) {
      llmStatus.value = {
        state: "invalid", provider: "OpenAI-compatible", enabled: false, transmissionEnabled: false,
        error: error instanceof Error ? error.message : "Не удалось получить конфигурацию LLM",
      };
    }
  }

  function updateLLMStatus(status: LLMStatus): void {
    llmStatus.value = status;
    llmError.value = status.error ?? "";
  }

  function addLLMHint(hint: LLMHintEvent): void {
    if (hint.discard) {
      llmHints.value = llmHints.value.filter((item) => item.generation !== hint.generation);
      return;
    }
    let current = llmHints.value.find((item) => item.generation === hint.generation);

    if (hint.reset && !current) {
      current = {
        generation: hint.generation,
        question: hint.question ?? "",
        text: "",
        done: hint.done ?? false,
      };
      llmHints.value.unshift(current);
      if (llmHints.value.length > 30) llmHints.value.pop();
      return;
    }

    if (!current) return;
    if (hint.question) current.question = hint.question;
    if (hint.text) current.text = (current.text ?? "") + hint.text;
    if (hint.done) current.done = true;
  }

  async function setLLMGenerationEnabled(enabled: boolean): Promise<void> {
    isTogglingLLM.value = true;
    llmError.value = "";
    try {
      if (enabled) {
        await AppService.EnableLLMGeneration();
      } else {
        await AppService.DisableLLMGeneration();
      }
      await refreshLLMStatus();
    } catch (error) {
      const message = error instanceof Error ? error.message : "Не удалось изменить состояние LLM";
      await refreshLLMStatus();
      llmError.value = message;
    } finally {
      isTogglingLLM.value = false;
    }
  }

  function updateTranscriptionStatus(status: TranscriptionStatus): void {
    transcriptionStatus.value = status;
    transcriptionError.value = status.error ?? "";
  }

  function addTranscriptEvent(event: TranscriptEvent): void {
    if (!event.text.trim()) return;
    if (transcript.value.length > 0) {
      const last = transcript.value[transcript.value.length - 1];
      if (!last.isFinal && last.source === event.source) {
        transcript.value[transcript.value.length - 1] = event;
        return;
      }
    }
    transcript.value.push(event);
    if (transcript.value.length > 200) transcript.value.shift();
  }

  function addDetectedQuestion(question: QuestionEvent): void {
    if (!question.text.trim()) return;
    const last = detectedQuestions.value[detectedQuestions.value.length - 1];
    if (last?.text === question.text) return;
    detectedQuestions.value.unshift(question);
    if (detectedQuestions.value.length > 50) detectedQuestions.value.pop();
  }

  function clearDetectedQuestions(): void {
    detectedQuestions.value = [];
  }

  async function startTranscription(): Promise<void> {
    isStartingTranscription.value = true;
    transcriptionError.value = "";
    try {
      await AppService.StartTranscription();
      await refreshTranscriptionStatus();
      await refreshDiagnosticLogStatus();
    } catch (error) {
      transcriptionError.value = error instanceof Error ? error.message : "Не удалось запустить транскрипцию";
      await refreshTranscriptionStatus();
      await refreshDiagnosticLogStatus();
    } finally {
      isStartingTranscription.value = false;
    }
  }

  async function stopTranscription(): Promise<void> {
    isStoppingTranscription.value = true;
    try {
      await AppService.StopTranscription();
      await refreshTranscriptionStatus();
      await refreshDiagnosticLogStatus();
    } catch (error) {
      transcriptionError.value = error instanceof Error ? error.message : "Не удалось остановить транскрипцию";
    } finally {
      isStoppingTranscription.value = false;
    }
  }


  async function waitForSystemAudio(timeoutMs = 15000): Promise<void> {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      const status = normalizeAudioStatus(
        await AppService.GetAudioStatus() as unknown as BackendAudioStatus,
      );
      audioStatus.value = status;

      if (status.system.state === "active") return;
      if (status.system.state === "failed") {
        throw new Error(status.system.lastError || "Не удалось запустить системный аудиопоток");
      }
      if (!status.running) {
        throw new Error(status.system.lastError || "Захват аудио остановился во время запуска");
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
    throw new Error(
      audioStatus.value.system.lastError ||
      "Не удалось дождаться запуска системного аудиопотока за 15 секунд",
    );
  }

  async function startInterview(): Promise<void> {
    if (isInterviewStarting.value || isInterviewStopping.value || interviewRunning.value) return;
    isInterviewStarting.value = true;
    const pressedAtUTC = new Date().toISOString();
    try {
      const diagnosticService = AppService as unknown as {
        RecordInterviewButtonAction: (action: string, timestamp: string) => Promise<void>;
      };
      await diagnosticService.RecordInterviewButtonAction("start", pressedAtUTC);
    } catch {
      // Diagnostic logging must never block interview startup.
    }
    interviewError.value = "";
    audioError.value = "";
    transcriptionError.value = "";
    llmError.value = "";
    transcript.value = [];
    detectedQuestions.value = [];
    llmHints.value = [];
    try {
      if (!audioStatus.value.running) {
        await AppService.StartAudioCapture();
      }
      // WASAPI workers start asynchronously; StartAudioCapture only confirms
      // that the engine was launched, not that the system stream is active.
      await waitForSystemAudio();

      // Enable classification before STT starts so the first stable transcript
      // segment cannot race ahead while LLM is still disabled.
      // LLM is best-effort: a missing or unavailable provider must not stop audio/STT.
      try {
        await AppService.EnableLLMGeneration();
        await refreshLLMStatus();
      } catch (error) {
        const message = error instanceof Error ? error.message : "LLM не удалось включить";
        llmError.value = message;
        await refreshLLMStatus();
        llmError.value = message;
      }

      if (transcriptionStatus.value.state !== "active" && transcriptionStatus.value.state !== "connecting") {
        await AppService.StartTranscription();
        await refreshTranscriptionStatus();
      }
      await refreshDiagnosticLogStatus();
      if (transcriptionStatus.value.state === "failed") {
        throw new Error(transcriptionError.value || "Не удалось подключить распознавание речи");
      }
      interviewRunning.value = true;
    } catch (error) {
      const message = error instanceof Error ? error.message : "Не удалось начать собеседование";
      interviewError.value = message;
      // Do not leave a half-started capture running when STT could not start.
      try { await AppService.StopTranscription(); } catch { /* preserve the start error */ }
      try { await AppService.StopAudioCapture(); } catch { /* preserve the start error */ }
      await refreshAudioStatus();
      await refreshTranscriptionStatus();
      await refreshDiagnosticLogStatus();
      await refreshLLMStatus();
    } finally {
      isInterviewStarting.value = false;
    }
  }

  async function stopInterview(): Promise<void> {
    if (isInterviewStarting.value || isInterviewStopping.value) return;
    isInterviewStopping.value = true;
    const pressedAtUTC = new Date().toISOString();
    try {
      const diagnosticService = AppService as unknown as {
        RecordInterviewButtonAction: (action: string, timestamp: string) => Promise<void>;
      };
      await diagnosticService.RecordInterviewButtonAction("stop", pressedAtUTC);
    } catch {
      // Diagnostic logging must never block interview shutdown.
    }
    interviewError.value = "";
    try {
      // StopTranscription disables LLM and cancels any in-flight generation.
      await AppService.StopTranscription();
      await AppService.StopAudioCapture();
      await refreshTranscriptionStatus();
      await refreshDiagnosticLogStatus();
      await refreshAudioStatus();
      await refreshLLMStatus();
      interviewRunning.value = false;
    } catch (error) {
      interviewError.value = error instanceof Error ? error.message : "Не удалось полностью остановить захват";
      await refreshAudioStatus();
      await refreshTranscriptionStatus();
      await refreshLLMStatus();
      interviewRunning.value = audioStatus.value.running || transcriptionStatus.value.state !== "stopped";
    } finally {
      isInterviewStopping.value = false;
    }
  }

  async function startAudioCapture(): Promise<void> {
    isStartingAudio.value = true;
    audioError.value = "";
    try {
      await AppService.StartAudioCapture();
      await refreshAudioStatus();
    } catch (error) {
      audioError.value =
        error instanceof Error ? error.message : "Не удалось запустить аудиозахват";
      await refreshAudioStatus();
    } finally {
      isStartingAudio.value = false;
    }
  }

  async function stopAudioCapture(): Promise<void> {
    isStoppingAudio.value = true;
    audioError.value = "";
    try {
      await AppService.StopAudioCapture();
      await refreshAudioStatus();
    } catch (error) {
      audioError.value =
        error instanceof Error ? error.message : "Не удалось остановить аудиозахват";
    } finally {
      isStoppingAudio.value = false;
    }
  }

  return {
    backendState,
    backendMessage,
    isChecking,
    audioStatus,
    isStartingAudio,
    isStoppingAudio,
    audioError,
    transcriptionStatus,
    llmStatus,
    transcript,
    detectedQuestions,
    llmHints,
    candidateProfile,
    isLoadingProfile,
    isSavingProfile,
    profileError,
    isTogglingLLM,
    llmError,
    providerSettings,
    deepgramAPIKeyInput,
    llmAPIKeyInput,
    isLoadingProviderSettings,
    isSavingProviderSettings,
    providerSettingsError,
    providerSettingsSaved,
    isStartingTranscription,
    isStoppingTranscription,
    transcriptionError,
    isInterviewStarting,
    isInterviewStopping,
    interviewError,
    interviewRunning,
    diagnosticLogStatus,
    screenCaptureProtectionEnabled,
    isSavingScreenCaptureProtection,
    screenCaptureProtectionError,
    refreshScreenCaptureProtection,
    setScreenCaptureProtection,
    refreshDiagnosticLogStatus,
    startInterview,
    stopInterview,
    checkBackend,
    refreshAudioStatus,
    updateAudioStatus,
    startAudioCapture,
    stopAudioCapture,
    refreshTranscriptionStatus,
    refreshLLMStatus,
    refreshProviderSettings,
    saveProviderSettings,
    clearProviderCredential,
    updateLLMStatus,
    addLLMHint,
    refreshCandidateProfile,
    saveCandidateProfile,
    clearCandidateProfile,
    setLLMGenerationEnabled,
    updateTranscriptionStatus,
    addTranscriptEvent,
    addDetectedQuestion,
    clearDetectedQuestions,
    startTranscription,
    stopTranscription,
  };
});
