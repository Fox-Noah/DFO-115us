<template>
  <GlassPanel>
    <h2>115US 客户端</h2>
    <dl class="gm-values">
      <div><dt>游戏目录</dt><dd>{{ target.directory || "尚未选择" }}</dd></div>
      <div><dt>GM 后台</dt><dd>{{ target.ready ? "已连接" : target.phase === "connecting" ? "正在连接" : "未连接" }}</dd></div>
    </dl>
    <div class="gm-controls">
      <RouterLink class="outline-button" to="/">选择 DFO.exe</RouterLink>
      <button type="button" class="outline-button" :disabled="target.phase === 'connecting'" @click="target.connect(true)">重新连接</button>
    </div>
  </GlassPanel>
</template>

<script setup>
import { RouterLink } from "vue-router";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import { useGmTargetStore } from "../stores/useGmTargetStore.js";
const target = useGmTargetStore();
</script>
