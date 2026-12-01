# 幸运值条（luck_gauge）NPK 落盘结论

任务：`选图难度界面90CN还原_20261013` / 子任务 `hud-port`　　日期：2026-10-13
⚠️ 全程**只写任务区**；**未部署**、未改现役 `ImagePacks2` / `NpkIndex.etc` / `Script.pvf`。

---

## 0. 一句话结论

**判定 = (i)**：`sprite/interface2/hud/luck_gauge/luck_gauge.img` 这条路径**已被 `NpkIndex.etc` 中既有组 `sprite_interface2_hud_aura_gauge.npk` 映射**（row=1, offset=580, size=5195）。
而且更重要的是——**该资源在 115US 已经存在**（以「别名块」形式寄居在 `sprite_interface2_hud_aura_gauge.NPK` 内，与 `aura_gauge.img` 共用同一物理块），内容与 90CN 的 `luck_gauge.img` **等价**（同一图素，仅跨代重编码）。

⇒ **唯一正确的落盘方式 = 什么都不用落。** `exe-index\candidate_rest\sprite_interface2_hud_luck_gauge.NPK` **不应部署**（部署也不会生效）。
team-lead 的前提「缺的只有资源包」**不成立**；`exe-resource-indexer` 的判定 (a)「只缺 NPK」**需更正**。

---

## 1. 已证证据链

### 1.1 ETC 已映射该路径（且指向已存在的包）

`_etc_pathprobe.py`（复用 `npkindex_sync.py` 的 `decode_etc`/`parse_etc`）对现役 `NpkIndex.etc`（sha256 `befa98d0…45e0`，14,443 组 / 363,907 行）检索：

| 路径 | 归属组 | row | offset | size |
|---|---|---|---|---|
| `sprite/interface2/hud/luck_gauge/luck_gauge.img` | **`sprite_interface2_hud_aura_gauge.npk`** | 1 | **580** | **5195** |
| `sprite/interface2/hud/aura_gauge/aura_gauge.img` | `sprite_interface2_hud_aura_gauge.npk` | 0 | **580** | **5195** |
| `sprite/interface2/hud/luck_icon/luck_icon.img` | `sprite_interface2_hud_luck_icon.npk` | 0 | 316 | 1113 |

### 1.2 该包里两条目共用同一物理块（别名）

```
$ npkutil list 115US/ImagePacks2/sprite_interface2_hud_aura_gauge.NPK
npk=...sprite_interface2_hud_aura_gauge.NPK entries=2 hash_ok=true
   0       580      5195  v5  sprite/interface2/hud/aura_gauge/aura_gauge.img
   1       580      5195  v5  sprite/interface2/hud/luck_gauge/luck_gauge.img   ← 同一 offset/size
```
`hash-entry` 两条目 sha256 **均 = `b7d6d8d020984dfde133022808cc7be0fc271840366dc6e3e43bed2daca134b7`**（同块必然同哈希）。
⇒ ETC row0/row1 的 `580/5195` 与该包条目表**逐字段一致**（`plan` 实测 `changed_records=0`，见 §1.5）。
⇒ 物理文件 mtime **2026-09-04**（未被今日任何操作触碰）。

### 1.3 内容与 90CN 等价（逐帧像素比对）

- 90CN 侧：`sprite_interface2_hud_aura_gauge.NPK` 与 `sprite_interface2_hud_luck_gauge.NPK` 的条目**同为 `f2e231b4…d9e87f` / 2862 B / offset 316** ⇒ 90CN 是把**同一张图**分别放进两个包。
- 115US 侧：两路径合并成**一个 5195 B 块**（v5 standard / 23 frames / 23 dds），内容为同代重编码。
- 逐帧像素对照（`_frames/luck/`，23/23 帧尺寸一致）：

| 对照 | 逐像素完全相同 | 最大通道差 | 平均差 |
|---|---|---|---|
| 115US `luck` 别名 vs 115US `aura`（同块自证） | **23/23** | 0 | 0.000 |
| **115US `aura` vs 90CN `aura`（跨代基线）** | 0/23 | **18** | **2.207** |
| **115US `luck` 别名 vs 90CN `luck`** | 0/23 | **18** | **2.207** |

