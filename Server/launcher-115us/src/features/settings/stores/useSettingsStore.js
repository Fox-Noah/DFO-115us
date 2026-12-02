import { defineStore } from "pinia";

export type WallpaperPreset = "violet" | "ember" | "blue";

export const useSettingsStore = defineStore("settings", {
  state: () => ({
    reduceMotion: localStorage.getItem("launcher.reduceMotion") === "true",
    ambientMotion: localStorage.getItem("launcher.ambientMotion") !== "false",
    wallpaperPreset: (localStorage.getItem("launcher.wallpaperPreset") as WallpaperPreset | null) ?? "violet",
    showStatusDetails: localStorage.getItem("launcher.showStatusDetails") !== "false",
  }),
  actions: {
    setReduceMotion(value: boolean) {
      this.reduceMotion = value;
      localStorage.setItem("launcher.reduceMotion", String(value));
    },
    setAmbientMotion(value: boolean) {
      this.ambientMotion = value;
      localStorage.setItem("launcher.ambientMotion", String(value));
    },
    setWallpaperPreset(value: WallpaperPreset) {
      this.wallpaperPreset = value;
      localStorage.setItem("launcher.wallpaperPreset", value);
    },
    setShowStatusDetails(value: boolean) {
      this.showStatusDetails = value;
      localStorage.setItem("launcher.showStatusDetails", String(value));
    },
  },
});
