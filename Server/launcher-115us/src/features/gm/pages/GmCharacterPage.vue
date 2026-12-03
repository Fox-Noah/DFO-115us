<template>
  <div class="gm-panels">
    <GlassPanel>
      <h2>角色档案</h2>
      <p v-if="!data">{{ loading ? "正在读取角色…" : "请选择角色" }}</p>
      <dl v-else class="gm-values">
        <div><dt>角色</dt><dd>{{ target.character?.name }}</dd></div>
        <div><dt>职业</dt><dd>{{ target.character?.class_name ?? "—" }}</dd></div>
        <div><dt>等级</dt><dd>{{ data.level ?? target.character?.level ?? "—" }}</dd></div>
        <div><dt>金币</dt><dd>{{ data.gold }}</dd></div>
        <div><dt>点券</dt><dd>{{ data.cera }}</dd></div>
        <div><dt>技能点</dt><dd>{{ data.skill_points?.join(" / ") ?? "—" }}</dd></div>
      </dl>
      <details v-if="details?.summary?.attributes && Object.keys(details.summary.attributes).length">
        <summary>角色详细属性</summary>
        <dl class="gm-values">
          <div v-for="(amount, name) in details.summary.attributes" :key="name"><dt>{{ name }}</dt><dd>{{ amount }}</dd></div>
        </dl>
      </details>
    </GlassPanel>
    <GlassPanel>
      <h2>角色调整</h2>
      <GmWriteForm :label="chosen.label" :operation="chosen.operation" :enabled="!!data" :payload="payload" @complete="refresh">
        <template #default="{ busy }">
          <label>属性
            <select v-model="action" :disabled="busy">
              <option v-for="item in actions" :key="item.id" :value="item.id">{{ item.label }}</option>
            </select>
          </label>
          <label>目标值 <input v-model.number="value" type="number" :min="chosen.min" :max="chosen.max" required :disabled="busy" /></label>
          <label v-if="action === 'sp_set' || action === 'vp_points_set'">第二套点数 <input v-model.number="secondary" type="number" min="0" max="65535" required :disabled="busy" /></label>
        </template>
      </GmWriteForm>
    </GlassPanel>
  </div>
</template>

<script setup>
import { computed, ref } from "vue";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import GmWriteForm from "../components/GmWriteForm.vue";
import { useGmQuery } from "../composables/useGmQuery.js";

const { target, data, loading, reload } = useGmQuery("snapshot", (store) => store.targetQuery, (store) => !!store.characterId);
const actions = [
  { id: "level", label: "设置等级", operation: "level", min: 2, max: 255 },
  { id: "gold_set", label: "设置金币", operation: "command", min: 0, max: 4294967295 },
  { id: "cera_set", label: "设置点券", operation: "command", min: 0, max: 4294967295 },
  { id: "sp_set", label: "设置技能点", operation: "command", min: 0, max: 65535 },
  { id: "vp_points_set", label: "设置 VP 点数", operation: "command", min: 0, max: 65535 },
];
const action = ref("level");
const value = ref(2);
const secondary = ref(0);
const chosen = computed(() => actions.find((item) => item.id === action.value));
const { data: details } = useGmQuery("character", (store) => ({ id: store.characterId }), (store) => !!store.characterId);
function payload() {
  if (action.value === "level") return { level: value.value };
  return { action: action.value, value: value.value, secondary: secondary.value, revision: data.value.revision };
}
function refresh() {
  void reload();
  void target.selectAccount(target.accountId, target.characterId);
}
</script>
