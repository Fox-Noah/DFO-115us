<template>
  <div class="gm-workspace">
    <OverlayScrollArea as="aside" class="gm-sidebar">
      <nav aria-label="GM 工具导航" class="nav-links">
        <button v-for="item in sections" :key="item.id" type="button" class="nav-link" :class="{ selected: active === item.id }" @click="active = item.id">
          <component :is="item.icon" :size="17" />{{ item.label }}
        </button>
      </nav>
    </OverlayScrollArea>
    <OverlayScrollArea as="section" class="gm-content">
      <h1>{{ current.label }}</h1>
      <p v-if="active === 'players' && target.account">
        {{ target.account.name }} · {{ target.character?.name ?? "暂无角色" }}
      </p>
      <p v-else>{{ current.message }}</p>
    </OverlayScrollArea>
  </div>
</template>

<script setup>
import { computed, ref } from "vue";
import { LayoutGrid, UsersRound } from "lucide-vue-next";
import OverlayScrollArea from "../../shared/components/OverlayScrollArea.vue";
import { useGmTargetStore } from "./stores/useGmTargetStore.js";

const target = useGmTargetStore();
const sections = [
  { id: "overview", label: "概览", icon: LayoutGrid, message: "GM 服务尚未接入。" },
  { id: "players", label: "玩家管理", icon: UsersRound, message: "暂无玩家数据。" },
];
const active = ref("overview");
const current = computed(() => sections.find((section) => section.id === active.value));
</script>
