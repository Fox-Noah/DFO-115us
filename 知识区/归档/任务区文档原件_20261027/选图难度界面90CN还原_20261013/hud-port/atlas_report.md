# HUD 图集对照册（atlas_report）
任务：`选图难度界面90CN还原_20261013` / 子任务 `hud-port`
日期：2026-10-13　样本：
- 115US `.\`（现役）
- 90CN 参照 `D:\Game\DNF\90-CNC\`（只读）

工具：`npkutil`（`D:\Game\DNF\通用工具区\NPK工具\npkutil\npkutil.exe`）
证据文件（本目录）：`_indexmeta-115us.ndjson`、`_indexmeta-90cn.ndjson`、`_imginfo/*.json`、`_frames/*/frame_*.png`、`atlas_frames_cn_vs_us.tsv`、脚本 `_atlas_cmp.py` / `_atlas_diff.py`

结论按 **已证 / 推断 / 未闭合** 分层，每条带证据。

---

## 0. 一句话

**115US 现役主 HUD 的图集是 `Interface2/hud/2026/HUD.img`（v2、103 帧，全新世代，与经典 0 帧内容相同）；
90CN 经典 HUD 的图集是 `Interface2/HUD/HUD.img`（v5、187 帧）。该经典图集在 115US 里 _不存在_（包内只有同名备用 `oldimageforreplay` 版本），
且 115US 已有的经典图集位 `Interface2/hud/hud02.img` 与 90CN 经典图集有 129/172 帧逐像素相同、43 帧内容不同、另有 15 帧 90CN 独有。**

---

## 1. 图集与所在 NPK 包（已证）

`npkutil list` / `indexmeta` 全量扫描两代 `ImagePacks2`（115US 14,490 个包记录 / 90CN 5,893 个包记录），定位 `interface2/hud/**` 下所有 `.img`：

| 图集（工程路径） | 115US 所在 NPK | 115US 状态 | 90CN 所在 NPK | 90CN 状态 |
|---|---|---|---|---|
| `Interface2/hud/2026/HUD.img` | `sprite_interface2_hud_2026.NPK` 条目 6，off=359902，size=280538 | 现役主 HUD 图集 | — | **无（90CN 无 2026 世代）** |
| `Interface2/HUD/HUD.img`（经典） | **不存在** | **缺失** | `sprite_interface2_hud.NPK` 条目 4，off=304757，size=509866 | 存在 |
| `Interface2/HUD/HUD.img`（回放备用 Copies） | `sprite_oldimageforreplay_interface2_hud.NPK` 条目 2（路径 `sprite/oldimageforreplay/interface2/hud/hud.img`，off=203782，size=571777） | 存在（路径不同，非 HUD 查找路径） | — | 无 |
| `Interface2/hud/hud02.img` | `sprite_interface2_hud.NPK` 条目 4，off=617806，size=468147 | 存在 | `sprite_interface2_hud.NPK` 条目 5，off=814623，size=484266 | 存在 |

复现命令：
```bash
npkutil list    "./ImagePacks2/sprite_interface2_hud_2026.NPK"
npkutil list    "./ImagePacks2/sprite_interface2_hud.NPK"
npkutil list    "D:/Game/DNF/90-CNC/ImagePacks2/sprite_interface2_hud.NPK"
npkutil imginfo "…/sprite_interface2_hud.NPK" "sprite/interface2/hud/hud.img" -json
```

### 1.1 关键否证：`Interface2/HUD/HUD.img` 在 115US 全包缺失

对 115US 全量 `indexmeta`（14,490 条记录）按 hex 名 `…696e74657266616365322f6875642f6875642e696d67`（`interface2/hud/hud.img`）扫描：

- 命中 **仅 1 条**：`sprite/oldimageforreplay/interface2/hud/hud.img`（备用回放包，路径前缀 `oldimageforreplay/`，非 HUD 运行期查找路径）。
- `sprite/interface2/hud/hud.img` **0 命中**。

⇒ 115US 的经典 `ui/hud/hud.xui` / `hud2.xui` 所引用的 `interface2/HUD/HUD.img` **在现役资源里找不到**（资源侧本身就断链）。
这与 EXE 侧「经典 HUD 无消费者」是**两处独立断链**，必须同时补齐才谈得上「经典 HUD 复活」。

---

## 2. 帧级概览（已证）

`npkutil imginfo -json`（原始 JSON 见 `_imginfo/`）：

| 图集 | version | variant | frame_count | dds_count | 条目字节 |
|---|---|---|---|---|---|
| 115US `interface2/hud/2026/HUD.img` | 2 | standard | **103** | 0 | 280,538 |
| 90CN `interface2/hud/hud.img` | 5 | rot90 | **187** | 2 | 509,866 |
| 115US `interface2/hud/hud02.img` | 5 | rot90 | **172** | 2 | 468,147 |
| 90CN `interface2/hud/hud02.img` | 5 | rot90 | 169 | 2 | 484,266 |
| 115US `oldimageforreplay/…/hud.img` | 2 | standard | 266 | 0 | 571,777 |

115US 2026 主图集逐帧尺寸已落表（`_imginfo/us2026_hud.json` / `atlas_frames_cn_vs_us.tsv`）：
最大帧 55 = 1067×600（全屏底图）、54 = 800×65、53 = 572×27、51 = 310×42、2 = 378×86（主条底）、13–33 = 17×17~28×28 的按钮/槽位小图。

---

## 3. 逐帧几何 + 内容（PNG md5）比对（已证）

比对方法：两代图集均用 `npkutil dump … -outdir` 导出全部帧为 PNG，逐帧 `md5sum`；几何取 `imginfo` 的 `w/h`。
明细表：**`atlas_frames_cn_vs_us.tsv`**（188 行，列：index / cn / us_hud02 / us2026 的尺寸与 md5 / semantics）。
脚本：`_atlas_cmp.py`、`_atlas_diff.py`。

### 3.1 90CN `hud.img`(187) ↔ 115US `hud02.img`(172)

| 指标 | 值 |
|---|---|
| 索引对位总数 | 187 |
| 尺寸相同 | 163 |
| **PNG-md5 相同（逐像素等价）** | **129** |
| 内容不同 | 43 |
| **仅 90CN 有（115US 缺）** | **15**（index 172–186） |
| 仅 115US 有 | 0 |
| 1×1 空占位帧 | 0（两代均无） |

- **语义等价帧（可直接互认）**：129 帧逐像素相同，含按钮族 5–19（24×29）、54×29 族 68–75、15×32 族 52–59、12×13 族 30–32 等。
- **内容不同的 43 帧**（尺寸多相同，内容是本地化/世代差异），典型：
  `0`(820×81 顶条)、`1`/`2`/`64`(56×56 球图)、`21`(81×2 线)、`68`–`75`(54×29 按钮面)、`82`(800×24)、`88`–`91`(40×40 球环)、`97`/`98`(高亮)、`111`–`114`、`142`(1067×600 底图)、`163`–`166`。完整清单见 TSV。
- **仅 90CN 有的 15 帧**（115US hud02 无对应索引）：172(27×31)、173(62×63)、174(38×37)、175(35×35)、176(18×18)、177–185(8×8 ×9)、186(9×22)。这些是 90CN 经典 HUD 的尾部小图标/角标帧，**115US 侧被裁掉**。

> **对「被置 1×1」的更正**：本任务实测，`hud.img` / `hud02.img` **都没有 1×1 空占位帧**。
> 「1×1 占位」在本任务范围内**未观测到**；如后续在别的图集（`menu_icon*` / `advhud`）发现，另行登记。

### 3.2 90CN `hud.img`(187) ↔ 115US `2026/HUD.img`(103)

| 指标 | 值 |
|---|---|
| 索引对位总数 | 187 |
| 尺寸相同 | **1**（index 87，27×27） |
| PNG-md5 相同 | **0** |
| 内容不同 | 103 |

⇒ **2026 主图集是全新一套帧序**（与经典仅 1 个索引巧合同尺寸、0 帧内容相同）。
**2026 的 103 帧全部为「2026 新增」，不存在与经典可互认的同索引帧。**

### 3.3 跨索引「按尺寸」反查（推断，用于评估纯美术替换的可行性）

对 2026 每帧在 90CN 经典图集里按「同宽高」反查候选（`_atlas_diff.py` 输出）：
仅 24 个 2026 帧能找到同尺寸经典帧，且**几乎全部是多对多语义歧义**（例：2026[31/32/34/87] 27×27 ↔ cn[37,85,87,115] 四个候选；2026[92..95] 23×23 ↔ cn[48,67,146]）。
→ **结论：无法仅凭索引或尺寸把经典图集帧「语义对齐」到 2026 帧序上**。方案 A 的「按语义索引换帧」不成立（详见 `port_plan.md` §2.1）。

---

## 4. 推断

1. `Interface2/hud/hud02.img`（115US）与 90CN `hud.img` 高度同源：129 帧逐像素一致 + 尺寸族完全一致 ⇒ 二者是同一经典图集谱系的相邻版本；90CN `hud.img` 是更早/更全的一支。
2. 115US 把经典图集位从 `hud.img` 更名为/演化为 `hud02.img`，并**未在 `sprite_interface2_hud.NPK` 内保留 `hud.img` 名**；但 115US 的经典 `hud.xui`/`hud2.xui` 仍引用旧名 `interface2/HUD/hud.img` ⇒ 这两份经典 xui 在 115US 是「布局在、图集断」的双重死资源。

---

## 5. 未闭合

1. 90CN `hud.img` 独有 15 帧（172–186）与 43 处内容异帧的**具体控件语义**未逐帧归属（需按经典 `hud.xui`/`hud2.xui` 的 imageIndex 反查；本轮未做逐控件映射）。
2. `sprite_interface2_hud.NPK` 内是否还有「别处引用 `hud.img`」的子系统（EXE 侧公会争霸战/连击燃烧/booster/PvP 引用的是串 `Interface2/hud/hud.img`，但那份串在 NPK 内无同名条目 ⇒ 运行时是否回退到 `oldimageforreplay`/`hud02`，需实测）。见 `port_plan.md` §5 风险。
3. 1×1 占位帧的普查未覆盖全部 HUD 家族图集（本轮覆盖 `hud.img`/`hud02.img`/`2026/HUD.img`；`menu_icon*`、`advhud`、`hud_alert`、`hudtabicon` 仅取帧数与版本，未逐帧 md5）。

---

## 6. 证据索引（本目录）

- `_indexmeta-115us.ndjson` / `_indexmeta-90cn.ndjson`：两代全包条目索引（name_hex）。
- `_imginfo/*.json`：各图集 `imginfo -json` 原始输出。
- `_frames/cn_hud/`（187 PNG）、`_frames/us_hud02/`（172 PNG）、`_frames/us2026_hud/`（103 PNG）：逐帧导出。
- `atlas_frames_cn_vs_us.tsv`：逐帧对照表（尺寸 + md5 + 语义判定）。
- `_atlas_cmp.py` / `_atlas_diff.py`：可重放脚本。
