# DFO.exe 补丁现状扫描

- 目标：DFO.exe
- 文件大小：246480896 B
- PE：PE32+ / ImageBase 0x140000000 / EntryRVA 0x8861010 / SizeOfImage 0xF89F000

| 清单 | 段数 | 已打 | 原版 | 前提不符 |
|---|---|---|---|---|
| 01-怪物HP缩放补丁\patch.json | 1 | 1 | 0 | 0 |
| 02-会话密钥指针补丁\patch.json | 1 | 0 | 0 | 1 |
| 03-死亡表现档位补丁\patch.json | 1 | 1 | 0 | 0 |
| 04-chr加载器去定标补丁\patch.json | 1 | 1 | 0 | 0 |
| 05-数值缩放系数补丁\patch.json | 4 | 1 | 1 | 2 |
| 06-整数常量补丁\patch.json | 1 | 0 | 1 | 0 |
| 07-玩家HPMP刷新去固定膨胀补丁\patch.json | 1 | 1 | 0 | 0 |
| manifest.json | 113 | 109 | 1 | 3 |

- 消费者守卫：211 段，失配 1

## 前提不符的站点

- manifest.json max-hp-short-frame-refresh @ 0x522A120 — 前提不符（当前字节与清单的 before/after 都不匹配）
- manifest.json init-599957a @ 0x599957A — 前提不符（当前字节与清单的 before/after 都不匹配）
- manifest.json text-virtual-size @ 0x2C0 — 前提不符（当前字节与清单的 before/after 都不匹配）
- 02-会话密钥指针补丁\patch.json 02#0 @ 0x52C803E — 前提不符（当前字节与清单的 before/after 都不匹配）
- 05-数值缩放系数补丁\patch.json 05#0 @ 0x9185647 — 前提不符（当前字节与清单的 before/after 都不匹配）
- 05-数值缩放系数补丁\patch.json 05#1 @ 0x9185687 — 前提不符（当前字节与清单的 before/after 都不匹配）
