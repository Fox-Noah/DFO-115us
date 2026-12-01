# 中央主 HUD 90CN 复原方案（EXE / PVF / NPK 三域）

任务：`选图难度界面90CN还原_20261013` / 子任务 `center-hud`（hud90-mechanism）
日期：2026-10-13
配套：`中央主HUD_机制对比.md`（问题 1–4 的答案与证据）

> 本文件只出**方案与候选**；**未改**现役 EXE / `Script.pvf` / `ImagePacks2`，**未部署**。
> 所有 VA 均指 115US `DFO.exe`（ImageBase `0x140000000`）；文件偏移 = VA − `0x140000000`（`.rdata`/`.text` 的 vaddr==raw 段内成立）。
> 候选字节在 `candidate\`；脚本 `_mk_menu_candidates.py` 可重放。

---

## 0. 方案总览

| 编号 | 方案 | 手段 | 域 | 能否还原中央主 HUD | 判定 |
|---|---|---|---|---|---|
| **M1** | 2026 子 xui 重排为经典几何 + 用现役经典图集 | 只改 `ui/hud/2026/*.xui` | PVF | 主条外形、按钮行、技能栏/物品槽/经验/疲劳的**位置与外观** | **最小可行（首选）** |
| **M2** | M1 + 底部主菜单窗切回 Ver2 | 改 xui + 1 处等长路径字节 | PVF+EXE | M1 + 底部菜单图标组 | **推荐叠加** |
| **M3** | M2 + 补 90CN `hud02.img`/`hpmp_vessel.img` | 改 NPK | PVF+EXE+NPK | M2 + 更贴近 90CN 的球体/底条美术 | 彻底，但**有跨子系统风险** |
| **M4** | 把 `2026/main.xui` 路径直接补丁成经典 xui | 2 处 .rdata 串补丁 | EXE | 无（解析器取件全空） | **不可行（必坏）** |
| **M5** | 让活动图标「平铺成一行」 | 改 `InfomationButtonFolderBox` 类行为 | EXE | 该项需 **重写控件类** | **无单点补丁；建议缓做** |
| **M6** | 复用经典解析器（写新布局解析器） | 改 EXE 代码洞 | EXE | 等价 M1 但多改 EXE | 不推荐 |

> **结论：首选 M1（纯 PVF，零风险）**，叠加 M2 的等长路径补丁（1 字符）；M3 视美术验收决定；M5 单独立项。

---

## 1. EXE 域（逐项精确落点）

### 1.1 底部主菜单窗：`MainMenuWindowVer3.xui` → `MainMenuWindowVer2.xui`（**等长，可原地覆盖**）

- **为什么能改**：字符串只差 1 个字符（`3`→`2`），加密后**物理长度不变**（30 字符，n=60B，占用 64B），可直接原地覆盖，**不需要新增代码洞**。
- 目标文件确实存在：115US `Script.pvf` 有 `ui/hud/mainmenuwindowver2.xui`（46,754B，type=3，ScriptVer 1.1）。

| 项 | 值 |
|---|---|
| 目标 blob VA | `0x14B0BDF20`（.rdata） |
| 引用点 | `0x1467654E7`（唯一） |
| 文件偏移 | `foff = 0xB0BDF20` |
| 原串 | `UI/HUD/MainMenuWindowVer3.xui\0`（30 字符） |
| 新串 | `UI/HUD/MainMenuWindowVer2.xui\0`（30 字符） |
| 物理长度 | 原 64B → 新 64B（**等长**） |
| 原始字节(64B) | `00544a2aa14c389a4ef0564f5b280269e8dbd81049169cf05774ac62109a6fca45031f512cc9510400880ad57791990c12af18b89d2e04127d7d48a7dac49ba5` |
| **期望字节(64B)** | `00001e00f54c389a9adb824eef11ad3f345d14ccb5e90ca7e38b1c1c44588583f1b02ecf9870a3bfdccb82a4db22fa62ae882c6b68aaaef520ec4415492a1624` |
| 回验 | 同算法解出 `UI/HUD/MainMenuWindowVer2.xui\0` ✅（`_mk_menu_candidates.py` 自动校验） |

**同批（需先补 PVF 条目才可用）**：

| 目标 blob VA | foff | 原串 → 新串 | 前置条件 |
|---|---|---|---|
| `0x14977F840` | `0x977F840` | `UI/HUD/MainMenuIconVer3.xui` → `MainMenuIconVer2.xui` | **115US PVF 无 `mainmenuiconver2.xui`** ⇒ 必须先新增该条目 |
| `0x14977FA20` | `0x977FA20` | `UI/HUD/MainMenuNewTagVer3.xui` → `MainMenuNewTagVer2.xui` | 同上，115US PVF 无 `mainmenunewtagver2.xui` |
| `0x14977F840` | `0x977F840` | 同上（期望字节 `00001c00f54c389a9adb824eef11ad3f345d14ccb5e90ca7e38b1c1c44588583f1b030cf9270d0bfdccb2aa15921cc891b2e5607315c9f0406b66a92`） | — |
| `0x14977FA20` | `0x977FA20` | 同上（期望字节 `00001e00f54c389a9adb824eef11ad3f345d14ccb5e90ca7e38b1c1c44588583f1b037cf9470b3bfe0cbdea2c7211ed9a246c49a6c6b3a5a2c6ce7964da9d17a`） | — |

> ⚠️ **重要限定（避免与「90CN 还原」混淆）**：115US 的 `mainmenuwindowver2.xui` 是 **115US 自己的旧版**（46,754B，ScriptVer 1.1），**不是 90CN 的**（90CN 为 18,660B XML，引用 `Interface2/hud/Menu_iconVer2_cn.img`）。所以 1.1 的补丁是「切回本代旧菜单」，**要得到 90CN 观感需同时把 90CN 的 `mainmenuwindowver2.xui` 内容写入 PVF**（PVF 域，见 §2.5），并解决其 `Menu_iconVer2_cn.img` 缺失（NPK 域，见 §3.8）。
>
> 仅当**同时**做 §2.5 + §3.8 时，1.1 的补丁才产「90CN 底栏」；否则只产「本代旧底栏」。**判定：推断（需实机对比）。**

### 1.2 球体图集串（可选，仅当球体外观与 90CN 明显不同时）

- 球体元件代码**在役**（`0x145215A90` 加载经典 `UI/HUD/hpmp_vessel.ani`，且该 ANI 存在于 115US PVF）。
- 但同一函数也加载 `Interface2/HUD/2026/HPMP_vessel.img`（`0x14521739B`；blob 串见 `xorstr_current.txt`），球体实际取用哪套**未逐路径闭环**（对比册 §6.2）。
- 若要强制经典图集：候选点是 `0x14521739B` 处的路径串**等长重编码**（`Interface2/HUD/2026/HPMP_vessel.img` → 等长同目录名，或指向 `Interface2/hud/hpmp_vessel.img` 但**长度不同需另找空间**）。
- **判定：未闭合，不建议先做**；先按 M1 走 PVF 定位，实机看球体差异再决定。

### 1.3 活动/状态图标「平铺成一行」（M5）——**无干净单点补丁**

- 现象：115US 用 `InfomationButtonFolderBox`（类名 blob `0x14A6C9CD8`，类型注册桩 `0x144FEFDA0` → `0x144FEFDF1`）把最多 7 个图标**折叠**成一个按钮；90CN **无该类**（0 命中），其图标行由 EXE 平铺绘制。
- 关键点（已证）：`widthMaxCount`（默认 7，属性解析 `0x14332A020` 的 `mov r8d,7`@`0x14332A201`）只是**每行上限**，把它改大**不会**展开；折叠/排布逻辑在 `0x14332D230`（调 `getSortedButtonList` `0x14332B5D0`），且 EXE 按 ID `informationFolder` 绑 vtable。
- ⇒ **要做到 90CN 的「平铺一行」，必须重写该控件类的排布行为**（等价于换一个绘制实现），**不是一条 jump/常量补丁能完成**。
- 可探索点（**未验证，非交付候选**）：`0x14332A201` 默认值、`0x14332D230` 的项类型分支（`.pdata [0x14332D230,0x14332DB26)`）。收益低、风险高。
- **建议**：M5 单独立项；在 M1 阶段可先**把 `informationFolder` 用 `Pos` 移到主 HUD 上方**（PVF 可做，位置改了但仍是折叠按钮），作为过渡。

### 1.4 明确**不建议**的 EXE 补丁

| 补丁 | 位置 | 为何不建议 |
|---|---|---|
| `UI/HUD/2026/main.xui` → 经典 xui | blob `0x149CF4310`，foff `0x9CF4310` | 2026 解析器 `0x143046470` 按 2026 容器名（`hud`/`center`/`left`/`right`/`drawOrder%i`）取件；经典 `hud2.xui` 是平铺控件，无这些名字 ⇒ **取件全空、HUD 残缺**。且经典布局实为 `hud2.xui` 而非 `hud.xui` |
| `Interface2/hud/2026/HUD.img` → `Interface2/HUD/HUD.img` | blob `0x149CF48C0`，foff `0x9CF48C0` | 主图集换代后，2026 xui 里的所有 `imageIndex` 语义全错（2026 与经典 **0 帧内容相同**，仅 1 个索引巧合同尺寸） |

---

## 2. PVF 域（**核心路线 M1**）

### 2.1 原则（已证可行性）

1. `2026/main.xui` 用 `UIPath` 数据驱动加载 `center/left/right` 等子 xui ⇒ **子面板的几何/图集全可改**。
2. EXE 解析器**按控件名取件**（81 名，见对比册 §2.2），与控件所在的容器无关 ⇒ **可以在容器之间搬运控件，只要保留全部 2026 控件名**。
3. 因此：**保留 2026 控件名与层级，改 `Pos/Size/ImagePack/imageIndex`**，即可让 2026 解析器装配出经典外观。这是 team-lead 问题 4 所指「替代方案」的正式形态。
4. 铁律（沿用上游）：**只改属性值，不增删控件、不改控件类型**（EXE 按 ID/类型取件）；改完必须 `decompile` 回读比对。

### 2.2 目标几何来源

- 90CN 现役布局 `ui/hud/hud2.xui` 的控件坐标（对比册 §1.2）即**目标几何**。
- 经典与 2026 都是 **800 宽、底部锚定**的 HUD 条（经典按钮行 x=274…528；2026 `hud` 覆盖 x=0…800），**坐标空间量级一致**，可按经典坐标直接落位。
- ⚠️ 两代的「根锚点 y」是否有整体偏移**未实测**（上游 `port_plan.md` §8.1 同项未闭合）⇒ 落位后需**实机微调 y**。

### 2.3 逐文件落点

#### (a) `ui/hud/2026/main.xui`（容器框架）

目的：让三区覆盖经典布局区域，坐标可直接用 `hud2.xui` 的值。

| 容器 | 现役 | 建议改为 | 依据 |
|---|---|---|---|
| `center` | `Pos=208,-13` `Size=385,89` | `Pos=0,0` `Size=800,97`（覆盖整条，作为主坐标系） | 经典主条宽 800 |
| `left` | `Size=210,76` | `Pos=0,0` `Size=0,0`（保留空容器，仅满足解析器取件名） | 减少坐标换算 |
| `right` | `Pos=572,0` `Size=228,76` | `Pos=0,0` `Size=0,0`（同上） | 同上 |

> 保留 `hud`/`drawOrder0..4` 及三个容器**名字不变**（解析器要）。控件全部下沉到 `center.xui`（或按需分配）；`left.xui`/`right.xui` 保留为**空 CONTROL**（必须仍可加载，故不能删条目）。

#### (b) `ui/hud/2026/center.xui` —— 经典「中央块」+ 双球占位

| 2026 控件 | 现役 Pos/Size | 目标（经典） | 图集/帧改动 |
|---|---|---|---|
| `back` | (0,0) 385×97，`2026/HUD.img` idx2 | 覆盖经典条：`(0,0) 800×97`，`Interface2/hud/hud.img` **idx2**（=90CN 底条帧，115US 已含等价帧） | 图集换代 |
| `hpStartPos` | (16,22) 58×58 | 经典血球位（约 `(190,20)`，**实机微调**） | 位置 |
| `mpStartPos` | (310,22) 58×58 | 经典蓝球位（约 `(560,20)`，**实机微调**） | 位置 |
| `HPMPPercentage` | 同 hpStartPos | 随血球 | 位置 |
| `ShiledGaugeEffect` | (18,21) 36×59 | 随血球 | 位置 |
| `shield`/`shield_numset`/`shieldFloat_numset` | 血球内 | 随血球 | 位置 |
| `hudOptionButton` | (307,64) 25×25 | 按经典放（或隐藏） | 位置 |
| `simple`(simple_hpmp.xui) | (73,-7) | 按需 | — |

> 双球**外观**由 EXE 装配（§1.2），PVF 只搬位置。

#### (c) `ui/hud/2026/center_default.xui` —— 技能栏

| 2026 控件 | 现役 | 目标（经典技能栏在**右侧**） |
|---|---|---|
| `exSkillSlotPanel` | (27,-2) 217×32，子槽 2/32/62/…/182 | 移到经典技能栏区（约 x=500…750），槽位间距与经典一致 |
| `skillSlotPanel` | (27,28) 217×32 | 同上，第二排（对应 `A S D F G H`）|
| `skill1_button`/`skill2_button` | (15,30) 15×30 | 经典 `hud2.xui` 的 (514,53) 15×32 |
| `learnedSkill` | (15,0) | 按需 |

槽位**数量保持 7/7**（EXE 按 `skillSlot%d`/`exSkillSlot%d` 取件；改数量有取件风险）。
热键字母由 EXE 随槽位绘制 ⇒ 搬槽即可。

#### (d) `ui/hud/2026/left.xui` —— 物品快捷槽

| 2026 控件 | 现役 | 目标（经典 1–6 在**中央**） |
|---|---|---|
| `itemSlotPanel` | (3,41) 182×32，6 槽 | 移到经典物品槽区（约 x=280…470），槽距 30 |
| `itemSlot0..5` | 各 32×32，`2026/HUD.img` idx15 | 改 `Interface2/hud/hud.img` 对应槽位帧（经典图集已在册） |
| `quickSlotOptionButtonBg`/`quickSlotOptionButton` | (182,56) | 随面板 |
| `buffCoolTimeDrawStartPos`/`buffIconOptionButton` | (4,14) | 按经典 buff 位 |

#### (e) `ui/hud/2026/right.xui` —— 按钮行 / 经验条 / 疲劳条

| 2026 控件 | 现役 | 目标（经典：按钮行在**中央 y=54**；疲劳在中央；经验条在中央） |
|---|---|---|
| `myinfo_button` | (7,27) 19×25 | (274,54) 24×29 |
| `inventory_button` | (25,27) | (299,54) 24×29 |
| `quest_button` | (63,27) | (324,54) 24×29 |
| `skill_button` | (44,27) | (349,54) 24×29 |
| `auction_button` | (82,27) | (374,54) 24×29 |
| `adventure_button` | (101,27) | 90CN 无此件 ⇒ `IsVisible=false`（或替换为 `library_button` 帧 148–151） |
| `main_menu` | (119,26) 27×27 | (399,54) 54×29 |
| `cerashop_button` | (168,26) 64×28 | (454,54) 54×29 |
| `informationFolder` | (143,26) 27×27 | 移到主 HUD 上方（过渡），或按 §1.3 处理 |
| `expBack` | (2,47) 225×30 | 经典中央经验条位（约 (280,20)），`Interface2/hud/hud.img` 对应帧 |
| `expBar` / `expBar*` 子件 | 内嵌 | 随 `expBack` |
| `fatigueGaugeBack` | (75,46) 158×23 | 经典中央疲劳位，`Interface2/hud/hud.img` idx6/7 等价帧 |
| `fatigue`/`accel`/`accelEdge`/`fatigue_accel_checkbox` | 内嵌 | 随 `fatigueGaugeBack` |

**图集指向**：全部按钮/槽位从 `Interface2/hud/2026/HUD.img` 改到 **`Interface2/hud/hud.img`**（经典图集，115US 现役已含且与 90CN **逐字节相同**，帧号沿用 90CN `hud2.xui` 的 5..19/30..32/52..59/68..75/93..98）。
⇒ 上游 A2 候选 `hud-port\candidate\us_ui_hud_2026_right.CLASSICART.raw` 已给出这 8 控件 30 处属性的精确映射，**可直接复用**。

#### (f) `ui/hud/2026/center_creator.xui` / `center_demonic.xui`

90CN 无分支 ⇒ 可把内容对齐 `center_default.xui`（保持各自控件名不变），或先不动。

### 2.4 落地方式（沿用项目纪律）

- 用 `pvfUtility decompile` 取原件 → 原地改属性 → `batch-write` 的 `raw` 模式写回（type-3 文本块）。
- 上游已演练：`C2` 候选用 `batch-write` 落过，产物 `verify ok`。
- 每步保留原条文字节备份（sha256），可回滚。

### 2.5 `mainmenuwindowver2.xui` 内容（配合 §1.1 的 M2）

- 要拿 90CN 的底栏：把 **90CN 的 `ui/hud/mainmenuwindowver2.xui`** 写入 115US 同路径（覆盖本代旧版），再落 §1.1 的路径补丁。
- 90CN 版引用 `Interface2/hud/Menu_iconVer2.img`、**`Menu_iconVer2_cn.img`**、`Interface/windowcommon.img`。
  - 115US 有 `menu_iconver2.img`（312,558B）✅
  - 115US **无** `menu_iconver2_cn.img` ❌ ⇒ 见 §3.8（或把 xui 里的 `_cn` 改名到无 `_cn` 版本，需帧对齐核对）。

---

## 3. NPK 域

### 3.1 现状（已实测，`npkutil`）

| 需求图集 | 115US 现役 | 与 90CN | 结论 |
|---|---|---|---|
| `sprite/interface2/hud/hud.img` | 24 条中的 entry 23，509,866B，sha256 `40234e11…d559` | **逐字节相同** | ✅ **已具备，M1 全靠它** |
| `sprite/interface2/hud/orbhor/orbhorred/orbseason/orbseasonblue.img` | 在册 | **逐字节相同** | ✅ 球环无需改 |
| `sprite/interface2/hud/hud02.img` | 468,147B `45a7b68d…` | 484,266B `f0c4364f…`（43 帧内容不同，90CN 多 15 帧 172–186） | ⚠️ 不同，M3 需替换 |
| `sprite/interface2/hud/hpmp_vessel.img` | 443,920B `caed7854…` | 164,549B `a492c460…` | ⚠️ 不同 |
| `sprite/interface2/hud/level02.img` | 3,119B | 2,513B | ⚠️ 不同 |
| `sprite/interface2/hud/menu_iconver2_cn.img` | **缺** | 有 | ❌ M2 需补 |
| `sprite/interface2/hud/hud_cn.img` / `level03.img` / `menu_icon_cn.img` | **缺** | 有 | 按需 |
| `sprite/interface2/hud/menu_iconver3*.img` | 有（115US 独有） | 无 | 90CN 风格下应隐藏/停用 |

### 3.2 最小路径（M1）：**NPK 包体零改动**（但**有 ETC 前置**，见 §3.5）

M1 的按钮行/槽位/经验/疲劳全部指向 `interface2/hud/hud.img`，而该条目**已存在于 NPK 且与 90CN 逐字节相同** ⇒ **不需要改 `sprite_interface2_hud.NPK` 包体**。

> ⚠️ **但存在一处未闭合的硬前置**：115US 是「外部索引」客户端——资源链是
> `xui/ani 路径 → IMG 路径 → NpkIndex.etc 的（包名, offset, size）→ NPK 条目数据`
> （依据 `通用知识区\115US-EXE\NPK外部索引与资源加载.md`）。
> 现役 `NpkIndex.etc` 对本包的 **23 条记录**与 NPK 的 **24 条**对齐，**未映射的那 1 条正是 `sprite/interface2/hud/hud.img`**
> （资源侧队友 `resources\候选与同步计划.md` §3.1 实测）。
> ⇒ 若 ETC 不覆盖该路径，客户端**可能解析不到** `Interface2/hud/hud.img`，M1 的按钮/槽位会缺图。
> **必须在 M1 落盘前解决**（见 §3.5）。

### 3.5 `hud.img` 的 ETC 映射（M1 的硬前置）

| 选项 | 做法 | 评价 |
|---|---|---|
| (a) 给 ETC 补 `sprite/interface2/hud/hud.img → (sprite_interface2_hud.NPK, offset, size)` 行 | 走 `npkindex_sync` 的**新增路径**通道（`--allow-prefix-extra` 只同步既有记录、**不补新行**；需另走 `append-groups` 或工具扩展） | **必须**；资源侧队友 §3.5/§5.1 已把此点挂给我定性 |
| (b) 依赖 EXE 的 NPK 内部索引回退 | 若客户端在读不到 ETC 行时会扫 NPK 自带索引，则可不补 | **未证**；`NPK外部索引与资源加载.md` 明言「切勿以 NPK 内部摘要有效推断可正常加载」⇒ 不采信 |
| (c) 不用 `hud.img`，改指向已映射的 `interface2/hud/2026/hud.img` | 违背还原目标（2026 帧序与经典不同） | 否决 |

**裁定**：M1 **不代表「NPK 域零工作」**——它代表「NPK 包体 0 字节、但需 1 条 ETC 新增映射」。

### 3.6 与资源侧队友（`hud90-resources`）候选的对接

队友已产三套 NPK 候选（`resources\candidate\`，均 `verify ok`，未部署）：

| 候选 | 内容 | 与本方案的关系 |
|---|---|---|
| `candidate_addonly.npk`（28 条，首选） | 现役包 + 4 个 90CN 缺失条目（`hud_cn.img`/`level03.img`/`menu_iconver2_cn.img`/`menu_icon_cn.img`） | 与 M1 **互补**：M1 不用这 4 条（按钮走 `hud.img`）；它们服务于 M2 的 `mainmenuwindowver2.xui`（`menu_iconver2_cn.img`）与 90CN 其它 UI |
| `candidate_classic_safeswap.npk`（方案 B） | A + 替换 **5 个帧数相同**条目（`hpmp_vessel`/`hud_bar_ani`/`level02`/`menu_icon`/`rankdisplay`，帧数 121/3/11/162/17 全等） | **可纳入 M3**：帧数不变 ⇒ 帧索引安全 |
| `candidate_fullswap.npk`（方案 C） | B + 替换 **3 个帧数不同**条目（`advhud` 11↔23、`hud02` 169↔172、`menu_iconver2` 144↔198） | 需机制侧裁定帧索引风险，见下 |

**机制侧对方案 C 的帧索引裁定（本任务答复）**：

| 条目 | 115US 消费者 | 裁定 |
|---|---|---|
| `menu_iconver2.img` | **无**：EXE xorstr 全量 **0 命中** `menu_iconver2`；115US PVF 全库 `search "Menu_iconVer2"` → **0 matches** | **安全（替换无副作用）** |
| `advhud.img` | EXE xorstr **0 命中** `advhud`；115US 现役 `ui/hud/adventurerhudui.xui` 用 **`2026/HUD_Adv.img`**（不引用 advhud.img）；仅 `ui/hud/hud_event/*` 事件变体未逐条查完 | **倾向安全（需补查 `ui/hud/hud_event/*.xui` 帧号上限）**；因丢的是**尾部 12 帧（11→23 截断到 11）**，只要无人引用 frame ≥ 11 即安全 |
| `hud02.img` | EXE 引用**唯一 1 处** = `0x143F0111E`（blob `0x14A195348`），位于 **AgitWar 公会争霸战**函数 `0x143F009B0–0x143F019B5`。对该函数区间做立即数扫描（`pe_reverse` capstone）得疑似帧号 `{43,44,45,81,82,83,95,96,97,216}` | **不可排除风险**：其中 `216 > 169`（90CN 帧数）⇒ 若 `216` 属 `hud02.img` 的帧索引，替换后会展越界帧。**建议剔除 `hud02.img`**，或先在实机隔离环境单独验证 AgitWar HUD 后再决定 |

> 结论：方案 C 的 **`menu_iconver2.img` 无副作用**；**`advhud.img` 倾向安全**；**`hud02.img` 待反汇编定界**。
> 若只做 M1/M2，**不需要方案 C**；方案 C 属 M3 的「像素级贴合」可选件。

### 3.7 资源侧三问的机制侧答复（hud90-resources 挂接口）

**(Q1) 消费者读经典命名空间 `Interface2/hud/hud.img` 还是 2026 命名空间 `Interface2/hud/2026/*.img`？**

- **主 HUD 读 2026**：EXE 解析器 `0x143046470` 硬编码 `Interface2/hud/2026/HUD.img`（blob `0x149CF48C0`，`0x143048C60`）；2026 子 xui 内的所有 `ImagePack` 也都指向 `2026/*.img`。
- **经典命名空间 `Interface2/hud/hud.img` / `Interface2/HUD/hud.img` 仍被 EXE 引用，但只在非主 HUD 子系统**（xorstr 全量命中）：`0x143EE5812`（连击燃烧）、`0x1455295D7`/`0x145529659`（冒险团 booster）、`0x14552D2ED`、`0x14556FF2C`、`0x145B66F66`/`0x145B6707D`、`0x144FF94D7`、`0x14569FBBA`、`0x145F825CC`（PvP）、`0x143F0103F`（AgitWar，另有 `Interface2/HUD/HUD02.img` @`0x143F0111E`）。
- **PVF 侧：115US 现役 `ui/hud/2026/*.xui` 无一条指向经典 `hud.img` 系列**（经典 `ui/hud/hud.xui`/`hud2.xui` 是死资源）。
- ⇒ **答复**：**当前读到的是 2026 命名空间**。经典条目**必须配合 xui/PVF 改指向才生效**——这正是 M1 的做法（把 2026 子 xui 的 `ImagePack` 改到 `Interface2/hud/hud.img`）。**你补的经典条目对「不改 xui」的现役画面不产生效果。**

**(Q2) `hud_cn` / `level03` / `menu_iconver2_cn` / `menu_icon_cn` 有消费者吗？**

实测（两口径全零）：

| 条目 | 115US EXE（xorstr 全量 216,815 条） | 115US PVF（全库 `search "" all`） |
|---|---|---|
| `hud_cn.img` | **0** | **0 matches** |
| `level03.img` | **0**（唯一近似 `hardLevel03_00.ani`，无关） | 命中的全是 `contents/**` 下**别处的同名 `level03.img`**，**无 HUD 侧引用** |
| `menu_iconver2_cn.img` | **0** | **0 matches** |
| `menu_icon_cn.img` | **0** | **0 matches** |

⇒ **答复**：4 条在 115US **当前无任何消费者**。它们的价值在**将来**：只有把 **90CN 的 `ui/hud/mainmenuwindowver2.xui`** 搬进 PVF（M2 路线）时，它引用的 `Menu_iconVer2_cn.img` 才成为**必需**（90CN `mainmenuwindowver2.xui` 三张图集 = `Interface2/hud/Menu_iconVer2.img` + `Menu_iconVer2_cn.img` + `Interface/windowcommon.img`）。⇒ **你的「补缺」是 M2 的前置件**，不是当前必需。`hud_cn/level03/menu_icon_cn` 同理（90CN 其它 UI 的备件）。

**(Q3) 帧数不同条目的越界引用** → 见 §3.6 的「机制侧对方案 C 的帧索引裁定」。

> 另：`hud.img` 与 `hud02.img` 的关系（供你决策）——115US `hud.img` 与 90CN **逐字节相同**（509,866B / `40234e11…`），而 90CN **现役布局用的是 `HUD02.img`**；经典 `hud.xui` 才用 `HUD.img`。
> 帧等价性有两份**不同**的实测，注意区分：
> ① 上游 `atlas_report.md` §3.1 = **90CN `hud.img` ↔ 115US `hud02.img`**（129 帧等价）；
> ② 资源侧 `图集对照册.md` §4.2（本轮补做）= **同包内 90CN `hud.img` ↔ 90CN `hud02.img`**：按钮族 `5-19/30-32/52-59/68-75` **34/34 逐像素全同**、全量 **165/169 全同**，例外 4 帧 `77/78/79`（内容不同）与 `80`（形状不同）。
> **这 4 个例外帧在 115US 2026 五个子 xui 与 90CN `hud2.xui`/`hud.xui` 中零引用**（left.xui 的两处 `NUM:77` 属 `Interface/NinePatch_Resource/NinePatch_Resource.img`）⇒ **M1 直接用 `hud.img` 完全安全，无需换 `hud02.img`**（详见 `M1_逐控件映射表.md` §4.1）。

### 3.8 彻底路径（M3）：补/换 3 类条目（**逐条给风险**）

| 动作 | 条目 | 做法 | 风险 | 回滚 |
|---|---|---|---|---|
| 新增 | `sprite/interface2/hud/menu_iconver2_cn.img`（从 90CN 复制） | `npkutil add-entry` → `npkindex-sync` | 新增包内条目使该 NPK 索引头增长、**包内后续条目 offset 顺延**；必须走 `npkindex-sync plan→sync→apply` | 删除条目 / 还原 NPK 原文件 + 还原 `NpkIndex.etc`（备份 `befa98d0…`） |
| 替换 | `sprite/interface2/hud/hud02.img` | `npkutil replace-entry`（带 `-expected-npk-sha256 / -expected-body-sha256`） | **共享条目**：`hud02.img` 还被 115US 其他子系统引用（`Interface2/HUD/HUD02.img` 在 AgitWar/HUD02 相关）；换版本可能改变这些子系统外观 | 还原原条目 body（sha256 `45a7b68d…`） |
| 替换 | `sprite/interface2/hud/hpmp_vessel.img` | 同上 | 与 `hpmp_vessel.ani` 的帧索引强耦合（90CN 164,549B vs 115US 443,920B，**帧数可能不同**）⇒ 直接换**可能导致动画错帧/越界** | 还原原 body（`caed7854…`） |
| 隐藏 | `menu_iconver3*.img` | 不推荐改包；改为在 xui 层 `IsVisible=false` | — | — |

> **风险顺序**：`menu_iconver2_cn.img`（低，纯新增，仍需索引同步） < `hud02.img`（中，共享条目） < `hpmp_vessel.img`（高，动画耦合）。
> 每项落盘前必须用隔离镜像做 `plan → changed_records` 核对（上游 `luck_gauge` 一役已确立该纪律）。

---

## 4. 最小可行路径（MVP，建议按此排期）

**范围**：只还原「主条外形 + 按钮行 + 技能栏 + 物品槽 + 经验/疲劳」的位置与外观。
**代价**：**纯 PVF**（EXE 0 字节改动、NPK 0 字节改动）。

1. **冻结基线**：`decompile` 现役 `ui/hud/2026/{main,center,center_default,left,right}.xui`，留原文 + sha256。
2. **改 `right.xui`**：复用上游 `C2` 候选（8 控件 30 处属性 → 经典 `hud.img` 帧）；再按 §2.3(e) 调 `Pos/Size` 到经典位。
3. **改 `center_default.xui`**：技能栏 7+7 槽搬到经典右侧位。
4. **改 `left.xui`**：物品槽 6 个搬到经典中央位，图集改 `hud.img`。
5. **改 `center.xui`**：`hpStartPos`/`mpStartPos` 搬到经典球位；`back` 改 `hud.img` 底条帧、拉到 800×97。
6. **改 `main.xui`**：按 §2.3(a) 把 `center` 拉成主坐标系，`left`/`right` 归零（保留名字）。
7. **写回 + 回读比对**（`batch-write` raw 模式）。
8. **实机校准**：y 锚点、槽距、球位（预期 1–2 轮微调）。

**MVP 做不到**：① 活动/状态图标平铺（→ M5）；② 球体器皿若与 90CN 明显不同（→ §1.2 / M3）；③ 底部菜单图标组（→ M2）。

---

## 5. 更彻底路径（EXE 允许自由改：写代码洞 / 改控制流）

> 依据（对比册 §7）：两侧共用同一套「`LoadXui(path)` + `GetControl(name,out)`」骨架。
> 115US 的现成可复用入口：`LoadXui = 0x145F6C080`、`GetControl = 0x145F6B5E0`、xorstr = `0x146E8C7D0`、HUD 窗口对象 = `this+0x60`（vtable `0x14A993C70`）；2026 解析器 = `0x143046470`。

**M2（推荐叠加，+1 字节 EXE）**：在 MVP 基础上做 §2.5 + §1.1 的等长路径补丁 + §3.8 的 `menu_iconver2_cn.img` 新增 ⇒ 底栏也变 90CN。

**M3（+NPK 替换）**：追加 `hud02.img`/`hpmp_vessel.img` 替换（高像素贴合，风险中高；`hud02.img` 建议剔除，见 §3.6）。

**M5′（彻底版「活动图标平铺一行」，需写代码洞）**：
- 现状：`InfomationButtonFolderBox` 的排布在 `0x14332D230`（`.pdata [0x14332D230,0x14332DB26)`），它调 `getSortedButtonList`（`0x14332B5D0`）把项列表存 `this+0x8A8`，再用 `[this+0x868]`(buttonListX/YOffset) / `[this+0x870]`(listX/YOffset) 逐项定位，并按项 type 分两支。
- 彻底做法：在代码洞实现 `TileLayout(this)`——直接遍历 `this+0x8A8`，忽略 `listYOffset`，按固定 X 步距横向平铺（全部同一 y），随后 `jmp` 回 `0x14332D230` 的返回点；把 `0x14332D230` 入口（或 `0x143329D1E` 调用点）`jmp` 到代码洞。
- 前置：需确定 list item 结构（`(type, x, y, ctrl*)` 的字段偏移）与绘制调用；**未验证**，属独立立项。
- 风险：控件类被 EXE 按 ID `informationFolder` 绑 vtable ⇒ 只改排布不改类型，风险可控；但改错项结构会崩。

**M6′（彻底版「直接复用经典布局」，写代码洞 + 改控制流）**：
- 目标：让 115US 直接加载经典 `ui/hud/hud2.xui` 并按其控件名装配。
- 做法：
  1. 代码洞写 `HudClassicInit(r15)`：`GetControl`/`LoadXui` 复用 `0x145F6B5E0` / `0x145F6C080`；路径用**现成 xorstr 解密后的经典串**（可由 §1.4 的等长补丁把 blob `0x149CF4310` 改成 `UI/HUD/hud2.xui\0`，或直接在洞内放新 blob）。
  2. 经典控件名（`myinfo_button`…）的绑定代码 115US **本来就有**（管理器 `0x145526430` 内 + `0x145520600`/`0x14551D3D0`），可直接复用。
  3. 把 `0x143046470` 的调用点 `0x145526F43` 改为 call `HudClassicInit`（或让它先跑经典、再跑 2026 作为兜底）。
- **仍解决不了的**：球体/技能栏/物品槽的**数值装配**在 115US 是按 2026 结构写的（`0x145215A90`、`CNRDBaseInterface::draw*`、`0x144A7AF60`），经典 xui 没有对应容器 ⇒ 要么在洞内补经典数值装配，要么同时保留 2026 容器做承载。
- 评价：工作量 ≈ M1（都要重做布局），但**多改 EXE、可维护性差** ⇒ **不推荐**；仅在「必须复用经典解析器/数值装配」时才考虑。

**不推荐**：M4（只改主 xui 路径，必残）、纯 M6（重写整个布局解析器）。

---

## 6. 风险与回滚

| 风险 | 说明 | 缓解 | 回滚 |
|---|---|---|---|
| 子 xui 取件失败 | 增删控件/改类型 → EXE 按 ID 取不到 | **只改属性值**；改动后 `decompile` 回读逐字比对 | 还原原条文字节（已留档） |
| 坐标锚点错 | 经典/2026 根 y 偏移未知 | 实机微调；分文件小步提交 | 同上 |
| 现役 PVF 被占用 | 客户端/启动器占用 `Script.pvf` → 无法落盘 | 只写 `candidate\`；部署由主线统一执行 | — |
| EXE 补丁守卫 | 两处补丁均落在 `.rdata`，不在现役 `.text` 补丁洞（RVA `0x91857xx..0x9185D65`） | 落盘前核 DNFUI 尺寸/ByteGuard 是否覆盖该数据区 | 精确原字节已记录，原位回写 |
| NPK 索引不同步 | 新增/替换条目后客户端不识别 | `npkindex-sync` 门禁 | 还原 NPK + `NpkIndex.etc` |
| 共享条目副作用 | `hud02.img`/`hpmp_vessel.img` 被其它子系统复用 | 换前先做隔离镜像 `plan` 差异核对 | 还原原 body |

**现役基线留档**：
- `Script.pvf`（部署前备份）
- `ImagePacks2\sprite_interface2_hud.NPK`（sha256 见 §3.1）
- `NpkIndex.etc`（现役 sha256 `f7ce82ac…`；资源侧队友已留逐字节备份 `resources\candidate\NpkIndex.before.etc`）
- `DFO.exe` 补丁处原字节（§1.1 表中已列）

---

## 7. 候选产物

| 文件 | 内容 | 状态 |
|---|---|---|
| `candidate\menu_window_patch.txt` | 3 处等长路径补丁的原/期望字节 + foff + 回验 | 已生成、已自检解码 |
| `_mk_menu_candidates.py` | 上述候选的可重放脚本 | 已跑通 |
| `_callers.py` / `_range_strings.py` | EXE 调用者扫描 / VA 区间串提取 | 已跑通 |
| `_90cn_hudmgr.asm` | 90CN HUD 管理器 `sub_1F7BCF0` 全反汇编（8,077 行） | 已生成 |
| （复用）`hud-port\candidate\us_ui_hud_2026_right.CLASSICART.raw` | `right.xui` 经典美术层（A2/C2） | 上游已生成，未部署 |

---

## 8. 未闭合（影响方案收敛）

1. **【M1 硬前置】`sprite/interface2/hud/hud.img` 不在现役 `NpkIndex.etc` 中**（ETC 23 行 / NPK 24 行，未映射的正是它）。115US 为「外部索引」客户端 ⇒ M1 落盘前**必须**给 ETC 补这条路径映射（`npkindex_sync` 现有 `--allow-prefix-extra` 只同步既有记录、不补新行）。**该点已回给 `hud90-resources`。**
2. **球体实际图集**：`0x145215A90` 同载经典 ANI 与 2026 img，何者生效未闭环 ⇒ 决定 §1.2 是否必要。
3. **坐标锚点/整体 y 偏移** 未实测 ⇒ MVP 第 8 步需实机校准。
4. **EXE 建议的 `Ver3→Ver2` 补丁产出的底栏是否为 90CN 观感**：取决于是否同时落 §2.5（PVF 内容替换）；仅落补丁只得到本代旧底栏。**推断，需实机对比。**
5. **`mainmenuiconver2.xui`/`mainmenunewtagver2.xui` 在 115US PVF 缺失** ⇒ 若要连带切换图标/新标 xui，需先新增这两个条目。
6. **90CN 状态图标行的 EXE 绘制函数未定位**（`Interface/status_icon.img` 消费者只到 `sub_1CC3A60` 与管理器）⇒ M5 缺先决条件。
7. **方案 C 的 `hud02.img` 帧越界风险不可排除**（AgitWar 函数内疑似帧号含 `216 > 169`）⇒ 建议剔除该项。
8. **`advhud.img` 的事件变体消费者未逐一查完**：115US PVF `search "advhud"` 只返回 `ui/hud/animation/*`、`ui/hud/hud_event/animation/*`、`common/etc/animation/*` 下的 `advhud*` **ANI**（非 xui），其中是否有一条 ANI 的帧引用落到 `advhud.img`（而非 `advhudglow/e ff.img`）未逐条核 ⇒ 维持「倾向安全、未闭合」。
