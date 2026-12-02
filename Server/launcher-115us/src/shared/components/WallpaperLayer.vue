<template>
  <div class="wallpaper-layer" :class="'wallpaper-layer--' + settings.wallpaperPreset" aria-hidden="true">
    <video
      v-if="appearance.wallpaperKind === 'video' && appearance.wallpaperUrl"
      class="wallpaper-media"
      :src="appearance.wallpaperUrl"
      autoplay
      loop
      muted
      playsinline
    />
    <img
      v-else-if="appearance.wallpaperKind === 'image' && appearance.wallpaperUrl"
      class="wallpaper-media"
      :src="appearance.wallpaperUrl"
      alt=""
    />
    <div v-else class="wallpaper-preset">
      <div class="wallpaper-moon" />
      <div class="wallpaper-ring wallpaper-ring--one" />
      <div class="wallpaper-ring wallpaper-ring--two" />
      <div class="wallpaper-spire wallpaper-spire--one" />
      <div class="wallpaper-spire wallpaper-spire--two" />
      <div class="wallpaper-spire wallpaper-spire--three" />
      <div class="wallpaper-skyline" />
      <div class="wallpaper-stars" />
    </div>
    <div class="wallpaper-shade" />
  </div>
</template>

<script setup lang="ts">
import { onMounted } from "vue";
import { useAppearanceStore } from "../../features/appearance/stores/useAppearanceStore";
import { useSettingsStore } from "../../features/settings/stores/useSettingsStore";

const appearance = useAppearanceStore();
const settings = useSettingsStore();
onMounted(() => appearance.restoreWallpaper());
</script>
