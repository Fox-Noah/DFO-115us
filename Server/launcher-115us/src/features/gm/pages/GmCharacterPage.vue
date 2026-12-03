<template>
  <div class="gm-attribute-page">
    <GlassPanel v-if="target.capabilities.advancement">
      <h2>角色进阶</h2>
      <p class="gm-current">当前 {{ advanceData?.current?.profession || "—" }} · {{ advanceData?.current?.advancement || "未转职" }} · {{ advanceData?.current?.awakening || "未觉醒" }}</p>
      <div class="gm-attribute-row">
        <label>职业 <select v-model.number="jobDraft" :disabled="!advanceData" @change="onJobChange"><option v-for="item in advanceData?.jobs ?? []" :key="item.id" :value="item.id">{{ item.label }}</option></select></label>
        <label>转职 <select v-model.number="branchDraft" :disabled="!advanceData"><option :value="0">未转职</option><option v-for="item in advanceData?.branches ?? []" :key="item.id" :value="item.id">{{ item.label }}</option></select></label>
        <label>觉醒 <select v-model.number="awakeningDraft" :disabled="!advanceData"><option :value="0">未觉醒</option><option v-for="item in advanceData?.awakenings ?? []" :key="item.id" :value="item.id">{{ item.label }}</option></select></label>
        <GmWriteForm label="应用职业进阶" button-label="应用" inline :enabled="!!advanceData && (jobDraft !== advanceData?.profession || branchDraft > 0 || awakeningDraft > 0)" :payload="advancePayload" @complete="refreshAdvance" />
      </div>
      <div v-if="target.capabilities.slots" class="gm-attribute-row gm-slot-row">
        <GmWriteForm v-for="slot in slots" :key="slot.mask" :label="slot.label" :button-label="slot.open ? slot.label + '已开启' : '开启' + slot.label" inline :enabled="!slot.open" :payload="() => slotPayload(slot.mask)" @complete="refreshAdvance" />
      </div>
      <p class="gm-hint">转职 / 觉醒按 PVF 授技表初始化自动学习技能；切换职业只改职业与进阶字段，不重建技能和装备。额外装备栏只写入存档解锁位。在线角色需重新选角才生效。</p>
    </GlassPanel>

    <div class="gm-attribute-grid">
      <GlassPanel>
        <h2>角色等级</h2>
        <p class="gm-current">{{ levelCurrent }} <span>当前等级</span></p>
        <GmWriteForm label="设置等级" button-label="保存" inline operation="level" :payload="levelPayload" @complete="refresh">
          <template #default="{ busy }"><input v-model.number="levelDraft" type="number" min="2" max="255" required aria-label="等级" :disabled="busy" /></template>
        </GmWriteForm>
      </GlassPanel>
      <GlassPanel>
        <h2>角色金币</h2>
        <p class="gm-current">{{ goldCurrent }} <span>当前金币</span></p>
        <GmWriteForm label="设置金币" button-label="保存" inline :payload="goldPayload" @complete="refresh">
          <template #default="{ busy }"><input v-model.number="goldDraft" type="number" min="0" max="4294967295" required aria-label="金币" :disabled="busy" /></template>
        </GmWriteForm>
      </GlassPanel>
      <GlassPanel>
        <h2>账号点券</h2>
        <p class="gm-current">{{ ceraCurrent }} <span>当前点券</span></p>
        <GmWriteForm label="设置点券" button-label="保存" inline :payload="ceraPayload" @complete="refresh">
          <template #default="{ busy }"><input v-model.number="ceraDraft" type="number" min="0" max="4294967295" required aria-label="点券" :disabled="busy" /></template>
        </GmWriteForm>
      </GlassPanel>
    </div>

    <GlassPanel>
      <h2>技能点</h2>
      <p class="gm-current">{{ pointsSummary }} <span>当前余额</span></p>
      <div class="gm-attribute-row">
        <label v-if="target.capabilities.sp">SP <input v-model.number="spDraft" type="number" min="0" max="65535" required aria-label="SP" /></label>
        <label v-if="target.capabilities.tp">TP <input v-model.number="tpDraft" type="number" min="0" max="65535" required aria-label="TP" /></label>
        <label v-if="target.capabilities.vp">VP <input v-model.number="vpDraft" type="number" min="0" max="65535" required aria-label="VP" /></label>
        <GmWriteForm label="保存技能点" button-label="保存" inline :payload="pointsPayload" @complete="refresh">
          <template #default="{ busy }"><span v-if="busy" class="gm-hint">写入中…</span></template>
        </GmWriteForm>
      </div>
    </GlassPanel>
  </div>
