import { defineStore } from "pinia";
import { ref } from "vue";
import { AppService } from "../../bindings/github.com/24dso-lab/voice_helper";

export const useAppStore = defineStore("app", () => {
  const backendState = ref<"checking" | "connected" | "error">("checking");
  const backendMessage = ref("Проверяем связь с Go...");
  const isChecking = ref(false);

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

  return {
    backendState,
    backendMessage,
    isChecking,
    checkBackend,
  };
});
