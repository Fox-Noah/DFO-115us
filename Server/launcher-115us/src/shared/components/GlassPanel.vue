<template>
  <section class="glass-panel" :class="'glass-panel--' + tone">
    <slot />
  </section>
</template>

<script setup>
defineProps({ tone: { type: String, default: "default" } });
</script>
