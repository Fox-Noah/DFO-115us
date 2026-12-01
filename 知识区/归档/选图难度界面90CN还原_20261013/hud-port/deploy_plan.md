# HUD 部署包与回滚方案（deploy_plan）
任务：`选图难度界面90CN还原_20261013` / 子任务 `hud-port`　　日期：2026-10-13
⚠️ 本文**只出命令与预期，未执行任何部署**。所有候选只写在本任务区；现役 `ImagePacks2` / `Script.pvf` / `NpkIndex.etc` 全程**未改动**。

---

## 0. 一次落盘包（3 个变更目标）

| # | 目标 | 现役 sha256 | 候选 | 候选 sha256 |
|---|---|---|---|---|
| 1 | `ImagePacks2\sprite_interface2_hud.NPK` | `1b5d2c7b9d2428e4ea7ff47b78c7c34f2b88eed1ff11c4e923e02d06cb569147`（2,733,986 B） | `candidate\sprite_interface2_hud.PLUS_CN_HUDIMG.NPK` | `eb0b75fb6af24700052fb0ee92775e7585f32ddb870782ec60d968779ddc77fe`（3,244,116 B） |
| 2 | `ImagePacks2\NpkIndex.etc` | `92d14428a99a5d61bdea74d45f82c14210ec1394f8f22bba1852c00b5a337466`（4,309,266 B） | `candidate\npindex\NpkIndex.candidate.etc` | `befa98d0df12e920eab9a9b2840635d9e7e0c50379830e59f97112a2bbc645e0`（4,309,261 B） |
| 3 | `Script.pvf` | `c7deadfd602c1fe6c1fb748582ae64da40cf579a260d83f82ab740c5f2d3bdcc`（756,106,139 B） | `candidate\pvf_merge\Script.pvf` | `18226854e9ceda7312a1b7575517ddf0c381bd7654de364b7e52e4a3af862600`（756,105,688 B） |
| 3b | `sk.dat` | `59d78371335d22dae0eaeca2a827939576e85a5f5ede4ba286f0438d2fbc6eaf` | 工具报 `unchanged=True` | **不需部署**（复用现役） |

PVF 候选含 **2 个条目**（一次 `batch-write`）：
- A `ui/hud/2026/right.xui`：目标哈希 `a92f8e9656b1c32e3866b32cc09beb5e6c2e21aac16b2f564ee1e13749fe4373`（原 `f0b8b3f1…be9e4a`）
- B `worldmap/ui/common/common.xui`：目标哈希 `8817a114d4d5181dd3fd41e0778891c5daa499c62b7ab4967faeb25b41622d6e`（原 `ea5c8e7b…5cfd50`）

---

## 1. 已完成的候选校验（证据）

### 1.1 PVF 合并候选（`candidate/pvf_merge/`）

生成命令（已完成）：
```bat
set PVF_PATH=.\Script.pvf
set PVF_TEXT_CHARS=0
set PVF_TEXT_ENCODING=cp936
dotnet 工具区/pvf-cli\Pvf110.Cli.dll ^
  batch-write "D:\...\hud-port\candidate\merge_manifest.tsv" "D:\...\hud-port\candidate\pvf_merge"
```
清单 `candidate\merge_manifest.tsv`（2 行，均 `raw`）。

工具自检（原样摘录）：
- `verify ok: all 14 entries in edited groups; all 82575 untouched encrypted groups byte-identical; entry identity/type and name/hash unchanged; only declared edited lengths may differ`
- `verify ok: 2 edited entries match; 500 sampled unedited entries byte-identical (mismatches=0)`
- `sk.dat written … (2,560B, unchanged=True)`

回读证明（已完成）：从候选 PVF `batch-extract` 两条目 → `cmp` 与候选 raw **完全一致**；另抽 3 个**非目标**条目
（`ui/hud/2026/main.xui`、`ui/hud/2026/left.xui`、`ui/hud/hud.xui`）与现役 PVF 逐字节相同。
→ 见 `candidate/pvf_merge/_recheck/`、`candidate/pvf_merge/_probe_new/`、`_raw2/_probe_orig/`。

