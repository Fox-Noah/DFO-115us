<template>
  <div class="gm-panels">
    <GlassPanel>
      <h2>{{ title }}</h2>
      <form class="gm-controls" @submit.prevent="refresh">
        <input v-model.trim="query" aria-label="按名称或编号筛选" placeholder="名称或编号" />
        <button class="outline-button" :disabled="loading || !target.characterId">刷新</button>
      </form>
      <div class="gm-rows">
        <button v-for="row in rows" :key="rowKey(row)" type="button" class="gm-row-button" :class="{ selected: selected && rowKey(row) === rowKey(selected) }" @click="choose(row)">
          <span>{{ row.name || row.template }}</span><span>{{ row.status || row.amount }}</span>
        </button>
        <p v-if="!rows.length">{{ loading ? "正在读取…" : "暂无记录" }}</p>
      </div>
    </GlassPanel>
    <GlassPanel>
      <h2>{{ selected?.name || "操作" }}</h2>
      <p v-if="selected">{{ selected.id || selected.template }}<template v-if="selected.container"> · {{ selected.container }} / {{ selected.slot }}</template></p>
      <GmWriteForm :label="actionLabel" :enabled="!!selected && !!data && !loading" :payload="payload" @complete="refresh">
        <template #default="{ busy }">
          <label v-if="mode === 'quests'">任务操作
            <select v-model="questAction" :disabled="busy">
              <option value="quest_ready">标记可交</option><option value="quest_complete">完成任务</option><option value="quest_abandon">放弃任务</option>
            </select>
          </label>
          <label v-else-if="mode === 'bag'">背包操作
            <select v-model="bagAction" :disabled="busy">
              <option value="item_edit" :disabled="!!selected?.equipment">修改数量</option><option value="item_delete">删除物品</option>
              <option value="equipment_edit" :disabled="!selected?.equipment">修改装备打造</option>
            </select>
          </label>
          <label v-if="mode === 'materials' || mode === 'bag' && bagAction === 'item_edit'">数量
            <input v-model.number="amount" type="number" :min="mode === 'materials' ? 0 : 1" max="4294967295" required :disabled="busy" />
          </label>
          <template v-if="mode === 'bag' && bagAction === 'equipment_edit'">
            <label v-for="[key, label, max] in equipmentFields" :key="key">{{ label }}
              <input v-model.number="equipment[key]" type="number" min="0" :max="max" required :disabled="busy" />
            </label>
          </template>
        </template>
      </GmWriteForm>
    </GlassPanel>
  </div>
</template>

<script setup>
import { computed, ref, watch } from "vue";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import GmWriteForm from "../components/GmWriteForm.vue";
import { useGmQuery } from "../composables/useGmQuery.js";
const props = defineProps({ mode: String, title: String });
const query = ref("");
const selected = ref(null);
const amount = ref(0);
const questAction = ref("quest_ready");
const bagAction = ref("item_edit");
const equipmentFields = [["upgrade", "强化", 31], ["amplify", "增幅属性", 4], ["amplify_value", "增幅等级", 255], ["refine", "锻造", 255]];
const equipment = ref({});
const operations = { bag: "snapshot", quests: "quests", materials: "materials" };
const { target, data, loading, reload } = useGmQuery(operations[props.mode], (store) => props.mode === "quests"
  ? { ...store.targetQuery, q: query.value } : store.targetQuery, (store) => !!store.characterId);
const rows = computed(() => {
  const values = data.value?.[props.mode === "bag" ? "items" : props.mode] ?? [];
  if (props.mode === "quests" || !query.value) return values;
  return values.filter((row) => (row.name + " " + row.template).toLowerCase().includes(query.value.toLowerCase()));
});
const actionLabel = computed(() => {
  if (props.mode === "materials") return "设置库存";
  if (props.mode === "bag") return { item_edit: "修改数量", item_delete: "删除物品", equipment_edit: "修改装备打造" }[bagAction.value];
  return { quest_ready: "标记可交", quest_complete: "完成任务", quest_abandon: "放弃任务" }[questAction.value];
});
function rowKey(row) { return row.container ? row.container + ":" + row.slot : row.id ?? row.template; }
function choose(row) {
  selected.value = row;
  amount.value = row.amount ?? 0;
  bagAction.value = row.equipment ? "equipment_edit" : "item_edit";
  equipment.value = Object.fromEntries(equipmentFields.map(([key]) => [key, row.equipment?.[key] ?? 0]));
}
function payload() {
  const row = selected.value;
  if (props.mode === "quests") return { action: questAction.value, ids: [row.id] };
  if (props.mode === "materials") return { action: "material_set", template: row.template, value: amount.value };
  const result = { action: bagAction.value, container: row.container, slot: row.slot, template: row.template, amount: amount.value, revision: data.value.revision };
  if (bagAction.value === "equipment_edit") {
    result.action = "item_edit";
    result.equipment = equipment.value;
  }
  return result;
}
function refresh() { selected.value = null; void reload(); }
watch(() => [target.accountId, target.characterId], () => { selected.value = null; });
</script>
