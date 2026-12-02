<template>
  <div class="page-content inner-page client-page">
    <div class="page-heading">
      <div>
        <span class="eyebrow">CLIENT LIBRARY</span>
        <h1>客户端管理</h1>
        <p>选择游戏目录，查看客户端版本与文件状态。</p>
      </div>
      <div class="page-heading-mark"><Gamepad2 :size="25" /></div>
    </div>

    <div class="client-grid">
      <GlassPanel class="client-main-card">
        <div class="client-title-row">
          <div class="client-icon"><Gamepad2 :size="23" /></div>
          <div>
            <span class="eyebrow">当前客户端</span>
            <h2>地下城与勇士</h2>
          </div>
          <span class="status-pill status-pill--muted"><span class="status-pulse" />模拟就绪</span>
        </div>

        <div class="client-path">
          <div class="path-copy">
            <span>安装目录</span>
            <strong>{{ directoryName || "尚未选择游戏目录" }}</strong>
          </div>
          <button class="outline-button" @click="directoryInput?.click()">
            <FolderOpen :size="16" />选择目录
          </button>
          <input
            ref="directoryInput"
            class="visually-hidden"
            type="file"
            webkitdirectory
            directory
            multiple
            @change="selectDirectory"
          />
        </div>

        <div class="client-details">
          <div><span>客户端版本</span><strong>v{{ launcher.server.clientVersion }}</strong></div>
          <div><span>启动器版本</span><strong>v{{ launcher.server.launcherVersion }}</strong></div>
          <div><span>更新状态</span><strong class="success-text"><CheckCircle2 :size="15" />当前版本</strong></div>
        </div>

        <button class="wide-action" :disabled="checking" @click="checkFiles">
          <LoaderCircle v-if="checking" class="spin" :size="17" />
          <RefreshCw v-else :size="17" />
          {{ checking ? "正在模拟检查" : "检查客户端文件" }}
        </button>
        <p v-if="checkMessage" class="check-result"><CheckCircle2 :size="15" />{{ checkMessage }}</p>
      </GlassPanel>

      <GlassPanel class="file-health-card">
        <div class="section-heading">
          <div><span class="eyebrow">FILE STATUS</span><h2>核心文件</h2></div>
          <ShieldCheck :size="19" class="subtle-icon" />
        </div>
        <div v-for="file in fileStatus" :key="file.name" class="file-row">
          <div class="file-type-icon"><FileBox :size="17" /></div>
          <div class="file-copy"><strong>{{ file.name }}</strong><span>{{ file.detail }}</span></div>
          <span class="file-state"><Check :size="13" />{{ file.state }}</span>
        </div>
        <div class="file-status-footer"><span class="status-pulse" />界面状态为模拟数据</div>
      </GlassPanel>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref } from "vue";
import {
  Check, CheckCircle2, FileBox, FolderOpen, Gamepad2, LoaderCircle,
  RefreshCw, ShieldCheck,
} from "lucide-vue-next";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import { useLauncherStore } from "../../launcher/stores/useLauncherStore";

const launcher = useLauncherStore();
const directoryInput = ref<HTMLInputElement | null>(null);
const directoryName = ref("");
const checking = ref(false);
const checkMessage = ref("");
const fileStatus = [
  { name: "DFO.exe", detail: "游戏客户端", state: "就绪" },
  { name: "Script.pvf", detail: "游戏数据", state: "就绪" },
  { name: "ImagePacks2", detail: "游戏资源", state: "就绪" },
];

function selectDirectory(event: Event) {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  directoryName.value = file.webkitRelativePath.split("/")[0] || "已选择游戏目录";
  checkMessage.value = "";
  input.value = "";
}

async function checkFiles() {
  checking.value = true;
  checkMessage.value = "";
  await new Promise((resolve) => window.setTimeout(resolve, 900));
  checking.value = false;
  checkMessage.value = "模拟检查完成";
}
</script>
