<template>
  <form class="gm-controls" @submit.prevent="submit">
    <slot :busy="busy" />
    <label>原因 <input v-model.trim="reason" required maxlength="160" /></label>
    <button type="submit" class="outline-button" :disabled="busy || !enabled || !reason">
      {{ busy ? "正在执行…" : label }}
    </button>
  </form>
</template>

<script setup>
import { ref, watch } from "vue";
import { useGmTargetStore } from "../stores/useGmTargetStore.js";
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";

const props = defineProps({
  label: { type: String, required: true },
  operation: { type: String, default: "command" },
  payload: { type: Function, required: true },
  enabled: { type: Boolean, default: true },
});
const emit = defineEmits(["complete"]);
const target = useGmTargetStore();
const status = useStatusStore();
const reason = ref("");
const busy = ref(false);
let pending = null;
watch(() => [target.accountId, target.characterId], () => { reason.value = ""; pending = null; });

async function submit() {
  if (busy.value || !props.enabled || !target.ready || !target.character || !reason.value) return;
  const description = props.label + " · " + target.character.name;
  if (!window.confirm("确认执行：" + description + "？")) return;
  const fields = {
    ...props.payload(),
    account: Number(target.accountId),
    character: Number(target.characterId),
    reason: reason.value,
  };
  const fingerprint = JSON.stringify([props.operation, fields]);
  if (pending?.fingerprint !== fingerprint) pending = { fingerprint, id: crypto.randomUUID() };
  const grantId = pending.id;
  busy.value = true;
  status.report("正在执行 " + description);
  try {
    const result = await target.request(props.operation, {}, { ...fields, grant_id: grantId });
    pending = null;
    status.report(result.message || description + "成功", "success");
    emit("complete");
  } catch (error) {
    status.report(String(error), "error");
  } finally {
    busy.value = false;
  }
}
</script>
