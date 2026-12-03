<template>
  <div class="gm-panels">
    <GlassPanel>
      <div class="gm-controls"><h2>角色邮箱</h2><button class="outline-button" :disabled="loading || !target.characterId" @click="reload">刷新</button></div>
      <div class="gm-rows">
        <button v-for="mail in data?.mail ?? []" :key="mail.id" type="button" class="gm-row-button" :class="{ selected: picked?.id === mail.id }" @click="picked = mail">
          <span>{{ mail.sender }} · {{ mail.text || mail.attachments || mail.id }}</span><span>{{ mail.status }}</span>
        </button>
        <p v-if="!data?.mail?.length">{{ loading ? "正在读取邮箱…" : "暂无邮件" }}</p>
      </div>
      <template v-if="picked">
        <p>{{ picked.attachments }}</p>
        <GmWriteForm label="删除邮件" :enabled="!loading" :payload="() => ({ action: 'mail_delete', mail_ids: [picked.id] })" @complete="refresh" />
      </template>
    </GlassPanel>
    <GlassPanel>
      <h2>发送邮件</h2>
      <GmWriteForm label="发送邮件" :enabled="!!target.characterId && !!message.trim()" :payload="() => ({ action: 'mail_send', message: message.trim(), value: gold })" @complete="refresh">
        <template #default="{ busy }">
          <label>正文 <input v-model="message" maxlength="180" required :disabled="busy" /></label>
          <label>金币 <input v-model.number="gold" type="number" min="0" max="4294967295" required :disabled="busy" /></label>
        </template>
      </GmWriteForm>
    </GlassPanel>
  </div>
</template>

<script setup>
import { ref, watch } from "vue";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import GmWriteForm from "../components/GmWriteForm.vue";
import { useGmQuery } from "../composables/useGmQuery.js";

const { target, data, loading, reload } = useGmQuery("mailbox", (store) => store.targetQuery, (store) => !!store.characterId);
const picked = ref(null);
const message = ref("");
const gold = ref(0);

function refresh() { picked.value = null; void reload(); }
watch(() => [target.accountId, target.characterId], () => {
  picked.value = null;
  message.value = "";
  gold.value = 0;
});
</script>
