import { defineStore } from "pinia";
import { defaultWallpaperPreset } from "../../appearance/wallpaperDefaults";
import { readGlassValue } from "../../appearance/glassPreferences";

export const useSettingsStore = defineStore("settings", {
  state: () => ({
    reduceMotion: localStorage.getItem("launcher.reduceMotion") === "true",
    ambientMotion: localStorage.getItem("launcher.ambientMotion") !== "false",
    wallpaperPreset: localStorage.getItem("launcher.wallpaperPreset") ?? defaultWallpaperPreset,
    showStatusDetails: localStorage.getItem("launcher.showStatusDetails") !== "false",
    glassBlur: readGlassValue("glassBlur", localStorage.getItem("launcher.glassBlur")),
    glassOpacity: readGlassValue("glassOpacity", localStorage.getItem("launcher.glassOpacity")),
  }),
  getters: {
    glassStyle() {
      return {
        "--chrome-blur": this.glassBlur + "px",
        "--surface-blur": this.glassBlur * 0.4 + "px",
        "--glass-opacity": this.glassOpacity + "%",
      };
    },
  },
  actions: {
    setGlassValue(key, value) {
      this[key] = readGlassValue(key, value);
      localStorage.setItem("launcher." + key, String(this[key]));
    },
    setReduceMotion(value) {
      this.reduceMotion = value;
      localStorage.setItem("launcher.reduceMotion", String(value));
    },
    setAmbientMotion(value) {
      this.ambientMotion = value;
      localStorage.setItem("launcher.ambientMotion", String(value));
    },
    setWallpaperPreset(value) {
      this.wallpaperPreset = value;
      localStorage.setItem("launcher.wallpaperPreset", value);
    },
    setShowStatusDetails(value) {
      this.showStatusDetails = value;
      localStorage.setItem("launcher.showStatusDetails", String(value));
    },
  },
});