### 1.2 NPK 候选 C1（`candidate/sprite_interface2_hud.PLUS_CN_HUDIMG.NPK`）

- `npkutil verify` → `hash_ok=true failed_imgs=0`，条目 23→24。
- 原 23 条目逐条 `hash-entry` 比对：**23/23 EQUAL**（明细 `_verify/hash_cmp.tsv`）。
- 新增条目 `sprite/interface2/hud/hud.img` 哈希 `40234e1132d6d3993fe96996553610f08fd8ac5a0db2b1be50d9866d1c85d559` == 90CN 源条目。

### 1.3 NPK 偏移影响（已证：全部既有条目 +264 B）

`npkutil list` 逐条对比：现有 **23 条 offset 全部 +264**，**size 全部不变**；新增第 24 条位于 **off=2,734,250 / size=509,866**。
264 B = 索引项从 23 条增到 24 条时索引头增长的字节数。⇒ **必须同步 `NpkIndex.etc`**（见 §2）。

---

## 2. NpkIndex.etc 同步（命令序列，**只出命令**）

工具：`D:\Game\DNF\通用工具区\NPK工具\npkindex-sync\run.cmd`（`npkindex_sync.py`，依赖相邻 `npkutil.exe`）。

**已用隔离镜像完成 dry-run**（`hud-port\_npidx_test\ImagePacks2\`，内含候选 NPK + 现役 etc 副本，**不触碰现役**）：

```bat
python -X utf8 D:\Game\DNF\通用工具区\NPK工具\npkindex-sync\npkindex_sync.py plan ^
  --root "D:\...\hud-port\_npidx_test\ImagePacks2" --packs "sprite_interface2_hud.npk" --allow-prefix-extra
```
结果：`eligible_changed_groups=[sprite_interface2_hud.npk]`、`changed_records=23`、`unmapped_npk_rows=1`（即新增的 `hud.img` 路径）。
> **无 `--allow-prefix-extra` 会被拒**：`NPK has extra records; use explicit --allow-prefix-extra only after identity audit`（etc_rows=23 / npk_rows=24）。

**正式三步（部署 NPK 之后、针对现役目录执行）：**

```bat
:: ① 生成候选 + 原字节备份 + 逐字段清单（只写任务区，不动现役）
python -X utf8 D:\Game\DNF\通用工具区\NPK工具\npkindex-sync\npkindex_sync.py sync ^
  --root ".\ImagePacks2" --packs "sprite_interface2_hud.npk" --allow-prefix-extra ^
  --expect-sha256 92d14428a99a5d61bdea74d45f82c14210ec1394f8f22bba1852c00b5a337466 ^
  --out    ".\任务区\选图难度界面90CN还原_20261013\hud-port\candidate\npindex\NpkIndex.candidate.etc" ^
  --backup ".\任务区\选图难度界面90CN还原_20261013\hud-port\candidate\npindex\NpkIndex.before.etc" ^
  --report ".\任务区\选图难度界面90CN还原_20261013\hud-port\candidate\npindex\sync_plan.json"

:: ② 安装（原子替换 + 回读校验；须在 NPK 已就位后执行）
python -X utf8 D:\Game\DNF\通用工具区\NPK工具\npkindex-sync\npkindex_sync.py apply ^
  --index     ".\ImagePacks2\NpkIndex.etc" ^
  --candidate "D:\...\hud-port\candidate\npindex\NpkIndex.candidate.etc" ^
  --backup    "D:\...\hud-port\candidate\npindex\NpkIndex.before.etc" ^
  --report    "D:\...\hud-port\candidate\npindex\sync_plan.json" ^
  --expect-sha256 92d14428a99a5d61bdea74d45f82c14210ec1394f8f22bba1852c00b5a337466

:: ③ 核对
python -X utf8 D:\Game\DNF\通用工具区\NPK工具\npkindex-sync\npkindex_sync.py verify ^
  --root ".\ImagePacks2"
