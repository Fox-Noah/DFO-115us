# 中央主 HUD 机制对比（90CN ↔ 115US）

任务：`选图难度界面90CN还原_20261013` / 子任务 `center-hud`（hud90-mechanism）
日期：2026-10-13
样本：
- 115US `.\DFO.exe`（246,480,896 B，sha256 `daeb02d78e2ca9cb82e979f0399b9fd5bfe176cc128b14f8c77538e3e148c2c4`，x64，ImageBase `0x140000000`）
- 90CN `D:\Game\DNF\90-CNC\DNF.exe`（82,620,416 B，sha256 `8a7af614769d0b47d0647b77c33bce725f2f20258651c01fc6c22ac1db44aa4d`，PE32，ImageBase `0x400000`）

> 全程**只读**现役文件；未启动客户端/启动器；未改 EXE / Script.pvf / ImagePacks2。
> 产物只写本任务目录 `center-hud\`。
> 复现脚本：本目录 `_callers.py`（x64 直接 call/jmp 引用扫描）、`_range_strings.py`（VA 区间内 xorstr 提取）、`_mk_menu_candidates.py`（补丁候选字节）。
> 复用：`exe-index\xorstr_current.txt`、`resource_refs.tsv`、`hud-port\xui\*`、90CN corpus（`90-CNC\逆向库\corpus`）。

---

## 0. 一句话结论（**含对上游既有结论的重要更正**）

- **90CN 的中央主 HUD 布局 = `ui/hud/hud2.xui`（不是 `hud.xui`）**，图集 `Interface2/HUD/HUD02.img`（+ `Interface2/HUD/HUD.img`）。
  **90CN EXE 中根本没有 `ui/hud/hud.xui` 这条路径串**（全库仅 4 条含 `hud.xui`，全部是 `MoonlightTavern/*Hud.xui`、`AdventurerMaker/mainHud.xui`），故 `hud.xui` 在 90CN 也是死资源。上游《`HUD探查_主HUD与活动图标行.md` §5.1》「90CN 只有经典 hud.xui」的定位**不准确**。
- 90CN 中央主 HUD 里**除按钮行/疲劳控件外全部由 EXE 绘制**（HP/MP 球、技能栏、物品快捷槽、经验条、状态图标行）。这正是「90CN 能靠切布局还原、115US 不能」的根因。
- **115US EXE 保留了经典「元件级」装配代码，但没有经典「布局级」装配代码**：
  - 没有 `ui/hud/hud.xui` / `UI/HUD/HUD2.xui` 任何串 ⇒ **无经典布局加载点**；
  - 但球体装配函数 `0x145215a90` **仍加载经典 `UI/HUD/hpmp_vessel.ani`、`UI/HUD/Blood_Mage_MP_01/02.ani`**（且该 ANI **确实存在于 115US `Script.pvf`**，已实测）⇒ 经典球体元件代码**在役**；
  - HUD 管理器仍按**经典控件名**取件（如 `active_fatigue_accel`），属遗留取件（2026 布局里无该名 ⇒ 取空）。
- 115US 相对 90CN **新增了** `InfomationButtonFolderBox` 控件类（90CN **0 命中**）——这就是用户说的「活动图标被折叠成一个『活动』按钮」的实现类。
- 结论：**改路径补丁（把 `UI/HUD/2026/main.xui` 指向经典 xui）单独落必坏**；可行路线是**在 2026 schema 内重建经典几何/图集**（PVF 为主），或在 EXE 自由改的前提下补写经典装配。

---

## 1. 90CN：中央主 HUD 由什么构成、怎么装配（问题 1）

### 1.1 顶层布局：`ui/hud/hud2.xui`（已证）

| 项 | 值 |
|---|---|
| xui 串 | `UI/HUD/HUD2.xui` |
| blob VA | `0x4569EE4`（.rdata） |
| **唯一引用点** | `0x1F7C5EC`（`call ev_xorstr_stub_wchar`） |
| 所在函数 | `sub_1F7BCF0`，`.pdata`/IDA 边界 `[0x1F7BCF0, 0x1F81BB3)`，size 24,259，1 caller / 104 callees |
| 调用者 | `sub_1F8DEB0` @ `0x1F8EFE9` |

反汇编（`_90cn_hudmgr.asm`，节选 0x1F7C5D9–0x1F7C638）：

```
0x1F7C5DC  mov  [esi+54h], eax          ; 创建 HUD 窗口对象
0x1F7C5DF  test eax, eax
0x1F7C5E1  jz   loc_1F7C5FD             ; 唯一分支 = 对象非空保护
0x1F7C5E7  push offset unk_4569EE4      ; str-blob: UI/HUD/HUD2.xui
0x1F7C5EC  call ev_xorstr_stub_wchar    ; str: UI/HUD/HUD2.xui
0x1F7C5F7  push eax
0x1F7C5F8  call sub_26E2BF0             ; <HUD窗口>::LoadXui(path)
; ——紧接着——
0x1F7C605  push offset unk_4421CC0      ; str-blob: Interface2/HUD/HUD.img
0x1F7C60A  call ev_xorstr_stub_wchar
0x1F7C623  call edx                     ; 图集工厂创建
0x1F7C633  call sub_21FEB30             ; 存 [esi+0xBC8]
; ——再紧接着——
0x1F7C675  push offset unk_4569E88      ; str-blob: Interface2/HUD/Aura_gauge/Aura_gauge.img
0x1F7C67A  call ev_xorstr_stub_wchar
0x1F7C6A0  call sub_21FEB30             ; 存 [esi+0x58]
```

⇒ **顶层入口无版本/配置分支**（同 115US 的结构：唯一非空保护）。**90CN 的 HUD2.xui 就是唯一的中央主 HUD 布局。**

### 1.2 布局内容（已证）

`ui/hud/hud2.xui`（`hud-port\xui\cn_ui_hud_hud2.xui.xml`，flat，无 UIPath）声明：

| 控件 ID | Pos | Size | 图集 | 帧 |
|---|---|---|---|---|
| `myinfo_button` | (274,54) | 24×29 | `interface2/HUD/HUD02.img` | 5/6/7/93/98 |
| `inventory_button` | (299,54) | 24×29 | 同 | 8/9/10/94/98 |
| `quest_button` | (324,54) | 24×29 | 同 | 11/12/13/95/98 |
| `skill_button` | (349,54) | 24×29 | 同 | 14/15/16/96/98 |
| `auction_button` | (374,54) | 24×29 | 同 | 17/18/19/97/98 |
| `library_button` | (324,54) | 24×29 | `interface2/HUD/hud.img` | 148–151/98（**IsVisible=false**）|
| `achievement_button` | (374,54) | 24×29 | 同 | 152–155/98（**IsVisible=false**）|
| `exp_toggle_button` | (77,80) | 12×13 | `HUD02.img` | 30/31/32/30 |
| `main_menu` | (399,54) | 54×29 | `HUD02.img` | 68/69/70/71 |
| `cerashop_button` | (454,54) | 54×29 | `HUD02.img` | 72/73/74/75 |
| `skill1_button` / `skill2_button` | (514,53) | 15×32 | `HUD02.img` | 52–55 / 56–59 |
| `aura_gauge_lineardodge` | (-2,60) | 48×48 | `HUD02.img` | 85 |
| `active_fatigue_accel` | (335,40) | 240×27 | ANI `UI/HUD/HUD_bar.ani` | — |
| `fatigue_accel_checkbox` | (277,40) | 67×11 | `HUD02.img` | 111–114 |
| `active_fatigue_accel_fire` | (897,262) | 126×90 | ANI `UI/Event/FatigueAcceleratePopupWindow/event_window_fire.ani` | — |
| `newly_skill` | (348,42) | 26×17 | ANI `UI/HUD/Animation/hud_new.ani` | — |

⇒ 与 EXE `sub_1F7BCF0` 取件名集合**逐条吻合**（`library_button`/`achievement_button` 只在 hud2.xui 里，是定位「EXE 绑的是 hud2.xui 而非 hud.xui」的决定性证据）。

### 1.3 装配分工（已证）

| 元素 | 由谁装配 | 证据（函数 / VA / 串） |
|---|---|---|
| 按钮行（信息/背包/任务/技能/拍卖/冒险团/菜单/商城/技能1-2/经验开关） | **布局 xui**（`hud2.xui`）+ EXE 按名取件 | `sub_1F7BCF0` 取件点 `0x1F7CE33…0x1F7E341` |
| 疲劳条 / 加速 | **布局 xui**（`active_fatigue_accel` + `fatigue_accel_checkbox`） | 同上 `0x1F80BB1` / `0x1F80C62` / `0x1F80D1E` |
| **HP/MP 球器皿** | **EXE 装配** | `sub_1CBD4A0` `[0x1CBD4A0,0x1CBDFE3)`；`UI/HUD/hpmp_vessel.ani` @ `0x1CBDA7F`,`0x1CBDAE3`；`UI/HUD/Blood_Mage_MP_01.ani` @ `0x1CBDB47`、`_02` @ `0x1CBDBAB` |
| **球体环 / 赛季环** | **EXE 装配** | 管理器 `sub_1F7BCF0`：`Interface2/hud/OrbHor.img` @`0x1F7D52C`；`OrbSeason_Red_00.ani`@`0x1F7D381`、`Blue`@`0x1F7D3EB`、`OrbHorRed_00.ani`@`0x1F7D455`、`OrbHor_00.ani`@`0x1F7D4BF` |
| **等级 / 数字** | **EXE 装配** | `Interface2/hud/Level02.img` @`0x1F7D84D`；`Common/digit/Level02/Level02.img`；`Common/digit/SP/SP.img`@`0x1F7D724`、`SP02.img`@`0x1F7D752`；`Interface/digit/redyel_stroke_small.img`@`0x1F7D928` |
| **技能快捷栏 / 扩展技能栏 / 换槽键** | **EXE 类 `CNRDBaseInterface` 绘制** | `drawSkillQuickSlot` → `sub_1F7A130`；`drawExSkillQuickSlot` → `sub_1F4A140`；`drawBaseSkillQuickSlot` → `sub_1F78980`；`drawSkillSlotSwapButton` → `sub_1F4B440`；`procHotKey` → `sub_1F4F650`。图集 `Interface/ExSkillQuickSlot.img`@`0x1F7CAC6`、`Interface/keyshortcut.img`@`0x1F7C826` |
| **状态图标行（buff/活动）** | EXE（**无 xui 控件**） | `Interface/status_icon.img`（blob `0x4508248`）消费者 = `sub_1CC3A60` 与管理器 `sub_1F7BCF0`@`0x1F7C2E3`；`Interface/status_icon_cn.img`@`0x1F80AEF`；活动信息图标 `Interface2/HUD/Information_button/Information_button{,_cn,_jp,_univ}.img`、`Interface2/hud/information_button/information_button.img` |
| **底部主菜单窗** | EXE 加载 `UI/HUD/MainMenuWindowVer2.xui` | blob `0x48D4028`，引用点 `0x308AEBA`，函数 `sub_30851B0`。该 xui 引用 `Interface2/hud/Menu_iconVer2.img` / `Menu_iconVer2_cn.img` / `Interface/windowcommon.img` |

### 1.4 关键否证：90CN **没有** `InfomationButtonFolderBox`（已证）

```
grep -ic "InfomationButtonFolderBox" 90-CNC\任务区\20260929-90CN字符串与PE工具\index\strings_all.txt  → 0
```
90CN 只有 `CNRDSkillFolderBox`（`0x1A97A9D`）与 `CNSlideFolderBox`（`0x1A97EFD`）。
⇒ 「把一排活动/系统图标折叠成一个按钮」是 **115US 新增的控件类行为**，不是 90CN 的样式；90CN 侧那排图标由 EXE 直接绘制（无 folder 概念）。

---

## 2. 115US：中央主 HUD 的对应实现（问题 2）

### 2.1 顶层布局：`UI/HUD/2026/main.xui` → UIPath 数据驱动三区（已证）

| 项 | 值 |
|---|---|
| xui 串 | `UI/HUD/2026/main.xui` |
| blob VA / foff | `0x149CF4310` / `0x9CF4310` |
| 唯一引用点 | `0x143046561`（`lea rcx` + `0x143046568 call` stub）→ `0x14304657A call 0x145F6C080`（`<HUD窗口>::LoadXui`） |
| 解析器 | `0x143046470`，`.pdata [0x143046470, 0x143049BBD)`，**81 条 xorstr** |
| 管理器 | `0x145526430`，`.pdata [0x145526430, 0x14552C1FB)`（≈24KB），**106 条 xorstr**；`0x145526F43 call 0x143046470`；自身被 `0x145511F70`@`0x145513A64` 调用 |

`main.xui` 用 `UIPath` 加载 4 个容器（`hud-port\xui\us_ui_hud_2026_main.xui.xml`）：

```xml
<UIContainer ID="STR:center" Pos="VECTOR:208, -13" Size="VECTOR:385, 89" UIPath="STR:UI/HUD/2026/center.xui" />
<UIContainer ID="STR:left"                        Size="VECTOR:210, 76" UIPath="STR:UI/HUD/2026/left.xui"   />
<UIContainer ID="STR:right"  Pos="VECTOR:572, 0"  Size="VECTOR:228, 76" UIPath="STR:UI/HUD/2026/right.xui"  />
```

⇒ **子面板内容/位置/图集全在 PVF，EXE 只硬编码「主入口 + 主图集」两条串**（B′ 立论成立）。

### 2.2 2026 解析器 `0x143046470` 的取件名（81 条，已证）

`hud` / `drawOrder%i` / `center` / `left` / `right` / `shadow` / `normal` / `back` / `simple` / `afterBack` / `afterGauge` / `invisible` / `lowHpAlarm` / `loop`/`start`/`end` / `hp`/`mp`/`shield` / `custom0`/`custom1` / `gauge`/`edge`/`ani`/`loss`/`over` / `special%d` / `itemSlot%d` / `creatorsSlot`/`demonicSlot`/`normalCharacterSlot` / `skillSlot%d` / `exSkillSlot%d` / `fatigueGauge`/`fatigueGaugeBack`/`fatigue`/`accel`/`accelEdge` / `selectExpComBox`/`expBarLv`/`expBarHonorLv`/`expBarPvpGrade`/`expBarFameValue`/`expSeasonLv`/`expRemainSp`/`expBarSelectBox`/`expBack`/`expBar` / `shieldPercent_img`/`shield_numset`/`shieldFloat_numset` / `skillSwapSlot` / `lvNumberSetStartPos` / `buffCoolTimeDrawStartPos`/`buffIconOptionButton` / `skillCoolTimeDrawStartPos` / `hpStartPos`/`mpStartPos` / `skill1_button`/`skill2_button` / `hudOptionButton` / **`informationFolder`** / `ShiledGaugeEffect` / `HPMPPercentage` / `quickSlotAutoUsePanel`(=`quickSlotAutoUseOptionPanel`) / `quickSlotOptionButtonBg`/`quickSlotOptionButton` / `cerashop_button`；外加图集 `Interface2/hud/2026/HUD.img` @`0x143048C60`。

### 2.3 各元素落点（已证）

| 元素 | 2026 落点 |
|---|---|
| 血球/蓝球 | `center.xui`：`back`(idx2, 385×97) + `hpStartPos`(16,22) 58×58 + `mpStartPos`(310,22) 58×58 + `special0..3` + `ShiledGaugeEffect`(CNGaugeVer3) + `HPMPPercentage` + `shield`(数字) + `simple_hpmp.xui` 容器 |
| **球体装配（EXE）** | 球器皿 ANI 装配 `0x145215A90` `[..,0x1452163FB)`：加载 `Interface2/HUD/2026/HUD.img`@`0x145215FA5`、**`UI/HUD/hpmp_vessel.ani`@`0x14521602D`/`0x1452160A9`**、`UI/HUD/hud_event/summer_2019/hpmp_vessel_event_1_top.ani`、`UI/HUD/hud_event/Blood_Mage_MP_{01,02}_event_1.ani`、`UI/HUD/Blood_Mage_MP_{01,02}.ani`、`Interface2/HUD/2026/HPMP_vessel.img`@`0x14521739B`。调用者：`0x14551F470`（2 处）、`0x14552D770`（管理器内 @`0x1455270A9`）。另有 2026 仪表盘选择器 `0x144A7AF60`（`Interface2/HUD/2026/HPMP_vessel.img`，状态码 `0xf/0x14..0x17 → [rbx+0x58]=1..7`，无直接 caller ⇒ 虚表调用） |
| 技能栏 | `center_default.xui`：`exSkillSlotPanel`(27,-2) 7×32×32 + `skillSlotPanel`(27,28) 7×32×32，`2026/HUD.img` idx13；`skill1_button`/`skill2_button`(NinePatch)；`learnedSkill` |
| 物品快捷槽 | `left.xui`：`itemSlotPanel`(3,41) 6×32×32，`2026/HUD.img` idx15；另有 `quickSlotAutoUseOptionPanel`、`quickSlotOptionButtonBg/Button`、`buffCoolTimeDrawStartPos` |
| 经验条 | `right.xui`：`expBack`(2,47,idx8) › `expBar`(76,18,idx9) + `expBarLv`/`expBarFameValue`/`expBarPvpGrade`/`expBarHonorLv`/`expSeasonLv`/`expRemainSp`/`selectExpComBox`(NinePatch) |
| 疲劳条 | `right.xui`：`fatigueGaugeBack`(75,46,idx6) › `fatigueGauge`(idx7) + `fatigue`(idx47) + `accel`(ANI `UI/HUD/HUD_bar.ani`) + `accelEdge`(`2026/HUD_bar_ani.img` idx3) + `fatigue_accel_checkbox`(43–46) |
| 按钮行 | `right.xui`：`myinfo_button`(7,27)/`inventory_button`(25,27)/`skill_button`(44,27)/`quest_button`(63,27)/`auction_button`(82,27)/**`adventure_button`**(101,27,2026 新增)/`main_menu`(119,26)/**`informationFolder`**(143,26)/`cerashop_button`(168,26) |
| **状态图标群** | `right.xui` 的 `<InfomationButtonFolderBox ID="STR:informationFolder" … widthMaxCount="7" normalAniPath="UI/HUD/2019StyleHUD/Animation/InformationNoti_Normal00.ani" notifyAniPath="…Alarm00.ani" />` |
| 底部主菜单窗 | `UI/HUD/MainMenuWindowVer3.xui`（blob `0x14B0BDF20` @`0x1467654E7`）+ `MainMenuIconVer3.xui`（`0x14977F840`）+ `MainMenuNewTagVer3.xui`（`0x14977FA20`）+ `MainMenuStaticIconVer3`（由 PVF） |
| 事件通知条 | 纯代码创建 `CNRDEventNotificationBar`（管理器 `0x145528F64` → `0x14552CAE0` → `0x1455A6B10`），**无 xui** |

---

## 3. 逐元素对照表（问题 3）

> 列「90CN 用哪个 xui 控件 + 哪个图集哪几帧」↔「115US 2026 用什么」+ 差距。
> 标 [X] = 差距需动 EXE；[P] = 可纯 PVF 改；[N] = 需补 NPK。

| # | 元素 | 90CN（目标） | 115US 2026（现状） | 差距 / 可改性 |
|---|---|---|---|---|
| 1 | **血球** | EXE 装配；`UI/HUD/hpmp_vessel.ani` + `Blood_Mage_MP_{01,02}.ani`；环 `interface2/hud/OrbHor.img`+`OrbSeason_Red_00.ani`；位置由 EXE 常量 | `center.xui` 占位 `hpStartPos`(16,22) 58×58；EXE 装配 `0x145215A90`（**同款经典 ANI** + `2026/HPMP_vessel.img`）；`0x144A7AF60` 选帧 | 位置 [P]（改 `hpStartPos`）；器皿外观 **图集换代** → [N] 需补 90CN 球图集帧，或 [X] 改 `0x14521739B` 的 2026 图集串 |
| 2 | **蓝球** | 同血球（`mpStartPos` 侧） | 同上（`mpStartPos`(310,22)） | 同上 |
| 3 | **技能栏 QWERTY/ASDFGH** | EXE `CNRDBaseInterface::drawSkillQuickSlot`/`drawExSkillQuickSlot`；**布局由 EXE 常量**，`hud2.xui` 无槽位控件 | `center_default.xui` `skillSlotPanel`/`exSkillSlotPanel` 各 7 槽 32×32；EXE 同类绘制 | 槽位**位置/数量 [P]**（改 `center_default.xui` 的 `Pos/Size/子控件数`）；热键字母随槽位 [P] |
| 4 | **物品快捷槽 1–6** | EXE 绘制；`hud2.xui` 无槽位控件 | `left.xui` `itemSlotPanel` 6×32×32 | 位置 [P]；外观 [P]（`imageIndex` 指向经典 `hud.img` 帧）|
| 5 | **状态/活动图标群（HUD 上方那排）** | **EXE 直接平铺绘制**；`Interface/status_icon.img`/`status_icon_cn.img` + `Information_button*.img`；**无 folder 类** | `right.xui` **`informationFolder` = `InfomationButtonFolderBox`** 折叠成 1 个按钮（`widthMaxCount=7`） | **核心差距**：折叠↔平铺是**控件类行为 [X]**（属性解析 `0x14332A020`、排布 `0x14332D230`、按 ID `informationFolder` 绑 vtable）；PVF 只能改位置与上限 |
| 6 | **疲劳值条** | `hud2.xui` `active_fatigue_accel`(240×27, ANI `UI/HUD/HUD_bar.ani`) + `fatigue_accel_checkbox` + `active_fatigue_accel_fire` | `right.xui` `fatigueGaugeBack`›`fatigueGauge` + `fatigue` + `accel` + `accelEdge` + `fatigue_accel_checkbox` | 位置 [P]；外观 [P]（指经典帧）/ [N]（`HUD_bar_ani.img` 115US 有 827B 小图，90CN 无该名）|
| 7 | **菜单（main_menu）** | `hud2.xui` `main_menu`(399,54) 54×29，`HUD02.img` 68–71 | `right.xui` `main_menu`(119,26) 27×27，`2026/HUD.img` 92–95 | 位置/尺寸/帧 **[P]**（A2 已给出映射） |
| 8 | **商城（cerashop）** | `hud2.xui` `cerashop_button`(454,54) 54×29，`HUD02.img` 72–75 | `right.xui` `cerashop_button`(168,26) 64×28，`2026/HUD.img` 38–41 + `Cerashop_New_Noti_00.ani` | **[P]** + 可关红点动画 |
| 9 | **经验/等级条** | EXE 绘制（`hud2.xui` 只有 `exp_toggle_button`）；图集 `Level02.img`/`Common/digit/Level02` | `right.xui` `expBack`/`expBar` + 6 个 `exp*` 子件（NinePatch） | 位置/图集 **[P]** |
| 10 | **底部主菜单窗** | EXE 加载 `UI/HUD/MainMenuWindowVer2.xui`（`Menu_iconVer2*.img`） | EXE 加载 `UI/HUD/MainMenuWindowVer3.xui`（`Menu_iconVer3*.img`） | **[EXE/等长路径补丁 或 PVF 重写 Ver3]**；注意 115US 无 `Menu_iconVer2_cn.img`、无 `MainMenuIconVer2.xui` |
| 11 | **按钮行 5 图标（信息/背包/技能/任务/拍卖）** | `hud2.xui` (274..374,54) 24×29，`HUD02.img` 5–19 | `right.xui` (7..82,27) 19×25，`2026/HUD.img` 16–25 | **[P]**（A2 已产出经典帧映射候选 `candidate/C2`） |
| 12 | **冒险团按钮** | 无（经典用 `AdventurerHudUi.xui`） | `right.xui` `adventure_button`(101,27) + `adventurerhudui.xui` | 90CN 无 ⇒ 需隐藏/替换 **[P]**（`IsVisible=false`）或改图 |

---

## 4. 115US EXE 是否还保留经典 HUD 的装配代码（问题 4，**决定性**）

### 4.1 分层结论

| 层次 | 是否保留 | 证据 |
|---|---|---|
| **经典「布局」加载点** | ❌ **没有** | `xorstr_current.txt` 全量 216,815 条 + EXE 明文/UTF-16 扫描：**无** `ui/hud/hud.xui`、`UI/HUD/HUD2.xui`、`2019stylehud/*` 串；`ui/hud/` 全部加载点仅 `2026/*`、`MainMenuWindowVer3.xui`、`MainMenuIconVer3.xui`、`MainMenuNewTagVer3.xui`、`CustomMessageBar.xui`、`quiclSlotAutoUseOptionWindow.xui` |
| **经典「元件」装配（球体）** | ✅ **保留且在役** | `0x145215A90` 加载 `UI/HUD/hpmp_vessel.ani`（经典路径，**该 ANI 实测存在于 115US `Script.pvf`**）、`UI/HUD/Blood_Mage_MP_{01,02}.ani`；被 `0x14551F470`/`0x14552D770`（均在 HUD 管理器簇内）调用 |
| **经典控件名取件** | ✅ 保留（遗留、取空） | 管理器 `0x145526430` 取 `active_fatigue_accel`@`0x14552A5E4`、`newly_shield`、`newly_skill`、`fatigue_accel_checkbox`；子函数 `0x145520600`/`0x14551D3D0` 取 `cerashop_button`/`skill1_button`/`skill2_button`/`main_menu`/`active_fatigue_accel`。其中 **`active_fatigue_accel` 在任何 2026 xui 中都不存在**（已 grep 全部 `us_ui_hud_2026_*.xml`）⇒ 属遗留取件，运行期返回空 |
| **经典布局解析器** | ❌ 没有 | 只有 2026 解析器 `0x143046470`（81 名，见 §2.2） |
| **新折叠控件类** | ➕ 115US 新增 | `InfomationButtonFolderBox` 8 处串（类名 blob `0x14A6C9CD8`，类型注册桩 `0x144FEFDA0`@`0x144FEFDF1`，源 `…/RDAR/InformationButtonFolderBox.cpp`）；**90CN 0 命中** |

### 4.2 对「改路径补丁是否可行」的判定

- 上游两处同尺寸 `.rdata` 串补丁（`UI/HUD/2026/main.xui`→`UI/HUD/hud.xui`、`Interface2/hud/2026/HUD.img`→`Interface2/HUD/HUD.img`）**单独落必坏**：
  ① 2026 解析器 `0x143046470` 按 **2026 容器名**（`hud`/`center`/`left`/`right`/`drawOrder%i`）取件，经典 `hud.xui`/`hud2.xui` 是**平铺控件**，无这些名字 ⇒ 取件全空、HUD 残缺；
  ② 且 `hud.xui` 在 90CN 也非现役布局（现役是 `hud2.xui`），指向它更没有意义。
- ⇒ **替代方案（team-lead 提示的那条）成立且是唯一正路**：**把经典 `hud2.xui` 的控件树「翻译」成 2026 解析器认识的控件名**，让 2026 解析器去装配经典外观。见 `中央主HUD_复原方案.md` §2。

### 4.3 补充：EXE 允许自由改时的额外空间

- 球体元件代码在役 ⇒ 若只想换球图集，可改 `0x14521739B` 处的 2026 图集串（`Interface2/HUD/2026/HPMP_vessel.img`）或直接换 NPK 内该条目（**注意**：与 90CN 帧数/尺寸不同，见 §5.3 的 NPK 差异）。
- 底部菜单窗是**等长路径**（`Ver3`→`Ver2`）⇒ 存在**干净的单点字节补丁**（已产出候选字节，见复原方案 §1）。「活动图标平铺」若要做，需重写 `InfomationButtonFolderBox`（无单点补丁）。

---

## 5. 证据与复现

### 5.1 命令

```bash
# 115US：函数调用者扫描（x64 直接 call/jmp rel32 → .pdata 归属）
python center-hud\_callers.py 0x145215a90 0x143046470 0x145526430 0x14332a020 0x14332d230 0x144fefda0
#   → 0x143046470←0x145526f43(0x145526430); 0x145215a90←0x14551f470×2,0x14552d770; 0x145526430←0x145511f70@0x145513a64

# 115US：VA 区间内 xorstr 提取
python center-hud\_range_strings.py 0x143046470 0x143049bbd      # 2026 解析器 81 串
python center-hud\_range_strings.py 0x145215a90 0x1452163fb      # 球体装配 9 串
python center-hud\_range_strings.py 0x14551f470 0x1455205f2      # 球体子装配 8 串

# 90CN：corpus（无需 IDA）
awk -F'\t' 'tolower($6)=="0x1f7bcf0"' 90-CNC\逆向库\corpus\xorstrings.tsv   # 管理器 113 串
awk -F'\t' 'tolower($2)=="0x4569ee4"' 90-CNC\逆向库\corpus\xorstrings.tsv   # HUD2.xui 唯一引用 0x1f7c5ec
# 90CN：反汇编（idalib）
python 通用工具区\逆向工具\ida_query\ida_query.py --db 90-CNC\逆向库\DNF.exe.i64 \
  --corpus 90-CNC\逆向库\corpus func 0x1F7BCF0 --asm

# 两代串全库否证
grep -ic "InfomationButtonFolderBox" 90-CNC\...\strings_all.txt        # 0
grep -c  "InfomationButtonFolderBox" exe-index\xorstr_current.txt      # 8
grep -iE "'UI/HUD/[A-Za-z0-9_]+\.xui'" exe-index\xorstr_current.txt    # 115US 全部 UI/HUD 加载点

# PVF：经典 ANI 存在性
PVF_PATH=./Script.pvf PVF_CLIENT_EXE=./DFO.exe PVF_TEXT_ENCODING=utf-8 \
  dotnet Pvf110.Cli.dll search "hpmp_vessel" "" all
#   → ui/hud/hpmp_vessel.ani  type=1 ；ui/hud/hud_event/hpmp_vessel_event_1.ani
```

### 5.2 NPK 实测（`npkutil list / hash-entry`）

| 条目 | 115US | 90CN | 判 |
|---|---|---|---|
| `sprite/interface2/hud/hud.img` | entry 23，off 2734250，509866B，sha256 `40234e11…d559` | entry 4，off 304757，509866B，同 sha256 | **逐字节相同**（现役已存在） |
| `sprite/interface2/hud/hud02.img` | 468147B，`45a7b68d…` | 484266B，`f0c4364f…` | **不同** |
| `sprite/interface2/hud/hpmp_vessel.img` | 443920B，`caed7854…` | 164549B，`a492c460…` | **不同** |
| `sprite/interface2/hud/orbhor.img` | 64159B | 同 sha256 | **相同** |
| `sprite/interface2/hud/orbhorred.img` | 62448B | 同 sha256 | **相同** |
| `sprite/interface2/hud/orbseason.img` | 262684B | 同 sha256 | **相同** |
| `sprite/interface2/hud/orbseasonblue.img` | 259723B | 同 sha256 | **相同** |
| `sprite/interface2/hud/level02.img` | 3119B | 2513B | 不同 |
| `sprite/interface2/hud/advhud.img` | 28356B | 36466B | 不同 |

115US 独有（90CN 无）：`menu_iconver3.img`、`menu_iconver3_icon*.img`、`hudskill.img`、`hudtabicon.img`、`hud_alert.img`。
90CN 独有（115US 无）：`hud_cn.img`、`level03.img`、`menu_iconver2_cn.img`、`menu_icon_cn.img`。

115US `sprite_interface2_hud_2026.NPK`（10 条）：`2026/blood_mage_mp_01/02.img`、`2026/hpmp_gaugebar{,_loop,_lowhp}.img`、`2026/hpmp_vessel.img`(139753B)、`2026/hud.img`(282518B)、`2026/hud_adv.img`、`2026/hud_bar_ani.img`、`2026/hud_creator.img`。

### 5.3 90CN 激活 HUD 的上下文（反汇编）

见 §1.1 反汇编片段与 `center-hud\_90cn_hudmgr.asm`（`ida_query func 0x1F7BCF0 --asm`，8,077 行）。

---

## 6. 未闭合

1. **90CN `hud.xui` 的真实用途**：90CN PVF 里存在但 EXE 无引用。是老版本残留，还是某个非默认模式的备选（经 ID 表/配置间接加载）——**未闭合**；不影响「现役布局 = hud2.xui」的判定（`HUD2.xui` blob 全库仅 1 引用、入口无分支）。
2. **球体实际取用哪套图集**：`0x145215A90` 同时加载经典 `UI/HUD/hpmp_vessel.ani` 与 `Interface2/HUD/2026/HPMP_vessel.img`；`0x144A7AF60` 只用 2026 图集。两者在何种状态下各生效**未逐路径验证**（需实机或调试器）。
3. **115US 管理器中遗留经典名的取件点是否有条件分支**（是否在某模式下会被「激活」而非取空）——已证无第二份布局可切，故不影响结论，但未逐点确认。
4. **`InfomationButtonFolderBox` 的 90CN 等价绘制路径**：90CN 的状态/活动图标行由 EXE 平铺绘制，具体绘制函数未定位（只定位到 `Interface/status_icon.img` 的两个消费者 `sub_1CC3A60` 与管理器）。做「平铺还原」需定位该绘制函数。
5. **`hud-port` 上游产物与本次的差异**：`atlas_report.md` §1.1 判定「115US 缺 `interface2/hud/hud.img`」已**过期**（现役 NPK 已有该条目，见 §5.2）；以本次实测为准。

---

## 7. 双侧 EXE 深潜：装配流程 / 控件类 / 构造与取件函数（反汇编证据）

> 本节为第二轮「进 PE 摸装配流程」的产物。115US（x64）本目录 `asm\*.asm` 已导出；90CN（PE32）见 `_90cn_hudmgr.asm` 与 `ida_query --db … disasm`。
> 工具：本目录 `_dump_115us_funcs.py`（capstone + `pe_reverse`）、`通用工具区\逆向工具\ida_query\ida_query.py`（90CN `.i64` + corpus）。

### 7.1 115US 装配流程（x64）

**(a) 控件类本体 / 构造 / 取件**（决定性，本次新证）

| 角色 | 地址 | 证据 |
|---|---|---|
| HUD 窗口对象分配 | `0x1430464CC mov ecx,0x88` + `call 0x146E8BA20` | 分配 136B；随后 `0x14304650B mov [r15+0x60], rax` |
| HUD 窗口**构造** | `0x145F6A730` | 函数体 `0x145F6A751 lea rax,[rip+0x4A29518]` → `0x145F6A758 mov [rcx],rax` ⇒ **安装 vtable `0x14A993C70`** |
| **vtable** | `0x14A993C70`（.rdata），**4 个虚函数** | `[0]=0x145F6AA20`（标量删除/析构）、`[1]=0x14014DE90`、`[2]=0x145F6D760`、`[3]=0x145F6CF30`（`[4]` 之后已是 .rdata 邻接数据，非虚表） |
| `<HUD窗口>::LoadXui` | `0x145F6C080` | 参数 `rcx=窗口对象, rdx=路径(wchar), r8b=flag`；体内 `0x145F6C0BD mov rax,[rcx+0x30]; test; je` 为「无 UI 管理器则直接返回」保护 |
| `<HUD窗口>::GetControl` | `0x145F6B5E0` | `rcx=窗口对象, rdx=输出, r8=名字`；例：`0x14304659C call 0x145F6B5E0` 取 `hud` |
| xorstr 解码 stub | `0x146E8C7D0`（wchar） | 全篇串均经它 |

> **RTTI 说明**：115US **无 `. ?AV…@@` RTTI 串**（对整 EXE 正则扫描 `Hud|HUD|Interface|Base` 类名 **0 命中**）⇒ 类名只能从 xorstr 的**类名注册串**取（如 `InfomationButtonFolderBox`，blob `0x14A6C9CD8`，注册桩 `0x144FEFDA0`@`0x144FEFDF1`）。vtable `0x14A993C70` 的 `[-8]` 指向的 COL 不含有效 TypeDescriptor，无法由此取名。

**(b) 装配顺序**（`asm\143046470_2026_布局解析器.asm`，3,438 条指令）

```
0x1430464CC  mov ecx,0x88 / call 0x146E8BA20        ; 分配 HUD 窗口对象
0x1430464E2..0x143046501  ... / call 0x145F6A730     ; 构造（装 vtable 0x14A993C70）
0x14304650B  mov [r15+0x60], rax                     ; HUD 窗口对象存入 this
0x143046556  cmp qword [r15+0x60],0 / je 0x143049B7E ; 唯一分支=非空保护
0x143046561  lea rcx,[rip+0x6CADDA8]                 ; -> blob 0x149CF4310 "UI/HUD/2026/main.xui"
0x143046568  call 0x146E8C7D0                        ; xorstr
0x14304657A  call 0x145F6C080                        ; LoadXui(path,0,0)
0x143046583  lea rcx,[rip+0x6CADDBE]  (= "hud") / call 0x145F6B5E0   ; GetControl("hud")
0x1430465AC  call 0x1401E5080                        ; 存入 [r15+0x2530]
0x143046600  loop: lea rcx,[rip+…] (= "drawOrder%i")
0x14304661D  call 0x146E8CF20                        ; sprintf 生成 drawOrderN
   …随后按 §2.2 的 81 名逐个 GetControl…
0x143048C60  lea rcx,[Interface2/hud/2026/HUD.img]   ; 主图集
0x1430497AB  … "informationFolder"                  ; 折叠控件绑定
```

**(c) 子 xui 加载顺序**：EXE 只加载 `main.xui`；`center`/`left`/`right` 及其下 `center_default`/`center_creator`/`center_demonic`/`simple_hpmp` **全部由 UI 框架按 `UIPath` 递归加载**（EXE 代码中无这些路径串）——这是「改 PVF 即可换几何」的机制性依据。

**(d) 图集取帧路径**

| 路径 | 函数 | 证据 |
|---|---|---|
| 球器皿 ANI 装配 | `0x145215A90`（658 条指令，`asm\145215a90_球体装配.asm`） | 逐 `[rdi+0x410/0x420/0x430/0x440…]` 槽位 `call 0x144724390`(ANI 载入) + `0x1401E5080`(赋值)；串：`Interface2/HUD/2026/HUD.img`、`UI/HUD/hpmp_vessel.ani` ×2、`Blood_Mage_MP_{01,02}.ani`、`…/2026/HPMP_vessel.img` |
| 仪表盘/球百分比取帧 | `0x144A7AF60`（247 指令，`asm\144a7af60_2026仪表盘选择器.asm`） | `cmp edx,0xf` → `mov [rbx+0x58],1..7`；`edx∈{0x14,0x15}` 走 `0x144548DA0` 路径条；`edx∈{0x16,0x17}` 走 `0x144548C10`；图集 `Interface2/HUD/2026/HPMP_vessel.img` |
| 折叠控件属性/排布 | `0x14332A020` / `0x14332D230` | 见 `asm\` 两个文件；`widthMaxCount` 默认 `mov r8d,7`@`0x14332A201` |

### 7.2 90CN 装配流程（PE32）

| 角色 | 地址 | 证据 |
|---|---|---|
| HUD 窗口对象分配 | `0x1F7C596 push 54h` + `0x1F7C598 call sub_759030` | 分配 84B |
| HUD 窗口**构造** | `0x1F72DE0` | `ecx=新对象, [ebp+arg_0]=?`；`0x1F72E26 mov dword [esi],0` / `[esi+4],0` ⇒ **对象首字段非 vtable**（非多态或 vtable 在子对象），随后 `call sub_1619B00` |
| **LoadXui** | `sub_26E2BF0` | `0x1F7C5F8 call sub_26E2BF0`（`ecx=[esi+54h]=HUD窗口, arg=path`）；体内 `0x26E2C23 mov eax,[esi+28h]; cmp; jz` 为「无 UI 管理器则返回」保护 |
| **GetControl** | `sub_26E0530` | `0x1F7CE38 mov ecx,[esi+54h]` + `0x1F7CE46 call sub_26E0530`（`out=[ebp-0x470], name="myinfo_button"`） |
| vtable（技能栏类） | `CNRDBaseInterface` | 方法串：`drawSkillQuickSlot`、`drawExSkillQuickSlot`、`drawBaseSkillQuickSlot`、`drawSkillSlotSwapButton`、`procHotKey`…（见 §1.3） |

**装配顺序**（`_90cn_hudmgr.asm` 0x1F7C5D9 起）：

```
0x1F7C598  call sub_759030            ; operator new(0x54)
0x1F7C5C1  call sub_1F72DE0          ; 构造 HUD 窗口
0x1F7C5DC  mov [esi+54h], eax         ; 存入 this
0x1F7C5DF  test eax,eax / jz          ; 唯一分支=非空保护
0x1F7C5EC  call ev_xorstr_stub_wchar  ; "UI/HUD/HUD2.xui"
0x1F7C5F8  call sub_26E2BF0           ; LoadXui
0x1F7C60A  call ev_xorstr_stub_wchar  ; "Interface2/HUD/HUD.img"
0x1F7C67A  call ev_xorstr_stub_wchar  ; "Interface2/HUD/Aura_gauge/Aura_gauge.img"
0x1F7CE46  call sub_26E0530           ; GetControl("myinfo_button") …逐个
```

### 7.3 两代装配模型对照（结论）

| 维度 | 90CN | 115US |
|---|---|---|
| 布局 xui | `ui/hud/hud2.xui`（**flat**） | `UI/HUD/2026/main.xui` → `UIPath` → 子 xui（**树状**） |
| 子 xui 加载者 | 无（无子 xui） | **UI 框架**（按 `UIPath`），非 EXE |
| HUD 窗口构造 | `sub_1F72DE0`（0x54B） | `0x145F6A730`（0x88B，vtable `0x14A993C70`） |
| LoadXui | `sub_26E2BF0` | `0x145F6C080` |
| GetControl | `sub_26E0530` | `0x145F6B5E0` |
| 元素来源 | 球/技能栏/物品槽/经验/状态图标 **全 EXE 绘制**；按钮行/疲劳在 xui | 全部在 xui（2026 子面板）；EXE 装配球、取帧、绑数 |
| 状态图标群 | EXE 平铺（无 folder 类） | `InfomationButtonFolderBox` 折叠 |

⇒ **同一套「LoadXui + GetControl(name)」骨架**，两代的差异全在「布局数据（xui）」与「哪一代的元件装配代码」。这正是 M1（PVF 重排）能成立、而 M4（直接换路径）会坏的结构性原因。
