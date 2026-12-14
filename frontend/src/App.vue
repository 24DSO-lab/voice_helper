<script setup lang="ts">
import { onMounted, onUnmounted, ref } from "vue";
import { storeToRefs } from "pinia";
import { Events } from "@wailsio/runtime";
import {
  useAppStore,
  type AudioStatus,
  type AudioStreamStatus,
  type TranscriptEvent,
  type QuestionEvent,
  type TranscriptionStatus,
  type LLMStatus,
  type LLMHintEvent,
} from "./stores/app";

const appStore = useAppStore();
const activeTab = ref<"workspace" | "settings">("workspace");
const {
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
} = storeToRefs(appStore);
const stateLabels: Record<string, string> = {
  stopped: "Остановлен",
  starting: "Запуск",
  connecting: "Подключение",
  stopping: "Остановка",
  active: "Работает",
  reconnecting: "Переподключение",
  failed: "Ошибка",
};

function stateLabel(state: string): string {
  return stateLabels[state] ?? state;
}

function stateClass(state: string): string {
  switch (state) {
    case "active":
      return "bg-emerald-400/10 text-emerald-300";
    case "starting":
    case "connecting":
    case "stopping":
    case "reconnecting":
      return "bg-amber-400/10 text-amber-300";
    case "failed":
      return "bg-rose-400/10 text-rose-300";
    default:
      return "bg-slate-800 text-slate-400";
  }
}

async function importProfileText(event: Event, field: "resumeText" | "vacancyText"): Promise<void> {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  if (file.size > 100 * 1024) {
    profileError.value = "Файл слишком большой: максимальный размер 100 КБ.";
    input.value = "";
    return;
  }
  try {
    candidateProfile.value[field] = await file.text();
    profileError.value = "";
  } catch {
    profileError.value = "Не удалось прочитать текстовый файл.";
  } finally {
    input.value = "";
  }
}

function meterWidth(value: number): string {
  return `${Math.min(100, Math.max(0, value * 100))}%`;
}

function streamDetails(stream: AudioStreamStatus): string {
  if (!stream.sampleRate) return "Ожидание запуска";
  return `${stream.sampleRate / 1000} kHz · ${stream.channels} ch · ${stream.format} · буфер ${stream.bufferMillis} ms`;
}

let stopListening: (() => void) | undefined;

onMounted(() => {
  const stopAudioListening = Events.On("audio:status", (event) => {
    appStore.updateAudioStatus(event.data as AudioStatus);
  });
  const stopTranscriptionStatusListening = Events.On("transcription:status", (event) => {
    appStore.updateTranscriptionStatus(event.data as TranscriptionStatus);
  });
  const stopTranscriptListening = Events.On("transcription:result", (event) => {
    appStore.addTranscriptEvent(event.data as TranscriptEvent);
  });
  const stopQuestionListening = Events.On("question:detected", (event) => {
    appStore.addDetectedQuestion(event.data as QuestionEvent);
  });
  const stopLLMStatusListening = Events.On("llm:status", (event) => {
    appStore.updateLLMStatus(event.data as LLMStatus);
  });
  const stopLLMHintListening = Events.On("llm:hint", (event) => {
    appStore.addLLMHint(event.data as LLMHintEvent);
  });
  stopListening = () => {
    stopAudioListening();
    stopTranscriptionStatusListening();
    stopTranscriptListening();
    stopQuestionListening();
    stopLLMStatusListening();
    stopLLMHintListening();
  };
  void appStore.checkBackend();
  void appStore.refreshAudioStatus();
  void appStore.refreshTranscriptionStatus();
  void appStore.refreshLLMStatus();
  void appStore.refreshProviderSettings();
  void appStore.refreshCandidateProfile();
});

onUnmounted(() => {
  stopListening?.();
});
</script>

