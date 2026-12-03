<template>
  <label class="field-label" for="game-directory">游戏目录</label>
  <button
    id="game-directory"
    type="button"
    class="input-wrap account-detail-field directory-button"
    :title="selection || '选择 DFO.exe'"
    :disabled="choosing"
    @click="chooseExecutable"
  >
    <FolderOpen :size="17" />
    <span>{{ selection || "选择 DFO.exe" }}</span>
    <ChevronRight :size="16" />
  </button>
  <input v-if="!desktop" ref="fileInput" type="file" accept=".exe" hidden @change="readBrowserFile" />
</template>

<script setup>
import { ref } from "vue";
import { invoke, isTauri } from "@tauri-apps/api/core";
import { open } from "@tauri-apps/plugin-dialog";
import { ChevronRight, FolderOpen } from "lucide-vue-next";
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";
import { useGmTargetStore } from "../../gm/stores/useGmTargetStore.js";

const status = useStatusStore();
const desktop = isTauri();
const storageKey = desktop ? "launcher.gameDirectory" : "launcher.previewExecutable";
const selection = ref(localStorage.getItem(storageKey) ?? "");
const fileInput = ref(null);
const choosing = ref(false);

function saveSelection(path) {
  const previous = localStorage.getItem(storageKey) ?? "";
  localStorage.setItem(storageKey, path);
  selection.value = path;
  status.report(desktop ? "游戏目录已保存" : "游戏文件选择已保存", "success");
  if (desktop && previous !== path) {
    void Promise.all([
      useGmTargetStore().connect(true),
      invoke("start_server", { directory: path })
        .then(() => status.finish("115US 服务端已启动", "success"))
        .catch((error) => status.finish(String(error), "error")),
    ]);
  }
}

function showError(message) {
  status.report(message, "error");
}

async function chooseExecutable() {
  if (!desktop) {
    fileInput.value.click();
    return;
  }

  choosing.value = true;
  try {
    const path = await open({
      multiple: false,
      title: "选择 DFO.exe",
      filters: [{ name: "游戏程序", extensions: ["exe"] }],
    });
    if (!path) return;
    const match = /^(.*[\\/])DFO\.exe$/i.exec(path);
    if (!match) {
      showError("请选择 DFO.exe");
      return;
    }
    saveSelection(match[1]);
  } catch {
    showError("无法选择或保存游戏目录");
  } finally {
    choosing.value = false;
  }
}

function readBrowserFile(event) {
  const input = event.target;
  try {
    const name = input.files[0]?.name;
    if (!name) return;
    if (name.toLowerCase() !== "dfo.exe") {
      showError("请选择 DFO.exe");
      return;
    }
    saveSelection(name);
  } catch {
    showError("无法保存游戏文件选择");
  } finally {
    input.value = "";
  }
}
</script>

<style scoped>
.directory-button {
  width: 100%;
  text-align: left;
}
.directory-button span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
</style>
