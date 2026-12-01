# HUD 布局对照册（layout_report）
任务：`选图难度界面90CN还原_20261013` / 子任务 `hud-port`　　日期：2026-10-13

反编译产物（本目录 `xui/`，均以 `PVF_TEXT_CHARS=0 PVF_TEXT_ENCODING=utf-8` + `pvfUtility decompile` 取得，
再用 `_decode_xui.py` 把「UTF-8 头行 + UTF-16LE 正文」还原为纯文本 `.xml`）：

| 归属 | 文件（`xui/`） | 大小(chars) |
|---|---|---|
| 115US 2026 | `us_ui_hud_2026_main.xui.xml` | 976 |
| | `us_ui_hud_2026_left.xui.xml` / `_right` / `_center` / `_center_creator` / `_center_default` / `_center_demonic` / `_simple_hpmp` / `_option` / `_preset_guide` | 3806 / 16174 / 5011 / 6551 / 5666 / 5834 / 7966 / 13928 / 8702 |
| 115US 经典 | `us_ui_hud_hud.xui.xml` (3860) / `us_ui_hud_hud2.xui.xml` (4483) | |
| 115US 2019 | `us_ui_hud_2019stylehud_2019stylemainhud*.xui.xml`（8 份） | 1148…5883 |
| 115US 图标组 | `us_ui_hud_mainmenuiconver3.xui.xml` / `_mainmenustaticiconver3` / `_mainmenunewtagver3` | 2077 / 1287 / 632 |
| 115US 冒险团 | `us_ui_hud_adventurerhudui.xui.xml` | 849 |
| 90CN 经典 | `cn_ui_hud_hud.xui.xml` (3868) / `cn_ui_hud_hud2.xui.xml` (4523) / `cn_ui_hud_adventurerhudui.xui.xml` (3406) / `cn_ui_hud_mainmenuwindow*.xui.xml` | |

---

## 0. 三代 HUD 的顶层结构（已证）

| 世代 | 顶层布局 | 结构 | 115US 是否存在 | EXE 是否加载 |
|---|---|---|---|---|
| 经典 | `ui/hud/hud.xui`、`ui/hud/hud2.xui` | **平铺控件**（无容器/无子 xui） | 存在（与 90CN 近逐行相同） | **否**（EXE 无此串） |
| 2019 | `ui/hud/2019stylehud/2019stylemainhud.xui` | `back` + `drawBeforeKeyFrame` + **`center`/`left`/`right`/`selectExp` 4 个 UIContainer** | 存在 | **否** |
| 2026（现役） | `ui/hud/2026/main.xui` | `drawOrder0` + `hud`{`center`/`left`/`right` 容器 + drawOrder1–3} + `drawOrder4` | 存在 | **是（唯一）** |

`ui/hud/2026/main.xui` 全文（976 chars）：

```xml
<CONTROL>
    <IControl ID="STR:drawOrder0" Size="VECTOR:0, 0" />
    <IControl ID="STR:hud" Size="VECTOR:0, 0">
        <UIContainer ID="STR:center" ModifiyValue="NUM:-1" Pos="VECTOR:208, -13" Size="VECTOR:385, 89" UIPath="STR:UI/HUD/2026/center.xui" />
        <IControl ID="STR:drawOrder1" Size="VECTOR:0, 0" />
        <UIContainer ID="STR:left"   ModifiyValue="NUM:-1"                          Size="VECTOR:210, 76" UIPath="STR:UI/HUD/2026/left.xui" />
        <IControl ID="STR:drawOrder2" Size="VECTOR:0, 0" />
        <UIContainer ID="STR:right"  ModifiyValue="NUM:-1" Pos="VECTOR:572, 0"      Size="VECTOR:228, 76" UIPath="STR:UI/HUD/2026/right.xui" />
        <IControl ID="STR:drawOrder3" Pos="VECTOR:10, 10" Size="VECTOR:0, 0" />
    </IControl>
    <IControl ID="STR:drawOrder4" Pos="VECTOR:10, 10" Size="VECTOR:0, 0" />
</CONTROL>
```

> **要点（已证）**：2026 的子面板（center/left/right → 各自 xui）**是由 `main.xui` 通过 `UIPath` 数据驱动加载的**，不是 EXE 写死的三份路径。
> 因此「换掉子面板内容/位置/图集」原则上**只需改 PVF 的 xui**，不必动 EXE——这是 `port_plan.md` 首选方案的立论基础。
> EXE 侧只硬编码「主入口 = `UI/HUD/2026/main.xui`」与「默认图集 = `Interface2/hud/2026/HUD.img`」两处串。

### 0.1 经典 `hud.xui` 115US vs 90CN（已证：近逐行相同）

