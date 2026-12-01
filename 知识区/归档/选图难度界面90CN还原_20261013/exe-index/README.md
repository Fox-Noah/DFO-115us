# exe-index — 115US DFO.exe 加密串全量解码 / 资源引用册（产物索引）

任务：`选图难度界面90CN还原_20261013` 的 EXE 逆向取证子任务。
样本：`.\DFO.exe`
size=246,480,896 B  sha256=`daeb02d78e2ca9cb82e979f0399b9fd5bfe176cc128b14f8c77538e3e148c2c4`
image_base=`0x140000000`  x64  timestamp=1788252440  段：`.text .rdata .data .pdata _RDATA .rsrc .edata .idata`

> 与旧产物（`DNF复刻\AI任务\证据\115US复刻\字体栈\xorstr_all.txt`，样本 258,972,712）**不是同一 EXE**，旧文件不可当现役基线。

---

## 0. 既有知识复用与跨版本对照（本次先行查库）

| 引用来源 | 复用内容 | 与本任务的关系 |
|---|---|---|
| `通用知识区\115US-EXE\EXE字符串混淆与xorstr解码.md` | 机制本体：`u8 tag\|u8 lenfield\|u16 chk\|cipher`、滚动 XOR（`key=c\|0x9A714CA0`，`key=key*0x1003F+plain`，尾字节 `*0x107`）、stub/解码器 VA | 直接沿用；本任务在其基础上补齐 char stub |
| `115US\知识区\01_现役基线与指纹.md` | 现役 `DFO.exe` SHA-256 = `DAEB02D78E2CA9CB82E979F0399B9FD5BFE176CC128B14F8C77538E3E148C2C4`，246,480,896B | **与本任务样本逐字节身份一致**，确认解码对应现役基线 |
| `通用知识区\115US-EXE\脱壳基底与补丁维护.md` | 脱壳 8 节、入口 `0x8861010`、SizeOfImage `0xF89F000`、`.text` VirtualSize `0x9184D65` | 与 `probe_layout.py` 实测一致；补丁纪律/恢复入口 |
| `通用知识区\90CN-EXE\00_总览.md` ＋ `90-CNC\知识区\EXE字符串与定向取证.md` | 90CN 同为该滚动 XOR 家族（`0x9A714CA0`/`0x1003F`/`0x107`、tag `0xA1`/`0x2CA1`），仅地址/调用约定不同；pe_strings 已解 `0x4A36D00` 等 | 跨版本证实机制公式，避免重复推导 |
| `通用工具区\逆向工具\00_索引.md` ＋ `pe_target\README.md` | `pe_strings.decode_blob`（单 blob 通用）；README 明言「**PE32+ 全量调用点搜索需按该样本寄存器传参模式另建提取器**，本 CLI 的 `--stub-*` 只接受 PE32」 | 证实本项目此前**没有** x64 全量调用点提取器，本任务新写是缺口补齐（非重复造轮子） |
| `通用工具区\逆向工具\ida_query`（现役 `115US\DFO.exe.i64`） | `--db … xrefs <blob> to` 权威 xref | **已核**：`xrefs 0x149cf4310 to` → 唯一 `0x143046561`，与自写 disp32 扫描结果一致 |
| `通用知识区\90CN-EXE\资源ID索引表TechImageIndex.md` | 数字 ID→图像路径 查表；「EXE 搜不到完整路径时先查此表」 | 已查：HUD **主布局 xui 走路径直载**（`lea 路径→LoadXui`），非 ID 查表；`ui/hud/hud.xui` 缺失不因 ID 间接 |
| `通用知识区\115US-EXE\选图界面资源组合机制.md` | 父任务选图页资源链（`WorldMap/selectdungeon02.img`、`sharingdifficulty.xui`、`ui/selectdungeon/scenario_dungeon_slot*.xui` 等） | 已在 `resource_refs.tsv` 全部命中（见 §7），可作父任务资源定位册 |
| `115US\知识区\06_客户端补丁与资源.md` | 现役 113 段补丁清单/位置；补丁迁移走 `Server\client-patchs\unpacked-repatch`，无整 EXE 副本 | 本补丁候选须按该纪律落盘（附原字节/期望字节/恢复） |

