<template>
  <component :is="as" class="scroll-area">
    <div ref="viewport" class="scroll-viewport" tabindex="0" @scroll.passive="measure">
      <div ref="content" class="scroll-content"><slot /></div>
    </div>
    <div
      v-if="thumb"
      class="scroll-thumb"
      :style="{ height: thumb.height + 'px', top: thumb.top + 'px' }"
      aria-hidden="true"
      @pointerdown="startDrag"
      @pointermove="drag"
      @lostpointercapture="dragStart = null"
    />
  </component>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from "vue";

defineProps({ as: { type: String, default: "div" } });

const viewport = ref(null);
const content = ref(null);
const thumb = ref(null);
let observer;
let dragStart = null;

function measure() {
  const { clientHeight, scrollHeight, scrollTop } = viewport.value;
  const range = scrollHeight - clientHeight;
  const track = Math.max(0, clientHeight - 8);
  if (range <= 0 || track <= 20) {
    thumb.value = null;
    return;
  }

  const height = Math.max(20, track * clientHeight / scrollHeight);
  const travel = track - height;
  thumb.value = { height, top: 4 + travel * scrollTop / range, ratio: range / travel };
}

function startDrag(event) {
  if (event.button !== 0 || !thumb.value) return;
  event.preventDefault();
  event.currentTarget.setPointerCapture(event.pointerId);
  dragStart = { y: event.clientY, top: viewport.value.scrollTop, ratio: thumb.value.ratio };
}

function drag(event) {
  if (dragStart && event.currentTarget.hasPointerCapture(event.pointerId)) {
    viewport.value.scrollTop = dragStart.top + (event.clientY - dragStart.y) * dragStart.ratio;
  }
}

onMounted(() => {
  observer = new ResizeObserver(measure);
  observer.observe(viewport.value);
  observer.observe(content.value);
  measure();
});

onUnmounted(() => observer?.disconnect());
</script>

<style scoped>
.scroll-area { position: relative; min-width: 0; min-height: 0; }
.scroll-viewport { width: 100%; height: 100%; overflow: auto; scrollbar-width: none; }
.scroll-viewport::-webkit-scrollbar { display: none; }
.scroll-content { display: flow-root; }
.scroll-thumb { position: absolute; z-index: 1; right: 1px; width: 9px; cursor: grab; touch-action: none; }
.scroll-thumb::after { content: ""; display: block; width: 4px; height: 100%; margin-left: auto; border-radius: 999px; background: var(--theme-scroll, #a390b5a6); }
.scroll-thumb:active { cursor: grabbing; }
.scroll-thumb:hover::after, .scroll-thumb:active::after { background: var(--theme-scroll-hover, #a894dd); }
</style>
