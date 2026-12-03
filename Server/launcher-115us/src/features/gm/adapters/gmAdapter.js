import { invoke, isTauri } from "@tauri-apps/api/core";

const adapters = {
  "115us": {
    connect(directory) {
      return invoke("gm_connect", { directory });
    },
    request(operation, query, body) {
      return invoke("gm_request", {
        operation,
        query: Object.fromEntries(Object.entries(query).map(([key, value]) => [key, String(value)])),
        body,
      });
    },
  },
};

export function getGmAdapter(version) {
  if (!isTauri()) throw new Error("请在桌面启动器中打开 GM 工具");
  const adapter = adapters[version];
  if (!adapter) throw new Error("当前客户端版本尚未接入 GM 工具");
  return adapter;
}
