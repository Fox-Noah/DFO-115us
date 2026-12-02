<template>
  <div class="app-root">
    <div class="ambient ambient--one" />
    <div class="ambient ambient--two" />
    <div class="ambient-grid" />
    <SideNavigation />

    <main class="main-shell">
      <header class="topbar" data-tauri-drag-region>
        <div class="breadcrumbs" data-tauri-drag-region>
          <span>115US</span>
          <span class="breadcrumb-separator">/</span>
          <strong>{{ routeTitle }}</strong>
        </div>
        <div class="topbar-right">
          <span class="preview-tag"><span class="preview-dot" />数据模拟</span>
          <span class="topbar-divider" />
          <span class="launcher-version">LAUNCHER {{ launcher.server.launcherVersion }}</span>
          <WindowControls />
        </div>
      </header>

      <div class="route-stage">
        <RouterView v-slot="{ Component }">
          <Transition name="page" mode="out-in">
            <component :is="Component" />
          </Transition>
        </RouterView>
      </div>
    </main>

    <div v-if="launcher.notice" class="toast" :class="'toast--' + launcher.noticeKind" role="status">
      <CheckCircle2 v-if="launcher.noticeKind === 'success'" :size="17" />
      <AlertCircle v-else-if="launcher.noticeKind === 'error'" :size="17" />
      <Info v-else :size="17" />
      <span>{{ launcher.notice }}</span>
      <button aria-label="关闭提示" @click="launcher.notice = ''"><X :size="14" /></button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { useRoute, RouterView } from "vue-router";
import { AlertCircle, CheckCircle2, Info, X } from "lucide-vue-next";
import SideNavigation from "./shared/components/SideNavigation.vue";
import WindowControls from "./shared/components/WindowControls.vue";
import { useLauncherStore } from "./features/launcher/stores/useLauncherStore";

const route = useRoute();
const launcher = useLauncherStore();
const routeTitle = computed(() => String(route.meta.title ?? "首页"));
</script>
