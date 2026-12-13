<script setup lang="ts">
import { onMounted } from "vue";
import { storeToRefs } from "pinia";
import { useAppStore } from "./stores/app";

const appStore = useAppStore();
const { backendState, backendMessage, isChecking } = storeToRefs(appStore);

onMounted(() => {
  void appStore.checkBackend();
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

    <section class="mt-14 max-w-3xl">
      <p class="text-xs font-semibold uppercase tracking-[0.24em] text-blue-300">Рабочее пространство</p>
      <h1 class="mt-3 text-3xl font-semibold tracking-tight text-white sm:text-4xl">
        Помощник собеседования
      </h1>
      <p class="mt-4 max-w-2xl text-sm leading-6 text-slate-400 sm:text-base">
        Базовый каркас приложения готов. Следующий этап — надёжный захват системного звука
        и микрофона в отдельных потоках.
      </p>
    </section>

    <section class="mt-10 grid gap-4 md:grid-cols-2" aria-label="Состояние аудиопотоков">
      <article class="rounded-2xl border border-white/10 bg-slate-900/70 p-5">
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-semibold text-slate-100">Системный звук</h2>
          <span class="rounded-full bg-slate-800 px-2.5 py-1 text-[11px] text-slate-400">Не запущен</span>
        </div>
        <p class="mt-3 text-sm text-slate-400">WASAPI Loopback</p>
        <p class="mt-1 text-xs text-slate-600">Захват ещё не реализован</p>
      </article>

      <article class="rounded-2xl border border-white/10 bg-slate-900/70 p-5">
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-semibold text-slate-100">Микрофон</h2>
          <span class="rounded-full bg-slate-800 px-2.5 py-1 text-[11px] text-slate-400">Не запущен</span>
        </div>
        <p class="mt-3 text-sm text-slate-400">WASAPI Capture</p>
        <p class="mt-1 text-xs text-slate-600">Захват ещё не реализован</p>
      </article>
    </section>

    <section class="mt-4 grid flex-1 gap-4 lg:grid-cols-2">
      <article class="min-h-56 rounded-2xl border border-white/10 bg-slate-900/50 p-5">
        <h2 class="text-sm font-semibold text-slate-100">Транскрипция</h2>
        <div class="mt-8 grid min-h-28 place-items-center rounded-xl border border-dashed border-white/10 px-4 text-center">
          <p class="max-w-xs text-sm leading-6 text-slate-500">
            Здесь появятся распознанные реплики после подключения потокового STT.
          </p>
        </div>
      </article>

      <article class="min-h-56 rounded-2xl border border-white/10 bg-slate-900/50 p-5">
        <h2 class="text-sm font-semibold text-slate-100">Подсказки</h2>
        <div class="mt-8 grid min-h-28 place-items-center rounded-xl border border-dashed border-white/10 px-4 text-center">
          <p class="max-w-xs text-sm leading-6 text-slate-500">
            Краткие подсказки появятся после реализации детектора вопросов и LLM-модуля.
          </p>
        </div>
      </article>
    </section>

    <footer class="mt-8 flex flex-wrap items-center justify-between gap-3 border-t border-white/10 pt-5">
      <p class="max-w-2xl text-xs leading-5 text-slate-500">
        Аудиозахват не включён. Приложение сейчас не записывает и не отправляет звук.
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
