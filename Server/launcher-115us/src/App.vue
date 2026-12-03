<template>
  <SettingsPanel v-if="route.name === 'preferences'" class="settings-window" />
  <div v-else class="app-root theme-surface" :style="[theme.style, settings.glassStyle]" :class="{ 'reduce-motion': settings.reduceMotion, 'ambient-motion': settings.ambientMotion }">
    <WallpaperLayer />
    <header class="topbar launcher-topbar" data-tauri-drag-region>
      <div class="topbar-brand">
        <img class="topbar-logo" :src="launcherLogo" alt="115US" width="28" height="28" data-tauri-drag-region />
        <WorkspaceSwitcher />
      </div>
      <div class="topbar-right">
        <button class="window-control" type="button" aria-label="设置" title="设置" @click="openPreferences"><Settings :size="17" /></button>
        <WindowControls />
      </div>
    </header>

    <main class="workspace">
      <RouterView />
    </main>

    <div v-if="launcher.notice && (route.name === 'home' || launcher.noticeKind === 'error')" class="toast" :class="'toast--' + launcher.noticeKind" role="status">
      <span>{{ launcher.notice }}</span>
      <button aria-label="关闭提示" @click="launcher.notice = ''"><X :size="14" /></button>
    </div>

    <dialog v-if="!desktop" ref="preferences" class="preferences-dialog">
      <SettingsPanel @close="preferences.close()" />
    </dialog>
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from "vue";
import { RouterView, useRoute } from "vue-router";
import { invoke, isTauri } from "@tauri-apps/api/core";
import { Settings, X } from "lucide-vue-next";
import WindowControls from "./shared/components/WindowControls.vue";
import WorkspaceSwitcher from "./shared/components/WorkspaceSwitcher.vue";
import launcherLogo from "../src-tauri/icons/icon.ico?url";
import WallpaperLayer from "./shared/components/WallpaperLayer.vue";
import SettingsPanel from "./features/settings/components/SettingsPanel.vue";
import { useAppearanceStore } from "./features/appearance/stores/useAppearanceStore";
import { defaultWallpaperPreset } from "./features/appearance/wallpaperDefaults";
import { readGlassValue } from "./features/appearance/glassPreferences";
import { useThemeStore } from "./features/theme/useThemeStore.js";
import { useLauncherStore } from "./features/launcher/stores/useLauncherStore";
import { useSettingsStore } from "./features/settings/stores/useSettingsStore";

const route = useRoute();
const launcher = useLauncherStore();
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

onMounted(() => window.addEventListener("storage", syncPreferences));
onUnmounted(() => window.removeEventListener("storage", syncPreferences));

async function openPreferences() {
  if (!desktop) {
    preferences.value.showModal();
    return;
  }

  try {
    await invoke("open_preferences");
  } catch {
    launcher.notice = "无法打开设置窗口";
    launcher.noticeKind = "error";
  }
}
</script>