```

**① 的已知产物**（本任务区已生成，sha256 已核）：
`sync` → `NpkIndex.candidate.etc` `befa98d0…`（4,309,261 B）、`NpkIndex.before.etc` `92d14428…`（== 现役）、
`sync_plan.json` `ffe21523…`；`changed_records=23`、`expanded_changed_bytes=46`、
`unmapped_extra_paths_hex = { sprite_interface2_hud.npk: [73 70 72 69 74 65 2f 69 6e 74 65 72 66 61 63 65 32 2f 68 75 64 2f 68 75 64 2e 69 6d 67] }`（即 `sprite/interface2/hud/hud.img`）。

**② 后预期 `verify`**（已用隔离镜像实测）：`field_mismatch_rows=0`、`unmapped_npk_rows=1`（仅目标包的新条目）、`mismatch_pack_count=1`。

### 2.1 未映射新条目会不会有问题？（推断，有先例）

现役安装 `verify` 实测：**10 个包**已经各带 **1 条未映射 NPK 条目**且 `field_mismatch_rows=0`（全部是 `sprite_monster_darkelftemple_*` 系列，
如 `sprite_monster_darkelftemple_mangs.npk` etc=29 / npk=30）。
⇒ **推断**：客户端容忍「ETC 未映射的尾部长尾条目」；C1 新增的 `hud.img`（同样只是尾部新增、同样未映射）**大概率可用**。
⇒ **但**「`Interface2/HUD/HUD.img` 这个路径在运行时能否被正确解析并取到图集」属**未闭合**，须实机验证（见 §6）。

---

## 3. 一次落盘的精确命令序列（**由主线在占用解除后执行**）

> 变量：`HP=.\任务区\选图难度界面90CN还原_20261013\hud-port`，`GAME=.`，
> `NPKU=D:\Game\DNF\通用工具区\NPK工具\npkutil\npkutil.exe`，`SYNC=D:\Game\DNF\通用工具区\NPK工具\npkindex-sync\npkindex_sync.py`，
> `PVFC=工具区/pvf-cli\Pvf110.Cli.dll`

### 步骤 0：前置守卫（**必须全部通过才继续**）

```bat
:: 0.1 确认客户端未运行、占用进程已退出
tasklist | findstr /I "DFO.exe DNF_Start.exe dfolauncher.exe wireprobe-pvf.exe"
::     期望：无输出（若 DFO.exe 在跑，立即中止，先关游戏）

:: 0.2 现役哈希守卫（任一不符即中止，说明中途被改过）
certutil -hashfile "%GAME%\ImagePacks2\sprite_interface2_hud.NPK" SHA256
::   期望 1b5d2c7b9d2428e4ea7ff47b78c7c34f2b88eed1ff11c4e923e02d06cb569147
certutil -hashfile "%GAME%\ImagePacks2\NpkIndex.etc" SHA256
::   期望 92d14428a99a5d61bdea74d45f82c14210ec1394f8f22bba1852c00b5a337466
certutil -hashfile "%GAME%\Script.pvf" SHA256
::   期望 c7deadfd602c1fe6c1fb748582ae64da40cf579a260d83f82ab740c5f2d3bdcc

