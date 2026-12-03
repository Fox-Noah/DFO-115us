<template>
  <div ref="viewport" class="fashion-preview">
    <div v-if="preview" class="fashion-stage" :style="stageStyle" aria-label="试穿预览">
      <img v-for="entry in activeFrames" :key="entry.index" alt="" :src="entry.src" :style="entry.style" />
    </div>
    <span v-else-if="loading"><LoaderCircle class="spin" :size="18" aria-label="正在生成预览" /></span>
    <span v-else>暂无预览</span>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { LoaderCircle } from "lucide-vue-next";

const props = defineProps({ preview: Object, playing: Boolean, loading: Boolean });
const viewport = ref(null);
const bounds = ref({ width: 0, height: 0 });
const elapsed = ref(0);
let observer;
let request;
let last;

const tracks = computed(() => (props.preview?.layers ?? []).map((layer) => {
  let duration = 0;
  const frames = (layer.frames ?? []).map((frame) => {
    duration += Math.max(1, Number(frame.delay) || 120);
    return { ...frame, until: duration, src: "data:image/png;base64," + frame.png };
  });
  return { frames, duration, start: layer.start_ms || 0, cycle: layer.cycle_ms || duration };
}));

const stageStyle = computed(() => {
  const { width, height } = props.preview ?? {};
  const scale = width > 0 && height > 0
    ? Math.max(0, Math.min(3, (bounds.value.width - 24) / width, (bounds.value.height - 24) / height))
    : 1;
  return { width: width + "px", height: height + "px", transform: "translate(-50%, -50%) scale(" + scale + ")" };
});

const activeFrames = computed(() => tracks.value.flatMap((track, index) => {
  if (!track.cycle) return [];
  const at = elapsed.value % track.cycle - track.start;
  if (at < 0 || at >= track.duration) return [];
  const frame = track.frames.find((item) => at < item.until);
  if (!frame?.png || !frame.w || !frame.h) return [];
  const effect = frame.effect || "";
  return [{
    index,
    src: frame.src,
    style: {
      left: frame.x + (props.preview.origin_x ?? 0) + "px",
      top: frame.y + (props.preview.origin_y ?? 0) + "px",
      width: frame.w + "px",
      height: frame.h + "px",
      mixBlendMode: effect.includes("LINEARDODGE") ? "plus-lighter" : effect === "DARK" ? "multiply" : "normal",
      filter: effect.includes("MONOCHROME") ? "grayscale(1)" : "",
    },
  }];
}));

function tick(now) {
  if (last !== undefined) elapsed.value += now - last;
  last = now;
  request = requestAnimationFrame(tick);
}

function stop() {
  cancelAnimationFrame(request);
  last = undefined;
}

watch(() => [props.preview, props.playing], ([preview, playing], [previous]) => {
  stop();
  if (preview !== previous) elapsed.value = 0;
  if (preview && playing) request = requestAnimationFrame(tick);
});

onMounted(() => {
  observer = new ResizeObserver(([entry]) => { bounds.value = entry.contentRect; });
  observer.observe(viewport.value);
  if (props.preview && props.playing) request = requestAnimationFrame(tick);
});
onUnmounted(() => { observer?.disconnect(); stop(); });
</script>

<style scoped>
.fashion-preview { position: relative; display: grid; place-items: center; flex: 1; min-height: 245px; overflow: hidden; background: var(--theme-base); border: 1px solid var(--line); border-radius: 6px; }
.fashion-stage { position: absolute; top: 50%; left: 50%; isolation: isolate; }
.fashion-stage img { position: absolute; image-rendering: pixelated; pointer-events: none; }
</style>
