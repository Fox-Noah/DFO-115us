# HUD 90CN 经典风格移植方案（port_plan）
任务：`选图难度界面90CN还原_20261013` / 子任务 `hud-port`　　日期：2026-10-13
⚠️ 本轮**未部署**任何候选到现役 `ImagePacks2` / `Script.pvf`；未改 `DFO.exe`；90CN 只读。

---

## 0. 结论速览

| 方案 | 手段 | 是否需改 EXE | 能还原 | 做不到 | 判定 |
|---|---|---|---|---|---|
| **A1 仅美术·NPK 帧替换** | 把经典帧按索引换进 `2026/HUD.img` | 否 | 几乎无 | 帧序无对应（2026 vs 经典 0 帧内容相同、仅 1 索引巧合同尺寸） | **不可行**（已证） |
| **A2 仅美术·改 xui 图集指向** | 只改 `2026/*.xui` 的 `ImagePack`/帧号 | 否 | 按钮行/经验/疲劳的**外观**（位置不变） | HP/MP 球体排布、技能栏、图标行平铺 | **部分可行**（本次已产出候选） |
| **B′ 美术+布局（不计 EXE）** | 改写 `2026/main.xui`+子 xui 为经典几何；补齐经典图集 | **否** | 主条外形、按钮行位置、技能栏/物品槽/经验/疲劳位置 | EXE 自绘元素（球内数值装配、幸运值/活动图标平铺、informationFolder 展开） | **首选**（分阶段） |
| **B″ 美术+布局（配合 EXE 补丁）** | B′ + 上游两处 .rdata 串补丁 | 是 | 在 B′ 基础上切换默认图集 | 2026 解析器仍按 2026 控件名取件，单改串会取不到控件 | 仅当改用经典解析器时才需要 |
| **C 纯 EXE 补丁** | 只落上游两个同尺寸串补丁 | 是 | 无（布局取件失败） | —— | **不推荐单独使用** |

> **首选 = B′**（在 PVF 侧重建经典布局 + 补齐经典图集，**不碰 EXE**）；A2 作为**可先行、零风险的"美术层"第一步**已产出候选；
> 只有「活动图标平铺成一行」「HP/MP 球内部装配」等 EXE 自绘部分，才需要走 EXE 逆向/补丁。

---

## 1. 立论依据（全部已证，证据见 `atlas_report.md` / `layout_report.md`）

1. EXE 只加载 `UI/HUD/2026/main.xui`（唯一引用点 0x143046561），且经典/2019 顶层 xui 串在 EXE 中**完全不存在** ⇒ 经典布局是死资源。
2. `2026/main.xui` 用 `UIPath` **数据驱动**加载 `center/left/right` 三个子 xui ⇒ **子面板的外观/位置/图集可纯 PVF 改**。
3. 2026 主图集 `Interface2/hud/2026/HUD.img`（v2/103 帧）与 90CN 经典 `Interface2/HUD/HUD.img`（v5/187 帧）
   **0 帧内容相同、仅 1 个索引同尺寸** ⇒ A1（按索引换帧）无法产生经典外观。
4. 115US **缺失** `Interface2/HUD/HUD.img`（全包扫描仅 `oldimageforreplay/...` 命中）⇒ 经典 `hud.xui`/`hud2.xui` 图集断链，
   任何经典路线都必须先补齐该图集。
5. 115US `hud02.img` 与 90CN `hud.img` 129/172 帧逐像素相同 ⇒ `hud02.img` 可作为经典图集的**在役等价物**（备选图集源）。
6. 经典 `hud.xui`/`hud2.xui` 的 115US 版与 90CN 版**近逐行相同**（仅 ScriptVer/ButtonDrawType/imageAutoResize/UseCommonResources/aura 尺寸）⇒ 90CN 经典几何可直接作为目标几何。

---

## 2. 方案 A（仅美术）

### 2.1 A1：对 `2026/HUD.img` 做手术式帧替换 —— **不可行**

- 帧序无对应：2026 与经典 **0 帧内容相同**，`PNG-md5` 全异；仅 index 87（27×27）尺寸巧合相同。
- 跨索引按尺寸反查也只有 24/103 帧能找到同尺寸经典帧，且几乎都是多对多歧义（如 27×27 ↔ cn{37,85,87,115}）。
- ⇒ 按索引「语义替换」不存在可判定的映射；强行替换只会得到错位图。

