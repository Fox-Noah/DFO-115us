import { defineStore } from "pinia";

const databaseName = "dnf115us-launcher";
const storeName = "wallpapers";
const activeWallpaperId = "active";

function openDatabase() {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(databaseName, 1);
    request.onupgradeneeded = () => {
      const database = request.result;
      if (!database.objectStoreNames.contains(storeName)) {
        database.createObjectStore(storeName, { keyPath: "id" });
      }
    };
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error("壁纸存储不可用"));
  });
}

export const useAppearanceStore = defineStore("appearance", {
  state: () => ({
    wallpaperUrl: "",
    wallpaperKind: "",
    wallpaperName: "",
    isRestoring: false,
  }),
  actions: {
    async restoreWallpaper() {
      if (this.isRestoring) return;
      this.isRestoring = true;
      try {
        const database = await openDatabase();
        const saved = await new Promise((resolve, reject) => {
          const request = database.transaction(storeName, "readonly").objectStore(storeName).get(activeWallpaperId);
          request.onsuccess = () => resolve(request.result);
          request.onerror = () => reject(request.error);
        });
        database.close();
        if (this.wallpaperUrl) URL.revokeObjectURL(this.wallpaperUrl);
        this.wallpaperUrl = saved?.blob ? URL.createObjectURL(saved.blob) : "";
        this.wallpaperKind = saved?.kind ?? "";
        this.wallpaperName = saved?.name ?? "";
      } catch {
        this.wallpaperUrl = "";
      } finally {
        this.isRestoring = false;
      }
    },
    async saveWallpaper(file) {
      const kind = file.type.startsWith("video/") ? "video" : file.type.startsWith("image/") ? "image" : "";
      if (!kind) throw new Error("请选择图片、MP4 或 WebM 视频");

      const database = await openDatabase();
      await new Promise((resolve, reject) => {
        const transaction = database.transaction(storeName, "readwrite");
        transaction.objectStore(storeName).put({
          id: activeWallpaperId,
          blob: file,
          kind,
          name: file.name,
        });
        transaction.oncomplete = () => resolve();
        transaction.onerror = () => reject(transaction.error ?? new Error("壁纸保存失败"));
        transaction.onabort = () => reject(transaction.error ?? new Error("壁纸保存失败"));
      }).finally(() => database.close());

      if (this.wallpaperUrl) URL.revokeObjectURL(this.wallpaperUrl);
      this.wallpaperUrl = URL.createObjectURL(file);
      this.wallpaperKind = kind;
      this.wallpaperName = file.name;
      localStorage.setItem("launcher.wallpaperRevision", crypto.randomUUID());
    },
    async clearWallpaper() {
      const database = await openDatabase();
      await new Promise((resolve, reject) => {
        const transaction = database.transaction(storeName, "readwrite");
        transaction.objectStore(storeName).delete(activeWallpaperId);
        transaction.oncomplete = () => resolve();
        transaction.onerror = () => reject(transaction.error ?? new Error("壁纸移除失败"));
        transaction.onabort = () => reject(transaction.error ?? new Error("壁纸移除失败"));
      }).finally(() => database.close());

      if (this.wallpaperUrl) URL.revokeObjectURL(this.wallpaperUrl);
      this.wallpaperUrl = "";
      this.wallpaperKind = "";
      this.wallpaperName = "";
      localStorage.setItem("launcher.wallpaperRevision", crypto.randomUUID());
    },
  },
});
