import { defineStore } from "pinia";

export const useStatusStore = defineStore("status", {
  state: () => ({
    latest: { message: "就绪", kind: "info" },
    operation: null,
  }),
  actions: {
    report(message, kind = "info") {
      this.latest = { message, kind };
    },
    begin(message, progress = null) {
      this.operation = { message, progress };
    },
    setProgress(progress) {
      if (this.operation) this.operation.progress = progress;
    },
    finish(message, kind) {
      this.report(message, kind);
      this.operation = null;
    },
  },
});