### 2.2 A2：只改 xui 的图集指向 —— **可行（本次已产出候选）**

思路：**位置/尺寸/结构/控件类型一律不动**，只把「经典等价按钮」的 `ImagePack` 与帧号从 2026 图集改到经典图集。
- 目标图集：`Interface2/HUD/hud.img`（由候选 C1 补齐，见 §6）。
- 目标帧号取 90CN `hud.xui` 的同名控件帧（已证同 ID/同语义）。

**精确替换清单（8 控件 / 30 处属性，均在 `ui/hud/2026/right.xui`）**（自动生成，明细见 `candidate/…CLASSICART.xml` 与下表）：

| 控件 | 属性 | 2026 → 经典 |
|---|---|---|
| `myinfo_button` | ImagePack, Up/Over/Down/Disable/highlight | `…/2026/HUD.img`→`Interface2/HUD/hud.img`；16/16/16/17/16 → **5/6/7/93/98**（addImagePath 同改，addImage* 26→98）|
| `inventory_button` | 同上 | 18/18/18/19 → **8/9/10/94/98** |
| `skill_button` | 同上 | 20/20/20/21 → **14/15/16/96/98** |
| `quest_button` | 同上 | 22/22/22/23 → **11/12/13/95/98** |
| `auction_button` | 同上 | 24/24/24/25 → **17/18/19/97/98** |
| `main_menu` | 同上 | 92/93/94/95 → **68/69/70/71**（addImage 65/65/65/66→98）|
| `cerashop_button` | 同上 | 38/39/40/41 → **72/73/74/75** |
| `exp_toggle_button` | 同上 | 10/11/12/12 → **30/31/32/30** |

**A2 能还原**：按钮行 5 个图标 + 菜单/商城 + 经验开关按钮的**外观（经典图素）**（尺寸按控件 Size 等比缩放）。
**A2 做不到**：位置仍是 2026 坐标；HP/MP 球、技能栏、经验条、疲劳条、活动图标行未动。
**风险评估**：低（只改 8 行、只改图集与帧号；控件 ID/类型/行为绑定不变，EXE 按 ID 绑定，不受影响）。
**回滚**：删除候选 PVF、恢复原 `right.xui`（原条文字节已留档 `candidate/us_ui_hud_2026_right.ORIG.xml`，sha256 `f0b8b3f1…`）。

---

## 3. 方案 B′（**首选**：美术 + 布局，不动 EXE）

### 3.1 为什么不需要 EXE 补丁

`2026/main.xui` → `UIPath` → `center/left/right` 子 xui **全部数据驱动**；EXE 只用两个硬编码串：
① 主入口 `UI/HUD/2026/main.xui`（blob `0x149cf4310`，唯一引用点 `0x143046561`）；② 默认图集 `Interface2/hud/2026/HUD.img`。
解析器 `0x143046470` 只按**控件名**取件，无版本分支 ⇒ **改 `2026/*.xui` 不碰 EXE 成立**（已与 EXE 侧交叉确认，见 `exe-index\HUD_EXE_绘制与补丁方案.md`）。
只要**保留 `main.xui` 的容器名与子 xui 文件名不变**，就能自由改写子 xui 的几何与美术，EXE 侧无需任何字节改动。

### 3.2 实施步骤（分阶段、每阶段可回滚）

1. **补齐经典图集**（候选 C1，已验证）：
   把 90CN `sprite/interface2/hud/hud.img`（v5/187 帧）新增进 115US `sprite_interface2_hud.NPK`。
   → 消除 §1.4 的图集断链；同时使 115US 现有经典 `hud.xui`/`hud2.xui` 资源自洽。
2. **改写中央 `center.xui` / `center_default.xui`**（HP/MP 球位、技能栏）：把 `back`/`hpStartPos`/`mpStartPos`/`skillSlotPanel`
   几何对齐经典（经典球心由 EXE 定，需要用 `hpmp_vessel`/`orbhor*` 的经典帧重建球底）。
   ⚠️ 此步是**风险最高**的一步（球体与数值由 EXE 装配），建议单独一轮 + 实机校准。
