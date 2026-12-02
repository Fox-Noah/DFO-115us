<template>
  <div class="page-content inner-page appearance-page">
    <div class="page-heading">
      <div>
        <span class="eyebrow">MAKE IT YOURS</span>
        <h1>外观与壁纸</h1>
        <p>为启动器选一片属于你的阿拉德天空。</p>
      </div>
      <div class="page-heading-mark"><PanelsTopLeft :size="25" /></div>
    </div>

    <GlassPanel class="appearance-card">
      <div class="appearance-preview" :class="'wallpaper-layer--' + settings.wallpaperPreset">
        <video
          v-if="appearance.wallpaperKind === 'video' && appearance.wallpaperUrl"
          class="preview-media"
          :src="appearance.wallpaperUrl"
          autoplay loop muted playsinline
        />
        <img v-else-if="appearance.wallpaperKind === 'image' && appearance.wallpaperUrl" class="preview-media" :src="appearance.wallpaperUrl" alt="当前壁纸预览" />
        <div v-else class="preview-orbit"><span /><span /><i /></div>
        <div class="preview-scrim" />
        <div class="preview-title">
          <span class="eyebrow">CURRENT DESKTOP</span>
          <strong>阿拉德的下一段旅程</strong>
          <span>{{ appearance.wallpaperName || presetNames[settings.wallpaperPreset] }}</span>
        </div>
        <span class="preview-badge"><Sparkles :size="13" />全屏动态背景</span>
      </div>

      <div class="appearance-controls">
        <div class="section-heading">
          <div><span class="eyebrow">WALLPAPER</span><h2>选择背景</h2></div>
          <button v-if="appearance.wallpaperUrl" class="text-button" @click="clearWallpaper">
            <RotateCcw :size="14" />恢复默认
          </button>
        </div>

        <div class="preset-grid">
          <button
            v-for="preset in presets"
            :key="preset.id"
            class="preset-option"
            :class="{ selected: !appearance.wallpaperUrl && settings.wallpaperPreset === preset.id }"
            @click="settings.setWallpaperPreset(preset.id)"
          >
            <span class="preset-art" :class="'preset-art--' + preset.id"><i /><b /></span>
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
    </GlassPanel>

    <div class="appearance-note"><Info :size="15" />自选图片与视频保存在本机。</div>
  </div>
</template>

<script setup lang="ts">
import { ref } from "vue";
import {
  AlertCircle, ArrowRight, CheckCircle2, Info, PanelsTopLeft,
  RotateCcw, Sparkles, Upload, Waves,
} from "lucide-vue-next";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import { useAppearanceStore } from "../stores/useAppearanceStore";
import { useSettingsStore, type WallpaperPreset } from "../../settings/stores/useSettingsStore";

const appearance = useAppearanceStore();
const settings = useSettingsStore();
const errorMessage = ref("");
const presetNames: Record<WallpaperPreset, string> = {
  violet: "深曜之境",
  ember: "暮光余烬",
  blue: "极夜星尘",
};
const presets: { id: WallpaperPreset; name: string; caption: string }[] = [
  { id: "violet", name: "深曜之境", caption: "幽紫 · 星环" },
  { id: "ember", name: "暮光余烬", caption: "琥珀 · 余光" },
  { id: "blue", name: "极夜星尘", caption: "冰蓝 · 微光" },
];

async function selectWallpaper(event: Event) {
  const input = event.target as HTMLInputElement;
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

async function clearWallpaper() {
  await appearance.clearWallpaper();
  errorMessage.value = "";
}
</script>
