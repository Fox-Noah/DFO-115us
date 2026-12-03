<template>
  <div class="theme-controls">
    <label for="theme-select">主题色调</label>
    <select id="theme-select" :value="theme.theme" @change="theme.setPreference('theme', $event.target.value)">
      <option v-for="(preset, id) in themeColors" :key="id" :value="id">{{ preset.label }}</option>
    </select>
    <input v-if="theme.theme === 'custom'" type="color" aria-label="自定义主题颜色" :value="theme.customColor" @input="theme.setPreference('customColor', $event.target.value)" />
  </div>
  <div class="theme-controls">
    <label for="text-color">文字与图标颜色</label>
    <button type="button" class="text-button theme-reset" :disabled="!theme.textColor" @click="theme.setPreference('textColor', null)">跟随主题</button>
    <input id="text-color" type="color" :value="theme.effectiveTextColor" @input="theme.setPreference('textColor', $event.target.value)" />
  </div>
</template>

<script setup>
import { themeColors } from "./themePalette.js";
import { useThemeStore } from "./useThemeStore.js";

const theme = useThemeStore();
</script>
