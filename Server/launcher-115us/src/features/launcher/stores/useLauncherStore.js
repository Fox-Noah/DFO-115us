import { defineStore } from "pinia";
import { mockLauncher } from "../data/mockLauncher";

type AccountMode = "login" | "register";

export const useLauncherStore = defineStore("launcher", {
  state: () => ({
    accountMode: "login" as AccountMode,
    account: "",
    password: "",
    rememberAccount: true,
    isSubmitting: false,
    isLaunching: false,
    launchProgress: 0,
    notice: "",
    noticeKind: "info" as "info" | "success" | "error",
    server: mockLauncher,
  }),
  actions: {
    setMode(mode: AccountMode) {
      this.accountMode = mode;
      this.notice = "";
    },
    async submitAccount() {
      if (!this.account.trim() || !this.password) {
        this.notice = "请输入账号和密码";
        this.noticeKind = "error";
        return;
      }
      this.isSubmitting = true;
      this.notice = "";
      await new Promise((resolve) => window.setTimeout(resolve, 850));
      this.isSubmitting = false;
      this.notice = this.accountMode === "register"
        ? "注册流程已在模拟界面完成"
        : "登录流程已在模拟界面完成";
      this.noticeKind = "success";
    },
    async startGame() {
      if (this.isLaunching) return;
      this.isLaunching = true;
      this.launchProgress = 0;
      this.notice = "正在模拟客户端启动";
      this.noticeKind = "info";
      for (const progress of [12, 27, 48, 72, 91, 100]) {
        await new Promise((resolve) => window.setTimeout(resolve, 310));
        this.launchProgress = progress;
      }
      this.isLaunching = false;
      this.notice = "模拟启动流程已完成";
      this.noticeKind = "success";
    },
  },
});
