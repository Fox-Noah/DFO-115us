# HUD 世代与选择机制（115US 当前 EXE 现状）

样本：`.\DFO.exe`
size=246,480,896 B  sha256=`daeb02d78e2ca9cb82e979f0399b9fd5bfe176cc128b14f8c77538e3e148c2c4`
image_base=`0x140000000`  x64  取证日期 2026-10-13

> 说明：本文件所有 VA 均指该 EXE 的内存 VA（ImageBase 0x140000000）。
> 字符串 `blob` 指 `.rdata` 中的加密串对象；引用点由 RIP 相对 `lea`/`call` 的 disp32 反推。
> 本文只做只读取证与**补丁方案**，未改动现役 EXE。
>
> 复用来源：样本身份与 `115US\知识区\01_现役基线与指纹.md` 一致（SHA `DAEB02D7…`）；
> 机制公式同 `通用知识区\115US-EXE\EXE字符串混淆与xorstr解码.md` 与 90CN 同家族（`90CN-EXE\00_总览.md`）；
> blob 引用点经现役 IDA 库 `.\DFO.exe.i64` 的 `ida_query --db … xrefs <blob> to` 复核。

---

## 0. 一句话判定

**当前 115US 主 HUD 的世代（布局 xui + 图集 img）由 EXE 硬编码为「2026 世代」，无任何版本/配置分支。**
PVF 里的经典 `ui/hud/hud.xui`、`hud2.xui` 与 2019 版 `2019stylehud/2019stylemainhud.xui` 在当前 EXE 中**没有任何消费者**（顶层入口串根本不存在），属死资源。

---

## 1. 已证（有文件/VA/命令证据）

### 1.1 EXE 里只存在 2026 世代的 HUD 入口 xui 串

对 `xorstr_current.txt`（本目录，全量解码 216,815 条）grep：

| 串 | 调用点 VA | blob VA | 出现次数 |
|---|---|---|---|
| `UI/HUD/2026/main.xui` | 0x143046568 | 0x149cf4310 | 1 |
| `UI/HUD/2026/adventurer.xui` | 0x1439a197b / 0x14552045a | 0x149fa8588 | 2 |
| `UI/HUD/2026/preset_guide.xui` | 0x1404b7be5 | 0x14927b930 | 1 |

复现：`grep -E "UI/HUD/2026" xorstr_current.txt`（+ `grep -i "UI/HUD/" ...` 全量）。

### 1.2 经典/2019 世代入口串在 EXE 中「完全不存在」

- xorstr：`grep -iE "hud\.xui|hud2\.xui|2019style" xorstr_current.txt`
  → 仅命中 `Character/Mage/CreatorAnimation/ui/hud_2019Style/...`（法师创造者动画，与主 HUD 无关）。
  → **没有** `UI/HUD/hud.xui`、`UI/HUD/hud2.xui`、`UI/HUD/2019stylehud/2019stylemainhud.xui`。
- 明文：`plain_scan.py` 对 `hud.xui / hud2.xui / 2019stylehud / UI/HUD/2026 / UI/HUD/` 做 ascii+utf16le 全文件扫描 → **0 命中**（`.rdata` 无明文资源路径）。
- 格式串：grep 形如 `%s….xui` 的格式串 → 无 HUD 相关（唯一命中是活动串 `UI/Event/20190808_FindSummer/Game_%d.xui`）。

⇒ EXE 侧**不可能**拼出经典/2019 的 HUD 布局路径。

### 1.3 `UI/HUD/2026/main.xui` 的引用点唯一且无条件

`hud_ripref_fast.py` 对 blob `0x149cf4310` 求 RIP 引用 → **1 条**：

```
0x143046561  lea rcx, [rip + 0x6cadda8]      ; -> blob 0x149cf4310 "UI/HUD/2026/main.xui"
0x143046568  call 0x146e8c7d0                ; xorstr wchar 解密 stub
0x143046576  mov  rcx, [r15+0x60]            ; this->hud窗口对象
0x14304657a  call 0x145f6c080                ; <HUD窗口>::LoadXui(path)
```

其前序唯一分支是**对象非空保护**，不是版本选择：

```
0x143046556  cmp  qword ptr [r15 + 0x60], 0
0x14304655b  je   0x143049b7e
0x143046561  lea  rcx, [rip + ...]           ; 无条件构造 main.xui 路径
```

**IDA 复核（权威）**：`python 通用工具区\逆向工具\ida_query\ida_query.py --db .\DFO.exe.i64 xrefs 0x149cf4310 to`
→ `0x149CF4310 <- 0x143046561`（唯一一条），与自写 disp32 扫描一致。

### 1.4 该引用点所在函数 = HUD 布局解析器（0x143046470）

