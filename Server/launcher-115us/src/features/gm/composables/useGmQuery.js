import { onUnmounted, ref, watch } from "vue";
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";
import { useGmTargetStore } from "../stores/useGmTargetStore.js";

export function useGmQuery(operation, params, enabled = () => true) {
  const target = useGmTargetStore();
  const status = useStatusStore();
  const data = ref(null);
  const loading = ref(false);
  let generation = 0;

  async function reload() {
    const current = ++generation;
    if (!target.ready || !enabled(target)) {
      data.value = null;
      loading.value = false;
      return;
    }
    loading.value = true;
    try {
      const result = await target.request(operation, params(target));
      if (current === generation) data.value = result;
    } catch (error) {
      if (current === generation) {
        data.value = null;
        status.report(String(error), "error");
      }
    } finally {
      if (current === generation) loading.value = false;
    }
  }

  watch(() => [target.ready, target.accountId, target.characterId, target.refreshToken], () => {
    data.value = null;
    void reload();
  }, { immediate: true });
  onUnmounted(() => { generation++; });
  return { target, data, loading, reload };
}
