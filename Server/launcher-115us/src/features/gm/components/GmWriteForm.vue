<template>
  <form class="gm-controls" :class="{ 'gm-inline-write': inline }" @submit.prevent="submit">
    <slot :busy="busy" />
    <button type="submit" class="outline-button" :disabled="busy || !enabled">
      {{ busy ? "正在执行…" : buttonLabel || label }}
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
  inline: { type: Boolean, default: false },
  buttonLabel: { type: String, default: "" },
});
const emit = defineEmits(["complete"]);
const target = useGmTargetStore();
const status = useStatusStore();
const busy = ref(false);
let pending = null;
watch(() => [target.accountId, target.characterId], () => { pending = null; });

async function submit() {
  if (busy.value || !props.enabled || !target.ready || !target.character) return;
  const description = props.label + " · " + target.character.name;
  if (!window.confirm("确认执行：" + description + "？")) return;
  const fields = {
    ...props.payload(),
    account: Number(target.accountId),
    character: Number(target.characterId),
    reason: "GM 工具 · " + props.label,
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