⇒ 两条跨代对照的**数值完全相同**（18 / 2.207），说明差异是**跨代编码/量化**（通道分解：R/G 差 1，B 差 7，A 差 12），**不是内容差异**。

### 1.4 `append-groups` 被拒的精确归类 = (i)「路径已被映射」

`npkindex_sync.py:381`：
```python
if not path or len(path) > 255 or norm(path) != path or path.hex() in paths:
    raise ValueError("new entry pathname is invalid or already mapped")
```
- `norm()` = 大写转小写 + `\`→`/`；该路径本就是小写+`/` ⇒ `norm(path)==path`，**不是** invalid 分支。
- `paths` 取自 `NpkIndex.etc` 全表所有行 ⇒ 失败子句是 **`path.hex() in paths`**（已映射）。
- 复现（隔离镜像，仅含候选独立包 + 现役 ETC 副本）：
  `error: new entry pathname is invalid or already mapped` （见 `candidate/npindex/luck_gauge_repro_append.txt`）
- 并且 `plan --packs sprite_interface2_hud_luck_gauge.npk` → `error: unknown or empty whitelist pack`（ECG 无该组名）⇒ 独立包名**在 ETC 中不存在**，客户端按 ETC 根本不会去找这个包。

### 1.5 隔离镜像：目标组零改动

镜像 `_luckprobe2/ImagePacks2/`（现役 ETC 副本 + `sprite_interface2_hud_aura_gauge.NPK` + `sprite_interface2_hud_luck_icon.NPK`）：
```
plan --packs sprite_interface2_hud_aura_gauge.npk
→ eligible_changed_groups=[] , changed_records=0 , blocked_groups={}
```
（`candidate/npindex/luck_gauge_plan_aura.txt`）⇒ **ETC 与该包已经一致，没有任何需要同步的字段。**

### 1.6 若强行要 90CN 原始字节：现有工具链**做不到**

```
$ npkutil replace-entry 115US/.../sprite_interface2_hud_aura_gauge.NPK \
      sprite/interface2/hud/luck_gauge/luck_gauge.img <90CN blob> -out SPLIT.npk \
      -expected-npk-sha256 20200839…4ce0ac -expected-body-sha256 b7d6d8d0…34b7
