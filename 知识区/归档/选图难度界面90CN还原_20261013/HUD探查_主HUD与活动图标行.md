# 主 HUD 还原 90CN（HUD 上方活动/系统图标行）—— 探查记录

状态：**探查阶段**（用户 2026-10-13 要求"先深度探查能不能改、怎么改"）。参照：`D:\90CN标准参考.mp4`（90CN 标准）对 `D:\QQ录屏_轻量版.mp4`（115US 现状）。抽帧与对照图在 `work/hud/`。

## 1. 用户指认的差异

| | 90CN（目标） | 115US（现状） |
|---|---|---|
| 主 HUD 上方 | 有一排**系统/活动小图标**（绿=幸运值、角色头像、`D`、骰子…）＋ `幸运值` 文本 ＋ `EXP-UP` 经验条，位于主条**上方** | 这一排看不到；相关入口被收进**"活动"按钮** |
| 底部左 | HP 球 `100%`、`Lv 4`、数字槽位 1–6 | HP 球 `70.8%`、技能槽直接排布 |
| 底部右 | MP 球 `100%`、技能槽 `Q W E R T Y / A S D F G H`、`冒险团 00`、`80` | MP 球 `89.2%`、`商城`／一排小图标（盾、盔、金、`商城`、齿轮、树…）＋绿条计数 |

即：**90CN 把系统/活动图标平铺在主 HUD 上方；115US 把它们合并成一个"活动"按钮。**

## 2. 关键发现：主 HUD 在 PVF 里是 XUI，且存在**多代样式**

`Script.pvf` 的 `ui/hud/` 下同时存在多代 HUD 布局（说明 HUD **样式可切换**，不是纯硬编码）：

| 世代 | 条目 |
|---|---|
| 经典 | `ui/hud/hud.xui`、`ui/hud/hud2.xui` |
| 2019 版 | `ui/hud/2019stylehud/2019stylemainhud.xui`（＋ `_left` / `_center` / `_center_creator` / `_center_other` / `_center_demonic` / `_right` / `_select`） |
| 2026 版（最新） | `ui/hud/2026/main.xui`、`left.xui`、`right.xui`、`center.xui`、`center_creator.xui`、`center_default.xui`、`center_demonic.xui`、`simple_hpmp.xui`、`option.xui`、`preset_guide.xui` |
| 底部菜单图标 | `mainmenuiconver3.xui`、`mainmenustaticiconver3.xui`、`mainmenunewtagver3.xui`、`mainmenuwindow.xui`、`mainmenuwindowver2.xui` |
| 活动通知 | `ui/hud/eventnotification/eventnotification_00..03.ani`（＋ `.als`）、`inforadiowave.ani` |
| 信息通知（2019） | `ui/hud/2019stylehud/animation/informationnoti_normal00/01.ani`、`informationnoti_alarm00/01.ani` |
| 底部标签 | `ui/hud/bottabpanel_on_00/01.ani`、`bottabpanel_off_00/01.ani` |
| 冒险团 HUD | `ui/hud/adventurerhudui.xui`、`ui/hud/hud_event/adventurerhudui_event_1.xui`、`ui/hud/hud_event/hud_event_2.xui` |

**结论初判**：HUD 由 **XUI 布局 + EXE 逻辑**共同驱动；用户要的"90CN 经典 HUD ＋ 活动图标平铺在主 HUD 上方"落在 **PVF 的 `ui/hud/*` 布局 + 可能配套的 EXE 侧样式选择/绘制**。资源侧（`eventnotification_*`、`informationnoti_*`、`bottabpanel_*`）**都在**，说明"图标行"这件事资源齐备。

## 3. 待取证（决定"能不能改、怎么改"）

按 `dnf-ui-modification` 的判定流程，必须逐项落证，不得只看资源存在就当结论：

1. **当前真实生效的是哪份 hud xui**——`hud.xui` / `2019stylemainhud.xui` / `2026/main.xui` 三选一（或按场景切换）。判定手段：读三份 xui 的控件树，与 115US 录屏的实际 HUD 元素逐项对齐（HP 球位置、技能槽排布、底部菜单图标组），命中的那份才是真实引用。**这是本任务的第一决定性分支。**
2. **HUD 样式由谁选择**——是 `*.etc`/`.lst`/options 配置（→ 改 PVF），还是 EXE 硬编码的版本分支（→ 改 EXE 补丁）。对照 115US 与 90CN 两代客户端的相关读取点。
3. **活动图标行由谁绘制与显隐**——`eventnotification` / `informationnoti` 的消费者；115US 是否把它并入了单一"活动"按钮（对应 `mainmenuiconver3` 里的图标位）。
4. **90CN 参照侧的资源与布局**——在 `D:\Game\DNF\90-CNC\Script.pvf` 里取同一组 `ui/hud/*` 做对照（90CN 用的是 2019 之前的老 HUD），逐帧核对。

