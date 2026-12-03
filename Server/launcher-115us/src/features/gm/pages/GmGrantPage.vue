<template>
  <div class="gm-panels">
    <GlassPanel>
      <h2>{{ title }}</h2>
      <form class="gm-controls" @submit.prevent="search">
        <input v-model.trim="draft" aria-label="物品名称或编号" placeholder="名称或编号" />
        <button class="outline-button" :disabled="loading">搜索</button>
      </form>
      <div class="gm-rows">
        <button v-for="item in data?.items ?? []" :key="item.id" type="button" class="gm-row-button" :class="{ selected: selected?.id === item.id }" @click="selected = item">
          <span>{{ item.name || item.id }}</span><span>{{ item.id }}</span>
        </button>
        <p v-if="!data?.items?.length">{{ loading ? "正在读取物品…" : "暂无匹配物品" }}</p>
      </div>
      <div class="gm-controls">
        <button class="outline-button" :disabled="loading || offset === 0" @click="paginate(-1)">上一页</button>
        <button class="outline-button" :disabled="loading || (data?.items?.length ?? 0) < limit" @click="paginate(1)">下一页</button>
      </div>
    </GlassPanel>
    <GlassPanel>
      <h2>发放清单</h2>
      <p v-if="selected">{{ selected.name || selected.id }}</p>
      <p v-else>请选择物品</p>
      <GmWriteForm :label="mode === 'equipment' ? '发放装备' : mode === 'pet' ? '发放宠物' : '发放物品'" :enabled="!!selected && selected.grantable !== false" :payload="payload" @complete="selected = null">
        <template #default="{ busy }">
          <label>数量 <input v-model.number="amount" type="number" min="1" max="4294967295" required :disabled="busy" /></label>
          <label>发放到 <select v-model="delivery" :disabled="busy"><option value="bag">背包</option><option value="mail">游戏邮箱</option></select></label>
          <template v-if="mode === 'equipment'">
            <label>强化 <input v-model.number="upgrade" type="number" min="0" max="31" required :disabled="busy" /></label>
            <label>增幅属性 <input v-model.number="amplify" type="number" min="0" max="4" required :disabled="busy" /></label>
            <label>增幅等级 <input v-model.number="amplifyValue" type="number" min="0" max="255" required :disabled="busy" /></label>
            <label>锻造 <input v-model.number="refine" type="number" min="0" max="255" required :disabled="busy" /></label>
          </template>
        </template>
      </GmWriteForm>
    </GlassPanel>
  </div>
</template>

<script setup>
import { ref } from "vue";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import GmWriteForm from "../components/GmWriteForm.vue";
import { useGmQuery } from "../composables/useGmQuery.js";

const props = defineProps({ mode: String, title: String });
const draft = ref("");
const keyword = ref("");
const offset = ref(0);
const selected = ref(null);
const amount = ref(1);
const delivery = ref("bag");
const upgrade = ref(0);
const amplify = ref(0);
const amplifyValue = ref(0);
const refine = ref(0);
const limit = 24;
const filters = { equipment: { kind: "equipment" }, item: { kind: "stackable" }, pet: { raw_type: "[creature]" } };
const { data, loading, reload } = useGmQuery("items", () => ({ ...filters[props.mode], q: keyword.value, offset: offset.value, limit }));
function search() { keyword.value = draft.value; offset.value = 0; selected.value = null; void reload(); }
function paginate(delta) { offset.value += delta * limit; void reload(); }
function payload() {
  const result = {
    action: "item_grant",
    template: selected.value.id,
    amount: amount.value,
    mail: delivery.value === "mail",
    message: "GM 发放",
  };
  if (props.mode === "equipment") result.equipment = {
    upgrade: upgrade.value, amplify: amplify.value, amplify_value: amplifyValue.value, refine: refine.value,
  };
  return result;
}
</script>