:: 0.3 候选哈希守卫
certutil -hashfile "%HP%\candidate\sprite_interface2_hud.PLUS_CN_HUDIMG.NPK" SHA256
::   期望 eb0b75fb6af24700052fb0ee92775e7585f32ddb870782ec60d968779ddc77fe
certutil -hashfile "%HP%\candidate\pvf_merge\Script.pvf" SHA256
::   期望 18226854e9ceda7312a1b7575517ddf0c381bd7654de364b7e52e4a3af862600
```

### 步骤 1：NPK 部署（HUD 包，原子复制 + 部署后核对）

```bat
:: 1.1 备份现役包（回滚基线）
mkdir "%HP%\backup" 2>nul
copy /Y "%GAME%\ImagePacks2\sprite_interface2_hud.NPK" "%HP%\backup\sprite_interface2_hud.NPK.orig"
:: 1.2 原子替换：先写同目录临时名，再 move 覆盖（避免半写）
copy /Y "%HP%\candidate\sprite_interface2_hud.PLUS_CN_HUDIMG.NPK" "%GAME%\ImagePacks2\sprite_interface2_hud.NPK.tmp"
move /Y "%GAME%\ImagePacks2\sprite_interface2_hud.NPK.tmp" "%GAME%\ImagePacks2\sprite_interface2_hud.NPK"
:: 1.3 部署后核对
certutil -hashfile "%GAME%\ImagePacks2\sprite_interface2_hud.NPK" SHA256
::    期望 eb0b75fb6af24700052fb0ee92775e7585f32ddb870782ec60d968779ddc77fe
"%NPKU%" verify "%GAME%\ImagePacks2\sprite_interface2_hud.NPK" -json
::    期望 hash_ok=true, failed_imgs=0, entries=24
```

### 步骤 2：NpkIndex.etc 同步（§2 的三步）

按 §2 的 `sync → apply → verify` 执行。
- `apply` 前脚本会重新解析原版/候选 ETC 并核对清单；`apply` 会用 `npkutil indexmeta` 复核现役新包条目表与内部摘要。
- 完成后 `verify --root %GAME%\ImagePacks2`：期望 `field_mismatch_rows=0`（`unmapped_npk_rows` 允许为 1，即目标包的新条目）。

### 步骤 3：PVF 部署

```bat
:: 3.1 备份现役 PVF（回滚基线）
copy /Y "%GAME%\Script.pvf" "%HP%\backup\Script.pvf.orig"
:: 3.2 覆盖（脚本文件被占用时此步会失败——正是需要先解除占用的原因）
copy /Y "%HP%\candidate\pvf_merge\Script.pvf" "%GAME%\Script.pvf"
:: 3.3 sk.dat 不需部署（工具报 unchanged=True）；如需保守起见可显式核对
certutil -hashfile "%GAME%\sk.dat" SHA256
::    期望 59d78371335d22dae0eaeca2a827939576e85a5f5ede4ba286f0438d2fbc6eaf
:: 3.4 部署后核对
certutil -hashfile "%GAME%\Script.pvf" SHA256
::    期望 18226854e9ceda7312a1b7575517ddf0c381bd7654de364b7e52e4a3af862600
```

### 步骤 4：条目级终检（可选但推荐）

```bat
set PVF_PATH=%GAME%\Script.pvf
dotnet "%PVFC%" hash-index "%HP%\_raw2\paths.txt" "%HP%\_verify\deployed_entry_hashes.tsv"
::    right.xui  期望 a92f8e9656b1c32e3866b32cc09beb5e6c2e21aac16b2f564ee1e13749fe4373
::    common.xui 期望 8817a114d4d5181dd3fd41e0778891c5daa499c62b7ab4967faeb25b41622d6e
```

---

## 4. 回滚

### 4.1 PVF 回滚（优先，粒度最小）

用**原条文字节** raw 写回（本任务区已备自包含回滚包 `candidate\rollback\`）：

```bat
set PVF_PATH=%GAME%\Script.pvf
set PVF_TEXT_CHARS=0
dotnet "%PVFC%" batch-write "%HP%\candidate\rollback\rollback_manifest.tsv" "%HP%\backup\pvf_rollback_out"
:: 完成后把 pvf_rollback_out\Script.pvf 覆盖回 %GAME%\Script.pvf 并核对哈希
```
回滚原文（sha256 已核）：
`candidate\rollback\ui_hud_2026_right.xui.orig` = `f0b8b3f19eb42ccd33e877d15e097990064b7a20eacf402deb4ab21590eb9e4a`
`candidate\rollback\worldmap_ui_common_common.xui.orig` = `ea5c8e7bf05d964af1a1dbcb16d0022836586175634ab8e20a7b989be15cfd50`

**更省事的等价回滚**：直接用步骤 3.1 的备份覆盖回去 —
`copy /Y "%HP%\backup\Script.pvf.orig" "%GAME%\Script.pvf"`，
部署后 `%GAME%\Script.pvf` 的 sha256 应回到 `c7deadfd…3bdcc`。

### 4.2 NPK 回滚

```bat
copy /Y "%HP%\backup\sprite_interface2_hud.NPK.orig" "%GAME%\ImagePacks2\sprite_interface2_hud.NPK"
certutil -hashfile "%GAME%\ImagePacks2\sprite_interface2_hud.NPK" SHA256
::    期望回到 1b5d2c7b9d2428e4ea7ff47b78c7c34f2b88eed1ff11c4e923e02d06cb569147
```

### 4.3 NpkIndex.etc 回滚

```bat
python -X utf8 "%SYNC%" rollback ^
  --index "%GAME%\ImagePacks2\NpkIndex.etc" ^
  --backup "%HP%\candidate\npindex\NpkIndex.before.etc" ^
  --expect-sha256 befa98d0df12e920eab9a9b2840635d9e7e0c50379830e59f97112a2bbc645e0 ^
  --backup-sha256 92d14428a99a5d61bdea74d45f82c14210ec1394f8f22bba1852c00b5a337466