3. **改写 `right.xui`**：按钮行 y 位置、经验条、疲劳条 → 经典几何（沿用 A2 的图集指向）。
4. **改写 `left.xui`**：物品槽/快捷槽几何对齐经典。
5. **（可选）`main.xui`**：把 `center/left/right` 的 `Pos/Size` 调到经典主条几何。

### 3.3 B′ 能还原 / 做不到

**能还原**：主条外形与三区布局、按钮行（位置+外观）、技能栏与物品槽的位置与外观、经验条/疲劳条位置与外观、冒险团按钮外观。
**做不到（须转 EXE / 消费者未定位）**：
- ①「活动/系统状态图标**平铺成一行**」——**已与 EXE 侧交叉确认**：控件类型由 xui 标签 `<InfomationButtonFolderBox>` 声明，但它是专用控件类（属性解析 `0x14332a020`、排布 `0x14332d230`，EXE 按 ID `informationFolder` 绑定 vtable）；`widthMaxCount=7` 只是每行上限 ⇒ **改属性/换控件类型都不会变平铺**，须改 EXE 控件类行为。
- ② HP/MP 球的**数值装配与动画**——EXE 侧有落点：2026 球图集选择器 `0x144a7af60`（状态码 0xf/0x14..0x17→帧 1..7）、装配 `0x145215a90`（含经典 `UI/HUD/hpmp_vessel.ani`）；帧选择含硬编码 case、改动成本高 ⇒ **建议仍按 B′ 步骤 2 走 PVF 几何+图集，EXE 不动**。
- ③ 幸运值条：**消费者未定位**——115US 与 90CN **两代 EXE 都没有** `luck_gauge`/`luck_icon` 路径串（EXE 侧交叉确认）。
  **更正**：`etc/techimageindexfile*.etc` **确实登记了**该资源（115US `file.etc` 第1506行 ID **752** → `sprite/interface2/hud/luck_gauge/luck_gauge.img`；`file2.etc` 第89818行 ID **104909**；90CN `file2.etc` 第98026行 ID **109012**）——初版「纯整数表无路径名」**结论无效**（body 为数值引用表、不含明文路径，须先 `decompile`）。
  且该路径在 115US **已能解析**（由 `sprite_interface2_hud_aura_gauge.NPK` 内别名块提供，内容与 90CN 等价）⇒ **资源不缺、无需落盘**，详见 `luck_gauge_落盘结论.md`。
  PVF 侧全量 `ui/**.xui`（5,214 个）**无任何**引用 `luck_gauge`/`luck_icon`（`search ... "ui/" all` = 0）。⇒ 归「**间接引用（ID 表）型**、消费链未闭合」，不是「改一条 EXE 路径」可解。
- ④ 底部标签 `bottabpanel_*` / 顶部 `toptabpanel_*`：PVF 侧资源齐（`ui/hud/` 下 10 条 `.ani/.als`），但**全量 5,214 个 `ui/**.xui` 零引用**（`search "bottabpanel"/"toptabpanel" "ui/" all` 各仅 2 条 `.als` 自命中），两代 EXE 亦无该两串 ⇒ **现役无消费者，疑死资源**。相近串 `HUDTabIcon.img`/`tab_panel`/`tabPanel_%d` 分别是 Raid SpecialGauge 图标、游玩模式页签、账号仓库页签，**不是** HUD 底/顶标签条，勿误引。

**风险**：中。子 xui 与 EXE 绑定（按 ID 取件、按类实例化），改几何一般安全；改**控件类型/增删控件**有取件失败风险 → 遵循「只改属性值，不增删控件」。

---

## 4. 方案 B″ / C（EXE 补丁路线）——评价

上游已备好两处**同尺寸原地重编码**的 `.rdata` 串补丁（未落盘）：

1. `0x149cf4310`：`UI/HUD/2026/main.xui\0` → `UI/HUD/hud.xui\0`（期望字节 `00000f00f54c389a9adb824eef11ad3f345d31cca1e9e4a78f8b8922b85ce325e858`）
2. `0x149cf48c0`：`Interface2/hud/2026/HUD.img\0` → `Interface2/HUD/HUD.img\0`（期望字节 `00001700e94c1f9adddb8a4e790f734946b4fc0b9f55e590c42862fb5112d7f87e6f313e4b653fcf99e2d6745acb3f9ef6ba`）