---

## 1. 产物

| 文件 | 内容 |
|---|---|
| `xorstr_current.txt` | **当前 EXE 全量解码**，格式 `0x<调用点VA> stub=0x<stub> cs=<1|2> blob=0x<blobVA>  '<文本>'`。共 217,003 行（成功 216,815 / `<FAIL>` 188）。 |
| `xorstr_current_fail.txt` | 188 条失败样本明细（blobs / 失败原因）。 |
| `resource_refs.tsv` | **IMG/XUI 引用册**。列：`kind  path  string_VA  blob_VA  code_refs  containing_section`（TSV，表头在首行）。216,815 行。40MB。 |
| `xref_index_current.json` | 用 `xref_index.py` 的 build 逻辑对**当前** EXE 生成的 xref 索引（WATCH disp 访问点）。旧 `xref_index.DFO.exe.258972712.*.json` **作废**。 |
| `HUD_世代与选择机制.md` | **HUD 专项结论**（判定 + 证据 + 补丁候选）。 |
| `HUD_EXE_绘制与补丁方案.md` | HUD 4 项 EXE 侧定位（①活动图标折叠 ②HP/MP球 ③幸运值条 ④bottabpanel）＋B′ 下串补丁评估。 |
| `HUD_剩余项_消费者定位.md` | ③幸运值条（EXE 无直接消费／ID 表已登记）／④tabpanel（疑死资源）／④′事件通知条宿主的消费者定位与改动清单。含 §6「全口径扫描 + 对 ID 表否证的复核」。 |
| `scan_rest_names.py` | ③④ 资源名全口径扫描（xorstr 表／抢救表／EXE 明文 ascii+utf16）。 |
| `xorstr_recovered.txt` | 对 188 条 FAIL 中 `blobs=[]` 的 156 条做全寄存器 `lea` 回搜**抢救出的 102 条**（其余 54 条仍 FAIL）。 |
| `candidate_rest\sprite_interface2_hud_luck_gauge.NPK` | ③ 候选资源（90CN 逐字节复制；未部署）。 |
| `HUD_patch_candidates.txt` | 补丁候选的原始/期望字节与回验。 |
| `hud_refs_disasm.txt` / `hud_refs_funcs.txt` / `hud_two_impls.txt` | HUD 取证支撑（引用点邻域反汇编 / 整函数反汇编 / 两处 HUD 函数字符串清单）。 |
| `probe_layout.py` … `patch_candidates.py` | 全部可重放脚本（见 §3）。 |

### 关键数字

- 解码：**216,815 成功 / 188 失败**（wchar 201,978 / char 15,025 调用点）。
- 唯一 blob 122,459 个；每个 blob 至少被其自身装载点 `lea` 引用（so `code_refs` 全非空）。
- `kind` 分布：`ani 23,478`、`img 4,184`、`xui 2,694`、`tbl 1,410`、`other-res 1,677`、`path 713`、`als 60`、`text 182,599`。
- `code_refs` 单行超 64 条的上限截断：`text` 18,556 行、`img` 436 行（如 `Interface/WindowCommon.img`、`Interface/NinePatch_Resource/...`、`Common/CommonEffect/BuffIcon.img` 等全局复用图集），截断处标 `;+Nmore`。

---

## 2. 机制（相对旧脚本的修正点）

解码机制见 `通用知识区\115US-EXE\EXE字符串混淆与xorstr解码.md`。当前 EXE 布局与旧脚本假设**一致**：

- 解码器本体 `0x146e8c490`；
- wchar stub `0x146e8c7d0`（`movzx eax,word[rcx]; cmp ax,0x2CA1; …; mov edx,2; jmp decoder`）；
- char stub `0x146e8c7b0`（`movzx eax,byte[rcx]; cmp al,0xA1; …; mov edx,1; jmp decoder`）。

**本任务修正（R1–R2，见 `dump_xorstr_current.py` 头注）：**