`.pdata` 函数区间 `[0x143046470, 0x143049bbd)`，函数内共加载 **81 条 xorstr**，是典型的「加载 xui → 按名取控件」的 HUD 初始化：

- 第一件事：`lea rcx,[main.xui] → stub → [this+0x60] → call 0x145f6c080`（加载布局）；
- 紧接着按名取控件：`hud` / `drawOrder%i` / `center` / `left` / `right` / `shadow` / `normal` / `back` / `afterBack` / `afterGauge` / `invisible` / `lowHpAlarm` / `loop`/`start`/`end` / `hp`/`mp`/`shield` / `special%d`/`itemSlot%d`/`skillSlot%d`/`exSkillSlot%d` / `creatorsSlot`/`demonicSlot`/`normalCharacterSlot` / `fatigueGauge`/`fatigueGaugeBack`/`fatigue`/`accel`/`accelEdge` / `selectExpComBox`/`expBarLv`/`expBar`/`expBack`/… / `skillSwapSlot` / `hpStartPos`/`mpStartPos` …
- 图集：`Interface2/hud/2026/HUD.img`（调用点 0x143048c60）；随后取 `skill1_button`/`skill2_button`/`hudOptionButton`/`cerashop_button` 等按钮。

**该函数内不存在任何「if 版本/配置 → 用另一份布局」的分支**，从入口（0x143046470）平铺直叙到取控件。

### 1.5 EXE 中另有经典图集/控件名消费者，但**不是主 HUD 入口**

- HUD 管理器 mega 函数 `[0x145526430, 0x14552c1fb)`（≈24KB），**唯一**被 `0x145513a64` 调用；它内部在 `0x145526f43` **调用 1.4 的 2026 布局解析器** 0x143046470。⇒ 它是「先装 2026 main.xui，再装各子元素」的管理器。
- 主 HUD 图集仍为 2026（`Interface2/HUD/2026/HUD.img` / `Hud_creator.img`）。
- 经典图集 `Interface2/hud/hud.img`（及 `Interface2/HUD/hud.img`、`Interface2/HUD/HUD.img`）确实被引用，但引用者均为**非主 HUD** 功能：
  - `0x143f0103f` — 公会争霸战 HUD（同函数内有 `Etc/AgitWar.etc`、`Interface2/UI/Community/Guild/...`）；
  - `0x143ee5812` — 连击燃烧系统（`etc/ComboBurningSystem.etc`）；
  - `0x1455295d7/0x145529659` — 该区域紧邻 `UI/cartelcommand/...` / `booster_keypressed.act`，是**冒险团指令(booster) UI**；
  - `0x145f825cc` — PvP 相关小面板。
  ⇒ 经典图集被这些子系统复用，**不构成「经典主 HUD 布局」存在的证据**。

### 1.6 HUD 管理器没有第二份布局入口

- 对 `UI/HUD/2026/main.xui` blob 的引用只有 1 处（见 1.3）；
- 无任何「经典/2019 HUD 的 xui」串（见 1.2）；
- ⇒ mega 管理器即使内含经典控件名（`myinfo_button`/`inventory_button`/`quest_button`/`skill_button`/`auction_button`/`exp_toggle_button`/`fatigue_accel_checkbox`，各出现 1 次），也没有可供切换的第二份顶层布局。

---

## 2. 推断

- **HUD 顶层世代 = EXE 硬编码 2026**。`ui/hud/hud.xui`、`hud2.xui`、`2019stylehud/*` 在 PVF 中虽存在但无 EXE 消费者 → 至少「顶层入口」为死资源。
- 经典控件名（`myinfo_button` 等）之所以仍存在于 mega 管理器，可能是**为兼容旧布局保留的通用取件逻辑**（取不到返回空），或来自被内联的其它方法；单凭此不足以支撑「存在经典 HUD 模式」。

## 3. 未闭合

1. mega 管理器 `0x145526430` 内既有 2026 又有经典控件/图集引用，是否在某些场景（如特定模式）走经典子布局——**未闭环**；本轮未对其 24KB 体量做逐方法归属（工作量大、且不影响「顶层入口恒为 2026」的判定）。
2. `.rdata` 加密 blob 可能有多份「同名不同 VA」副本；本轮已确认 `UI/HUD/2026/main.xui` 全库仅 1 个 blob、1 处引用，但**其它 HUD 子串**未逐一做副本比对。
3. `0x145f6c080`（被当作 `<HUD窗口>::LoadXui`）未做体量级确认，仅据调用形态判定（`rcx=窗口对象, rdx=路径`）。
4. **IDA 库抽样只确认了 main.xui**：`ida_query --db xrefs 0x149cf4310 to` 返回唯一 `0x143046561`（与本文件一致）；对 2026 图集等另外 4 个 blob 返回空（现役 `.i64` 建于 2026-10-07，可能早于 2026-10-11 现役 EXE）。故 HUD 串引用点以自写 disp32 扫描为准，IDA 仅作一致性抽样。

