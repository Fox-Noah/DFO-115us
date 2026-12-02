<template>
  <GlassPanel class="server-panel">
    <div class="panel-heading">
      <div>
        <span class="eyebrow">服务器状态</span>
        <h2>{{ server.serverName }}</h2>
      </div>
      <span class="status-pill"><span class="status-pulse" />模拟在线</span>
    </div>

    <div class="server-route">
      <div class="server-emblem"><Swords :size="22" /></div>
      <div class="server-route-copy">
        <strong>{{ server.serverRegion }}</strong>
        <span>115US · 经典频道</span>
      </div>
      <ChevronDown :size="15" class="subtle-icon" />
    </div>

    <div class="server-metrics">
      <div class="metric">
        <span class="metric-label"><UsersRound :size="14" />在线冒险者</span>
        <strong>{{ server.onlinePlayers.toLocaleString() }}</strong>
      </div>
      <div class="metric">
        <span class="metric-label"><Activity :size="14" />响应延迟</span>
        <strong>{{ server.latency }}<small>ms</small></strong>
      </div>
    </div>

    <div class="service-list">
      <div v-for="service in server.storage" :key="service.label" class="service-row">
        <span><span class="service-dot" />{{ service.label }}</span>
        <span>{{ service.value }}</span>
      </div>
    </div>
  </GlassPanel>
</template>

<script setup lang="ts">
import { Activity, ChevronDown, Swords, UsersRound } from "lucide-vue-next";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import { mockLauncher as server } from "../data/mockLauncher";
</script>
