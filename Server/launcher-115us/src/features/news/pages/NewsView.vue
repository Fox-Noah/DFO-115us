<template>
  <div class="page-content inner-page news-page">
    <div class="page-heading">
      <div>
        <span class="eyebrow">DISPATCHES FROM ARAD</span>
        <h1>公告中心</h1>
        <p>版本动态、活动与重要通知。</p>
      </div>
      <div class="page-heading-mark"><ScrollText :size="25" /></div>
    </div>

    <div class="news-layout">
      <GlassPanel class="news-list-panel">
        <div class="filter-tabs">
          <button
            v-for="category in categories"
            :key="category"
            :class="{ active: activeCategory === category }"
            @click="activeCategory = category"
          >{{ category }}<span>{{ categoryCount(category) }}</span></button>
        </div>
        <button
          v-for="item in visibleNews"
          :key="item.id"
          class="news-list-item"
          :class="{ selected: selected?.id === item.id }"
          @click="selected = item"
        >
          <span class="news-category" :class="'news-category--' + item.category">{{ item.category }}</span>
          <strong>{{ item.title }}</strong>
          <span class="news-list-summary">{{ item.summary }}</span>
          <span class="news-list-date">{{ item.date }} <ArrowUpRight :size="13" /></span>
        </button>
        <div v-if="visibleNews.length === 0" class="empty-state">此分类暂无公告</div>
      </GlassPanel>

      <GlassPanel v-if="selected" class="news-article">
        <div class="article-meta">
          <span class="news-category" :class="'news-category--' + selected.category">{{ selected.category }}</span>
          <span>{{ selected.date }}</span>
        </div>
        <h2>{{ selected.title }}</h2>
        <p class="article-lead">{{ selected.summary }}</p>
        <div class="article-divider" />
        <p class="article-body">{{ selected.body }}</p>
        <div class="article-callout">
          <Sparkles :size="17" />
          <span>踏上旅程前，记得检查客户端版本。</span>
          <RouterLink to="/client">查看客户端 <ArrowRight :size="14" /></RouterLink>
        </div>
      </GlassPanel>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useRoute, RouterLink } from "vue-router";
import { ArrowRight, ArrowUpRight, ScrollText, Sparkles } from "lucide-vue-next";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import { mockNews, type NewsCategory, type NewsItem } from "../data/mockNews";

const route = useRoute();
const categories: NewsCategory[] = ["全部", "更新", "活动", "公告"];
const activeCategory = ref<NewsCategory>("全部");
const selected = ref<NewsItem>(mockNews[0]);
const visibleNews = computed(() =>
  activeCategory.value === "全部"
    ? mockNews
    : mockNews.filter((item) => item.category === activeCategory.value),
);

function categoryCount(category: NewsCategory) {
  return category === "全部" ? mockNews.length : mockNews.filter((item) => item.category === category).length;
}

watch(
  () => route.query.id,
  (id) => {
    const item = mockNews.find((news) => String(news.id) === String(id));
    if (item) {
      selected.value = item;
      activeCategory.value = "全部";
    }
  },
  { immediate: true },
);
</script>
