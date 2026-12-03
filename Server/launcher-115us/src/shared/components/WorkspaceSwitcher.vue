<template>
  <nav class="workspace-switcher" :class="{ 'gm-active': route.name === 'gm' }" aria-label="工作区">
    <span class="workspace-indicator" aria-hidden="true" />
    <RouterLink to="/">启动器</RouterLink>
    <RouterLink to="/gm">GM 工具</RouterLink>
  </nav>
</template>

<script setup>
import { RouterLink, useRoute } from "vue-router";

const route = useRoute();
</script>

<style scoped>
.workspace-switcher {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  position: relative;
  isolation: isolate;
  height: var(--topbar-control-height);
  padding: 3px;
  border: 1px solid var(--line);
  border-radius: 7px;
  background: color-mix(in srgb, var(--theme-base) 70%, transparent);
}

.workspace-indicator {
  position: absolute;
  inset: 3px auto 3px 3px;
  width: calc(50% - 3px);
  border-radius: 4px;
  background: var(--theme-fill);
  transition: transform 320ms cubic-bezier(.22, 1, .36, 1);
}

.gm-active .workspace-indicator {
  transform: translateX(100%);
}

a {
  position: relative;
  display: grid;
  place-items: center;
  padding-inline: 11px;
  color: var(--text-color);
  font-size: 13px;
  text-align: center;
  white-space: nowrap;
  transition: color 150ms ease;
}

a:hover {
  color: color-mix(in srgb, var(--text-color) 86%, white);
}

@media (max-width: 620px) {
  a { padding-inline: 5px; }
}
</style>