- **R1**：旧 `enum_stubs.py` 用 `0f b7 01`(word) 判 stub 入口，char stub 是 `0f b6 01`(byte) → 旧脚本 `entry=None`，**char(cs=1) 串全部漏掉**（旧 `xorstr_all.txt` 实测 0 条 cs=1）。本脚本同时支持 `0f b7 01` / `0f b6 01`。
- **R2**：内嵌明文快路径（stub 的 `tag==0x2CA1` 分支，明文从 `rcx+4` 起）在解码器里显式处理。
- 结果：wchar 206,023 调用点 + char 15,148 调用点。

**失败 188 条**：156 条调用前 64B 内无 `lea rcx/ecx,[rip+…]`（blob 经寄存器/表间接传入）；32 条有 blob 但长度字段/密文非法（多为相邻 blob 共享同一指针或尾部越界）。明细见 `xorstr_current_fail.txt`。

---

## 3. 复现命令（均在 `%USERPROFILE%\miniconda3\python.exe` 下）

```bash
cd "./任务区/选图难度界面90CN还原_20261013/exe-index"

python probe_layout.py            # 段布局 + 解码器/stub 入口核对
python dump_xorstr_current.py     # -> xorstr_current.txt / _fail.txt   (~36s)
python build_resource_refs.py     # -> resource_refs.tsv                (~34s)
python xref_build_current.py      # -> xref_index_current.json          (~6.5min)
python hud_ripref_fast.py         # -> hud_refs_disasm.txt（HUD blob 引用点邻域）
python dump_funcs.py              # -> hud_refs_funcs.txt（整函数反汇编）
python probe_hud_impls.py         # -> hud_two_impls.txt
python patch_candidates.py        # -> HUD_patch_candidates.txt
python plain_scan.py              # 明文资源路径扫描（0 命中）
```

依赖：`pe_reverse.py` / `ripref.py` / `xref_index.py` 来自
`D:\Game\DNF\通用工具区\逆向工具\pe_static`（capstone 5.0.7 + numpy）。

---

## 4. 结论摘要

### 4.1 已证

- 当前 EXE 存在两套字符串解密 stub：wchar(`0x146e8c7d0`) 与 char(`0x146e8c7b0`)，共用解码器 `0x146e8c490`。
- 全量可解 **216,815** 条；资源路径（`UI/ Interface/ Interface2/ Contents/ Character/ Live/ …`）与 `.img/.xui/.ani/.als` 均在册。
- EXE 只引用 **2026 世代** HUD：`UI/HUD/2026/main.xui`（1 处引用，`0x143046561`）、`adventurer.xui`、`preset_guide.xui`；主 HUD 图集 `Interface2/hud/2026/HUD.img`。
- 经典 `UI/HUD/hud.xui` / `hud2.xui` / `2019stylehud/2019stylemainhud.xui` 在 EXE 中**无任何串**（xorstr + 明文皆无）。

### 4.2 推断

- **HUD 世代由 EXE 硬编码为 2026**，无版本/配置分支（`UI/HUD/2026/main.xui` 加载点无条件、仅对象非空保护；其入口函数 0x143046470 无第二份布局分支）。
- PVF 中经典/2019 的 HUD 顶层 xui 为**无消费者死资源**。

### 4.3 补丁候选（只出方案，未改 EXE）

把主 HUD 换回经典世代，改两处 `.rdata` 加密 blob（同尺寸原地重编码，已回验可解码）：

1. `0x149cf4310`（foff `0x9cf4310`）：`UI/HUD/2026/main.xui\0` → `UI/HUD/hud.xui\0`
   期望字节(34B)：`00000f00f54c389a9adb824eef11ad3f345d31cca1e9e4a78f8b8922b85ce325e858`
2. `0x149cf48c0`（foff `0x9cf48c0`）：`Interface2/hud/2026/HUD.img\0` → `Interface2/HUD/HUD.img\0`
   期望字节(50B)：`00001700e94c1f9adddb8a4e790f734946b4fc0b9f55e590c42862fb5112d7f87e6f313e4b653fcf99e2d6745acb3f9ef6ba`

