# exe_m6 — 中央主 HUD 经典装配复原（M6′，EXE 侧）

任务：`选图难度界面90CN还原_20261013` / 子任务 `center-hud` / 交付目录 `exe_m6`
日期：2026-10-13
作者：teammate `hud-exe-patcher`

> **纪律**：只读现役 `.\DFO.exe` / `Script.pvf`；所有产物只写本目录；未启动客户端/启动器；未部署。

---

## 1. 目录索引

| 文件 / 目录 | 内容 |
|---|---|
| `M6_设计.md` | **主设计**：控制流与对象布局实证、`LoadXui`/`GetControl` 调用约定、布局选型、`HudClassicInit` 伪码→汇编→机器码、代码洞放置方案、PE 头改动、补丁点总表、风险 |
| `M5_活动图标平铺_设计.md` | **第二步（未实现）**：活动图标「横向平铺」的 list item 结构实证 + `TileLayout` 设计 |
| `candidate\DFO.exe` | **打过补丁的候选 EXE**（由现役逐字节复制后仅改 3 段） |
| `candidate\DFO.patched.sha256` | 候选 sha256 |
| `patch_record\segment.json` | 补丁段主记录（对齐 `Server\client-patchs\` 既有格式） |
| `patch_record\guards.json` | 逐段守卫：段原/期望 sha256、紧邻上下文守卫布尔 |
| `patch_record\apply.py` | 落地 / 回滚 / 预检脚本（`--check` / `--apply` / `--restore`） |
| `patch_record\README.md` | 补丁记录格式与用法说明 |
| `校验.md` | 反汇编对照、字节级 diff、全文件其余未变证明、回滚步骤 |
| `_work\` | 复现脚本与中间产物：`build_m6.py`（生成候选）、`verify_m6.py`（校验）、`dump.py`（反汇编工具）、`cave.bin`、`mgr_full.asm`、提取的经典 xui 原文 |

---

## 2. 结论速览

| 项 | 值 |
|---|---|
| 方案 | hook HUD 管理器唯一调用点 `0x145526F43`（`call 0x143046470`）→ 新增代码洞 `HudClassicInit` `0x149185D70`（125 B） |
| 加载的经典布局 | **`ui/hud/hud2.xui`**（115US `Script.pvf` 实存 9,018 B type=3；与 90CN 现役布局同源；覆盖管理器全部经典取件名） |
| 回跳 | `0x145526F48` |
| 补丁点 | `text-virtual-size` @`0x2C0`(4B) / `hud-manager-parser-call` @`0x5526F43`(5B) / `hud-classic-init-cave` @`0x9185D70`(125B) |
| 候选 sha256 | `8168d8e76075957630f2f65fcb386007a7a36bef21704f6361e3e0860192a7fc` |
| 现役 sha256 | `daeb02d78e2ca9cb82e979f0399b9fd5bfe176cc128b14f8c77538e3e148c2c4` |
| M5′ | **设计完成，未实现**（未进入候选） |
| 运行期 | **未闭合**（本任务禁启动客户端） |

---

## 3. 与已落盘 M1（PVF 平移）的关系

- **M1**（`center-hud\` 既有产物）：纯 PVF 改 `ui/hud/2026/*.xui` 的 `Pos/Size/ImagePack/imageIndex`，让 2026 解析器装配出经典几何。**不动 EXE**；但受限于 2026 解析器的 81 个控件名与容器结构，且活动图标仍是折叠按钮。
- **M6′（本目录）**：直接让 EXE 加载经典 `hud2.xui`，回到经典「装配方式」本身。管理器**自带的经典取件名**（`myinfo_button`…`active_fatigue_accel`）随即命中。
- **二者互斥但可回退**：
  - M6′ 若实机生效 ⇒ **M1 的多余**（同一处 HUD 不必再平移），建议保留 M1 产物作回退（M1 零 EXE 改动、风险最低）。
  - M6′ 若实机不生效（见 `M6_设计.md` §8 风险）⇒ 用 `apply.py --restore`（或复制现役）回滚候选，继续走 M1。
- 目录分工：M1 产物在父目录 `center-hud\`（`M1_逐控件映射表.md`、`candidate\pvf_m1\`）；M6′ 全部产物在本目录 `exe_m6\`。

---

## 4. 需要先补的前置（最小补法）

| # | 前置 | 影响 | 最小补法 |
|---|---|---|---|
| 1 | `sprite/interface2/hud/hud.img` **未映射进 `NpkIndex.etc`**（NPK 有 24 条、ETC 23 条，缺的正是它） | 经典布局按钮/槽位可能**缺图**（控件仍在，不崩） | 走 `npkindex_sync` 的「新增路径」通道给 ETC 补 `sprite/interface2/hud/hud.img → (sprite_interface2_hud.NPK, offset, size)`（与 M1 的同一硬前置） |
| 2 | 实机验证 M6′（本任务禁启动） | 决定 M6′ 与 M1 的取舍 | 用候选 `candidate\DFO.exe` 在隔离环境实机跑：看主条/按钮行/球体是否按经典装配、有无闪退 |
| 3 | `.pdata` 缺洞条目 | 仅 SEH 展开时缺帧（低频） | 若实机遇展开异常，再补 RUNTIME_FUNCTION（需改 `.pdata` 的 RT 表，另立项） |
| 4 | M5′ 的折叠绘制路径未定位 | 影响活动图标平铺 | 见 `M5_活动图标平铺_设计.md` §4 |

**其它不需要**：经典 ANI（`UI/HUD/hpmp_vessel.ani`、`Blood_Mage_MP_*.ani`）与 `Interface2/HUD/hud.img` 的**包体**在 115US 现役已存在（`hud.img` 与 90CN 逐字节相同）。

---

## 5. 复现

```powershell
# 重新生成候选 + 补丁记录（会覆盖 candidate\DFO.exe）
python exe_m6\_work\build_m6.py
# 校验（diff 清单、守卫、全文件完整性）
python exe_m6\_work\verify_m6.py
# 补丁预检 / 回滚
python exe_m6\patch_record\apply.py --check   --client exe_m6\candidate\DFO.exe
python exe_m6\patch_record\apply.py --restore --client exe_m6\candidate\DFO.exe
```

依赖：`%USERPROFILE%\miniconda3\python.exe`（capstone 5.0.7、keystone 0.9.2）；逆向工具 `D:\Game\DNF\通用工具区\逆向工具\pe_static\pe_reverse.py`。