</template>

<script setup>
import { computed, ref, watch } from "vue";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import GmWriteForm from "../components/GmWriteForm.vue";
import { useGmQuery } from "../composables/useGmQuery.js";

const { target, data, reload } = useGmQuery("snapshot", (store) => store.targetQuery, (store) => !!store.characterId);
const { data: vpData, reload: reloadVp } = useGmQuery("vp", () => ({}), (store) => !!store.characterId && target.capabilities.vp);
const { data: advanceData, reload: reloadAdvance } = useGmQuery("advancement", (store) => store.targetQuery, (store) => !!store.characterId && target.capabilities.advancement);

const levelDraft = ref(2);
const goldDraft = ref(0);
const ceraDraft = ref(0);
const spDraft = ref(0);
const tpDraft = ref(0);
const vpDraft = ref(0);
const jobDraft = ref(0);
const branchDraft = ref(0);
const awakeningDraft = ref(0);

const slots = computed(() => [
  { mask: 1, label: "辅助装备栏", open: !!(data.value?.expand_equip_flags & 1) },
  { mask: 2, label: "魔法石栏", open: !!(data.value?.expand_equip_flags & 2) },
  { mask: 16, label: "耳环栏", open: !!(data.value?.expand_equip_flags & 16) },
]);
const skillPoints = computed(() => (Array.isArray(data.value?.skill_points) ? data.value.skill_points : [0, 0]));
const levelCurrent = computed(() => target.character?.level ?? "—");
const goldCurrent = computed(() => data.value?.gold ?? "—");
const ceraCurrent = computed(() => data.value?.cera ?? "—");
const pointsSummary = computed(() => {
  const parts = [];
  if (target.capabilities.sp) parts.push("SP " + (skillPoints.value[0] ?? 0));
  if (target.capabilities.tp) parts.push("TP " + tpDraft.value);
  if (target.capabilities.vp) parts.push("VP " + (vpData.value?.points ?? 0));
  return parts.join(" · ") || "—";
});

watch([data, () => target.character], ([snapshot, character]) => {
  if (!snapshot) return;
  levelDraft.value = character?.level ?? 2;
  goldDraft.value = snapshot.gold ?? 0;
  ceraDraft.value = snapshot.cera ?? 0;
  spDraft.value = Number(skillPoints.value[0]) || 0;
  tpDraft.value = Number(snapshot.technique_points?.[0]) || 0;
});
watch(vpData, (value) => { vpDraft.value = Number(value?.points) || 0; }, { immediate: true });
watch(advanceData, (value) => {
  jobDraft.value = Number(value?.profession) || 0;
  branchDraft.value = Number(value?.advancement) || 0;
  awakeningDraft.value = Number(value?.awakening) || 0;
});
function onJobChange() {
  branchDraft.value = 0;
  awakeningDraft.value = 0;
}

const levelPayload = () => ({ level: Number(levelDraft.value) });
const goldPayload = () => ({ action: "gold_set", value: Number(goldDraft.value), revision: data.value.revision });
const ceraPayload = () => ({ action: "cera_set", value: Number(ceraDraft.value), revision: data.value.revision });
const advancePayload = () => ({ action: "advance_set", profession: jobDraft.value, advancement: branchDraft.value, awakening: awakeningDraft.value, revision: data.value.revision });
const slotPayload = (mask) => ({ action: "slot_unlock", slot_mask: mask, revision: data.value.revision });
const pointsPayload = () => ({
  action: "points_set",
  value: Number(spDraft.value),
  secondary: Number(target.capabilities.tp ? tpDraft.value : vpDraft.value),
  revision: data.value.revision,
});

function refresh() {
  void reload();
  void reloadVp();
  void target.selectAccount(target.accountId, target.characterId);
}
function refreshAdvance() {
  void reload();
  void reloadAdvance();
  void reloadVp();
  void target.selectAccount(target.accountId, target.characterId);
}
</script>