`diff us_ui_hud_hud.xui.xml cn_ui_hud_hud.xui.xml` 仅 4 类差异：
`ScriptVer 1.1↔1.0`、115US 去掉 `ButtonDrawType="STR:NORMALIMAGE"`、115US 增加 `imageAutoResize="BOOL:false"` 与 `UseCommonResources="BOOL:false"`、`aura_gauge_lineardodge` 尺寸 `48,48→21,21`。
**控件 ID / 坐标 / 图集 / 帧号全部一致。**

`hud2.xui` 的 115US↔90CN 差异更实质：90CN 大部分控件图集为 `interface2/HUD/HUD02.img`，115US 改为 `interface2/HUD/hud.img`（**该图集在 115US 包内不存在**，见 `atlas_report.md` §1.1）。

---

## 1. 用户最关心：「主 HUD 上方的活动/系统图标行」

### 1.1 90CN 经典侧（已证）

90CN 只有经典一代，**没有**独立的"活动图标行" xui 条目；该行由两部分构成：

**(a) 主 HUD 按钮行**——在 `ui/hud/hud.xui` 里是 10 个平铺 `CNButton`（y=52 一行 + 经验切换）：

| 控件 ID | Pos | Size | 图集 | Up/Over/Down/Disable/highlight |
|---|---|---|---|---|
| `myinfo_button` | (283, 52) | 24×26 | `interface2/HUD/HUD.img` | 5 / 6 / 7 / 93 / 98 |
| `inventory_button` | (309, 52) | 24×26 | 同 | 8 / 9 / 10 / 94 / 98 |
| `quest_button` | (335, 52) | 24×26 | 同 | 11 / 12 / 13 / 95 / 98 |
| `skill_button` | (361, 52) | 24×26 | 同 | 14 / 15 / 16 / 96 / 98 |
| `auction_button` | (387, 52) | 24×26 | 同 | 17 / 18 / 19 / 97 / 98 |
| `main_menu` | (413, 52) | 51×26 | 同 | 68 / 69 / 70 / 71 |
| `cerashop_button` | (466, 52) | 50×26 | 同 | 72 / 73 / 74 / 75 |
| `skill1_button` / `skill2_button` | (519, 51) | 14×26 | 同 | 52–55 / 56–59 |
| `exp_toggle_button` | (65, 76) | 12×13 | 同 | 30 / 31 / 32 / 30 |
| `aura_gauge_lineardodge` | (-2, -30) | 21×21 | 同 | imageIndex 85 |

**(b) 事件/系统状态图标（幸运值、EXP-UP、活动通知等）**——在经典侧**没有任何 xui 声明**，
资源在 `ui/hud/eventnotification/eventnotification_00..03.ani`、`ui/hud/inforadiowave.ani`、
`ui/hud/hudtabicon.img`、以及独立包 `sprite_interface2_hud_luck_icon`（115US/90CN 均有）与 `sprite_interface2_hud_luck_gauge`（**仅 90CN 有**），
在 EXE/HUD 逻辑中平铺绘制（**推断**，见下校正）。
> **校正（与 EXE 侧交叉确认 + 二轮更正）**：EXE 侧实测**两代 EXE 都没有** `luck_gauge`/`luck_icon` 路径串；
> 但 **`etc/techimageindexfile*.etc` 确有该资源的登记**（`decompile` 口径：115US ID 752 / 104909，90CN ID 109012）
> —— 初版「纯整数表无路径名」**结论无效**（body 是数值引用表、不含明文路径；`decompile` 会把引用解析成路径）。
> **全量 5,214 个 `ui/**.xui` 无任何引用** `luck_gauge`/`luck_icon`。⇒ 该图标行**归属不明**；「由 EXE 用 luck_gauge 平铺绘制」为**推断**、尚未闭环。

### 1.2 115US 2026 侧对应物（已证）

| 经典元素 | 2026 对应控件（文件） | 2026 Pos / Size | 2026 图集 / 帧 | 差距 |
|---|---|---|---|---|
| `myinfo_button` | `myinfo_button`（right.xui） | (7,27) 19×25（容器在 x572） | `Interface2/hud/2026/HUD.img` 16/16/16/17 + addImage 26 | 位置/尺寸/图集换代 + 新增发光 |
| `inventory_button` | 同名 | (25,27) 19×25 | 18/18/18/19 +26 | 同上 |
| `skill_button` | 同名 | (44,27) 19×25 | 20/20/20/21 +26 | 同上 |
| `quest_button` | 同名 | (63,27) 19×25 | 22/22/22/23 +26 | 同上 |
| `auction_button` | 同名 | (82,27) 19×25 | 24/24/24/25 +26 | 同上 |
| `skill1/skill2_button` | 同名（center_default.xui） | (15,30) 15×30 | NinePatch 8–11 +addImage 73/74 | 图集换成 NinePatch |
| `main_menu` | 同名 | (119,26) 27×27 | 92/93/94/95 +addImage 65 | 同上 |
| `cerashop_button` | 同名 | (168,26) 64×28 | 38/39/40/41 + `Cerashop_New_Noti_00.ani` | +商城红点动画 |
| `exp_toggle_button` | `exp_toggle_button`（right.xui, expBack 内） | (5,9) 70×12 | 10/11/12/12 | 位置/尺寸换代 |
| （90CN 无） | **`adventure_button`** | (101,26) 19×25 | 96/96/96/97 | 2026 新增（冒险团入口），另有 `adventurerhudui.xui` |
| （90CN 无，经典用 EXE 平铺） | **`informationFolder`** = `InfomationButtonFolderBox` | (143,26) 27×27 | 92/93/94/95；`normalAniPath=UI/HUD/2019StyleHUD/Animation/InformationNoti_Normal00.ani`、`notifyAniPath=…Alarm00.ani`、`widthMaxCount=7` | **这就是用户说的"活动按钮"**：把最多 7 个信息/活动图标**折叠**成一个按钮 |

