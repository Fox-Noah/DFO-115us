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
      v-else-if="appearance.wallpaperUrl || settings.wallpaperPreset === defaultWallpaperPreset"
      class="wallpaper-media"
      :src="appearance.wallpaperUrl || defaultWallpaperUrl"
      alt=""
    />
    <div v-else class="wallpaper-preset">
      <div class="wallpaper-moon" />







    </div>
    <div class="wallpaper-shade" />
  </div>
</template>

<script setup>
import { onMounted } from "vue";
import { defaultWallpaperPreset, defaultWallpaperUrl } from "../../features/appearance/wallpaperDefaults";
import { useAppearanceStore } from "../../features/appearance/stores/useAppearanceStore";
import { useSettingsStore } from "../../features/settings/stores/useSettingsStore";

const appearance = useAppearanceStore();
const settings = useSettingsStore();
onMounted(() => appearance.restoreWallpaper());
</script>
