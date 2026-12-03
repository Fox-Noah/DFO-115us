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
      <button :class="{ active: store.accountMode === 'login' }" :disabled="store.isSubmitting || store.isLaunching" @click="store.setMode('login')">登录</button>
      <button :class="{ active: store.accountMode === 'register' }" :disabled="store.isSubmitting || store.isLaunching" @click="store.setMode('register')">注册</button>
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

      <template v-if="store.accountMode === 'register'">
        <label class="field-label" for="account-confirm">确认密码</label>
        <div class="input-wrap account-detail-field">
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
      </template>
      <GameDirectoryField v-else />

      <div class="form-options">
        <div class="remember-options">
          <label class="check-label">
            <input v-model="store.rememberAccount" type="checkbox" @change="onRememberAccountChange" />
            <span class="custom-check"><Check :size="12" /></span>
            <span>记住账号</span>
          </label>
          <label class="check-label">
            <input :checked="store.rememberPassword" type="checkbox" @change="store.toggleRememberPassword()" />
            <span class="custom-check"><Check :size="12" /></span>
            <span>记住密码</span>
          </label>
        </div>
        <button class="text-button recovery-button" type="button" @click="showRecovery">
          忘记密码 <ArrowUpRight :size="13" />
        </button>
      </div>

      <button class="primary-action" type="submit" :disabled="store.isSubmitting || store.isLaunching">
        <LoaderCircle v-if="store.isSubmitting || store.isLaunching" class="spin" :size="18" />
        <Gamepad2 v-else :size="18" />
        <span>{{ actionLabel }}</span>
        <ArrowRight :size="17" />
      </button>
    </form>

  </GlassPanel>
</template>

<script setup>
import { computed, ref } from "vue";
import {
  ArrowRight, ArrowUpRight, Check, Eye, EyeOff, Gamepad2,
  KeyRound, LoaderCircle, LockKeyhole, ShieldCheck, UserRound,
} from "lucide-vue-next";
import { useLauncherStore } from "../stores/useLauncherStore";
import GlassPanel from "../../../shared/components/GlassPanel.vue";
import GameDirectoryField from "./GameDirectoryField.vue";
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";

const store = useLauncherStore();
const status = useStatusStore();
const showPassword = ref(false);
const confirmation = ref("");
const actionLabel = computed(() => {
  if (store.gameRunning) return "停止游戏";
  if (store.isLaunching) return "正在启动";
  if (store.isSubmitting) return "正在提交";
  return store.accountMode === "register" ? "创建账号" : "登录游戏";
});

function showRecovery() {
  status.report("账号找回入口将在账号服务接入后开放");
}

function onRememberAccountChange() {
  if (!store.rememberAccount && store.rememberPassword) store.toggleRememberPassword();
}

async function submit() {
  if (store.gameRunning) {
    await store.stopGame();
    return;
  }
  if (store.accountMode === "register" && store.password !== confirmation.value) {
    status.report("两次输入的密码不一致", "error");
    return;
  }
  await store.submitAccount();
}
</script>

<style scoped>
.recovery-button {
  border-radius: 6px;
}
</style>
