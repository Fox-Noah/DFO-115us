<template>
  <div class="page-content inner-page settings-page">
    <div class="page-heading">
      <div>
        <span class="eyebrow">PREFERENCES</span>
        <h1>启动器设置</h1>
        <p>调整界面偏好与状态展示。</p>
      </div>
      <div class="page-heading-mark"><Settings2 :size="25" /></div>
    </div>

    <div class="settings-grid">
      <GlassPanel class="settings-card">
        <div class="section-heading">
          <div><span class="eyebrow">DISPLAY</span><h2>界面显示</h2></div>
          <Monitor :size="18" class="subtle-icon" />
        </div>
        <div class="setting-row">
          <div class="setting-icon"><Activity :size="17" /></div>
          <div class="setting-copy"><strong>服务器状态详情</strong><span>显示在线人数、延迟与服务状态</span></div>
          <button class="switch" :class="{ on: settings.showStatusDetails }" role="switch" :aria-checked="settings.showStatusDetails" @click="settings.setShowStatusDetails(!settings.showStatusDetails)"><span /></button>
        </div>
        <div class="setting-row">
          <div class="setting-icon"><Waves :size="17" /></div>
          <div class="setting-copy"><strong>减少动态效果</strong><span>降低页面过渡与背景动效</span></div>
          <button class="switch" :class="{ on: settings.reduceMotion }" role="switch" :aria-checked="settings.reduceMotion" @click="settings.setReduceMotion(!settings.reduceMotion)"><span /></button>
        </div>
        <div class="setting-row">
          <div class="setting-icon"><Sparkles :size="17" /></div>
          <div class="setting-copy"><strong>背景动态氛围</strong><span>保留星尘与柔和的光影流动</span></div>
          <button class="switch" :class="{ on: settings.ambientMotion }" role="switch" :aria-checked="settings.ambientMotion" @click="settings.setAmbientMotion(!settings.ambientMotion)"><span /></button>
        </div>
      </GlassPanel>

      <GlassPanel class="settings-card about-card">
        <div class="section-heading">
          <div><span class="eyebrow">ABOUT LAUNCHER</span><h2>关于启动器</h2></div>
          <Info :size="18" class="subtle-icon" />
        </div>
        <div class="about-brand">
          <div class="brand-mark brand-mark--large"><span>115</span></div>
          <div><strong>DNF · 115US</strong><span>桌面启动器</span></div>
        </div>
        <div class="about-row"><span>启动器版本</span><strong>0.1.0 · Preview</strong></div>
        <div class="about-row"><span>前端框架</span><strong>Vue 3 · TypeScript</strong></div>
        <div class="about-row"><span>桌面容器</span><strong>Tauri 2 · Rust</strong></div>
        <div class="mock-badge"><span class="preview-dot" />当前为前端模拟版本</div>
      </GlassPanel>
    </div>
  </div>
</template>

<script setup lang="ts">
import {
  Activity, Info, Monitor, Settings2, Sparkles, Waves,
} from "lucide-vue-next";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import { useSettingsStore } from "../stores/useSettingsStore";

const settings = useSettingsStore();
</script>
