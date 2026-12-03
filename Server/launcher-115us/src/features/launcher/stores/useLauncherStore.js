import { defineStore } from "pinia";
import { invoke, isTauri } from "@tauri-apps/api/core";
import { mockLauncher } from "../data/mockLauncher";
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";

const directory = () => localStorage.getItem("launcher.gameDirectory") ?? "";
const rememberPassword = () => localStorage.getItem("launcher.rememberPassword") === "1";

export const useLauncherStore = defineStore("launcher", {
  state: () => ({
    accountMode: "login",
    account: localStorage.getItem("launcher.account") ?? "",
    sessionAccount: "",
    password: rememberPassword() ? localStorage.getItem("launcher.password") ?? "" : "",
    rememberAccount: true,
    rememberPassword: rememberPassword(),
    isSubmitting: false,
    isLaunching: false,
    gameRunning: false,
    gamePids: [],
    ticket: "",
    server: mockLauncher,
  }),
  actions: {
    setMode(mode) {
      this.accountMode = mode;
    },
    toggleRememberPassword() {
      this.rememberPassword = !this.rememberPassword;
      if (this.rememberPassword) this.rememberAccount = true;
      // 取消勾选立即清除已保存的密码。
      if (!this.rememberPassword) localStorage.removeItem("launcher.password");
      localStorage.setItem("launcher.rememberPassword", this.rememberPassword ? "1" : "0");
    },
    async pollGameStatus() {
      if (!isTauri()) return;
      try {
        const result = await invoke("game_status");
        this.gameRunning = !!result?.running;
        this.gamePids = result?.pids ?? [];
      } catch {
        this.gameRunning = false;
        this.gamePids = [];
      }
    },
    async stopGame() {
      if (this.isSubmitting) return;
      const status = useStatusStore();
      status.begin("正在停止游戏客户端", 0);
      try {
        await invoke("stop_game");
        await this.pollGameStatus();
        status.finish("游戏客户端已停止", "success");
      } catch (error) {
        status.finish(String(error), "error");
      }
    },
    async submitAccount() {
      if (this.isSubmitting || this.isLaunching || this.gameRunning) return;
      const status = useStatusStore();
      const account = this.account.trim();
      const mode = this.accountMode;
      if (!account || !this.password) {
        status.report("请输入账号和密码", "error");
        return;
      }
      this.isSubmitting = true;
      status.begin(mode === "register" ? "正在注册账号" : "正在登录并启动游戏", 0);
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
        const savedPassword = this.password;
        this.password = rememberPassword() ? savedPassword : "";
        if (this.rememberAccount) localStorage.setItem("launcher.account", account);
        else localStorage.removeItem("launcher.account");
        if (rememberPassword() && savedPassword) localStorage.setItem("launcher.password", savedPassword);
        else localStorage.removeItem("launcher.password");
        // 旧启动器行为：登录成功即拉起游戏，不再需要二次点击。
        await this.startGame();
        await this.pollGameStatus();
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
