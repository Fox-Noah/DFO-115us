<template>
  <div class="fashion-workbench">
    <header class="fashion-heading">
      <h1>时装搭配</h1>
    </header>

    <div class="fashion-columns">
      <GlassPanel class="fashion-card">
        <h2>时装搜索</h2>
        <form class="fashion-controls" @submit.prevent="loadCatalog(1)">
          <select :value="job" aria-label="预览职业" @change="changeJob($event.target.value)">
            <option v-for="[key, label] in jobs" :key="key" :value="key">{{ label }}</option>
          </select>
          <select v-model="part" aria-label="时装部位" @change="loadCatalog(1)">
            <option value="">全部部位</option>
            <option v-for="[key, label] in parts" :key="key" :value="key">{{ label }}</option>
          </select>
          <input v-model.trim="search" aria-label="名称或编号" placeholder="名称或编号" />
          <button type="submit" class="outline-button" :disabled="!target.ready || catalogLoading">搜索</button>
        </form>
        <OverlayScrollArea class="fashion-list">
          <button v-for="item in catalog.items" :key="item.id" class="fashion-option" :class="{ selected: outfit.some(piece => piece.id === item.id) }" type="button" @click="togglePiece(item)">
            <strong>{{ item.name }}</strong><span>{{ item.type }} · {{ item.id }}</span>
          </button>
          <span v-if="!catalog.items.length">{{ catalogLoading ? "正在读取目录…" : "暂无时装" }}</span>
        </OverlayScrollArea>
        <div class="fashion-pagination">
          <button class="outline-button" :disabled="!target.ready || catalogLoading || catalog.page <= 1" @click="loadCatalog(catalog.page - 1)">上一页</button>
          <span>{{ catalog.page }} / {{ pageCount(catalog) }}</span>
          <button class="outline-button" :disabled="!target.ready || catalogLoading || catalog.page >= pageCount(catalog)" @click="loadCatalog(catalog.page + 1)">下一页</button>
        </div>
      </GlassPanel>

      <GlassPanel class="fashion-card">
        <div class="fashion-heading">
          <h2>试穿预览</h2>
          <div class="fashion-controls">
            <label class="check-label"><input v-model="playing" type="checkbox" /> 动画</label>
            <select v-model="action" aria-label="预览动作" @change="loadPreview">
              <option value="rest">站街</option><option value="stay">进图</option><option value="move">移动</option>
            </select>
          </div>
        </div>
        <FashionPreview :preview="preview" :loading="previewLoading" :playing="playing" />
        <div class="fashion-controls">
          <button class="outline-button" type="button" :disabled="!outfit.length" @click="applyOutfit([])">还原</button>
          <button class="outline-button" type="button" :disabled="!target.ready || previewLoading" @click="loadPreview">刷新预览</button>
        </div>
      </GlassPanel>

      <GlassPanel class="fashion-card">
        <h2>时装预设</h2>
        <div class="fashion-controls">
          <button type="button" class="outline-button" :aria-pressed="presetMode === 'personal'" @click="presetMode = 'personal'">我的预设</button>
          <button type="button" class="outline-button" :aria-pressed="presetMode === 'game'" @click="showGameSets">游戏套装</button>
        </div>
        <OverlayScrollArea class="fashion-list">
          <div v-for="preset in shownPresets" :key="preset.id" class="fashion-preset">
            <button type="button" class="fashion-option" :disabled="!target.ready" @click="applyOutfit(preset.items)">{{ preset.name }}</button>
            <button v-if="presetMode === 'personal'" type="button" class="text-button" :aria-label="'删除 ' + preset.name" @click="removePreset(preset.id)"><X :size="15" /></button>
          </div>
          <span v-if="!shownPresets.length">{{ setsLoading && presetMode === "game" ? "正在读取套装…" : "暂无预设" }}</span>
        </OverlayScrollArea>
        <div v-if="presetMode === 'game'" class="fashion-pagination">
          <button class="outline-button" :disabled="setsLoading || sets.page <= 1" @click="loadSets(sets.page - 1)">上一页</button>
          <span>{{ sets.page }} / {{ pageCount(sets) }}</span>
          <button class="outline-button" :disabled="setsLoading || sets.page >= pageCount(sets)" @click="loadSets(sets.page + 1)">下一页</button>
        </div>
      </GlassPanel>
    </div>

    <GlassPanel class="fashion-outfit">
      <div class="fashion-heading">
        <h2>试穿清单</h2>
        <form class="fashion-controls" @submit.prevent="savePreset">
          <input v-model.trim="presetName" aria-label="预设名称" maxlength="40" placeholder="预设名称" />
          <button type="submit" class="outline-button" :disabled="!outfit.length || !presetName">存为预设</button>
        </form>
      </div>
      <div class="fashion-slots" tabindex="0" aria-label="试穿部位">
        <div v-for="[slot, label] in parts" :key="slot" class="fashion-slot">
          <span>{{ label }}</span>
          <button v-if="piecesByPart[slot]" type="button" class="text-button" :title="piecesByPart[slot].name" @click="togglePiece(piecesByPart[slot])">{{ piecesByPart[slot].name }}</button>
          <span v-else>—</span>
        </div>
      </div>
    </GlassPanel>
  </div>
