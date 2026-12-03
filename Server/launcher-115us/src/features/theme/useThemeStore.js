import { defineStore } from "pinia";
import { readColorOverride, readCustomColor, readTheme, themeColors, themeTextColor } from "./themePalette.js";

const preferences = {
  theme: { key: "launcher.theme", parse: readTheme },
  customColor: { key: "launcher.customColor", parse: readCustomColor },
  textColor: { key: "launcher.textColor", parse: readColorOverride },
};

export const useThemeStore = defineStore("theme", {
  state: () => Object.fromEntries(
    Object.entries(preferences).map(([name, { key, parse }]) => [name, parse(localStorage.getItem(key))]),
  ),
  getters: {
    themeColor: (state) => themeColors[state.theme].color ?? state.customColor,
    effectiveTextColor() {
      return this.textColor ?? themeTextColor(this.themeColor);
    },
    style() {
      return {
        "--theme-color": this.themeColor,
        "--text-color": this.effectiveTextColor,
      };
    },
  },
  actions: {
    setPreference(name, value) {
      const { key, parse } = preferences[name];
      const parsed = parse(value);
      if (parsed === null) localStorage.removeItem(key);
      else localStorage.setItem(key, parsed);
      this[name] = parsed;
    },
    syncStorage(event) {
      for (const [name, { key, parse }] of Object.entries(preferences)) {
        if (event.key === key || event.key === null) {
          this[name] = parse(event.key === null ? null : event.newValue);
        }
      }
    },
  },
});
