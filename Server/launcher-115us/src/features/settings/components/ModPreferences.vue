<template>
  <div class="mod-preferences">
    <div class="setting-row">
      <label for="mod-host">客户端插件框架</label>
      <button id="mod-host" class="switch" :class="{ on: mods.host }" type="button" role="switch" :aria-checked="mods.host" @click="toggle('host')"><span /></button>
    </div>
    <div class="setting-row">
      <label for="mod-input">中文输入支持</label>
      <button id="mod-input" class="switch" :class="{ on: mods.input }" type="button" role="switch" :aria-checked="mods.input" @click="toggle('input')"><span /></button>
    </div>
    <p v-if="error" class="inline-error" role="alert">{{ error }}</p>
  </div>
</template>

<script setup>
import { ref } from "vue";

const storageKey = "launcher.mockMods";
const error = ref("");
const mods = ref(load());

function load() {
  try {
    const stored = localStorage.getItem(storageKey);
    if (stored !== null) {
      const saved = JSON.parse(stored);
      const host = saved?.host === true;
      return { host, input: host && saved?.input === true };
    }

    const host = localStorage.getItem("launcher.mockMods.host") === "true";
    return { host, input: host && localStorage.getItem("launcher.mockMods.input") === "true" };
  } catch {
    error.value = "无法读取 MOD 设置";
    return { host: false, input: false };
  }
}

function toggle(key) {
  const next = { ...mods.value, [key]: !mods.value[key] };
  if (key === "host" && !next.host) next.input = false;
  if (key === "input" && next.input) next.host = true;

  try {
    localStorage.setItem(storageKey, JSON.stringify(next));
    mods.value = next;
    error.value = "";
  } catch {
    error.value = "MOD 设置保存失败";
  }
}
</script>
