import { defineStore } from "pinia";
import { mockLauncher } from "../data/mockLauncher";
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";

export const useLauncherStore = defineStore("launcher", {
  state: () => ({
    accountMode: "login",
    account: localStorage.getItem("launcher.account") ?? "",
    sessionAccount: "",
    password: "",
    rememberAccount: true,
    isSubmitting: false,
    isLaunching: false,
    server: mockLauncher,
  }),
  actions: {
    setMode(mode) {
      this.accountMode = mode;
    },
    async submitAccount() {
      if (this.isSubmitting || this.isLaunching) return;
      const status = useStatusStore();
      const account = this.account.trim();
      const mode = this.accountMode;
      if (!account || !this.password) {
        status.report("请输入账号和密码", "error");
        return;
      }
      this.isSubmitting = true;
      status.begin(mode === "register" ? "正在模拟注册" : "正在模拟登录");
      await new Promise((resolve) => window.setTimeout(resolve, 850));
      this.isSubmitting = false;
      this.password = "";
      if (mode === "login") {
        this.sessionAccount = account;
        try {
          if (this.rememberAccount) localStorage.setItem("launcher.account", account);
          else localStorage.removeItem("launcher.account");
        } catch {
          status.finish("模拟登录成功，账号偏好保存失败", "error");
          return;
        }
      }
      status.finish(mode === "register" ? "模拟注册成功" : "模拟登录成功", "success");
    },
    async startGame() {
      if (this.isLaunching || !this.sessionAccount || this.sessionAccount !== this.account.trim()) return;
      this.isLaunching = true;
      const status = useStatusStore();
      status.begin("正在模拟客户端启动", 0);
      for (const progress of [12, 27, 48, 72, 91, 100]) {
        await new Promise((resolve) => window.setTimeout(resolve, 310));
        status.setProgress(progress);
      }
      this.isLaunching = false;
      status.finish("模拟启动成功", "success");
    },
  },
});