:: 回滚后 verify --root %GAME%\ImagePacks2 应回到 field_mismatch_rows=0 且目标包不再出现在 mismatch_packs
```
> 顺序：先回滚 NPK，再回滚 NpkIndex（或反之皆可，因 `rollback` 只校验 ETC 自身哈希）。

---

## 5. 落盘顺序与依赖

```
步骤0 守卫（进程 + 4 个哈希）
  └─ 步骤1 NPK 部署 ──► 步骤2 NpkIndex sync/apply/verify   （apply 需要新 NPK 已就位才能复核）
  └─ 步骤3 PVF 部署 ──► 步骤4 条目级终检
```
- **步骤 1 与步骤 3 之间无强耦合**，可分别独立回滚。
- **步骤 2 必须在步骤 1 之后**；若只做 PVF 不做 NPK，则跳过步骤 1、2，直接步骤 3。

---

## 6. 已知落盘阻塞与未闭合

### 6.1 阻塞（需主线处理）

- 现役 `Script.pvf` **正被本包提权进程占用**：`DNF_Start.exe` / `dfolauncher.exe` / `wireprobe-pvf.exe`；
  且客户端未运行（无法用"关游戏"自然释放）。**步骤 3.2 的覆盖会失败**。
- 因此：**步骤 1（NPK）与步骤 2（索引）可先行**（不涉及被占用文件），**步骤 3（PVF）须在占用解除后由主线执行**。
- 按项目纪律，本子代理**不终止用户的提权进程**、不部署；仅交付就绪产物路径与命令。

### 6.2 未闭合

1. C1 新增的 `sprite/interface2/hud/hud.img` 在 `NpkIndex.etc` 中**未被映射**；先例（现役 10 个 `sprite_monster_darkelftemple_*` 包各有 1 条未映射行且运行正常）支持"可容忍"，但**`Interface2/HUD/HUD.img` 能否被客户端解析成功需实机验证**。
2. EXE 串 `Interface2/hud/hud.img` 被公会争霸战/连击燃烧/booster/PvP 引用，而现役包内无该名条目（疑似运行时回退）；C1 新增同名条目后这些子系统的取图**行为可能改变**，需实机回归。
3. `apply` 会重新校验现役 NPK 的完整映射条目与内部摘要，本轮只在**隔离镜像**跑通；现役目录的 `apply` 未执行。
4. PVF 候选 B（底部横幅条）的**实机观感**未验证（归用户实机验收）。

---

## 7. 本任务区新增产物索引

| 路径 | 内容 |
|---|---|
| `candidate\merge_manifest.tsv` | 合并 PVF 的两行 raw 清单 |
| `candidate\pvf_merge\Script.pvf` | **合并候选 PVF**（含 A+B 两条目） |
| `candidate\pvf_merge\sk.dat` | 工具输出（unchanged） |
| `candidate\pvf_merge\_recheck\` | 回读两条目（与候选 raw 一致） |
| `candidate\npindex\NpkIndex.candidate.etc` | 索引同步候选 |
| `candidate\npindex\NpkIndex.before.etc` | 索引原字节备份（== 现役） |
| `candidate\npindex\sync_plan.json` | 逐字段变更清单 |
| `candidate\rollback\` | PVF 回滚原文 + `rollback_manifest.tsv` |
| `_npidx_test\ImagePacks2\` | 索引 dry-run 隔离镜像（可删） |
| `_verify\npindex_verify_live.json` | 现役 `verify` 输出 |
| `_verify\hash_cmp.tsv` | C1 非目标条目哈希比对明细 |

---

# 执行记录：已按本文 §3 完成一次落盘（2026-10-13，主线执行）

占用解除（`DNF_Start.exe`/`dfolauncher.exe`/`wireprobe-pvf.exe` 均不在运行，`Script.pvf` 独占打开测试通过）后，主线按序执行：

| 步骤 | 结果 |
|---|---|
| 0.2 现役哈希守卫 | 三份全部命中期望值（`sprite_interface2_hud.NPK` `1b5d2c7b…`、`NpkIndex.etc` `92d14428…`、`Script.pvf` `c7deadfd…`） |
| 0.3 候选哈希守卫 | 全部命中（C1 `eb0b75fb…`、合并 PVF `18226854…`） |
| 1 NPK 部署 | 备份 → 原子替换（`tmp`+`mv`）→ 部署后哈希 `eb0b75fb…` ✓；`npkutil verify`：`entries=24 hash_ok=true failed_imgs=0` |
| 2 NpkIndex 同步 | `apply` → 现役索引 `befa98d0…` ✓；`verify`：`field_mismatch_rows=0`、`unmapped_npk_rows=11`（10 条既有 `sprite_monster_darkelftemple_*` + 本包新增 1 条）、`mismatch_pack_count=11`（目标包因该 1 条未映射行在内，与既有先例同类） |
| 3 PVF 部署 | 备份 `backup\Script.pvf.orig` → 覆盖 → 现役 `Script.pvf` = `18226854…` ✓；`sk.dat` 未动 = `59d78371…` ✓ |
| 4 条目级终检 | `ui/hud/2026/right.xui` = `a92f8e96…` ✓；`worldmap/ui/common/common.xui` = `8817a114…` ✓；非目标 `ui/hud/2026/main.xui`、`left.xui` 均在位 |

**回滚基线（本次实际生成）**：`hud-port\backup\sprite_interface2_hud.NPK.orig`（`1b5d2c7b…`）、`hud-port\backup\Script.pvf.orig`（`c7deadfd…`）、`hud-port\candidate\npindex\NpkIndex.before.etc`（`92d14428…`）；PVF 亦可用 `candidate\rollback\` 的条目原文 raw 写回（粒度更小）。

**本次落盘生效内容**：① 底部横幅条切回 90CN 整条烘焙图 `#76` 并移除新版键位子控件（`worldmap/ui/common/common.xui`）；② `ui/hud/2026/right.xui` 8 行属性指向 90CN 经典图集；③ 经典图集 `sprite/interface2/hud/hud.img`（== 90CN 源条目）新增进 `sprite_interface2_hud.NPK`。

**仍未闭合**：① C1 新增的 `hud.img` 在 ETC 中未映射，运行时 `Interface2/HUD/HUD.img` 能否解析须实机验证；② 新增同名 `hud.img` 是否影响公会争霸战/连击燃烧/booster/PvP 取图须实机回归；③ 底部横幅条与 `right.xui` 的实机观感未验证；④ HP/MP 球装配、幸运值条、`bottabpanel`/`toptabpanel`、活动图标"平铺成一行"仍属 EXE 侧，见 `exe-index\HUD_EXE_绘制与补丁方案.md`。