</template>

<script setup>
import { computed, onUnmounted, ref, watch } from "vue";
import { X } from "lucide-vue-next";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import OverlayScrollArea from "../../../shared/components/OverlayScrollArea.vue";
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";
import FashionPreview from "./FashionPreview.vue";
import { withPiece } from "./fashionApi.js";
import { useGmTargetStore } from "../stores/useGmTargetStore.js";

const jobs = [
  ["swordman", "鬼剑士（男）"], ["at swordman", "鬼剑士（女）"],
  ["fighter", "格斗家（女）"], ["at fighter", "格斗家（男）"],
  ["gunner", "神枪手（男）"], ["at gunner", "神枪手（女）"],
  ["mage", "魔法师（女）"], ["at mage", "魔法师（男）"],
  ["priest", "圣职者（男）"], ["at priest", "圣职者（女）"],
  ["thief", "暗夜使者"], ["knight", "守护者"], ["demoniclancer", "魔枪士"], ["gunblader", "枪剑士"], ["archer", "弓箭手"],
];
const parts = [
  ["hair", "头部"], ["hat", "帽子"], ["face", "脸部"], ["breast", "胸部"], ["coat", "上衣"],
  ["waist", "腰带"], ["pants", "下装"], ["shoes", "鞋子"], ["skin", "皮肤"], ["weapon", "武器装扮"], ["aurora", "光环"],
];

const status = useStatusStore();
const target = useGmTargetStore();
const emptyCatalog = () => ({ items: [], page: 1, total: 0, page_size: 18 });
const emptySets = () => ({ sets: [], page: 1, total: 0, page_size: 18 });
const job = ref(jobs[0][0]);
const part = ref("");
const search = ref("");
const playing = ref(true);
const action = ref("rest");
const catalog = ref(emptyCatalog());
const sets = ref(emptySets());
const outfit = ref([]);
const preview = ref(null);
const catalogLoading = ref(false);
const setsLoading = ref(false);
const previewLoading = ref(false);
const presetMode = ref("personal");
const presetName = ref("");
const presetKey = "launcher.fashionPresets";
const presets = ref(readPresets());
const shownPresets = computed(() => presetMode.value === "game" ? sets.value.sets : presets.value.filter((entry) => entry.job === job.value));
const piecesByPart = computed(() => Object.fromEntries(outfit.value.map((piece) => [piece.part, piece])));
let catalogVersion = 0;
let setsVersion = 0;
let previewVersion = 0;

function readPresets() {
  try {
    const saved = JSON.parse(localStorage.getItem(presetKey) ?? "[]");
    return Array.isArray(saved) ? saved.filter((entry) => entry?.id && entry?.job && Array.isArray(entry.items)) : [];
  } catch {
    return [];
  }
}

function pageCount(result) {
  return Math.max(1, Math.ceil(result.total / result.page_size));
}

function showError(error) {
  status.report(error instanceof Error ? error.message : String(error), "error");
}

async function loadCatalog(page) {
  if (!target.ready) return;
  const version = ++catalogVersion;
  catalogLoading.value = true;
  try {
    const result = await target.request("catalog", { preview_job: job.value, q: search.value, avatar_part: part.value, page });
    if (version === catalogVersion) catalog.value = result;
  } catch (error) {
    if (version === catalogVersion) showError(error);
  } finally {
    if (version === catalogVersion) catalogLoading.value = false;
  }
}

async function loadSets(page) {
  if (!target.ready) return;
  const version = ++setsVersion;
  setsLoading.value = true;
  try {
    const result = await target.request("sets", { preview_job: job.value, page });
    if (version === setsVersion) sets.value = result;
  } catch (error) {
    if (version === setsVersion) showError(error);
  } finally {
    if (version === setsVersion) setsLoading.value = false;
  }
}

