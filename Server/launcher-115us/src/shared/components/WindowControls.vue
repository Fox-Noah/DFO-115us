<template>
  <div v-if="isDesktop" class="window-controls">
    <button class="window-control" aria-label="最小化" @click="minimize">
      <Minus :size="14" :stroke-width="1.8" />
    </button>
    <button class="window-control" aria-label="最大化或还原" @click="toggleMaximize">
      <Square v-if="!maximized" :size="12" :stroke-width="1.8" />
      <Copy v-else :size="12" :stroke-width="1.8" />
    </button>
    <button class="window-control window-control--close" aria-label="关闭" @click="close">
      <X :size="15" :stroke-width="1.8" />
    </button>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from "vue";
import { Copy, Minus, Square, X } from "lucide-vue-next";
import { getCurrentWindow } from "@tauri-apps/api/window";
import { isTauri } from "@tauri-apps/api/core";

const isDesktop = isTauri();
const maximized = ref(false);

async function minimize() {
  if (isDesktop) await getCurrentWindow().minimize();
}

async function toggleMaximize() {
  if (!isDesktop) return;
  const current = getCurrentWindow();
  await current.toggleMaximize();
  maximized.value = await current.isMaximized();
}

async function close() {
  if (isDesktop) await getCurrentWindow().close();
}

onMounted(async () => {
  if (isDesktop) maximized.value = await getCurrentWindow().isMaximized();
});
</script>
