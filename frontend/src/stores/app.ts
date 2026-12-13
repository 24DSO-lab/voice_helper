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

  async function startAudioCapture(consentConfirmed: boolean): Promise<void> {
    if (!consentConfirmed) {
      audioError.value = "Перед запуском необходимо подтвердить уведомление участников и согласие.";
      return;
    }
    isStartingAudio.value = true;
    audioError.value = "";
    try {
      await AppService.StartAudioCapture(consentConfirmed);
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
    checkBackend,
    refreshAudioStatus,
    updateAudioStatus,
    startAudioCapture,
    stopAudioCapture,
  };
});
