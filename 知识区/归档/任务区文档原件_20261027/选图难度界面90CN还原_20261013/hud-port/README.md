# hud-port — 主 HUD 90CN 经典还原（美术资源取证 + 移植方案 + 候选产物）

任务：`选图难度界面90CN还原_20261013` 的 HUD 美术/布局子任务。日期 2026-10-13。
**只读**现役 115US 与 90CN；**未部署**任何候选；**未改** `DFO.exe`。

## 交付物（先读这三份）

| 文件 | 内容 |
|---|---|
| [`atlas_report.md`](atlas_report.md) | **图集对照册**：2 代主图集所在 NPK / 帧数 / 变体 / 逐帧尺寸 + 内容(md5) 比对；「语义等价 / 2026 新增 / 缺失」结论表；关键否证：115US **缺** `Interface2/HUD/HUD.img` |
| [`layout_report.md`](layout_report.md) | **布局对照册**：三代 HUD 顶层结构、元素级对照表；**用户核心问题**「主 HUD 上方活动/系统图标行」在经典/2026 两侧的控件级答案 |
| [`port_plan.md`](port_plan.md) | **移植方案**：A1/A2/B′/B″/C 五路评审 + 首选 **B′** + 精确替换清单 + 风险回滚 + 候选产物与验证 |
| [`deploy_plan.md`](deploy_plan.md) | **部署包与回滚**：一次落盘命令序列（NPK→NpkIndex→PVF）、守卫哈希、索引同步三步、回滚、落盘阻塞 |
| [`luck_gauge_落盘结论.md`](luck_gauge_落盘结论.md) | **幸运值条落盘判定**：判定 (i) 路径已被既有组映射；且资源已存在（别名块）⇒ **无需落盘**；附三条拒绝复现与 65 包失配旁证 |

## 候选产物（`candidate/`，均已验证，**未部署**）

| 候选 | 说明 | 校验 |
|---|---|---|
| `sprite_interface2_hud.PLUS_CN_HUDIMG.NPK` | 候选 C1：把 90CN 经典图集 `sprite/interface2/hud/hud.img` 新增进 115US HUD 包 | `verify hash_ok=true failed_imgs=0`；原 23 条目 **23/23 逐字节相同**；新增条目哈希 == 90CN 源 |
| `us_ui_hud_2026_right.CLASSICART.raw` / `.xml` | 候选 C2：`ui/hud/2026/right.xui` 经典美术层（只改 8 行属性） | 非目标行逐字符不变；`batch-write` 报「82576 组未动组逐字节相同」；回读 == 候选 raw |
| `_verify/c2_recheck/` | C2 单独落盘的回读证明（已由 `pvf_merge` 取代） | 回读 == 候选 raw |
| `us_ui_hud_2026_right.ORIG.xml` | C2 回滚基线（原条文字节） | sha256 `f0b8b3f1…` |
| `pvf_merge/Script.pvf` | **合并候选 PVF**（`ui/hud/2026/right.xui` + `worldmap/ui/common/common.xui` 一次写入） | sha256 `18226854e9ceda7312a1b7575517ddf0c381bd7654de364b7e52e4a3af862600`；`sk.dat` unchanged |
| `npindex/NpkIndex.candidate.etc` | **索引同步候选**（目标包 23 条 offset +264，新增 1 条未映射） | sha256 `befa98d0…`；`sync_plan.json` 逐字段清单 |
| `rollback/` | PVF 回滚原文 + `rollback_manifest.tsv`（自包含） | sha256 == 现役原条目 |

> **一次落盘包 → 见 [`deploy_plan.md`](deploy_plan.md)**：NPK → NpkIndex → PVF 的命令序列、守卫哈希、回滚。

## 证据与可重放脚本

- `_indexmeta-115us.ndjson` / `_indexmeta-90cn.ndjson`：两代全包条目索引（`npkutil indexmeta`）。
- `_imginfo/*.json`：各图集 `imginfo -json`。
- `_frames/{cn_hud,us_hud02,us2026_hud}/frame_*.png`：逐帧导出（187 / 172 / 103）。
- `atlas_frames_cn_vs_us.tsv`：逐帧对照表。
- `xui/*.xml`：两代 HUD 全部 xui 文本（`decompile` + `_decode_xui.py` 解码 UTF-16LE）。
- `_raw/ui/hud/2026/right.xui`：候选用原始条目字节。
- `_verify/hash_cmp.tsv`：C1 非目标条目哈希比对明细。
- `_verify/npindex_verify_live.json`：现役 NpkIndex `verify` 输出。
- `_verify/luck_tabpanel_probe.md`：**未定位项取证**（幸运值条 / bottabpanel 的 PVF 侧尝试闭合，结果未闭合）；脚本 `_etc_scan.py`。
- 脚本：`_atlas_cmp.py`、`_atlas_diff.py`、`_decode_xui.py`、`_decompile.sh`、`_mk_right_candidate.py`、`_etc_scan.py`。

> **EXE 侧交叉校正**（exe-resource-indexer）：`port_plan.md` §7 与 `layout_report.md` §1.1(b)/§3.2/§4.3 已把「幸运值条 / bottabpanel **绘制在 EXE**」更正为「**消费者未定位 / 疑死资源**」，并补上 HP/MP 球与 `InfomationButtonFolderBox` 的 EXE 落点证据。
> **二轮更正（ID 表假阴性）**：`etc/techimageindexfile*.etc` 的条目 body 是**数值引用表**（逐行 `[u8][u16 id][u8][u16 tag][u32 payload]`），`payload` 为「被解析成资源路径的引用」，**body 不含明文路径** ⇒ 在其上 grep 文本必然 0 命中，我据此得出的结论**撤回**。`decompile` 后该表**确含资源路径登记**（幸运值条：115US ID 752 / 104909、90CN ID 109012）。旧脚本 `_etc_scan.py`/`_etc_idtable_cmp.py`/`_etc_hashprobe.py` **已作废**，改用 `_etc_idtable_cmp2.py`（对 decompile 文本比对）。详见 `_verify\luck_tabpanel_probe.md`。
> **新增决定性结论**：全量 5,214 个 `ui/**.xui` **零引用** `bottabpanel`/`toptabpanel`/`luck_gauge`/`luck_icon` ⇒ bottabpanel/toptabpanel **现役无消费者（疑死资源）**；幸运值条**资源不缺**（已解析到别名块）⇒ **无需落盘**（见 [`luck_gauge_落盘结论.md`](luck_gauge_落盘结论.md)）。

## 一句话结论

EXE 硬编码只认 `UI/HUD/2026/main.xui` + 图集 `Interface2/hud/2026/HUD.img`，且经典/2019 顶层 xui 串在 EXE 中不存在；
但 `2026/main.xui` 的子面板是 **`UIPath` 数据驱动**的 ⇒ **首选方案 B′：在 PVF 侧把 2026 子 xui 改写成经典几何 + 补齐经典图集，无需动 EXE**。
唯「活动/系统图标平铺成一行」「HP/MP 球内部装配」等 EXE 自绘部分才必须转 EXE 逆向。
