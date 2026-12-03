<template>
  <SettingsPanel v-if="route.name === 'preferences'" class="settings-window" />
  <div v-else class="app-root theme-surface" :style="[theme.style, settings.glassStyle]" :class="{ 'reduce-motion': settings.reduceMotion, 'ambient-motion': settings.ambientMotion }">
    <WallpaperLayer />
    <header class="topbar launcher-topbar" v-on="titlebarDrag">
      <div class="topbar-brand">
        <WorkspaceSwitcher data-tauri-drag-region="false" />
        <GmTargetPicker v-if="route.name === 'gm'" data-tauri-drag-region="false" />
        <div class="topbar-drag-space" aria-hidden="true" />
      </div>
      <div class="topbar-right" data-tauri-drag-region="false">
        <button class="window-control" type="button" aria-label="设置" title="设置" @click="openPreferences"><Settings :size="17" /></button>
        <WindowControls />
      </div>
    </header>

    <main class="workspace">
      <RouterView />
    </main>

    <StatusBar />

    <dialog v-if="!desktop" ref="preferences" class="preferences-dialog">
      <SettingsPanel @close="preferences.close()" />
    </dialog>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from "vue";
import { useLauncherStore } from "./features/launcher/stores/useLauncherStore.js";
import { RouterView, useRoute } from "vue-router";
import { invoke, isTauri } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { Settings } from "lucide-vue-next";
import WindowControls from "./shared/components/WindowControls.vue";
import WorkspaceSwitcher from "./shared/components/WorkspaceSwitcher.vue";
import WallpaperLayer from "./shared/components/WallpaperLayer.vue";
import SettingsPanel from "./features/settings/components/SettingsPanel.vue";
import GmTargetPicker from "./features/gm/components/GmTargetPicker.vue";
import { useAppearanceStore } from "./features/appearance/stores/useAppearanceStore";
import { defaultWallpaperPreset } from "./features/appearance/wallpaperDefaults";
import { readGlassValue } from "./features/appearance/glassPreferences";
import { useThemeStore } from "./features/theme/useThemeStore.js";
import StatusBar from "./shared/components/StatusBar.vue";
import { useStatusStore } from "./shared/stores/useStatusStore.js";
import { useTitlebarDrag } from "./shared/composables/useTitlebarDrag.js";
import { useSettingsStore } from "./features/settings/stores/useSettingsStore";
import { useGmTargetStore } from "./features/gm/stores/useGmTargetStore.js";

const route = useRoute();
const status = useStatusStore();
const titlebarDrag = useTitlebarDrag(() => status.report("无法执行窗口操作", "error"));
const settings = useSettingsStore();
const theme = useThemeStore();
const appearance = useAppearanceStore();
const preferences = ref(null);
const desktop = isTauri();

function syncPreferences(event) {
  theme.syncStorage(event);
  if (event.key === "launcher.glassBlur") settings.glassBlur = readGlassValue("glassBlur", event.newValue);
  if (event.key === "launcher.glassOpacity") settings.glassOpacity = readGlassValue("glassOpacity", event.newValue);
  if (event.key === "launcher.wallpaperRevision") void appearance.restoreWallpaper();
  if (event.key === "launcher.wallpaperPreset") settings.wallpaperPreset = event.newValue ?? defaultWallpaperPreset;
  if (event.key === "launcher.ambientMotion") settings.ambientMotion = event.newValue !== "false";
}

onMounted(() => {
  window.addEventListener("storage", syncPreferences);
  if (desktop) {
    const serverMessages = ["正在启动 115US 服务端", "115US 服务端已就绪"];
    void listen("launch-progress", (event) => {
      const { message, progress } = event.payload ?? {};
      if (!message) return;
      const value = Number.isFinite(progress) ? progress : null;
      const isServerOperation = serverMessages.includes(status.operation?.message);
      if (value === 100) {
        if (isServerOperation) status.finish(message, "success");
        else status.report(message, "success");
      } else if (!status.operation) {
        status.begin(message, value);
      } else if (isServerOperation) {
        status.setProgress(value ?? status.operation.progress);
      }
    });
    // 每 2 秒扫描客户端进程，驱动「登录游戏 / 停止游戏」按钮切换。
    const launcher = useLauncherStore();
    void launcher.pollGameStatus();
    const gameMonitor = window.setInterval(() => void launcher.pollGameStatus(), 2000);
    window.__gameMonitor = gameMonitor;
    const directory = localStorage.getItem("launcher.gameDirectory") ?? "";
    if (directory) {
      // 服务端与 GM 后台并行预热，不等用户点 GM 工具或启动按钮。
      void Promise.all([
        useGmTargetStore().connect(),
        invoke("start_server", { directory })
          .then(() => {
            if (!status.operation || serverMessages.includes(status.operation.message)) status.finish("115US 服务端已启动", "success");
            else status.report("115US 服务端已启动", "success");
          })
          .catch((error) => status.finish(String(error), "error")),
      ]);
    }
  }
});
onUnmounted(() => {
  window.removeEventListener("storage", syncPreferences);
  if (window.__gameMonitor) window.clearInterval(window.__gameMonitor);
});

async function openPreferences() {
  if (!desktop) {
    preferences.value.showModal();
    return;
  }

  try {
    await invoke("open_preferences");
  } catch {
    status.report("无法打开设置窗口", "error");
  }
}
</script>
