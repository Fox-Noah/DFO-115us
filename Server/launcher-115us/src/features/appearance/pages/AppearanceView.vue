<template>
  <div class="page-content inner-page appearance-page">
    <section class="appearance-card">
      <div class="appearance-preview" :class="'wallpaper-layer--' + settings.wallpaperPreset">
        <video
          v-if="appearance.wallpaperKind === 'video' && appearance.wallpaperUrl"
          class="preview-media"
          :src="appearance.wallpaperUrl"
          autoplay loop muted playsinline
        />
        <img v-else-if="appearance.wallpaperUrl || settings.wallpaperPreset === defaultWallpaperPreset" class="preview-media" :src="appearance.wallpaperUrl || defaultWallpaperUrl" alt="当前壁纸预览" />
        <div v-else class="preview-orbit"><span /><span /><i /></div>
        <div class="preview-scrim" />
        <div class="preview-title">
          <span>{{ appearance.wallpaperName || presetNames[settings.wallpaperPreset] }}</span>
        </div>

      </div>

      <div class="appearance-controls">
        <div class="section-heading">
          <div><span class="eyebrow">WALLPAPER</span><h2>选择背景</h2></div>
          <button v-if="appearance.wallpaperUrl || settings.wallpaperPreset !== defaultWallpaperPreset" class="text-button" @click="selectPreset(defaultWallpaperPreset)">
            <RotateCcw :size="14" />恢复默认
          </button>
        </div>

        <div class="preset-grid">
          <button
            v-for="preset in presets"
            :key="preset.id"
            class="preset-option"
            :class="{ selected: !appearance.wallpaperUrl && settings.wallpaperPreset === preset.id }"
            @click="selectPreset(preset.id)"
          >
            <span class="preset-art" :class="'preset-art--' + preset.id">
              <img v-if="preset.id === defaultWallpaperPreset" :src="defaultWallpaperUrl" alt="" />
            </span>
            <span class="preset-copy"><strong>{{ preset.name }}</strong><small>{{ preset.caption }}</small></span>
            <CheckCircle2 v-if="!appearance.wallpaperUrl && settings.wallpaperPreset === preset.id" :size="17" class="preset-check" />
          </button>
        </div>

        <label class="upload-zone">
          <input type="file" accept="image/*,video/mp4,video/webm" @change="selectWallpaper" />
          <span class="upload-icon"><Upload :size="18" /></span>
          <span class="upload-copy"><strong>使用自己的壁纸</strong><small>选择图片、MP4 或 WebM 视频</small></span>
          <span class="upload-button">浏览文件 <ArrowRight :size="14" /></span>
        </label>
        <p v-if="errorMessage" class="inline-error"><AlertCircle :size="15" />{{ errorMessage }}</p>

        <div class="glass-controls">
          <ThemeControls />
          <label class="glass-control">
            <span>模糊度 <output>{{ settings.glassBlur }} px</output></span>
            <input type="range" v-bind="blurRange" :value="settings.glassBlur" :style="rangeStyle(settings.glassBlur, blurRange)" @input="settings.setGlassValue('glassBlur', $event.target.value)" />
          </label>
          <label class="glass-control">
            <span>不透明度 <output>{{ settings.glassOpacity }}%</output></span>
            <input type="range" v-bind="opacityRange" :value="settings.glassOpacity" :style="rangeStyle(settings.glassOpacity, opacityRange)" @input="settings.setGlassValue('glassOpacity', $event.target.value)" />
          </label>
        </div>

        <div class="motion-row">
          <div class="motion-icon"><Waves :size="17" /></div>
          <div class="motion-copy"><strong>动态氛围</strong><span>柔和的星尘与背景流光</span></div>
          <button
            class="switch"
            :class="{ on: settings.ambientMotion }"
            role="switch"
            :aria-checked="settings.ambientMotion"
            aria-label="动态氛围"
            @click="settings.setAmbientMotion(!settings.ambientMotion)"
          ><span /></button>
        </div>
      </div>
    </section>

  </div>
</template>

<script setup>
import { ref } from "vue";
import {
  AlertCircle, ArrowRight, CheckCircle2,
  RotateCcw, Upload, Waves,
} from "lucide-vue-next";
import { useAppearanceStore } from "../stores/useAppearanceStore";
import { defaultWallpaperPreset, defaultWallpaperUrl } from "../wallpaperDefaults";
import { glassControls } from "../glassPreferences";
import ThemeControls from "../../theme/ThemeControls.vue";

import { useSettingsStore } from "../../settings/stores/useSettingsStore";

const appearance = useAppearanceStore();
const settings = useSettingsStore();
const { min: blurMin, max: blurMax } = glassControls.glassBlur;
const { min: opacityMin, max: opacityMax } = glassControls.glassOpacity;
const blurRange = { min: blurMin, max: blurMax };
const opacityRange = { min: opacityMin, max: opacityMax };

function rangeStyle(value, { min, max }) {
  return { "--range-fill": ((value - min) / (max - min)) * 100 + "%" };
}
const errorMessage = ref("");
const presetNames = {
  [defaultWallpaperPreset]: "默认壁纸",
  violet: "深曜之境",
  ember: "暮光余烬",
  blue: "极夜星尘",
};
const presets = [
  { id: defaultWallpaperPreset, name: presetNames[defaultWallpaperPreset], caption: "DNF" },
  { id: "violet", name: "深曜之境", caption: "幽紫 · 星环" },
  { id: "ember", name: "暮光余烬", caption: "琥珀 · 余光" },
  { id: "blue", name: "极夜星尘", caption: "冰蓝 · 微光" },
];

async function selectWallpaper(event) {
  const input = event.target;
  const file = input.files?.[0];
  if (!file) return;
  try {
    await appearance.saveWallpaper(file);
    errorMessage.value = "";
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : "壁纸保存失败";
  } finally {
    input.value = "";
  }
}

async function selectPreset(id) {
  if (appearance.wallpaperUrl && !(await clearWallpaper())) return;
  settings.setWallpaperPreset(id);
}

async function clearWallpaper() {
  try {
    await appearance.clearWallpaper();
    errorMessage.value = "";
    return true;
  } catch (error) {
    errorMessage.value = error.message;
    return false;
  }
}
</script>