> **回答用户核心问题**：
> 90CN「主 HUD 上方的活动/系统图标」= (a) `hud.xui` 的 y=52 按钮行（表 1.1a）**＋** (b) 状态图标行（资源 `eventnotification_*.ani`/`hudtabicon.img`/`luck_*`，**绘制消费者未定位**）。
> 在 2026 schema 下，(a) 被搬到 `right.xui`/`center_default.xui` 的同类同名 `CNButton`（表 1.2），(b) 被 `InfomationButtonFolderBox`（`informationFolder`，Pos 143,26）**收进一个可展开的"活动"文件夹**。
> **折叠 ↔ 平铺的切换是 EXE 控件类行为**（已与 EXE 侧交叉确认：专用控件类，属性解析 `0x14332a020`、排布 `0x14332d230`，EXE 按 ID 绑定 vtable；PVF 只能改位置与 `widthMaxCount=7` 上限）。
> ⇒ **把这排图标重新"平铺回上方"= 需要改 EXE 的图标行绘制/折叠逻辑**（PVF 只能改文件夹按钮的位置与上限，不能把它展开成平铺行）。

---

## 2. 元素级对照表（其余元素）

| 元素 | 90CN 经典 | 115US 2026 | 差距判定 |
|---|---|---|---|
| **HP/MP 球** | `hud.xui`/`hud2.xui` **无球体控件** → 由 EXE 绘制；资源 `interface2/hud/hpmp_vessel.img`(90CN 121 帧) + `orbhor/orbhorred/orbseason*.img` | `center.xui`：`back`(idx2, 385×97) + `hpStartPos`/`mpStartPos`(各 58×58) + `ShiledGaugeEffect`(CNGaugeVer3, `HP_shield_effect.img`) + `HPMPPercentage` + `simple_hpmp.xui`；球体图集 `2026/hpmp_gaugebar*.img`、`2026/hpmp_vessel.img`(33 帧) | **2026 把球体数据化到 xui**；图集换代（vessel 121→33 帧）。EXE 仍接管数值/动画 |
| **技能栏** | EXE 绘制；`hudskill.img` 在 115US 仅 747B（空占位）| `center_default.xui`：`exSkillSlotPanel` 7 槽 + `skillSlotPanel` 7 槽，各 32×32，`2026/HUD.img` idx13 | 2026 槽位/排列显式数据化；图集换代 |
| **物品快捷槽** | EXE 绘制 | `left.xui`：`itemSlotPanel` 6 槽 32×32，idx15 | 同上 |
| **经验条** | `hud.xui` 只有 `exp_toggle_button`，**无经验条控件**（EXE 绘制） | `right.xui`：`expBack`(idx8) › `expBar`(idx9) + `expBarLv`/`expBarFameValue`/`expBarPvpGrade`/`expBarHonorLv`/`expSeasonLv`/`expRemainSp`/`selectExpComBox`（NinePatch）| 2026 数据化 + 新增多个经验/名誉/赛季条目 |
| **疲劳条/加速** | `hud.xui`：`active_fatigue_accel`(ani `UI/HUD/HUD_bar.ani`)、`fatigue_accel_checkbox`、`active_fatigue_accel_fire` | `right.xui`：`fatigueGaugeBack`(idx6) › `fatigueGauge`(idx7) + `fatigue`(idx47) + `accel`(ani) + `accelEdge`(`HUD_bar_ani.img` idx3) + checkbox(43–46) | 2026 数据化 |
| **底部菜单图标组** | 90CN **只有** `Menu_icon.img`/`Menu_iconVer2.img`（无 ver3） | `mainmenuiconver3.xui`(`Menu_iconVer3.img` idx9-13) + `mainmenustaticiconver3.xui`(`Menu_iconVer3_icon.img`) + `mainmenunewtagver3.xui` + `menu_iconver3_icon_global.img` | **115US 有 ver3 图标组，90CN 完全没有** → 回 90CN 风格需替换/隐藏这一组 |
| **活动/信息通知** | `ui/hud/eventnotification/eventnotification_00..03.ani`(+.als)、`inforadiowave.ani`、`hudtabicon.img`；**无 xui 控件** | `right.xui` 的 `informationFolder`(`InfomationButtonFolderBox`) + `UI/HUD/2019StyleHUD/Animation/InformationNoti_{Normal,Alarm}0{0,1}.ani`；`2019stylehud` 也有同名控件 | **核心差距**，见 §1.2 结论 |
| **底部标签** | `ui/hud/bottabpanel_on_00/01.ani`、`bottabpanel_off_00/01.ani`(+.als) | 同名资源 **存在**；115US 另有 `toptabpanel_on_00.ani` | 资源齐（`find-paths tabpanel` 实测 10 条）；**消费者未定位**——两代 EXE 均无该两串、HUD xui 也未引用 ⇒ 疑 115US 死资源。相近串 `HUDTabIcon.img`/`tab_panel`/`tabPanel_%d` 是 Raid SpecialGauge / 游玩模式页签 / 账号仓库页签，**勿误引** |
| **冒险团 HUD** | `adventurerhudui.xui`：`controlRoot`(762,501) 40×41，图集 `Interface2/hud/AdvHud.img` 帧 0–5 + `Pattern*ImgIndex` 172–183 + `aniGlow`/`aniNewFeat`/`aniMercReturn`/`aniCapsule`(AdvLvBalloon_*.ani) + `capsulePanel`(`popup.img`) + 3 段文本（含韩文残留） | `adventurerhudui.xui`：`controlRoot`(566,576) 22×23，图集 `Interface2/hud/2026/HUD_Adv.img` 帧 0–4，**无 balloon / 无 capsulePanel / 无文本** | **115US 大幅精简**（只剩一个按钮） |
| **新手/预设指引** | 无 | `2026/preset_guide.xui`（18 图 + 3 文本 + POPUPWINDOW） | 115US 新增 |
| **HUD 设置面板** | 无 | `2026/option.xui`(13928 chars, 含 CNRadioButton/CNCheckBox/CNToolTips) | 115US 新增 |
| **创造者/魔枪/默认中央面板** | 无（经典无分支） | `center_creator.xui` / `center_demonic.xui` / `center_default.xui`（75+ 控件） | 2026 分支化 |