---

## 4. 补丁候选（**只出方案，未改现役 EXE**）

目标：把主 HUD 从 **2026 世代** 换成 **经典世代**（90CN 目标 = 经典 `ui/hud/hud.xui` + 图集 `Interface2/HUD/HUD.img`）。

### 4.1 位置一：布局 xui

| 项 | 值 |
|---|---|
| blob VA | `0x149cf4310`（.rdata） |
| 文件偏移 | `0x9cf4310`（.rdata 的 vaddr==raw） |
| 原串 | `UI/HUD/2026/main.xui\0`（21 字符，n=42B，物理占用 46B） |
| 原字节(46B) | `0054412aa14c389a4ef0564f5b280269e8dba7101816e8f03e742a5c438eef19d6fdcdd84472f04e31281fc63157` |
| 新串 | `UI/HUD/hud.xui\0`（15 字符，n=30B，物理占用 34B） |
| **期望字节(34B)** | `00000f00f54c389a9adb824eef11ad3f345d31cca1e9e4a78f8b8922b85ce325e858` |
| 说明 | 长度 34B ≤ 原 46B；只覆盖前 34B，其后原字节保持不动。新字节已用同算法回验可解出 `UI/HUD/hud.xui\0`。 |

### 4.2 位置二：主 HUD 图集

| 项 | 值 |
|---|---|
| blob VA | `0x149cf48c0`（.rdata） |
| 文件偏移 | `0x9cf48c0` |
| 原串 | `Interface2/hud/2026/HUD.img\0`（28 字符，n=56B，占用 60B） |
| 原字节(60B) | `0054482abd4c1f9a21f0264f2d251472b232bf4f2b8254dab811d2412d54ad3e32c275c862c5c50b688f52b7104826b7b4cd256e3dae68e372e7268d` |
| 新串 | `Interface2/HUD/HUD.img\0`（23 字符，n=46B，占用 50B） |
| **期望字节(50B)** | `00001700e94c1f9adddb8a4e790f734946b4fc0b9f55e590c42862fb5112d7f87e6f313e4b653fcf99e2d6745acb3f9ef6ba` |
| 说明 | 长度 50B ≤ 原 60B；其后原字节保持不动。 |

> 生成/回验脚本：`patch_candidates.py`（同目录，产出 `HUD_patch_candidates.txt`）。
> 加密算法与 EXE 解码器互逆：`lenfield=c(even)`，`key=c|0x9A714CA0`，`n=(((c<<7)|c)^chk)*cs`，逐 dword `cipher=key^plain; key=key*0x1003F+plain`，尾字节 `cipher8=(key&0xFF)^plain8; key=key*0x107+plain8`。

### 4.3 风险与前置条件（**必读**）

- 该补丁把「**2026 世代主 HUD**」换成「**经典 `hud.xui` 布局**」。
- **单改这两处不保证成品可用**：2026 布局解析器 0x143046470 与 mega 管理器按 **2026 版控件名**（`hud`/`center`/`left`/`right`/`drawOrder%i`/`afterBack`/`afterGauge`/`expBar*`/`fatigueGauge`…）取件；经典 `hud.xui` 用的是 `myinfo_button`/`inventory_button`/… 命名。若经典布局不含 2026 控件名，取件会失败（多半是控件为空而非崩溃，但 HUD 会残缺）。
- 因此**更稳的路线是 PVF 侧**：准备一份「经典 `hud.xui` 布局 + 补齐 2026 控件名（作为空/占位控件）」的兼容布局，再落本补丁只改路径。**或**先按 90CN 对照把经典 xui 的控件名补齐后再验证。
- 严格按用户纪律：本任务**未修改**现役 EXE；`Script.pvf` 本轮亦未改动。

---

## 5. 本轮产物（均在本目录）

- `xorstr_current.txt` / `xorstr_current_fail.txt`：当前 EXE 全量解码（216,815 条成功 / 188 条失败）。
- `hud_refs_disasm.txt`：各 HUD 入口串 blob 的引用点 + 前后 0x60 字节 capstone 反汇编（含条件跳转标注）。
- `hud_refs_funcs.txt`：5 个相关函数的整函数反汇编（.pdata 边界）。
- `hud_two_impls.txt`：两处「HUD 函数」内的全部字符串清单。
- `HUD_patch_candidates.txt`：补丁候选（原/期望字节、验证解码）。
- 脚本：`dump_xorstr_current.py`、`hud_ripref_fast.py`、`dump_funcs.py`、`probe_hud_impls.py`、`patch_candidates.py`、`plain_scan.py`。
