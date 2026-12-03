<template>
  <GlassPanel>
    <div class="gm-controls"><h2>操作记录</h2><button class="outline-button" :disabled="loading" @click="reload">刷新</button></div>
    <div class="gm-table-wrap">
      <table class="gm-table">
        <thead><tr><th>时间</th><th>角色编号</th><th>操作人</th><th>原因</th></tr></thead>
        <tbody><tr v-for="row in data?.history ?? []" :key="row.grant_id"><td>{{ new Date(row.at).toLocaleString("zh-CN") }}</td><td>{{ row.character_id }}</td><td>{{ row.operator }}</td><td>{{ row.reason }}</td></tr></tbody>
      </table>
    </div>
    <p v-if="!data?.history?.length">{{ loading ? "正在读取记录…" : "暂无记录" }}</p>
  </GlassPanel>
</template>

<script setup>
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import { useGmQuery } from "../composables/useGmQuery.js";
const { data, loading, reload } = useGmQuery("history", (target) => ({ account: target.accountId }), (target) => !!target.accountId);
</script>