error: target overlaps/aliases entry sprite/interface2/hud/aura_gauge/aura_gauge.img; no candidate written
```
（`candidate/npindex/luck_gauge_repro_replace.txt`）
- 因为两条目共用物理块，`replace-entry` 的别名/重叠保护**拒绝**写入 —— 这是**正确的**保护（否则会连带改掉 `aura_gauge`）。
- 要走「拆别名」路线，必须先给 `npkutil` 增加 **split-alias** 能力（把共享块拆成两块、只重定位目标条目），再跑 `npkindex-sync`（行数不变，普通 `plan/sync` 即可，无需 `--allow-prefix-extra`）。
- **但本轮判定为无必要**（§1.3 内容等价），故不作为推荐路径，也不产出该候选。

---

## 2. 唯一正确的落盘序列

**无需落盘。** 现役 `sprite_interface2_hud_luck_gauge.NPK` 不存在是**正常状态**，不是缺陷：

1. `sprite/interface2/hud/luck_gauge/luck_gauge.img` 已由 ETC 组 `sprite_interface2_hud_aura_gauge.npk` row1 解析到既有包内块；
2. 该块内容与 90CN 幸运值条等价；
3. 若要新增独立包，`append-groups` 会因路径已映射而拒绝；即使绕过，ETC 无组名 ⇒ 客户端不会加载 ⇒ **纯无效产物**。

⇒ **不要**把 `exe-index\candidate_rest\sprite_interface2_hud_luck_gauge.NPK` 复制进 `ImagePacks2\`；**不要**为它改 `NpkIndex.etc`；**不要**改 `Script.pvf`（ID 表两代都已自带该行，实测）。

**守卫哈希（用于确认「确实没动」）**
| 文件 | 期望 sha256 |
|---|---|
| `ImagePacks2\NpkIndex.etc` | `befa98d0df12e920eab9a9b2840635d9e7e0c50379830e59f97112a2bbc645e0` |
| `ImagePacks2\sprite_interface2_hud_aura_gauge.NPK` | `20200839090e386c2851eca7e3e39f9ddaf994eb08a9e7e0e9e39805dd4ce0ac` |
| `ImagePacks2\sprite_interface2_hud_luck_icon.NPK` | （不在 mismatch 列表，未触碰） |
| 期望「不存在」的文件 | `ImagePacks2\sprite_interface2_hud_luck_gauge.NPK`（**正确状态即为不存在**） |

**回滚**：不适用（零改动）。若已误拷贝该独立包，直接删除该文件即可回到正确状态（删除后 ETC 无需任何同步，因为该组名本就不在 ETC）。

---

## 3. 旁证观察（非本任务范围，但需团队知晓）

本轮 `verify --root .\ImagePacks2` 实测：
- `field_mismatch_rows = 558`、`mismatch_pack_count = 65`、`unmapped_npk_rows = 11`
- 失配包**与 HUD 无关**（`sprite_common_etc.npk`、`sprite_common_etc_damagefontskin.npk`、`sprite_contents_2022_dungeonandlife_ui.npk` …）
- 这些包的 mtime = **2026-10-13 17:48–17:49**（`find … -newermt` 统计：**今日有 66 个 NPK 被改写**）
- 对照组：17:35 我在**同一台机、同一 ETC 的上一版**（`92d14428…`）上跑 verify 时是 `field_mismatch_rows=0`

⇒ **推断**：有另一路工作在 17:48 前后批量部署了 65+ 个 NPK，但**未跑 `npkindex-sync`**，导致这些包的 offset/size 与 `NpkIndex.etc` 失配。**与本任务无关**（目标组 `sprite_interface2_hud_aura_gauge.npk` **不在**失配列表内），但建议部署方补跑：
```bat
python -X utf8 D:\Game\DNF\通用工具区\NPK工具\npkindex-sync\npkindex_sync.py verify --root ".\ImagePacks2"
python -X utf8 ...\npkindex_sync.py plan --root ".\ImagePacks2" --all-existing
:: 审计通过后再 sync/apply（--all-existing 会跳过不满足校验的组）
```

---

## 4. 未闭合

1. 客户端是否**只**按 ETC 解析（而非同时扫目录）：本轮以「115US 把 luck_gauge 合并进 aura_gauge 包」为**强推断**（否则 115US 无需保留该别名行），但未做实机验证。
2. 若确需 90CN 的**逐字节原始**资源（而非等价重编码），需先给 `npkutil` 增 `split-alias`，再走普通 `plan/sync/apply`；本轮未实现。
3. 90CN 侧为何把同一张图同时放进 `aura_gauge` 与 `luck_gauge` 两个包（历史遗留 or 两处独立引用）未确认。

---

## 5. 本轮产物（`hud-port\`）

| 路径 | 内容 |
|---|---|
| `luck_gauge_落盘结论.md` | 本文 |
| `candidate\npindex\luck_gauge_repro_plan.txt` | `plan` 拒绝复现（unknown/empty whitelist） |
| `candidate\npindex\luck_gauge_repro_append.txt` | `append-groups` 拒绝复现（pathname invalid or already mapped） |
| `candidate\npindex\luck_gauge_repro_replace.txt` | `replace-entry` 拒绝复现（target overlaps/aliases） |
| `candidate\npindex\luck_gauge_plan_aura.txt` | 隔离镜像 `plan`：目标组 `changed_records=0` |
| `candidate\npindex\luck_gauge_plan_missing.txt` | 隔离镜像 `plan`：独立包名 → unknown whitelist |
| `candidate\npindex\luck_gauge_alias_proof.tsv` | 路径→组/row/offset/size/entry sha256 对照 |
| `candidate\luck_gauge\cn90_luck_gauge.img.blob` | 90CN `luck_gauge.img` 条目原文（仅留证，**不用于部署**） |
| `candidate\luck_gauge\verify_live.json` | 现役 `verify` 原始输出（含 §3 的 558/65 观察） |
| `_etc_pathprobe.py` | 复用 npkindex_sync 解码逻辑做全表路径→组检索的脚本 |
| `_frames\luck\{us115_alias,us115_aura,cn90,cn90_aura}\` | 23 帧逐帧导出（§1.3 像素比对的证据） |
