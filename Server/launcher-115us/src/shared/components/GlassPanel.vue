<template>
  <section class="glass-panel" :class="'glass-panel--' + tone">
    <slot />
  </section>
</template>

<script setup lang="ts">
withDefaults(defineProps<{ tone?: "default" | "solid" }>(), { tone: "default" });
</script>
