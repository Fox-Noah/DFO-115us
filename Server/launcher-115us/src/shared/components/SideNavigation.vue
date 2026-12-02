<template>
  <aside class="sidebar">
    <RouterLink class="brand" to="/" aria-label="115US 首页">
      <span class="brand-mark"><span>115</span></span>
      <span class="brand-copy">
        <strong>115US</strong>
        <small>ARAD · GAME LAUNCHER</small>
      </span>
    </RouterLink>

    <div class="nav-label">工作台</div>
    <nav class="nav-links" aria-label="主导航">
      <RouterLink
        v-for="item in primaryItems"
        :key="item.to"
        class="nav-link"
        :to="item.to"
      >
        <component :is="item.icon" :size="18" :stroke-width="1.8" />
        <span>{{ item.label }}</span>
        <span v-if="item.to === '/news'" class="nav-count">04</span>
      </RouterLink>
    </nav>

    <div class="sidebar-spacer" />
    <div class="sidebar-divider" />
    <RouterLink class="nav-link" to="/appearance">
      <PanelsTopLeft :size="18" :stroke-width="1.8" />
      <span>外观</span>
    </RouterLink>
    <RouterLink class="nav-link nav-link--settings" to="/settings">
      <Settings2 :size="18" :stroke-width="1.8" />
      <span>设置</span>
    </RouterLink>

    <div class="sidebar-profile">
      <div class="profile-avatar">A</div>
      <div class="profile-copy">
        <strong>冒险者</strong>
        <span>离线账号</span>
      </div>
      <ChevronRight :size="15" class="profile-arrow" />
    </div>
  </aside>
</template>

<script setup lang="ts">
import { RouterLink } from "vue-router";
import { Bell, Compass, MonitorCog, PanelsTopLeft, Settings2, ChevronRight } from "lucide-vue-next";

const primaryItems = [
  { to: "/", label: "首页", icon: Compass },
  { to: "/news", label: "公告中心", icon: Bell },
  { to: "/client", label: "客户端", icon: MonitorCog },
];
</script>
