import { defineStore } from "pinia";
import { getGmAdapter } from "../adapters/gmAdapter.js";
import { useStatusStore } from "../../../shared/stores/useStatusStore.js";

export const useGmTargetStore = defineStore("gmTarget", {
  state: () => ({
    version: "115us",
    phase: "idle",
    error: "",
    directory: "",
    accounts: [],
    characters: [],
    accountId: "",
    characterId: "",
    generation: 0,
    accountGeneration: 0,
    charactersBusy: false,
  }),
  getters: {
    ready: (state) => state.phase === "ready",
    account: (state) => state.accounts.find(({ id }) => String(id) === state.accountId),
    character: (state) => state.characters.find(({ id }) => String(id) === state.characterId),
    targetQuery: (state) => ({ account: state.accountId, character: state.characterId }),
  },
  actions: {
    request(operation, query = {}, body = null) {
      return getGmAdapter(this.version).request(operation, query, body);
    },
    async connect(force = false) {
      const directory = localStorage.getItem("launcher.gameDirectory") ?? "";
      if (this.phase === "connecting" || (!force && this.ready && this.directory === directory)) return;
      const generation = ++this.generation;
      this.accountGeneration++;
      this.$patch({ phase: "connecting", error: "", directory, accounts: [], characters: [], accountId: "", characterId: "", charactersBusy: false });
      const status = useStatusStore();
      status.report("正在准备 115US GM 后台");
      try {
        await getGmAdapter(this.version).connect(directory);
        const result = await this.request("overview");
        if (generation !== this.generation) return;
        this.accounts = (result.accounts ?? []).map((account) => ({ ...account, name: account.username }));
        this.phase = "ready";
        status.report("115US GM 后台已就绪", "success");
        if (this.accounts.length) await this.selectAccount(this.accounts[0].id);
      } catch (error) {
        if (generation !== this.generation) return;
        this.error = error instanceof Error ? error.message : String(error);
        this.phase = "error";
        status.report(this.error, "error");
      }
    },
    async selectAccount(id, preferredCharacter = "") {
      const account = this.accounts.find((entry) => String(entry.id) === String(id));
      if (!account) return;
      const request = ++this.accountGeneration;
      this.$patch({ accountId: String(account.id), characterId: "", characters: [], charactersBusy: true });
      const status = useStatusStore();
      try {
        const result = await this.request("characters", { account: this.accountId });
        if (request !== this.accountGeneration) return;
        this.characters = result.characters ?? [];
        this.characterId = this.characters.some(({ id: character }) => String(character) === preferredCharacter)
          ? preferredCharacter
          : this.characters.length ? String(this.characters[0].id) : "";
        status.report(this.character ? "已选择 " + account.name + " · " + this.character.name : "该账号没有角色", "success");
      } catch (error) {
        if (request === this.accountGeneration) status.report(String(error), "error");
      } finally {
        if (request === this.accountGeneration) this.charactersBusy = false;
      }
    },
    selectCharacter(id) {
      if (this.characters.some((entry) => String(entry.id) === String(id))) this.characterId = String(id);
    },
  },
});
