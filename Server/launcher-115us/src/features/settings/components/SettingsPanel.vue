<template>
  <section ref="panel" class="preferences-panel theme-surface" :class="{ 'reduce-motion': settings.reduceMotion, 'ambient-motion': settings.ambientMotion }" :style="[theme.style, settings.glassStyle]">
    <header class="topbar preferences-title" data-tauri-drag-region>
      <h1 data-tauri-drag-region>设置</h1>
      <button class="window-control window-control--close" type="button" aria-label="关闭设置" @click="close"><X :size="16" /></button>
    </header>
    <OverlayScrollArea as="aside" class="preferences-sidebar">
      <nav class="workspace-tabs preferences-tabs" aria-label="设置分类">
        <button type="button" :class="{ selected: section === 'appearance' }" :aria-pressed="section === 'appearance'" @click="section = 'appearance'"><Palette :size="17" />外观</button>
        <button type="button" :class="{ selected: section === 'mods' }" :aria-pressed="section === 'mods'" @click="section = 'mods'"><Puzzle :size="17" />MOD</button>
      </nav>
    </OverlayScrollArea>
    <OverlayScrollArea class="preferences-content">
      <AppearanceView v-if="section === 'appearance'" />
      <ModPreferences v-else />
    </OverlayScrollArea>
  </section>
</template>

<script setup>
import { nextTick, onMounted, ref } from "vue";
import { invoke, isTauri } from "@tauri-apps/api/core";
import { getCurrentWindow } from "@tauri-apps/api/window";
import { Palette, Puzzle, X } from "lucide-vue-next";
import OverlayScrollArea from "../../../shared/components/OverlayScrollArea.vue";
import AppearanceView from "../../appearance/pages/AppearanceView.vue";
import { useAppearanceStore } from "../../appearance/stores/useAppearanceStore";
import { useSettingsStore } from "../stores/useSettingsStore";
import { useThemeStore } from "../../theme/useThemeStore.js";
import ModPreferences from "./ModPreferences.vue";

const emit = defineEmits(["close"]);
const section = ref("appearance");
const panel = ref(null);
const settings = useSettingsStore();
const theme = useThemeStore();

onMounted(async () => {
  if (!isTauri()) return;
  await useAppearanceStore().restoreWallpaper();
  await nextTick();
  panel.value.getBoundingClientRect();
  await invoke("show_preferences");
});

function close() {
  if (isTauri()) void getCurrentWindow().close();
  else emit("close");
}
</script>
