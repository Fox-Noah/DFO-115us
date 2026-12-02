import { defineStore } from "pinia";
import { mockLauncher } from "../data/mockLauncher";

export const useLauncherStore = defineStore("launcher", {
  state: () => ({
    accountMode: "login",
    account: localStorage.getItem("launcher.account") ?? "",
    sessionAccount: "",
    password: "",
    rememberAccount: true,
    isSubmitting: false,
    isLaunching: false,
    launchProgress: 0,
    notice: "",
    noticeKind: "info",
    server: mockLauncher,
  }),
  actions: {
    setMode(mode) {
      this.accountMode = mode;
      this.notice = "";
    },
    async submitAccount() {
      if (this.isSubmitting || this.isLaunching) return;
      const account = this.account.trim();
      const mode = this.accountMode;
      if (!account || !this.password) {
        this.notice = "请输入账号和密码";
        this.noticeKind = "error";
        return;
      }
      this.isSubmitting = true;
      this.notice = "";
      await new Promise((resolve) => window.setTimeout(resolve, 850));
      this.isSubmitting = false;
      this.password = "";
      if (mode === "login") {
        this.sessionAccount = account;
        if (this.rememberAccount) localStorage.setItem("launcher.account", account);
        else localStorage.removeItem("launcher.account");
      }
      this.notice = mode === "register"
        ? "注册流程已在模拟界面完成"
        : "登录流程已在模拟界面完成";
      this.noticeKind = "success";
    },
    async startGame() {
      if (this.isLaunching || !this.sessionAccount || this.sessionAccount !== this.account.trim()) return;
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
