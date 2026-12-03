<template>
  <div class="gm-target-picker">
    <div class="gm-target-field">
      <span id="gm-account-label">账号</span>
      <select aria-labelledby="gm-account-label" :value="target.accountId" :disabled="!target.accounts.length" @change="selectAccount($event.target.value)">
        <option v-if="!target.accounts.length" value="">暂无账号</option>
        <option v-for="account in target.accounts" :key="account.id" :value="account.id">{{ account.name }}</option>
      </select>
    </div>
    <div class="gm-target-field">
      <span id="gm-character-label">角色</span>
      <select aria-labelledby="gm-character-label" :value="target.characterId" :disabled="!target.characters.length" @change="selectCharacter($event.target.value)">
        <option v-if="!target.characters.length" value="">暂无角色</option>
        <option v-for="character in target.characters" :key="character.id" :value="character.id">{{ character.name }}</option>
      </select>
    </div>
  </div>
</template>

<script setup>
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";
import { useGmTargetStore } from "../stores/useGmTargetStore.js";

const target = useGmTargetStore();
const status = useStatusStore();

function selectAccount(id) {
  target.selectAccount(id);
  status.report(target.character
    ? "已选择 " + target.account.name + " · " + target.character.name
    : "已选择 " + target.account.name + "，暂无角色", "success");
}

function selectCharacter(id) {
  target.selectCharacter(id);
  if (target.character) status.report("已选择角色 " + target.character.name, "success");
}
</script>

<style scoped>
.gm-target-picker {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.gm-target-field { display: flex; align-items: center; gap: 5px; white-space: nowrap; min-width: 0; }
select {
  width: clamp(65px, 13vw, 128px);
  min-width: 0;
  height: var(--topbar-control-height);
  padding-inline: 5px;
  border: 1px solid var(--line);
  border-radius: 5px;
  background: var(--theme-base);
  color: var(--text-color);
  font: inherit;
}
@media (max-width: 650px) {
  .gm-target-picker { gap: 4px; }
  .gm-target-field > span { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
}
</style>
