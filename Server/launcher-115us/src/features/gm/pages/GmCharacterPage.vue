<template>
  <div class="gm-panels gm-single">
    <GlassPanel>
      <h2>角色档案</h2>
      <p v-if="!data">{{ loading ? "正在读取角色…" : "请选择角色" }}</p>
      <dl v-else class="gm-values">
        <div><dt>角色</dt><dd>{{ target.character?.name }}</dd></div>
        <div><dt>职业</dt><dd>{{ target.character?.class_name ?? "—" }}</dd></div>
        <div class="gm-field-edit">
          <dt>等级</dt>
          <dd>
            <span class="gm-field-value">{{ target.character?.level ?? "—" }}</span>
            <GmWriteForm label="设置等级" button-label="修改" inline operation="level" :enabled="!!target.character" :payload="levelPayload" @complete="refresh">
              <template #default="{ busy }">
                <input v-model.number="levelDraft" type="number" min="2" max="255" required aria-label="等级目标值" :disabled="busy" />
              </template>
            </GmWriteForm>
          </dd>
        </div>
        <div class="gm-field-edit">
          <dt>金币</dt>
          <dd>
            <span class="gm-field-value">{{ data.gold }}</span>
            <GmWriteForm label="设置金币" button-label="修改" inline :payload="goldPayload" @complete="refresh">
              <template #default="{ busy }">
                <input v-model.number="goldDraft" type="number" min="0" max="4294967295" required aria-label="金币目标值" :disabled="busy" />
              </template>
            </GmWriteForm>
          </dd>
        </div>
        <div class="gm-field-edit">
          <dt>点券</dt>
          <dd>
            <span class="gm-field-value">{{ data.cera }}</span>
            <GmWriteForm label="设置点券" button-label="修改" inline :payload="ceraPayload" @complete="refresh">
              <template #default="{ busy }">
                <input v-model.number="ceraDraft" type="number" min="0" max="4294967295" required aria-label="点券目标值" :disabled="busy" />
              </template>
            </GmWriteForm>
          </dd>
        </div>
        <div class="gm-field-edit">
          <dt>技能点</dt>
          <dd>
            <span class="gm-field-value">{{ data.skill_points?.join(" / ") ?? "—" }}</span>
            <GmWriteForm label="设置技能点" button-label="修改" inline :payload="spPayload" @complete="refresh">
              <template #default="{ busy }">
                <input v-model.number="spDraft[0]" type="number" min="0" max="65535" required aria-label="第一套技能点" :disabled="busy" />
                <span>/</span>
                <input v-model.number="spDraft[1]" type="number" min="0" max="65535" required aria-label="第二套技能点" :disabled="busy" />
              </template>
            </GmWriteForm>
          </dd>
        </div>
        <div class="gm-field-edit">
          <dt>VP 点数</dt>
          <dd>
            <span class="gm-field-value">{{ vp ? `${vp.points} / ${vp.points_alt}` : "—" }}</span>
            <GmWriteForm label="设置 VP 点数" button-label="修改" inline :payload="vpPayload" @complete="refresh">
              <template #default="{ busy }">
                <input v-model.number="vpDraft[0]" type="number" min="0" max="65535" required aria-label="第一套 VP 点数" :disabled="busy" />
                <span>/</span>
                <input v-model.number="vpDraft[1]" type="number" min="0" max="65535" required aria-label="第二套 VP 点数" :disabled="busy" />
              </template>
            </GmWriteForm>
          </dd>
        </div>
      </dl>
      <details v-if="details?.summary?.attributes && Object.keys(details.summary.attributes).length">
        <summary>角色详细属性</summary>
        <dl class="gm-values">
          <div v-for="(amount, name) in details.summary.attributes" :key="name"><dt>{{ name }}</dt><dd>{{ amount }}</dd></div>
        </dl>
      </details>
    </GlassPanel>
  </div>
</template>

<script setup>
import { ref, watch } from "vue";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import GmWriteForm from "../components/GmWriteForm.vue";
import { useGmQuery } from "../composables/useGmQuery.js";

const { target, data, loading, reload } = useGmQuery("snapshot", (store) => store.targetQuery, (store) => !!store.characterId);
const { data: vp, reload: reloadVp } = useGmQuery("vp", () => ({}), (store) => !!store.characterId);
const levelDraft = ref(2);
const goldDraft = ref(0);
const ceraDraft = ref(0);
const spDraft = ref([0, 0]);
const vpDraft = ref([0, 0]);

watch([data, () => target.character], ([snapshot, character]) => {
  if (!snapshot) return;
  levelDraft.value = character?.level ?? 2;
  goldDraft.value = snapshot.gold ?? 0;
  ceraDraft.value = snapshot.cera ?? 0;
  spDraft.value = Array.isArray(snapshot.skill_points) ? [...snapshot.skill_points] : [0, 0];
});
watch(vp, (value) => {
  if (!value) return;
  vpDraft.value = [Number(value.points) || 0, Number(value.points_alt) || 0];
}, { immediate: true });

const levelPayload = () => ({ level: Number(levelDraft.value) });
const goldPayload = () => ({ action: "gold_set", value: Number(goldDraft.value), revision: data.value.revision });
const ceraPayload = () => ({ action: "cera_set", value: Number(ceraDraft.value), revision: data.value.revision });
const spPayload = () => ({ action: "sp_set", value: Number(spDraft.value[0]), secondary: Number(spDraft.value[1]), revision: data.value.revision });
const vpPayload = () => ({ action: "vp_points_set", value: Number(vpDraft.value[0]), secondary: Number(vpDraft.value[1]), revision: data.value.revision });

function refresh() {
  void reload();
  void reloadVp();
  void target.selectAccount(target.accountId, target.characterId);
}
</script>
