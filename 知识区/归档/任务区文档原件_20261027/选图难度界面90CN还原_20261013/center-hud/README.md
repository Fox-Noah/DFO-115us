# center-hud —— 中央主 HUD 90CN 还原（机制对比 + 复原方案）

任务：`选图难度界面90CN还原_20261013` / 子任务 `center-hud`（执行者 hud90-mechanism）
日期：2026-10-13
目标：查清 **90CN 的「中央主 HUD」如何实现**、**115US 现役如何实现**，并给出**可执行的三域（EXE/PVF/NPK）复原落点**。

> 只读现役文件；**未启动客户端/启动器**；**未改** `DFO.exe` / `Script.pvf` / `ImagePacks2`；产物只写本目录。
> 部署由主线统一执行。

---

## 交付物

| 文件 | 内容 |
|---|---|
| **`M1_逐控件映射表.md`** | **M1 实施产物说明**：坐标标定（两代共用 800×600 虚拟空间，已验证）、逐控件映射表、M1 做不到的部分、球体图集闭环、落盘前置、候选与回读证据 |
| **`candidate\pvf_m1\Script.pvf`** | **M1 候选 PVF**（756,105,396 B，sha256 `1d21a77f…031e9`，**未部署**）：5 份 2026 子 xui 重排为经典几何 + 90CN `mainmenuwindowver2.xui` |
| **`candidate\exe_patch\menu_window_patch.txt`** | M1 可叠加的 EXE 等长路径补丁（原/期望字节、foff、守卫、回滚、自检回读） |
| `candidate\pvf_m1\{main,center,center_default,left,right}.{raw,xml}` + `cn_menu.raw` | 6 条被写入的条目原文（UTF-16LE raw + 可读 xml） |
| `candidate\pvf_m1\{m1_manifest.tsv,m1_diff.txt}` | 写入清单与逐文件改动控件清单 |
| **`中央主HUD_机制对比.md`** | 问题 1–4 的答案：90CN 中央主 HUD 的构成与装配函数；115US 的对应实现；**逐元素对照表**；**115US EXE 是否保留经典装配代码**（含决定性判定）。全部带 VA / 反汇编 / 命令 / 字节 |
| **`中央主HUD_复原方案.md`** | 问题 5：EXE / PVF / NPK 三域逐项精确落点；**最小可行路径（M1）** 与**更彻底路径（M2/M3/M5′/M6′）**；风险与回滚；候选字节 |
| `candidate\menu_window_patch.txt` | EXE 侧**等长**路径补丁候选（旧路径，见上表新路径为准） |
| `_mk_menu_candidates.py` / `_extract_xui.py` / `_mk_m1_candidates.py` / `_verify_m1.py` / `_measure_hud.py` | M1 全链路可重放脚本（提取 → 生成 → 写回 → 校验 → 标定） |
| `_callers.py` | 115US x64 直接 `call/jmp rel32` 引用扫描 + `.pdata` 函数归属 |
| `_range_strings.py` | 从 `xorstr_current.txt` 提取指定 VA 区间内的解码串 |
| `_90cn_hudmgr.asm` | 90CN HUD 管理器 `sub_1F7BCF0` 全反汇编（8,077 行，`ida_query func --asm`） |
| `asm\` | **115US 12 个关键 HUD 函数**的反汇编导出（装配流程/球体/仪表盘/文件夹类/管理器） |
| `_dump_115us_funcs.py` | 上述反汇编导出的重放脚本 |
| `_115us_mainmenuwindowver2.raw` | 115US `ui/hud/mainmenuwindowver2.xui` 的解编译头部（未闭合项） |

---

## 核心结论（速览）

1. **90CN 现役中央主 HUD 布局 = `ui/hud/hud2.xui`**（图集 `Interface2/HUD/HUD02.img`），由 `sub_1F7BCF0` @ `0x1F7C5EC` 无条件加载；**不是 `hud.xui`**（90CN EXE 里根本没有 `ui/hud/hud.xui` 串）。
2. 90CN 中央主 HUD 中 **HP/MP 球、技能栏、物品快捷槽、经验条、状态图标行全部由 EXE 绘制**；`hud2.xui` 只描述**按钮行 + 疲劳/加速控件**。
3. **115US 已经没有经典「布局级」装配代码**（无 `hud.xui`/`HUD2.xui` 串），**但保留了经典「元件级」代码**：
   - 球体装配 `0x145215A90` 仍加载经典 `UI/HUD/hpmp_vessel.ani`（该 ANI **实测存在于 115US `Script.pvf`**）与 `Blood_Mage_MP_{01,02}.ani`；
   - HUD 管理器仍按经典控件名取件（如 `active_fatigue_accel`），属遗留（2026 布局无该名 ⇒ 取空）。
4. **115US 新增了 `InfomationButtonFolderBox`**（90CN 0 命中）——「活动/系统图标被折叠成一个『活动』按钮」的实现类；**平铺还原需重写该类**，无单点补丁。
5. **改主 xui 路径（`UI/HUD/2026/main.xui`→经典）单独落必坏**（2026 解析器按 2026 容器名取件，经典平铺布局取不到）。
6. **最小可行路线 = 纯 PVF**：把 90CN `hud2.xui` 的控件树「翻译」进 `ui/hud/2026/{main,center,center_default,left,right}.xui`（保留全部 2026 控件名，只改 `Pos/Size/ImagePack/imageIndex`），按钮/槽位图集直接用**现役已存在且与 90CN 逐字节相同**的 `interface2/hud/hud.img` ⇒ **EXE 0 字节、NPK 0 字节**。
7. **可叠加**：EXE 侧 1 字符等长补丁把底部菜单窗切回 `MainMenuWindowVer2.xui`（候选字节已出）。
8. **M1 有一处硬前置（已回给 `hud90-resources`）**：115US 是「外部索引」客户端（`NpkIndex.etc` 决定路径→包/偏移），而 `sprite/interface2/hud/hud.img` 虽已在 NPK 内、**却不在 ETC 的 23 条记录里** ⇒ 落 M1 前必须给 ETC 补这条路径映射。


## M1 实施状态（本轮新增）

- **候选已产出**：`candidate\pvf_m1\Script.pvf`（756,105,396 B，sha256 `1d21a77f…031e9`）——**6 条 PVF 条目改写**：
  `ui/hud/2026/{main,center,center_default,left,right}.xui` 重排为 90CN `hud2.xui` 的经典几何 + 图集，另写入 90CN 的 `ui/hud/mainmenuwindowver2.xui`。
- **写回与回读全绿**：`batch-write` raw 模式 → `all 82573 untouched encrypted groups byte-identical`；回读 6 目标 == 我方 raw；3 条非目标（`simple_hpmp.xui`/`quiclslotautouseoptionwindow.xui`/`hud2.xui`）与现役逐字节相同。
- **EXE 0 字节、NPK 包体 0 字节**（仅需 1 条 `NpkIndex.etc` 补行，见 §落盘前置）。
- **可叠加**：`candidate\exe_patch\menu_window_patch.txt`（1 字符等长补丁，含守卫/回滚）。
- **新闭环**：`ui/hud/hpmp_vessel.ani` 的 `[IMAGE PATH]` 实测 = `Interface2/hud/2026/HPMP_vessel.img` ⇒ **球体实际取 2026 图集**（经典 ANI 名 + 2026 图集路径）。
- **落盘硬前置**：把 `sprite/interface2/hud/hud.img` 补进 `NpkIndex.etc`（资源侧候选 `NpkIndex.add_hudimg_row.etc` 已就绪）。

### 与队友 `hud90-resources` 的对接

- 队友已产出三套 NPK 候选（`resources\candidate\{candidate_addonly,candidate_classic_safeswap,candidate_fullswap}.npk` + `NpkIndex.candidate.etc` + 回滚基线），均 `verify ok`、未部署。
- 本侧对其**方案 C 帧索引风险**的裁定：`menu_iconver2.img` **无消费者（安全）**；`advhud.img` EXE 0 引用、现役 `adventurerhudui.xui` 用 2026 图集（**倾向安全**）；`hud02.img` 唯一消费者是 AgitWar 函数，其疑似帧号含 `216 > 169` ⇒ **不可排除、建议剔除**。详见 `中央主HUD_复原方案.md` §3.6。

---

## 现役关键数字（本次实测）

| 项 | 值 |
|---|---|
| 115US `DFO.exe` sha256 | `daeb02d78e2ca9cb82e979f0399b9fd5bfe176cc128b14f8c77538e3e148c2c4` |
| 90CN `DNF.exe` sha256 | `8a7af614769d0b47d0647b77c33bce725f2f20258651c01fc6c22ac1db44aa4d` |
| 90CN `UI/HUD/HUD2.xui` blob / 引用 | `0x4569EE4` / `0x1F7C5EC`（唯一） |
| 115US `UI/HUD/2026/main.xui` blob / 引用 | `0x149CF4310` / `0x143046561`（唯一） |
| 115US 2026 解析器 / HUD 管理器 | `0x143046470`（81 串）/ `0x145526430`（106 串） |
| `sprite/interface2/hud/hud.img` | 115US 与 90CN **逐字节相同**（509,866B，sha `40234e11…d559`） |
| 球环图集（orbhor/orbhorred/orbseason/orbseasonblue） | 两代**逐字节相同** |
| `hud02.img` / `hpmp_vessel.img` / `level02.img` / `advhud.img` | 两代**不同** |

---

## 复现入口

```bash
# 机制对比：全部命令见 中央主HUD_机制对比.md §5.1
python center-hud\_callers.py 0x145215a90 0x143046470 0x145526430
python center-hud\_range_strings.py 0x143046470 0x143049bbd
python center-hud\_mk_menu_candidates.py        # 重生成 candidate\menu_window_patch.txt
```

## 纪律

- 所有结论按「已证 / 推断 / 未闭合」分层，未闭合项集中在两份报告的末章。
- 未部署、未改现役；候选字节只写 `candidate\`。
