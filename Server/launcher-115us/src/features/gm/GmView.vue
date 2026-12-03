<template>
  <div class="gm-workspace gm-workbench">
    <OverlayScrollArea as="aside" class="gm-sidebar">
      <nav aria-label="GM 工具导航" class="nav-links">
        <button v-for="page in gmPages" :key="page.id" type="button" class="nav-link" :class="{ selected: active === page.id }" :aria-pressed="active === page.id" @click="active = page.id">
          <component :is="page.icon" :size="17" />{{ page.label }}
        </button>
      </nav>
      <div class="gm-sidebar-actions">
        <button type="button" class="outline-button" :disabled="target.phase === 'connecting'" @click="target.connect(true)">重启服务</button>
        <button type="button" class="outline-button" :disabled="!target.ready" @click="target.refreshData()">刷新数据</button>
      </div>
    </OverlayScrollArea>
    <OverlayScrollArea :key="active" as="section" class="gm-content">
      <template v-if="target.ready || active === 'settings'">
        <h1 v-if="active !== 'fashion'" class="gm-page-title">{{ current.label }}</h1>
        <component :is="current.component" :key="active" v-bind="current.props" />
      </template>
      <GlassPanel v-else class="gm-connect-panel">
        <h1>{{ current.label }}</h1>
        <p>{{ target.phase === "connecting" ? target.bootMessage || "正在准备 115US GM 后台…" : target.error || "请先选择 DFO.exe" }}</p>
        <div class="gm-controls">
          <RouterLink class="outline-button" to="/">选择 DFO.exe</RouterLink>
          <button type="button" class="outline-button" :disabled="target.phase === 'connecting'" @click="target.connect()">重新连接</button>
        </div>
      </GlassPanel>
    </OverlayScrollArea>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from "vue";
import { RouterLink } from "vue-router";
import OverlayScrollArea from "../../shared/components/OverlayScrollArea.vue";
import GlassPanel from "../../shared/components/GlassPanel.vue";
import { useGmTargetStore } from "./stores/useGmTargetStore.js";
import { gmPages } from "./gmPages.js";
import "./gm-workbench.css";

const target = useGmTargetStore();
const active = ref(gmPages[0].id);
const current = computed(() => gmPages.find((page) => page.id === active.value));
// App 启动时已经预热；这里只兜底已配置目录但尚未连接的情况。
onMounted(() => { if (localStorage.getItem("launcher.gameDirectory")) void target.connect(); });
</script>