---

## 3. 推断

1. 经典 `hud.xui`/`hud2.xui` 只描述「按钮行 + 疲劳加速控件」，**HP/MP 球、技能栏、经验条、状态图标行都在 EXE 里画**；2026 世代把这些**逐个迁进了 xui**。这正是「90CN 能用切布局还原、115US 不能只切布局还原」的根因。
2. `2019stylemainhud.xui` 的容器结构（back/drawBeforeKeyFrame/center/left/right/selectExp）是 `2026/main.xui` 的直接前身 ⇒ 2026 schema 就是 2019 schema 的延续。
3. 115US 保留 2019/经典两代 xui 但 EXE 不加载，属历史遗留死资源（与 EXE 取证一致）。

---

## 4. 未闭合

1. 经典 `hud.xui`/`hud2.xui` 里各 `imageIndex` 到 `Interface2/HUD/HUD.img` 的**逐控件语义**已明确（见 §1.1a），但**HP/MP 球、技能栏、经验条在经典 EXE 中的具体绘制函数/帧号未定位**（属 EXE 逆向，本轮未做）。
2. `InformationNoti_*.ani` 与 `eventnotification_*.ani` 的**帧内容是否等价**未做帧级 md5 比对（两代资源均存在，路径不同）。
3. 幸运值资源：`sprite_interface2_hud_luck_icon.NPK` **两代都有**；`sprite_interface2_hud_luck_gauge.NPK` **仅 90CN 有，115US 缺失**（`ls ImagePacks2 | grep -i luck` 实测）。⇒ 90CN 的「幸运值条」在 115US 连资源都不在，属需补齐的缺口。
   **消费者仍未定位，但资源不缺**：两代 EXE 无 `luck_gauge`/`luck_icon` 路径串（EXE 侧交叉确认）；全量 `ui/**.xui`（5,214 个）**零引用**。
   **二轮更正**：`etc/techimageindexfile*.etc` **确有该资源登记**（115US ID 752 / 104909，90CN ID 109012；`decompile` 口径）——初版「纯整数 3 列表」**结论无效**（body 为数值引用表、不含明文路径）；且 **115US 该路径已由 `sprite_interface2_hud_aura_gauge.NPK` 内别名块解析成功、内容与 90CN 等价** ⇒ 无需落盘（见 `luck_gauge_落盘结论.md`）。