**风险**：2026 布局解析器按 2026 控件名取件；单改串不保证布局可用——详见 `HUD_世代与选择机制.md` §4.3。

---

## 5. 未闭合

1. HUD 管理器 mega 函数 `0x145526430`（24KB）内含经典控件名/经典图集，是否构成「经典子模式」未逐方法归属；不影响「顶层入口恒为 2026」的判定。
2. 188 条 `<FAIL>`：156 条为寄存器/表间接传 blob，未做数据流回溯；32 条非法长度（疑似相邻 blob 共享指针）。
3. `0x145f6c080`（判定为 `<HUD窗口>::LoadXui`）仅据调用形态推断；`ida_query --db disasm/func` 需 corpus（本机 115US 无 corpus），本轮未取到符号名。
4. `resource_refs.tsv` 中 `text` 类短串的 `code_refs` 有 64 条上限截断（标 `;+Nmore`）；如需完整长列表，重跑 `build_resource_refs.py` 调大 `CAP`。
5. **「缺失」判定的间接引用例外**：按 `90CN-EXE\资源ID索引表TechImageIndex.md`，EXE 可能经 `TechImageIndexFile*.etc` 数字 ID 换路径。已对 HUD 主 xui 排除该例外（其加载为路径常量直传），但未逐条排查其它 HUD 子资源是否经 ID 表间接引用。
6. **IDA 抽样校验的不一致（未闭合，非反证）**：`ida_query --db xrefs ... to` 对 `0x149cf4310`（main.xui）返回唯一 `0x143046561`，与自写 disp32 扫描**一致**；但对 `0x149cf48c0`/`0x149cf8bc0`/`0x14a190830`/`0x14a6cb2e8` 四个 blob 返回**空**，而自写扫描在这些 blob 上均有引用命中。原因未定（可能现役 `.i64` 为 2026-10-07 旧建，与 2026-10-11 现役 EXE 的代码/节内容不完全一致）。故 `resource_refs.tsv` 的 `code_refs` **以自写 disp32 扫描为准**，IDA 结果仅作抽样一致性证据，不作覆盖性结论。

---

## 6. 父任务（选图/难度界面）资源交叉核对

父任务目标资源在本书中均可定位（`resource_refs.tsv` 命中数）：

| 串 | 命中 | 备注 |
|---|---|---|
| `WorldMap/selectdungeon02.img` | 35 行 / blob `0x14977dd90` | 36 个引用点，选图页外框/横幅帧 |
| `Interface/selectdungeon02.img` | 1 行 / blob `0x1498c99a0` | 独立 blob |
| `sharingdifficulty.xui` | 1 | 共享难度条 |
| `sharing_difficulty.img` | 1 | |
| `ui/selectdungeon/scenario_dungeon_slot*` / `repeat_dungeon_slot*` | 1 / 4 | 地下城槽位 |
| `worldmap/ui/common/common.xui`（大小写见册） | 2 | 页面外框 |

旁证（非本任务结论）：`通用知识区\115US-EXE\选图界面资源组合机制.md` 所记 `worldmap/worldmappatterntable.tbl` 在现役 EXE 字符串中**未命中**；命中的是 `WorldMap/WorldMapPatternTable2ND.tbl`（blob `0x14b2955d0`）。供父任务核对是否为改名/替代，未做定论。

---

## 7. 纪律声明

- 全程**只读**现役 `DFO.exe`；未启动游戏/启动器；未改动 `ImagePacks2`、`Script.pvf` 或根目录任何文件。
- 补丁**只出方案与字节**，未落盘现役 EXE；正式落盘须按 `Server\client-patchs\unpacked-repatch` 的“精确原字节+恢复+相邻守卫”纪律，并核对现役 113 段补丁与 DNFUI 尺寸/ByteGuard 守卫（见 `115US\知识区\06_客户端补丁与资源.md`）。
- 所有产物写在本任务目录 `exe-index/` 内。
- IDA 交叉验证用现役 `.\DFO.exe.i64`（只读 `--db` 查询）。
