import { defineStore } from "pinia";
import { mockAccounts } from "../data/mockTargets.js";

export const useGmTargetStore = defineStore("gmTarget", {
  state: () => ({
    accountId: mockAccounts[0]?.id ?? "",
    characterId: mockAccounts[0]?.characters[0]?.id ?? "",
  }),
  getters: {
    accounts: () => mockAccounts,
    account: (state) => mockAccounts.find(({ id }) => id === state.accountId),
    characters() {
      return this.account?.characters ?? [];
    },
    character() {
      return this.characters.find(({ id }) => id === this.characterId);
    },
  },
  actions: {
    selectAccount(id) {
      const account = this.accounts.find((item) => item.id === id);
      if (!account) return;
      this.accountId = account.id;
      this.characterId = account.characters[0]?.id ?? "";
    },
    selectCharacter(id) {
      if (this.characters.some((item) => item.id === id)) this.characterId = id;
    },
  },
});