## 4. 与当前未完成项的耦合

- 本任务同样落在 **PVF**（`ui/hud/*`，必要时 `ui/etc` 或选项配置），而**当前 `Script.pvf` 被本包提权进程占用**（`DNF_Start.exe` 23228 / `dfolauncher.exe` 8220 / `wireprobe-pvf.exe` 28172），上一轮"底部横幅条"的候选已就绪但**尚未部署**。本任务的部署同样需要先解除占用。
- 若最终判定样式选择在 EXE 侧，则按用户授权走**逆向 + 最小字节补丁**路线（保留精确原字节与恢复方式）。

## 5. 决定性取证（本轮已完成）

### 5.1 两代的 HUD 世代对比（PVF 条目存在性）

| HUD 世代 | 115US | 90CN |
|---|---|---|
| 经典 `ui/hud/hud.xui` | **有**（3843 字符） | **有**（3851 字符） |
| `ui/hud/2019stylehud/2019stylemainhud.xui` | 有（1165 字符，控件 back/center/left/right/selectExp…） | **不存在** |
| `ui/hud/2026/main.xui` | 有（996 字符，drawOrder0..4 / hud / center / left / right） | **不存在** |

⇒ **90CN 只有经典 HUD 一代；115US 多了 2019 与 2026 两代**。用户要的 90CN 主 HUD ＝ **经典 `ui/hud/hud.xui`**。

### 5.2 经典 `hud.xui` 两代逐行比对

**几乎完全相同**：同控件 ID、同坐标、同图集 `interface2/HUD/HUD.img`：

- `myinfo_button` (283,52)、`inventory_button` (309,52)、`quest_button` (335,52)、`skill_button` (361,52)、`auction_button` (387,52) —— **这一排 y=52 的按钮就是"主 HUD 上方那一排图标"**；
- `main_menu` (413,52)、`cerashop_button` (466,52)、`skill1_button`/`skill2_button` (519,51)；
- `exp_toggle_button` (65,76)、`aura_gauge_lineardodge`、`fatigue_accel_checkbox` 等。

差异仅：`ScriptVer 1.0→1.1`、去掉默认的 `ButtonDrawType=NORMALIMAGE`、新增 `imageAutoResize`、`aura_gauge_lineardodge` 尺寸 48,48→21,21。

⇒ **目标布局与图集在 115US 内已经齐备且与 90CN 等价**；缺的不是资源，而是**"当前生效的是哪一代 HUD"**。

### 5.3 可行性判定

- **能改**。落点已收敛为"**HUD 世代选择机制**"：
  - 若由 PVF/配置（`*.etc`、`.lst`、options、`ui/hud/*` 的入口声明）决定 → **改 PVF 即可**（把生效布局切回经典 `hud.xui`，并让上方那排按钮组显示）；
  - 若由 EXE 硬编码的世代分支决定 → 按用户 2026-10-13 授权走**逆向 + 最小字节补丁**（保留精确原字节与恢复方式）。
- **下一步第一动作**：判定"当前真实生效的是哪一代"——不能只看条目存在。手段：读 `ui/hud` 下的入口声明/配置项，并在两代 EXE 里对比 HUD 世代的分支读取点；同时用 115US 录屏的 HUD 元素（HP 球、技能槽、底部菜单图标组）逐项对齐 `hud.xui` / `2019stylemainhud.xui` / `2026/main.xui` 三份布局，命中的那份才是真实引用（本技能 `dnf-ui-modification` §2 的强制流程）。
- 活动图标行的资源（`ui/hud/eventnotification/eventnotification_00..03.ani`、`2019stylehud/animation/informationnoti_*.ani`）在 115US 内均存在，属于"资源齐、显隐/布局待定"。

### 5.4 与部署阻塞的耦合

本任务落点同样在 **PVF**（`ui/hud/*`，必要时所含配置）。当前 `Script.pvf` 被本包提权进程占用（`DNF_Start.exe` 23228 / `dfolauncher.exe` 8220 / `wireprobe-pvf.exe` 28172），上一轮"底部横幅条"候选**仍未部署**。占用解除前无法落盘。

## 6. 产物

- 抽帧：`work/hud/cn90_*.png`（20 帧）、`work/hud/us115_*.png`（20 帧）
- 对照：`work/hud/sheet_cn90.png`、`sheet_us115.png`、`cmp_top_bottom.png`、`cn90_hud*.png`、`us115_hud*.png`、`*_above.png`
- HUD XUI 原文：`work/hud/xui/{us,cn}_ui_hud_*.raw`