<template>
  <main class="mx-auto flex min-h-screen w-full max-w-6xl flex-col px-6 py-8 sm:px-10">
    <header class="flex items-center justify-between gap-4">
      <div class="flex items-center gap-3">
        <div class="grid size-11 place-items-center rounded-xl border border-blue-400/20 bg-blue-400/10 text-lg font-semibold text-blue-200">
          VH
        </div>
        <div>
          <p class="text-sm font-semibold tracking-wide text-slate-100">VOICE HELPER</p>
          <p class="text-xs text-slate-500">Interview copilot</p>
        </div>
      </div>

      <div
        class="flex items-center gap-2 rounded-full border px-3 py-2 text-xs"
        :class="{
          'border-emerald-400/20 bg-emerald-400/10 text-emerald-300': backendState === 'connected',
          'border-amber-400/20 bg-amber-400/10 text-amber-300': backendState === 'checking',
          'border-rose-400/20 bg-rose-400/10 text-rose-300': backendState === 'error'
        }"
        role="status"
        aria-live="polite"
      >
        <span class="size-2 rounded-full bg-current"></span>
        {{ backendMessage }}
      </div>
    </header>

    <nav class="mt-8 flex gap-2 border-b border-white/10 pb-2" aria-label="Основная навигация">
      <button type="button" class="rounded-lg px-4 py-2 text-sm font-medium transition" :class="activeTab === 'workspace' ? 'bg-blue-500/15 text-blue-200' : 'text-slate-400 hover:bg-white/5 hover:text-slate-200'" :aria-current="activeTab === 'workspace' ? 'page' : undefined" @click="activeTab = 'workspace'">Рабочее пространство</button>
      <button type="button" class="rounded-lg px-4 py-2 text-sm font-medium transition" :class="activeTab === 'settings' ? 'bg-blue-500/15 text-blue-200' : 'text-slate-400 hover:bg-white/5 hover:text-slate-200'" :aria-current="activeTab === 'settings' ? 'page' : undefined" @click="activeTab = 'settings'">Настройки</button>
    </nav>

    <template v-if="activeTab === 'workspace'">
    <section class="mt-14 max-w-3xl">
      <p class="text-xs font-semibold uppercase tracking-[0.24em] text-blue-300">Рабочее пространство</p>
      <h1 class="mt-3 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
        Помощник собеседования
      </h1>
      <p class="mt-4 max-w-2xl text-sm leading-6 text-slate-400 sm:text-base">
        Go захватывает системный звук и микрофон раздельно. PCM остаётся внутри backend;
        интерфейс показывает уровни сигнала и распознанную речь.
      </p>
    </section>

    <section class="mt-10 rounded-2xl border border-white/10 bg-slate-900/60 p-5" aria-label="Управление аудиозахватом">
      <div class="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h2 class="text-sm font-semibold text-slate-100">Аудиозахват</h2>
          <p class="mt-1 text-xs text-slate-500">
            {{ audioStatus.running ? "Служба захвата запущена" : "Захват остановлен" }}
          </p>
        </div>
        <div class="flex flex-wrap gap-2">
          <button
            type="button"
            class="rounded-lg bg-blue-500 px-4 py-2.5 text-xs font-semibold text-white transition hover:bg-blue-400 disabled:cursor-not-allowed disabled:opacity-40"
            :disabled="audioStatus.running || isStartingAudio || isStoppingAudio"
            @click="appStore.startAudioCapture()"
          >
            {{ isStartingAudio ? "Запуск..." : "Начать захват" }}
          </button>
          <button
            type="button"
            class="rounded-lg border border-white/15 bg-slate-800 px-4 py-2.5 text-xs font-semibold text-slate-200 transition hover:bg-slate-700 disabled:cursor-not-allowed disabled:opacity-40"
            :disabled="!audioStatus.running || isStartingAudio || isStoppingAudio"
            @click="appStore.stopAudioCapture()"
          >
            {{ isStoppingAudio ? "Остановка..." : "Остановить" }}
          </button>
        </div>
      </div>

      <p class="mt-5 text-xs leading-5 text-slate-500">
        Захват системного звука и микрофона запускается только по нажатию кнопки.
        Аудио не сохраняется на диск. При включении транскрипции системный звук передаётся Deepgram; микрофон остаётся локальным и не отправляется.
      </p>

      <p v-if="audioError" class="mt-3 rounded-lg border border-rose-400/20 bg-rose-400/10 px-3 py-2 text-xs text-rose-300" role="alert">
        {{ audioError }}
      </p>
    </section>

    </template>

    <section v-if="activeTab === 'settings'" class="mt-6 rounded-2xl border border-white/10 bg-slate-900/60 p-5" aria-label="Настройки провайдеров">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-sm font-semibold text-slate-100">Настройки провайдеров</h2>
          <p class="mt-1 text-xs text-slate-500">Настройки подключения к внешним сервисам</p>
        </div>
        <span
          class="rounded-full px-2.5 py-1 text-[11px]"
          :class="llmStatus.state === 'invalid' || llmStatus.state === 'error' ? 'bg-rose-400/10 text-rose-300' : llmStatus.enabled ? 'bg-emerald-400/10 text-emerald-300' : 'bg-slate-800 text-slate-400'"
          role="status"
          aria-live="polite"
        >
          {{ llmStatus.state === "unconfigured" ? "Не настроена" : llmStatus.state === "invalid" ? "Ошибка конфигурации" : llmStatus.state === "generating" ? "Генерация подсказки" : llmStatus.state === "error" ? "Ошибка запроса" : llmStatus.enabled ? "Включена" : "Выключена" }}
        </span>
      </div>

      <div class="mt-5 grid gap-5 lg:grid-cols-2">
        <div class="space-y-3">
          <h3 class="text-xs font-semibold uppercase tracking-wide text-slate-300">Распознавание речи · Deepgram Nova-3</h3>
          <div>
            <label for="deepgram-key" class="mb-1 block text-xs text-slate-400">API-ключ</label>
            <input id="deepgram-key" v-model="deepgramAPIKeyInput" type="text" autocomplete="off" spellcheck="false" placeholder="Вставь ключ Deepgram" class="w-full rounded-lg border border-white/10 bg-slate-950/70 px-3 py-2 text-xs text-slate-200 outline-none focus:border-blue-400/50" />
            <p class="mt-1 text-[11px] text-slate-500">{{ providerSettings.deepgramAPIKeyConfigured ? "Ключ сохранён в Windows Credential Manager. Пустое поле оставит его без изменений." : "Ключ ещё не сохранён." }}</p>
          </div>
          <div>
            <label for="deepgram-endpointing" class="mb-1 block text-xs text-slate-400">Пауза для завершения реплики (мс)</label>
            <input id="deepgram-endpointing" v-model.number="providerSettings.deepgramEndpointing" type="number" min="100" max="5000" step="50" class="w-full rounded-lg border border-white/10 bg-slate-950/70 px-3 py-2 text-xs text-slate-200 outline-none focus:border-blue-400/50" />
          </div>
          <button v-if="providerSettings.deepgramAPIKeyConfigured" type="button" class="text-xs text-rose-300 hover:text-rose-200" @click="appStore.clearProviderCredential('deepgram')">Очистить сохранённый ключ Deepgram</button>
        </div>
        <div class="space-y-3">
          <h3 class="text-xs font-semibold uppercase tracking-wide text-slate-300">Генерация подсказок · OpenAI-compatible</h3>
          <div>
            <label for="llm-base-url" class="mb-1 block text-xs text-slate-400">API Base URL</label>
            <input id="llm-base-url" v-model.trim="providerSettings.llmBaseUrl" type="url" placeholder="https://api.example.com/v1" class="w-full rounded-lg border border-white/10 bg-slate-950/70 px-3 py-2 text-xs text-slate-200 outline-none focus:border-blue-400/50" />
          </div>
          <div>
            <label for="llm-model" class="mb-1 block text-xs text-slate-400">Модель</label>
            <input id="llm-model" v-model.trim="providerSettings.llmModel" type="text" placeholder="Название модели провайдера" class="w-full rounded-lg border border-white/10 bg-slate-950/70 px-3 py-2 text-xs text-slate-200 outline-none focus:border-blue-400/50" />
          </div>
          <div>
            <label for="llm-key" class="mb-1 block text-xs text-slate-400">API-ключ</label>
            <input id="llm-key" v-model="llmAPIKeyInput" type="text" autocomplete="off" spellcheck="false" placeholder="Вставь ключ LLM-провайдера" class="w-full rounded-lg border border-white/10 bg-slate-950/70 px-3 py-2 text-xs text-slate-200 outline-none focus:border-blue-400/50" />
            <p class="mt-1 text-[11px] text-slate-500">{{ providerSettings.llmApiKeyConfigured ? "Ключ сохранён в Windows Credential Manager. Пустое поле оставит его без изменений." : "Ключ ещё не сохранён (для локальных серверов может быть не нужен)." }}</p>
          </div>
          <div class="grid grid-cols-3 gap-2">
            <div>
              <label for="llm-timeout" class="mb-1 block text-xs text-slate-400">Таймаут</label>
              <input id="llm-timeout" v-model.trim="providerSettings.llmTimeout" type="text" placeholder="30s" class="w-full rounded-lg border border-white/10 bg-slate-950/70 px-2 py-2 text-xs text-slate-200" />
            </div>
            <div>
              <label for="llm-tokens" class="mb-1 block text-xs text-slate-400">Токены</label>
              <input id="llm-tokens" v-model.number="providerSettings.llmMaxTokens" type="number" min="1" max="4096" class="w-full rounded-lg border border-white/10 bg-slate-950/70 px-2 py-2 text-xs text-slate-200" />
            </div>
            <div>
              <label for="llm-temperature" class="mb-1 block text-xs text-slate-400">Температура</label>
              <input id="llm-temperature" v-model.number="providerSettings.llmTemperature" type="number" min="0" max="2" step="0.1" class="w-full rounded-lg border border-white/10 bg-slate-950/70 px-2 py-2 text-xs text-slate-200" />
            </div>
          </div>
          <label class="flex items-start gap-2 text-xs text-slate-400">
            <input v-model="providerSettings.llmAllowInsecureLocalHttp" type="checkbox" class="mt-0.5 accent-blue-400" />
            Разрешить HTTP только для локального loopback-адреса (localhost / 127.0.0.1)
          </label>
          <button v-if="providerSettings.llmApiKeyConfigured" type="button" class="text-xs text-rose-300 hover:text-rose-200" @click="appStore.clearProviderCredential('llm')">Очистить сохранённый ключ LLM</button>
        </div>
      </div>
      <div class="mt-4 flex flex-wrap items-center gap-3">
        <button type="button" class="rounded-lg bg-blue-500 px-4 py-2.5 text-xs font-semibold text-white transition hover:bg-blue-400 disabled:opacity-40" :disabled="isLoadingProviderSettings || isSavingProviderSettings" @click="appStore.saveProviderSettings()">
          {{ isSavingProviderSettings ? "Сохранение..." : "Сохранить настройки" }}
        </button>
        <span v-if="providerSettingsSaved" class="text-[11px] text-amber-300">Настройки сохранены. Перезапусти приложение, чтобы применить изменения.</span>
        <span v-if="providerSettingsSaved" class="text-[11px] text-emerald-300">Настройки сохранены.</span>
      </div>
      <p class="mt-2 text-[11px] leading-5 text-slate-500">
        API-ключи передаются напрямую Go backend и сохраняются в Windows Credential Manager. Они не записываются в профиль SQLite и не возвращаются интерфейсу. Пустое поле ключа не удаляет ранее сохранённый ключ.
      </p>
      <p v-if="providerSettingsError" class="mt-2 text-xs text-rose-300" role="alert">{{ providerSettingsError }}</p>
      <div class="mt-3 grid gap-2 text-xs text-slate-400 sm:grid-cols-2">
        <p>Провайдер: <span class="text-slate-200">{{ llmStatus.provider }}</span></p>
        <p>Модель: <span class="text-slate-200">{{ llmStatus.model || "не выбрана" }}</span></p>
      </div>
      <p class="mt-3 text-xs leading-5 text-slate-500">
        Пока подсказки выключены, данные в LLM не отправляются. При включении выбранному провайдеру передаются
        текст обнаруженного вопроса и ограниченный по размеру текст сохранённого резюме и вакансии (если они заполнены).
        Аудио, микрофон и полный транскрипт не отправляются. Между запросами выдерживается минимум 3 секунды;
        когда новый вопрос допускается к отправке, предыдущая генерация отменяется. API-ключ остаётся в Go backend.
      </p>
      <div class="mt-3 flex flex-wrap items-center gap-2">
        <button
          type="button"
          class="rounded-lg px-3 py-2 text-xs font-semibold transition disabled:cursor-not-allowed disabled:opacity-40"
          :class="llmStatus.enabled ? 'border border-white/15 bg-slate-800 text-slate-200 hover:bg-slate-700' : 'bg-blue-500 text-white hover:bg-blue-400'"
          :disabled="llmStatus.state === 'unconfigured' || llmStatus.state === 'invalid' || isTogglingLLM"
          @click="appStore.setLLMGenerationEnabled(!llmStatus.enabled)"
        >
          {{ isTogglingLLM ? "Применение..." : llmStatus.enabled ? "Выключить подсказки" : "Включить подсказки" }}
        </button>
        <span v-if="llmStatus.enabled" class="text-xs text-amber-300">Текст вопросов и сохранённый профиль будут отправляться внешнему провайдеру.</span>
      </div>
      <p v-if="llmError || llmStatus.error" class="mt-3 text-xs text-rose-300" role="alert">{{ llmError || llmStatus.error }}</p>
    </section>


    </section>
    </section>

    <template v-if="activeTab === 'workspace'">
    <section class="mt-4 rounded-2xl border border-white/10 bg-slate-900/60 p-5" aria-label="Профиль кандидата">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-sm font-semibold text-slate-100">Профиль кандидата</h2>
          <p class="mt-1 text-xs text-slate-500">Резюме и описание целевой вакансии</p>
        </div>
        <span class="text-[11px] text-slate-500">{{ isLoadingProfile ? "Загрузка..." : candidateProfile.updatedAt ? "Сохранён локально" : "Ещё не сохранён" }}</span>
      </div>
      <p class="mt-3 text-xs leading-5 text-slate-500">
        Текст хранится в локальной SQLite базе в папке LocalAppData на этом компьютере (без дополнительного шифрования). Он не отправляется провайдеру, пока ты явно не включишь LLM.
        При включённой LLM ограниченные фрагменты резюме и вакансии могут отправляться вместе с вопросом.
        В MVP поддерживаются вставка текста и импорт .txt (до 100 КБ на файл); PDF и DOCX пока не поддерживаются.
      </p>
      <div class="mt-4 grid gap-4 md:grid-cols-2">
        <div>
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <label for="resume-text" class="text-xs font-medium text-slate-300">Резюме</label>
            <label class="cursor-pointer text-xs text-blue-300 hover:text-blue-200">
              Импорт .txt
              <input class="sr-only" type="file" accept=".txt,text/plain" @change="importProfileText($event, 'resumeText')" />
            </label>
          </div>
          <textarea
            id="resume-text"
            v-model="candidateProfile.resumeText"
            rows="10"
            maxlength="100000"
            placeholder="Вставь сюда текст резюме: опыт, проекты, технологии, достижения..."
            class="w-full resize-y rounded-xl border border-white/10 bg-slate-950/70 p-3 text-sm leading-6 text-slate-200 outline-none placeholder:text-slate-600 focus:border-blue-400/50"
            :disabled="isLoadingProfile || isSavingProfile"
          ></textarea>
        </div>
        <div>
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <label for="vacancy-text" class="text-xs font-medium text-slate-300">Описание вакансии</label>
            <label class="cursor-pointer text-xs text-blue-300 hover:text-blue-200">
              Импорт .txt
              <input class="sr-only" type="file" accept=".txt,text/plain" @change="importProfileText($event, 'vacancyText')" />
            </label>
          </div>
          <textarea
            id="vacancy-text"
            v-model="candidateProfile.vacancyText"
            rows="10"
            maxlength="100000"
            placeholder="Вставь описание вакансии: задачи, требования, стек, ожидания..."
            class="w-full resize-y rounded-xl border border-white/10 bg-slate-950/70 p-3 text-sm leading-6 text-slate-200 outline-none placeholder:text-slate-600 focus:border-blue-400/50"
            :disabled="isLoadingProfile || isSavingProfile"
          ></textarea>
        </div>
      </div>
      <div class="mt-3 flex flex-wrap gap-2">
        <button
          type="button"
          class="rounded-lg bg-blue-500 px-4 py-2.5 text-xs font-semibold text-white transition hover:bg-blue-400 disabled:cursor-not-allowed disabled:opacity-40"
          :disabled="isLoadingProfile || isSavingProfile"
          @click="appStore.saveCandidateProfile()"
        >
          {{ isSavingProfile ? "Сохранение..." : "Сохранить профиль" }}
        </button>
        <button
          type="button"
          class="rounded-lg border border-white/15 bg-slate-800 px-4 py-2.5 text-xs font-semibold text-slate-200 transition hover:bg-slate-700 disabled:cursor-not-allowed disabled:opacity-40"
          :disabled="isLoadingProfile || isSavingProfile || (!candidateProfile.resumeText && !candidateProfile.vacancyText)"
          @click="appStore.clearCandidateProfile()"
        >
          Удалить профиль
        </button>
      </div>
      <p v-if="profileError" class="mt-3 text-xs text-rose-300" role="alert">{{ profileError }}</p>
    </section>

    </template>

    <template v-if="activeTab === 'workspace'">
    <section class="mt-4 grid gap-4 md:grid-cols-2" aria-label="Состояние аудиопотоков">
      <article class="rounded-2xl border border-white/10 bg-slate-900/70 p-5">
        <div class="flex items-center justify-between gap-3">
          <h2 class="text-sm font-semibold text-slate-100">Системный звук</h2>
          <span class="rounded-full px-2.5 py-1 text-[11px]" :class="stateClass(audioStatus.system.state)">
            {{ stateLabel(audioStatus.system.state) }}
          </span>
        </div>
        <p class="mt-3 text-xs text-slate-400">WASAPI Loopback</p>
        <p class="mt-1 text-xs text-slate-600">{{ streamDetails(audioStatus.system) }}</p>
        <div class="mt-5">
          <div class="flex items-center justify-between text-[11px] text-slate-500">
            <span>Уровень сигнала</span>
            <span>{{ audioStatus.system.rms.toFixed(3) }} RMS</span>
          </div>
          <div class="mt-2 h-2 overflow-hidden rounded-full bg-slate-800">
            <div class="h-full rounded-full bg-blue-400 transition-[width] duration-200" :style="{ width: meterWidth(audioStatus.system.rms) }"></div>
          </div>
        </div>
        <div class="mt-4 flex justify-between text-[11px] text-slate-500">
          <span>Пиковый: {{ audioStatus.system.peak.toFixed(3) }}</span>
          <span>Кадров: {{ audioStatus.system.frames.toLocaleString() }}</span>
        </div>
        <p v-if="audioStatus.system.lastError" class="mt-3 text-xs text-rose-300">{{ audioStatus.system.lastError }}</p>
      </article>

      <article class="rounded-2xl border border-white/10 bg-slate-900/70 p-5">
        <div class="flex items-center justify-between gap-3">
          <h2 class="text-sm font-semibold text-slate-100">Микрофон</h2>
          <span class="rounded-full px-2.5 py-1 text-[11px]" :class="stateClass(audioStatus.microphone.state)">
            {{ stateLabel(audioStatus.microphone.state) }}
          </span>
        </div>
        <p class="mt-3 text-xs text-slate-400">WASAPI Capture</p>
        <p class="mt-1 text-xs text-slate-600">{{ streamDetails(audioStatus.microphone) }}</p>
        <div class="mt-5">
          <div class="flex items-center justify-between text-[11px] text-slate-500">
            <span>Уровень сигнала</span>
            <span>{{ audioStatus.microphone.rms.toFixed(3) }} RMS</span>
          </div>
          <div class="mt-2 h-2 overflow-hidden rounded-full bg-slate-800">
            <div class="h-full rounded-full bg-emerald-400 transition-[width] duration-200" :style="{ width: meterWidth(audioStatus.microphone.rms) }"></div>
          </div>
        </div>
        <div class="mt-4 flex justify-between text-[11px] text-slate-500">
          <span>Пиковый: {{ audioStatus.microphone.peak.toFixed(3) }}</span>
          <span>Кадров: {{ audioStatus.microphone.frames.toLocaleString() }}</span>
        </div>
        <p v-if="audioStatus.microphone.lastError" class="mt-3 text-xs text-rose-300">{{ audioStatus.microphone.lastError }}</p>
      </article>
    </section>

    <section class="mt-4 grid flex-1 gap-4 lg:grid-cols-2">
      <article class="min-h-56 rounded-2xl border border-white/10 bg-slate-900/50 p-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 class="text-sm font-semibold text-slate-100">Транскрипция</h2>
            <p class="mt-1 text-xs text-slate-500">Deepgram Nova-3 · только системный звук</p>
          </div>
          <span
            class="rounded-full px-2.5 py-1 text-[11px]"
            :class="stateClass(transcriptionStatus.state)"
            role="status"
            aria-live="polite"
          >
            {{ stateLabel(transcriptionStatus.state) }}
          </span>
        </div>
        <div class="mt-4 flex flex-wrap gap-2">
          <button
            type="button"
            class="rounded-lg bg-blue-500 px-3 py-2 text-xs font-semibold text-white transition hover:bg-blue-400 disabled:cursor-not-allowed disabled:opacity-40"
            :disabled="!audioStatus.running || audioStatus.system.state !== 'active' || transcriptionStatus.state === 'connecting' || transcriptionStatus.state === 'active' || isStartingTranscription || isStoppingTranscription"
            @click="appStore.startTranscription()"
          >
            {{ isStartingTranscription ? "Подключение..." : "Включить транскрипцию" }}
          </button>
          <button
            type="button"
            class="rounded-lg border border-white/15 bg-slate-800 px-3 py-2 text-xs font-semibold text-slate-200 transition hover:bg-slate-700 disabled:cursor-not-allowed disabled:opacity-40"
            :disabled="transcriptionStatus.state !== 'active' && transcriptionStatus.state !== 'connecting' || isStartingTranscription || isStoppingTranscription"
            @click="appStore.stopTranscription()"
          >
            {{ isStoppingTranscription ? "Остановка..." : "Отключить" }}
          </button>
        </div>
        <p class="mt-3 text-xs leading-5 text-slate-500">
          При активном STT системный звук передаётся Deepgram по защищённому соединению. Микрофон не передаётся.
        </p>
        <p v-if="transcriptionError" class="mt-3 text-xs text-rose-300" role="alert">{{ transcriptionError }}</p>
        <div class="mt-4 max-h-56 space-y-3 overflow-y-auto rounded-xl border border-white/10 p-3">
          <p v-if="transcript.length === 0" class="py-5 text-center text-xs text-slate-500">
            Здесь появится распознанная речь интервьюера.
          </p>
          <p
            v-for="(item, index) in transcript"
            :key="index"
            class="text-sm leading-6"
            :class="item.isFinal ? 'text-slate-200' : 'text-slate-400 italic'"
          >
            {{ item.text }}
          </p>
        </div>
      </article>

      <article class="min-h-56 rounded-2xl border border-white/10 bg-slate-900/50 p-5">
        <div class="flex items-center justify-between gap-3">
          <h2 class="text-sm font-semibold text-slate-100">Возможные вопросы</h2>
          <span class="text-[11px] text-slate-500">{{ detectedQuestions.length }}</span>
        </div>
        <p class="mt-1 text-xs text-slate-500">
          Эвристическое обнаружение по финальным репликам системного звука.
        </p>
        <div class="mt-4 max-h-64 space-y-3 overflow-y-auto rounded-xl border border-white/10 p-3">
          <p v-if="detectedQuestions.length === 0" class="py-5 text-center text-xs text-slate-500">
            Пока вопросов не обнаружено.
          </p>
          <div
            v-for="(question, index) in detectedQuestions"
            :key="index"
            class="rounded-lg border border-blue-400/10 bg-blue-400/5 p-3"
          >
            <p class="text-sm leading-6 text-slate-100">{{ question.text }}</p>
            <p class="mt-1 text-[10px] uppercase tracking-wide text-blue-300">
              {{ question.reason === "question_mark" ? "Вопросительная интонация / знак" : question.reason === "interview_prompt" ? "Формулировка интервью" : "Вопросительное слово" }}
              · потенциальный вопрос
            </p>
          </div>
        </div>
      </article>
    </section>

    <section class="mt-4 rounded-2xl border border-white/10 bg-slate-900/50 p-5" aria-label="Подсказки LLM">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-sm font-semibold text-slate-100">Подсказки к ответам</h2>
          <p class="mt-1 text-xs text-slate-500">Краткие варианты формулировок. Проверяй их и адаптируй под свой реальный опыт.</p>
        </div>
        <div class="flex items-center gap-2">
          <span class="text-[11px] text-slate-500">{{ llmStatus.enabled ? "LLM включена" : "LLM выключена" }}</span>
          <button type="button" class="rounded-lg px-3 py-2 text-xs font-semibold transition disabled:cursor-not-allowed disabled:opacity-40" :class="llmStatus.enabled ? 'border border-white/15 bg-slate-800 text-slate-200 hover:bg-slate-700' : 'bg-blue-500 text-white hover:bg-blue-400'" :disabled="llmStatus.state === 'unconfigured' || llmStatus.state === 'invalid' || isTogglingLLM" @click="appStore.setLLMGenerationEnabled(!llmStatus.enabled)">{{ isTogglingLLM ? "Применение..." : llmStatus.enabled ? "Выключить подсказки" : "Включить подсказки" }}</button>
        </div>
      </div>
      <p v-if="llmError || llmStatus.error" class="mt-3 text-xs text-rose-300" role="alert">{{ llmError || llmStatus.error }}</p>
      <div class="mt-4 max-h-80 space-y-3 overflow-y-auto rounded-xl border border-white/10 p-3">
        <p v-if="llmHints.length === 0" class="py-5 text-center text-xs text-slate-500">
          Подсказки появятся после включения LLM и обнаружения потенциального вопроса.
        </p>
        <article v-for="(hint, index) in llmHints" :key="index" class="rounded-lg border border-emerald-400/10 bg-emerald-400/5 p-3">
          <p class="text-xs text-slate-500">Вопрос: {{ hint.question }}</p>
          <p class="mt-2 whitespace-pre-wrap text-sm leading-6 text-slate-100">{{ hint.text }}</p>
        </article>
      </div>
    </section>

    </template>

    <footer v-if="activeTab === 'workspace'" class="mt-8 flex flex-wrap items-center justify-between gap-3 border-t border-white/10 pt-5">
      <p class="max-w-2xl text-xs leading-5 text-slate-500">
        Аудиозахват запускается только по явному действию пользователя.
      </p>
      <button
        type="button"
        class="rounded-lg border border-blue-400/30 bg-blue-400/10 px-3 py-2 text-xs font-medium text-blue-200 transition hover:bg-blue-400/20 disabled:cursor-wait disabled:opacity-50"
        :disabled="isChecking"
        @click="appStore.checkBackend()"
      >
        {{ isChecking ? "Проверка..." : "Проверить backend" }}
      </button>
    </footer>
  </main>
</template>