async function loadPreview() {
  if (!target.ready) return;
  const version = ++previewVersion;
  previewLoading.value = true;
  status.report("正在生成试穿预览");
  try {
    const result = await target.request("preview", {
      ...(target.characterId ? target.targetQuery : {}),
      job: job.value,
      action: action.value,
      items: outfit.value.map((piece) => piece.id).join(","),
    });
    if (version !== previewVersion) return;
    preview.value = result;
    if (result.skipped?.length) status.report("部分图层未载入：" + result.skipped.join("；"), "error");
    else status.report(result.note || "试穿预览已更新", "success");
  } catch (error) {
    if (version === previewVersion) {
      preview.value = null;
      showError(error);
    }
  } finally {
    if (version === previewVersion) previewLoading.value = false;
  }
}

function changeJob(value) {
  job.value = value;
  catalog.value = emptyCatalog();
  sets.value = emptySets();
  preview.value = null;
  applyOutfit([]);
  void loadCatalog(1);
  if (presetMode.value === "game") void loadSets(1);
}

function applyOutfit(items) {
  outfit.value = [...new Map(items.map((piece) => [piece.part, piece])).values()];
  void loadPreview();
}

function togglePiece(item) {
  applyOutfit(withPiece(outfit.value, item));
}

function showGameSets() {
  presetMode.value = "game";
  if (!sets.value.total) void loadSets(1);
}

function writePresets(next) {
  try {
    localStorage.setItem(presetKey, JSON.stringify(next));
    presets.value = next;
    return true;
  } catch {
    status.report("无法保存时装预设", "error");
    return false;
  }
}

function savePreset() {
  if (!outfit.value.length || !presetName.value) return;
  const entry = { id: crypto.randomUUID(), name: presetName.value, job: job.value, items: outfit.value };
  if (writePresets([entry, ...presets.value])) {
    presetName.value = "";
    presetMode.value = "personal";
    status.report("时装预设已保存", "success");
  }
}

function removePreset(id) {
  if (writePresets(presets.value.filter((entry) => entry.id !== id))) status.report("时装预设已删除", "success");
}

watch(() => target.ready, (ready) => {
  if (!ready) {
    catalogVersion++;
    setsVersion++;
    previewVersion++;
    catalog.value = emptyCatalog();
    sets.value = emptySets();
    preview.value = null;
    outfit.value = [];
    return;
  }
  void loadCatalog(1);
  void loadPreview();
  if (presetMode.value === "game") void loadSets(1);
}, { immediate: true });
watch(() => target.characterId, () => {
  preview.value = null;
  applyOutfit([]);
});
onUnmounted(() => { catalogVersion++; setsVersion++; previewVersion++; });
</script>

<style scoped>
.fashion-workbench { display: grid; gap: 14px; min-width: 0; }
.fashion-heading, .fashion-controls, .fashion-pagination { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.fashion-heading, .fashion-pagination { justify-content: space-between; }
.fashion-controls :is(input:not([type="checkbox"]), select) {
  min-width: 0;
  min-height: 34px;
  padding-inline: 8px;
  background: var(--theme-base);
  color: var(--text-color);
  border: 1px solid var(--line);
  border-radius: 6px;
  font: inherit;
}
.fashion-controls input:not([type="checkbox"]) { width: clamp(95px, 13vw, 165px); }
.fashion-columns { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) minmax(180px, .7fr); gap: 12px; }
.fashion-card { display: flex; flex-direction: column; min-width: 0; height: clamp(400px, 64vh, 620px); gap: 10px; padding: 14px; }
.fashion-card h2, .fashion-outfit h2 { margin: 0; font-size: 16px; }
.fashion-list { flex: 1; min-height: 0; }
.fashion-option { display: grid; gap: 3px; width: 100%; padding: 8px; border: 1px solid transparent; border-radius: 6px; background: transparent; text-align: left; overflow-wrap: anywhere; }
.fashion-option:hover, .fashion-controls [aria-pressed="true"] { background: var(--theme-hover); }
.fashion-option.selected { background: var(--theme-fill); border-color: var(--accent); }
.fashion-option span { font-size: 12px; }
.fashion-preset { display: flex; align-items: center; }
.fashion-pagination { font-size: 12px; }
.fashion-pagination button { height: 34px; padding: 0 10px; border: 1px solid var(--line); border-radius: 6px; }
.fashion-outfit { padding: 14px; }
.fashion-slots { display: flex; gap: 6px; margin-top: 10px; overflow-x: auto; scrollbar-width: none; }
.fashion-slot { display: grid; align-content: start; gap: 5px; flex: 0 0 85px; min-height: 53px; padding: 5px; border: 1px solid var(--line); border-radius: 5px; font-size: 12px; }
.fashion-slot button { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; display: block; text-align: left; }
@media (max-width: 850px) {
  .fashion-columns { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .fashion-card:last-child { grid-column: 1 / -1; height: 260px; }
}
@media (max-width: 570px) {
  .fashion-columns { grid-template-columns: minmax(0, 1fr); }
}
</style>
