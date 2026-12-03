import { defineStore } from "pinia";
import { invoke, isTauri } from "@tauri-apps/api/core";
import { mockLauncher } from "../data/mockLauncher";
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";

const directory = () => localStorage.getItem("launcher.gameDirectory") ?? "";

export const useLauncherStore = defineStore("launcher", {
  state: () => ({
    accountMode: "login",
    account: localStorage.getItem("launcher.account") ?? "",
    sessionAccount: "",
    password: "",
    rememberAccount: true,
    isSubmitting: false,
    isLaunching: false,
    ticket: "",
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
      status.begin(mode === "register" ? "正在注册账号" : "正在登录账号", 0);
      try {
        if (!isTauri()) throw new Error("浏览器预览不支持真实账号服务");
        const result = await invoke("account_login", {
          directory: directory(),
          username: account,
          password: this.password,
          register: mode === "register",
        });
        this.ticket = result.ticket;
        this.sessionAccount = result.username || account;
        this.password = "";
        if (this.rememberAccount) localStorage.setItem("launcher.account", account);
        else localStorage.removeItem("launcher.account");
        // 与旧启动器一致：登录成功即自动拉起游戏，不再要求用户再点一次「开始游戏」。
        await this.startGame();
      } catch (error) {
        status.finish(String(error), "error");
      } finally {
        this.isSubmitting = false;
      }
    },
    async startGame() {
      if (this.isLaunching) return;
      const status = useStatusStore();
      if (!isTauri() || !this.ticket || !this.sessionAccount) {
        status.report("请先登录账号", "error");
        return;
      }
      this.isLaunching = true;
      status.begin("正在启动游戏客户端", 0);
      try {
        await invoke("launch_game", {
          directory: directory(),
          username: this.sessionAccount,
          ticket: this.ticket,
        });
        status.finish("游戏已启动", "success");
      } catch (error) {
        status.finish(String(error), "error");
      } finally {
        this.isLaunching = false;
      }
    },
  },
});