**评价**：
- 补丁 #1 单独使用**必坏**：0x143046470 解析器按 2026 控件名（`hud`/`drawOrder%i`/`center`/`left`/`right`/`fatigueGauge`/`expBar*`…）取件，
  经典 `hud.xui` 里没有这些名字 ⇒ 取件全部落空，HUD 残缺（多半不崩）。
- 补丁 #2 单独使用会指向 115US 中**不存在的** `Interface2/HUD/HUD.img`（见 §1.4）⇒ 必须与候选 C1 同发。
- ⇒ 若要走 EXE 路线，正确顺序是 **先 C1 补图集 → 再造一份「经典布局 + 2026 控件名占位」的 `hud.xui` 兼容版 → 才落补丁 #1/#2**。
  而这本质上与我们 B′ 的工作量相当，却多了改 EXE 的风险 ⇒ **不推荐**，仅在确认必须复用经典解析器时才考虑。

---

## 5. 风险与回滚

| 风险 | 说明 | 缓解 |
|---|---|---|
| 图集命名/回退 | EXE 串 `Interface2/hud/hud.img` 被公会争霸战/连击燃烧/booster/PvP 引用，但 115US 包内**无该名条目**（疑似运行时回退到 hud02/oldimageforreplay）。新增同名条目可能改变这些子系统的取图 | C1 部署前先**实测**这些子系统；或改新增为 `Interface2/HUD/HUD.img` 的**大小写等价名**（NPK 名大小写敏感，需确认） |
| NPK 偏移顺延 | C1 使 `sprite_interface2_hud.NPK` 索引头增长 264B，**包内全部条目 offset 顺延** | 若有外部 `.idx` 索引，按 `npkindex-sync plan→sync→apply` 同步；本候选未部署故未同步 |
| 子 xui 取件失败 | 改写时增删控件/改类型 → EXE 取不到 | 只改属性值；改动后 `decompile` 回读比对 |
| PVF 占用 | 现役 `Script.pvf` 被本包提权进程占用，无法落盘现役 | 本轮只写 `candidate/`；部署由主线统一执行 |
| 回滚基线 | —— | 原 NPK 原文件 + 原条文字节已留档（见 §6） |

---

## 6. 候选产物（已生成并自检）

全部在 `hud-port/candidate/`，**未部署**。

### 6.1 候选 C1：补齐经典图集 `candidate/sprite_interface2_hud.PLUS_CN_HUDIMG.NPK`

- 生成：`npkutil add-entry 115US/sprite_interface2_hud.NPK sprite/interface2/hud/hud.img <90CN blob> -out …`
  （blob 取自 90CN：`npkutil extract-entry 90CN/sprite_interface2_hud.NPK sprite/interface2/hud/hud.img -out candidate/cn_hud.img.blob`）
