<template>
  <footer class="status-bar" aria-label="操作状态">
    <span class="status-message" role="status" :title="entry.message">
      <LoaderCircle v-if="status.operation" class="spin" :size="14" />
      <CircleCheck v-else-if="entry.kind === 'success'" :size="14" />
      <CircleAlert v-else-if="entry.kind === 'error'" :size="14" />
      <Info v-else :size="14" />
      <span>{{ entry.message }}</span>
    </span>
    <template v-if="progress !== null">
      <progress :value="progress" max="100" aria-label="操作进度" />
      <span class="status-percent" aria-hidden="true">{{ progress }}%</span>
    </template>
  </footer>
</template>

<script setup>
import { computed } from "vue";
import { CircleAlert, CircleCheck, Info, LoaderCircle } from "lucide-vue-next";
import { useStatusStore } from "../stores/useStatusStore.js";

const status = useStatusStore();
const entry = computed(() => status.operation ?? status.latest);
const progress = computed(() => status.operation?.progress ?? null);
</script>

<style scoped>
.status-bar {
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
  padding-inline: 16px;
  border-top: 1px solid var(--line);
  background: color-mix(in srgb, var(--theme-base) var(--glass-opacity), transparent);
  backdrop-filter: blur(var(--chrome-blur));
  font-size: 12px;
}
.status-message { display: flex; align-items: center; gap: 7px; min-width: 0; margin-right: auto; }
.status-message > span { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.status-percent { min-width: 34px; text-align: right; font-variant-numeric: tabular-nums; }
progress { width: clamp(44px, 14vw, 144px); height: 5px; accent-color: var(--accent); }
</style>
