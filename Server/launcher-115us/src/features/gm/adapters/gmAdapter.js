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

// 版本能力表：point 字段和角色进阶接口的可用性按版本区分，不靠运行时猜测。
// 115US 的 technique_points 是 VP 余额；90 系同名字段是 TP，没有 VP。
const capabilities = {
  "115us": { sp: true, tp: false, vp: true, advancement: true, slots: true },
  "90cn": { sp: true, tp: true, vp: false, advancement: true, slots: true },
};

export function getGmCapabilities(version) {
  return capabilities[version] ?? { sp: false, tp: false, vp: false, advancement: false, slots: false };
}

export function getGmAdapter(version) {
  if (!isTauri()) throw new Error("请在桌面启动器中打开 GM 工具");
  const adapter = adapters[version];
  if (!adapter) throw new Error("当前客户端版本尚未接入 GM 工具");
  return adapter;
}