- 自检：`npkutil verify` → `hash_ok=true failed_imgs=0`；条目 23→24。
- **非目标改动=0 证明**：对原 23 条目逐条 `hash-entry` 比对，**23/23 EQUAL`**（明细 `_verify/hash_cmp.tsv`）。
- 新增条目证明：`hash-entry` = `40234e1132d6d3993fe96996553610f08fd8ac5a0db2b1be50d9866d1c85d559` == 90CN 源条目哈希。
- 源：115US NPK sha256 `1b5d2c7b…569147`；候选 sha256 `eb0b75fb…c77fe`。

### 6.2 候选 C2：`ui/hud/2026/right.xui` 经典美术层（方案 A2）

- 生成：`python _mk_right_candidate.py`（读 `_raw/ui/hud/2026/right.xui`，只改 §2.2 的 8 行属性，其余逐字符不变）
- 候选 raw（UTF-16LE 块）：`candidate/us_ui_hud_2026_right.CLASSICART.raw`，sha256 `a92f8e96…74373`
- 原条文字节留档：`candidate/us_ui_hud_2026_right.ORIG.xml`，sha256 `f0b8b3f1…be9e4a`
- 落盘验证：`pvfUtility batch-write candidate/batchwrite_manifest.tsv candidate/pvf_out`（`raw` 模式）
  → `verify ok: all 82576 untouched encrypted groups byte-identical`、`1 edited entries match; 500 sampled unedited entries byte-identical (mismatches=0)`
- **回读证明**：从候选 PVF `extract` 回该条目，`cmp` 与候选 raw **完全一致**。
- 候选 PVF：`candidate/pvf_out/Script.pvf`（756,105,996 B），sha256 `f64405c0…461866`

> C1 与 C2 **组合有效**：C2 让按钮行指向经典图集，C1 提供该图集。二者均未部署。

---

## 7. 须转 EXE / 消费者未定位的剩余项（PVF/NPK 无法闭合）

> 本节已按 EXE 侧（`exe-index\HUD_EXE_绘制与补丁方案.md`，exe-resource-indexer）交叉校正。
> **重要更正**：原「幸运值条 / bottabpanel 绘制在 EXE」的推断**不成立**——两代 EXE 都没有对应路径串，不能按「改一条 EXE 路径」排期。
> **二轮更正**：`etc/techimageindexfile*.etc` 的「纯整数表」结论**无效**（body 为数值引用表、不含明文路径）——`decompile` 后**确含资源路径登记**；且幸运值条**资源不缺**。详见 `_verify\luck_tabpanel_probe.md` 与 `luck_gauge_落盘结论.md`。

1. **① 活动/系统状态图标平铺成一行** —— 确认须改 EXE：`InfomationButtonFolderBox` 是专用控件类（属性解析 `0x14332a020`、排布 `0x14332d230`），EXE 按 ID `informationFolder` 绑定 vtable；PVF 只能改位置/上限，**无法展开成平铺行**。
2. **② HP/MP 球体**的数值装配、动画与球环绘制 —— EXE 有落点（球图集选择器 `0x144a7af60`、装配 `0x145215a90`）；但帧选择含硬编码 case，成本高，**建议不动 EXE**，走 B′ 的 PVF 几何+图集。
3. **③ 幸运值条** —— **消费者未定位**（两代 EXE 无 `luck_gauge`/`luck_icon` 路径串；PVF 全量 `ui/**.xui` 无引用）。但 **`etc/techimageindexfile*.etc` 确有其登记**（ID 752 / 104909 / 109012，`decompile` 口径），且 **115US 该路径已能解析、内容与 90CN 等价** ⇒ **资源不缺**（详见 `luck_gauge_落盘结论.md`）。⇒ 缺口在「谁按该槽位取图」，不在资源。
4. **④ 底部/顶部标签条** `bottabpanel_*` / `toptabpanel_*` —— **现役无消费者，疑死资源**：PVF 资源齐（10 条），但全量 5,214 个 `ui/**.xui` **0 引用**（`search "bottabpanel"/"toptabpanel" "ui/" all` 各仅 2 条 `.als` 自命中），EXE 侧四路口径亦全空。相近串 `HUDTabIcon.img`/`tab_panel`/`tabPanel_%d` 是 Raid SpecialGauge 图标 / 游玩模式页签 / 账号仓库页签，**勿误引**。
5. 若坚持复用**经典解析器**（`hud.xui` 直读），则需落 §4 的两个串补丁 **并** 另写兼容布局。

---

## 8. 未闭合

1. `2026/main.xui` 的 `center/left/right` 容器 `Pos/Size` 是否为**屏幕底部锚定**、以及经典 `hud.xui` 坐标系的锚点 → 未实测（需实机校准，属用户实机验收范畴）。
2. 经典 EXE 侧 HP/MP 球、技能栏、经验条的绘制函数与帧号 → 未定位。
3. C1 新增 `sprite/interface2/hud/hud.img` 是否影响公会争霸战/连击燃烧/booster/PvP 的取图 → 未实机验证。
4. A2/B′ 组合的**实机观感**未验证（按项目纪律归用户实机验收）。
5. 幸运值条 / 底部标签条的**间接消费者**未定位（见 §7 第 3/4 条）。已排除「EXE 直接路径串」；**未排除** `TechImageIndexFile*.etc`——该表**确有 lucky 资源登记**（`decompile` 口径），但表只给「槽位号→路径」，**谁按槽位号取图仍未定位**。
6. `techimageindexfile.etc`（115US 独有，ID 1–7972）与 `file1`（ID 1–60000）**ID 区间重叠**、命名空间如何区分未闭合（见 `_verify\luck_tabpanel_probe.md` §5）。
