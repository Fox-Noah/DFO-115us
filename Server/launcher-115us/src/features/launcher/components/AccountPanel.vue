<template>
  <GlassPanel class="account-panel">
    <div class="panel-heading account-heading">
      <div>
        <span class="eyebrow">冒险者通行证</span>
        <h2>{{ store.accountMode === "login" ? "登录游戏" : "创建账号" }}</h2>
      </div>
      <div class="account-mark"><KeyRound :size="17" /></div>
    </div>

    <div class="account-tabs" role="tablist" aria-label="账号操作">
      <button :class="{ active: store.accountMode === 'login' }" @click="store.setMode('login')">登录</button>
      <button :class="{ active: store.accountMode === 'register' }" @click="store.setMode('register')">注册</button>
    </div>

    <form class="account-form" @submit.prevent="submit">
      <label class="field-label" for="account-name">游戏账号</label>
      <div class="input-wrap">
        <UserRound :size="17" class="input-icon" />
        <input
          id="account-name"
          v-model="store.account"
          autocomplete="username"
          placeholder="输入账号"
          maxlength="32"
        />
        <span class="input-key">ID</span>
      </div>

      <label class="field-label" for="account-password">密码</label>
      <div class="input-wrap">
        <LockKeyhole :size="17" class="input-icon" />
        <input
          id="account-password"
          v-model="store.password"
          :type="showPassword ? 'text' : 'password'"
          :autocomplete="store.accountMode === 'register' ? 'new-password' : 'current-password'"
          placeholder="输入密码"
          maxlength="128"
        />
        <button class="input-action" type="button" :aria-label="showPassword ? '隐藏密码' : '显示密码'" @click="showPassword = !showPassword">
          <EyeOff v-if="showPassword" :size="16" />
          <Eye v-else :size="16" />
        </button>
      </div>

      <label v-if="store.accountMode === 'register'" class="field-label" for="account-confirm">确认密码</label>
      <div v-if="store.accountMode === 'register'" class="input-wrap">
        <ShieldCheck :size="17" class="input-icon" />
        <input
          id="account-confirm"
          v-model="confirmation"
          type="password"
          autocomplete="new-password"
          placeholder="再次输入密码"
          maxlength="128"
        />
      </div>

      <div class="form-options">
        <label class="check-label">
          <input v-model="store.rememberAccount" type="checkbox" />
          <span class="custom-check"><Check :size="12" /></span>
          <span>记住账号</span>
        </label>
        <button class="text-button" type="button" @click="showRecovery = !showRecovery">
          忘记密码 <ArrowUpRight :size="13" />
        </button>
      </div>

      <div v-if="showRecovery" class="inline-hint">
        <CircleHelp :size="15" />
        <span>账号找回入口将在账号服务接入后开放。</span>
      </div>

      <button class="primary-action" type="submit" :disabled="store.isSubmitting || store.isLaunching">
        <LoaderCircle v-if="store.isSubmitting" class="spin" :size="18" />
        <Gamepad2 v-else :size="18" />
        <span>{{ store.isSubmitting ? "正在提交" : store.accountMode === "login" ? "登录后进入游戏" : "创建账号" }}</span>
        <ArrowRight :size="17" class="action-arrow" />
      </button>

      <button
        v-if="store.accountMode === 'login' && store.noticeKind === 'success' && !store.isLaunching"
        class="secondary-action"
        type="button"
        @click="store.startGame()"
      >
        <Play :size="15" /> 开始游戏
      </button>
    </form>

    <div v-if="store.isLaunching" class="launch-progress">
      <div class="launch-progress-copy">
        <span>正在准备客户端</span>
        <strong>{{ store.launchProgress }}%</strong>
      </div>
      <div class="progress-track"><span :style="{ width: store.launchProgress + '%' }" /></div>
    </div>

    <div class="account-foot">
      <ShieldCheck :size="14" />
      <span>本地演示界面 · 账号请求未连接服务端</span>
    </div>
  </GlassPanel>
</template>

<script setup lang="ts">
import { ref } from "vue";
import {
  ArrowRight, ArrowUpRight, Check, CircleHelp, Eye, EyeOff, Gamepad2,
  KeyRound, LoaderCircle, LockKeyhole, Play, ShieldCheck, UserRound,
} from "lucide-vue-next";
import { useLauncherStore } from "../stores/useLauncherStore";
import GlassPanel from "../../../shared/components/GlassPanel.vue";

const store = useLauncherStore();
const showPassword = ref(false);
const showRecovery = ref(false);
const confirmation = ref("");

async function submit() {
  if (store.accountMode === "register" && store.password !== confirmation.value) {
    store.notice = "两次输入的密码不一致";
    store.noticeKind = "error";
    return;
  }
  await store.submitAccount();
}
</script>
