<template>
  <div class="mod-preferences">
    <div class="setting-row">
      <label for="mod-host">客户端插件框架</label>
      <input id="mod-host" v-model="hostEnabled" type="checkbox" @change="updateHost" />
    </div>
    <div class="setting-row">
      <label for="mod-input">中文输入支持</label>
      <input id="mod-input" v-model="inputEnabled" type="checkbox" @change="updateInput" />
    </div>
    <button class="outline-button" type="button" @click="save">保存设置</button>
    <span v-if="saved" class="success-text" role="status">模拟设置已保存</span>
  </div>
</template>

<script setup>
import { ref } from "vue";

const hostEnabled = ref(localStorage.getItem("launcher.mockMods.host") === "true");
const inputEnabled = ref(hostEnabled.value && localStorage.getItem("launcher.mockMods.input") === "true");
const saved = ref(false);

function updateHost() {
  if (!hostEnabled.value) inputEnabled.value = false;
  saved.value = false;
}

function updateInput() {
  if (inputEnabled.value) hostEnabled.value = true;
  saved.value = false;
}

function save() {
  localStorage.setItem("launcher.mockMods.host", String(hostEnabled.value));
  localStorage.setItem("launcher.mockMods.input", String(inputEnabled.value));
  saved.value = true;
}
</script>
