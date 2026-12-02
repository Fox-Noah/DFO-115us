<template>
  <div class="page-content home-page">
    <section class="hero-card">
      <div class="hero-backdrop" />
      <div class="hero-grain" />
      <div class="hero-copy">
        <div class="hero-overline"><span class="hero-star"><Sparkles :size="13" /></span> ARAD · 115US</div>
        <h1>阿拉德的<br /><span>下一段旅程</span></h1>
        <p>熟悉的冒险，再次开启。</p>
        <RouterLink class="hero-cta" to="#account" @click.prevent="scrollToAccount">
          <span>进入游戏</span><ArrowDown :size="16" />
        </RouterLink>
      </div>
      <div class="hero-visual" aria-hidden="true">
        <div class="hero-rune hero-rune--outer" />
        <div class="hero-rune hero-rune--middle" />
        <div class="hero-rune hero-rune--inner" />
        <div class="hero-orb"><span /><span /><span /></div>
        <div class="hero-orb-glow" />
        <div class="hero-caption"><span>DNF</span><i /> ADVENTURE AWAITS</div>
      </div>
      <div class="hero-index"><span>01</span> / 03</div>
      <div class="hero-bottom-line" />
    </section>

    <div class="home-columns">
      <div class="home-main-column">
        <AccountPanel id="account" />
        <GlassPanel class="news-preview">
          <div class="section-heading">
            <div>
              <span class="eyebrow">LATEST TRANSMISSION</span>
              <h2>最新公告</h2>
            </div>
            <RouterLink class="subtle-link" to="/news">全部公告 <ArrowUpRight :size="15" /></RouterLink>
          </div>
          <RouterLink
            v-for="item in latestNews"
            :key="item.id"
            class="news-row"
            :to="{ path: '/news', query: { id: item.id } }"
          >
            <span class="news-category" :class="'news-category--' + item.category">{{ item.category }}</span>
            <span class="news-title">{{ item.title }}</span>
            <span class="news-date">{{ item.date }}</span>
            <ChevronRight :size="15" class="news-chevron" />
          </RouterLink>
        </GlassPanel>
      </div>

      <aside class="home-side-column">
        <ServerStatusPanel />
        <GlassPanel class="client-version-card">
          <div class="version-card-top">
            <div class="version-icon"><Monitor :size="17" /></div>
            <span class="version-label">客户端版本</span>
            <span class="version-state"><span />已就绪</span>
          </div>
          <strong class="version-number">v{{ launcher.server.clientVersion }}</strong>
          <div class="version-card-footer">
            <span>版本更新于 {{ launcher.server.lastUpdated }}</span>
            <RouterLink to="/client" aria-label="客户端详情"><ArrowUpRight :size="15" /></RouterLink>
          </div>
        </GlassPanel>

        <div class="home-footnote">
          <span class="mini-crest"><Sparkles :size="13" /></span>
          <span>每一次启程，都是新的故事。</span>
        </div>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { RouterLink } from "vue-router";
import {
  Activity, ArrowDown, ArrowUpRight, ChevronRight, Monitor, Sparkles,
} from "lucide-vue-next";
import AccountPanel from "../../launcher/components/AccountPanel.vue";
import ServerStatusPanel from "../../launcher/components/ServerStatusPanel.vue";
import { useLauncherStore } from "../../launcher/stores/useLauncherStore";
import { mockNews } from "../../news/data/mockNews";
import GlassPanel from "../../../shared/components/GlassPanel.vue";

const launcher = useLauncherStore();
const latestNews = computed(() => mockNews.slice(0, 2));

function scrollToAccount() {
  document.getElementById("account")?.scrollIntoView({ behavior: "smooth", block: "center" });
}
</script>
