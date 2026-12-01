# ETC 补行结论 — 让 `sprite/interface2/hud/hud.img` 在现役 `NpkIndex.etc` 里被映射

> 任务 `选图难度界面90CN还原_20261013` / 子任务 `center-hud` / 资源（索引）侧
> 作者：hud90-resources　日期：2026-10-13
> **只读**现役 `ImagePacks2`；**未部署**；产物只写任务区 `candidate/`。
> 基线 = 现役最新 `NpkIndex.etc` sha256 `f7ce82acade77960bda7a62087193277d03390d6816365242ec9e40e5c6805b4`（4309616 B）。

---

## 0. 结论（TL;DR）

| 问题 | 结论 |
|---|---|
| 现成工具链能否给**既有包**补 ETC 新行？ | **不能**。`plan/sync`（只认 ETC 已有组）与 `append-groups`（只认全新组）适用域互斥，**都不覆盖「既有组内追加记录」**。 |
| 根因 | 工具的写原语只有两类：①「既有组内 offset/size 改写(行数不变)」②「整组追加(组名全新+路径全库唯一)」。**缺第③类：既有组内追加记录**。 |
| 唯一可行的补行办法 | 任务区自研 `_etc_addrows_gen.py`（复用官方 `decode_etc/encode_etc/parse_etc/exact_compression_level`，**不改共享工具**）。 |
| **能不能落盘** | **能**。已在**硬链接隔离镜像**（37 GB / 14491 文件）上端到端跑通：M1 ETC 使 hud 组从 `unmapped 1` 变为**完全对齐**。 |
| 另一条**官方工具**路线 | 把 `hud.img` 放进**全新小包** `sprite_interface2_hud_cn.npk` 再走官方 `append-groups`——**已实测通过**（见 §6）。 |

---

## 1. 判定依据：工具源码行号 + 报错子句（已证）

文件：`D:\Game\DNF\通用工具区\NPK工具\npkindex-sync\npkindex_sync.py`

### 1.1 `selection()` L170-177 —— 白名单只认 ETC 已有组

```python
170 def selection(args, groups):
171     if args.all_existing: return set(groups)
173     if not args.packs: raise ValueError("provide --packs or --all-existing")
174     selected = {p.strip().lower() for p in args.packs.split(",")}
176     if "" in selected or not selected <= groups.keys():
177         raise ValueError(f"unknown or empty whitelist pack: {selected - groups.keys()}")
```
**复现 B（已证）**：`plan --packs sprite_interface2_hud_extra.npk`
→ `error: unknown or empty whitelist pack: {'sprite_interface2_hud_extra.npk'}`
⇒ `plan/sync/verify` 传给一个 **ETC 里不存在的包名**（如"给新包用的候选名"）时命中 L176-177。

### 1.2 `make_plan()` L220-238 + `offset_shift_reason()` L181-200 —— `--allow-prefix-extra` 明确不补行

```python
222         elif len(new) > len(old) and not args.allow_prefix_extra:
223             reason = "NPK has extra records; use explicit --allow-prefix-extra only after identity audit"
227             reason = offset_shift_reason(old, new)
237         if len(new) > len(old):
238             unmapped_extra[name] = [r["name_hex"] for r in new[len(old):]]   # ← 多出的 NPK 行只登记为 unmapped
252         raise ValueError(f"whitelisted packs blocked: {json.dumps(blocked, ensure_ascii=False)}")
```
```python
181 def offset_shift_reason(old, new):
183     base_delta = (len(new) - len(old)) * 264          # ← 每个新增条目使头表 +264 B
196         if offset + base_delta + cumulative != replacement[0]:
197             return f"unexplained offset shift at row {indices[0]}"
228     if reason and getattr(args, "allow_direct_realign", False):   # ← 仅在"路径/计数/顺序已匹配"时豁免平移模型
233         reason = None
```
**复现 C（已证）**：`plan --packs sprite_interface2_hud.NPK --allow-prefix-extra`
→ `error: whitelisted packs blocked: {..., "reason": "unexplained offset shift at row 0", "etc_rows": 23, "npk_rows": 24, ..., "unmapped_npk_rows": 1, ...}`
⇒ `--allow-prefix-extra` 的语义是**「容忍 NPK 多行、只同步既有行」**，新行**只登记、永不写入 ETC**（L237-238）。
⇒ 现役情景下（ETC 23 行已与 NPK 前 23 行**本就对齐**），加 `--allow-direct-realign` 可得 `changed_records=0`、`unmapped=1`（即只需补 1 行）。

### 1.3 `group_append_bytes()` L369-412 —— `append-groups` 拒绝既有包

```python
380     for meta in metas:
381         pack = meta["pack"]
382         if (not isinstance(pack, str) or pack != pack.lower() or
383                 not pack.endswith(".npk") or any(c in pack for c in "/\\\0") or
384                 pack in groups or pack in added):
385             raise ValueError("new group name is invalid or already mapped")
...
395             if not path or len(path) > 255 or norm(path) != path or path.hex() in paths:
396                 raise ValueError("new entry pathname is invalid or already mapped")
```
**复现 A（已证）**：`append-groups --packs sprite_interface2_hud.npk --pack-prefix imagepacks2/`
→ `error: new group name is invalid or already mapped`（由 L384 的 `pack in groups` 命中）
⇒ L396 的 `paths` 是**全库已映射路径集合**（L377 构建）——报 `new entry pathname ... already mapped` 说明该路径**已被其它组映射**（与本案 `hud.img` 未映射不同）。

### 1.4 `validate_apply()` L288-366 —— 即使手搓 ETC，`apply` 也会拒绝

```python
299     old_groups, old_records = parse_etc(before)
300     new_groups, new_records = parse_etc(after)
301     if len(before) != len(after) or old_records != new_records or old_groups.keys() != new_groups.keys():
302         raise ValueError("apply ETC group/record structure changed")
307         old_rows, new_rows = old_groups[pack], new_groups[pack]
308         if len(old_rows) != len(new_rows):
309             raise ValueError(...)
```
⇒ `apply` 要求 **记录总数/每组行数 / 每行 field_pos 完全不变** ⇒ **补行后的候选无法走 `apply`**。

### 1.5 小结（共同根因）

| 原语 | 适用 | 行数约束 | 组名约束 |
|---|---|---|---|
| 既有组 offset/size 改写（`sync`） | 既有包、行数不变 | 不变 | 必须已存在 |
| 整组追加（`append-groups`） | 全新包、路径全库唯一 | +N | 必须全新 |
| **既有组内追加记录** | ← **本案所需** | +N | 必须已存在 | ← **工具缺失** |

---

## 2. 唯一可行补行办法（自研，复用官方原语）

`_etc_addrows_gen.py`（本任务区，**未改共享工具**）：

已解析的 ETC 结构（`_etc_explore.py` 只读探查）：
```
expanded = 组序列
每组 = <count u32><plen u32><组名 plen 字节> + count × <path_len u32><path><offset u32><size u32>
目标组原始名（含前缀、大小写）= "imagepacks2/sprite_interface2_hud.NPK"
原始：zlib level=9；expanded 29468114 B；14443 组 / 363907 记录
```
算法：定位目标组 → 在**记录块尾部**插入新记录 → 组头 `count` +N → **插入点前缀与后缀字节逐字节保持** → 用**原 zlib level** 重编码。

自校验（内置，全 PASS）：
1. 候选回读 == 期望 expanded；
2. 组键集合不变；总记录数 = 原 + 新增数；
3. **非目标组的记录内容（path/offset/size）逐条不变**（`field_pos` 因插入整体后移，属预期）；
4. 目标组既有行 **path 顺序与字节不变**；
5. 插入点**前缀/后缀字节逐字节相同**。

---

## 3. M1 候选（首选交付，本册不部署）

| 项 | 值 |
|---|---|
| 路径 | `candidate\NpkIndex.add_hudimg_row.etc` |
| sha256 | `91e497a80385f1067fd2bdec5cacd993a9176d5409c8650c9e2de9f7be28b1ff` |
| 字节数 | 4309624 |
| 基线 | 现役 `NpkIndex.etc` `f7ce82ac…`（**当前最新**，非旧备份） |
| 变更 | 目标组行数 **23 → 24**；**0 条既有行改动**；新增第 24 行 |
| 新增行 | `sprite/interface2/hud/hud.img` → `(offset 2734250, size 509866)` |
| NPK 改动 | **无**（现役 `sprite_interface2_hud.NPK` 0 字节改动，sha 保持 `eb0b75fb…`） |
| 报告 | `candidate\etc_addrows_m1.json` |

> 注：`hud.img` 的 (2734250, 509866) 取自**现役包**实际条目表；该条目内容 = 90CN 同条目，整条目 sha `40234e11…`、逐帧 187/187 相同。

---

## 4. 隔离镜像端到端证据（已证）

**镜像做法**：对现役 `ImagePacks2`（37 GB / 14491 文件）做 **NTFS 硬链接镜像** `cp -al`（瞬时、零额外占用）；
只对镜像内 `NpkIndex.etc` 采用「**先 `rm` 断链、再 `cp` 候选**」（避免写穿硬链接伤到现役）；
`verify` 全程只读。跑完即 `rm -rf` 镜像，并复核现役哈希未变。

| 轮次 | index sha256 | `mismatch_pack_count` | `unmapped_npk_rows` | hud 组 | `missing_packs` |
|---|---|:--:|:--:|---|:--:|
| 基线（现役） | `f7ce82ac…` | 11 | 11 | etc 23 / npk 24 / **unmapped 1** | 0 |
| **M1 镜像** | `91e497a8…` | **10** | **10** | **不在失配列表**（etc 24 / npk 24 / unmapped 0 / mismatch 0 / paths_match_prefix true） | 0 |

⇒ **整库 14443 组重新审计后，hud 组完全对齐；`hud.img` 由"未映射"变为"已映射"。**
⇒ 替换候选后 `sha256(现役 NpkIndex.etc) = f7ce82ac…` 未变（未写穿硬链接）。

证据 JSON：`_raw\verify_live_baseline.json`（基线）、`_raw\verify_m1_mirror.json`（M1 镜像）。

---

## 5. 精确落盘命令序列（**本册不执行**）

```bash
IDX="./ImagePacks2/NpkIndex.etc"
NPKB="./ImagePacks2/sprite_interface2_hud.NPK"

# ── 落盘前守卫 ──
sha256sum "$IDX"      # 必须 = f7ce82acade77960bda7a62087193277d03390d6816365242ec9e40e5c6805b4
sha256sum "$NPKB"     # 必须 = eb0b75fb6af24700052fb0ee92775e7585f32ddb870782ec60d968779ddc77fe （M1 不改 NPK）
cp "$IDX" candidate/NpkIndex.before.etc        # 逐字节备份（若尚未存在）

# ── 建议先停客户端，再落盘（M1 只动索引，不动 NPK）──
cp candidate/NpkIndex.add_hudimg_row.etc "$IDX"

# ── 落盘后核对 ──
python "D:/Game/DNF/通用工具区/NPK工具/npkindex-sync/npkindex_sync.py" \
  verify --root "./ImagePacks2" --packs "sprite_interface2_hud.NPK"
# 期望：该组不再出现在结果中（或 field_mismatch=0 且 unmapped=0）
```
> M1 场景**不需要**改 NPK（`hud.img` 已在现役包内）。故落盘 = **1 个文件替换**（`NpkIndex.etc`）。

---

## 6. 替代路线：官方工具 `append-groups`（已实测通过）

若团队要求「只用官方工具 + 可走 `apply` 守卫安装」，则走**全新小包**路线：

1. 用 `npkutil subset` 从现役内容抽出 `hud.img` 生成**单条目新包**：
   ```
   candidate/sprite_interface2_hud_cn.npk   （510182 B，sha d8fc32995bcc09240466abf76940f34d949f7972478cac3dbfe141dd93251f1b）
     0  v5  frames=187  dds=2  roundtrip=true  sprite/interface2/hud/hud.img  ok
   ```
   命令：`npkutil subset candidate_addonly.npk -entries hudimg.json -out candidate/sprite_interface2_hud_cn.npk -expected-npk-sha256 6d2f377f…`
2. 官方 `append-groups`（**关键坑**：磁盘文件名必须与白名单**同为小写 `.npk`**，见下）：
   ```
   candidate/NpkIndex.alt_newpack.etc   （sha bfb2aee8cd80186e510aebbdc4d4e115616072f54591fa1804168cfdb0211047）
   → added_groups=1, added_records=1
   ```
3. 生成的组：`imagepacks2/sprite_interface2_hud_cn.npk` →
   `sprite/interface2/hud/hud.img = (offset 316, size 509866)`。

**踩坑记录（已证）**：
- `npkutil indexmeta -packs` 的包名匹配**区分大小写**。若新包在盘上是 `sprite_interface2_hud_cn.NPK` 而白名单是小写，报
  `npkutil indexmeta failed: error: requested NPK basenames not found: map[sprite_interface2_hud_cn.npk:true]`。
  ⇒ **新包在盘上必须命名为小写 `sprite_interface2_hud_cn.npk`** 才能被 `append-groups` 接受。
- `pack_prefix` 必须是显式相对目录且以 `/` 结尾（L371-375），如 `imagepacks2/`。

**隔离镜像验证（已证）**：全库 `verify` → 新组 `sprite_interface2_hud_cn.npk` **不在失配列表**（0 unmapped / 0 mismatch），
`groups=14444 / records=363908`，`missing_packs=0`；`hud.img` 现映射于新组。
（现象：原 hud 组仍报 `unmapped 1`——因 `hud.img` 物理上仍在原包内但改由新组映射；属**可接受的外观残留**。）
证据 JSON：`_raw\verify_alt_mirror.json`。

### 6.1 两条路线对比

| | **M1 补行（自研）** | **替代：全新小包（官方）** |
|---|---|---|
| 落盘文件数 | 1（`NpkIndex.etc`） | 2（`NpkIndex.etc` + 新包） |
| NPK 改动 | 0 | 新增 1 个包（重复存储 509866 B） |
| 是否走官方哈希守卫/`apply` | 否（`apply` 会拒绝，需带守卫的字节替换） | **是**（`apply` 支持 `npkindex_append_groups_v1` 清单） |
| 审计残留 | 无 | 原 hud 组仍有 1 条 `unmapped`（外观） |
| 结论 | **推荐**（最干净） | 备选（若必须用官方 `apply`） |

---

## 7. 回滚

| 场景 | 回滚动作 |
|---|---|
| M1 | 恢复 `NpkIndex.etc` 到 sha `f7ce82ac…`：`cp candidate/NpkIndex.before.etc "…/ImagePacks2/NpkIndex.etc"`。NPK 未改，无需动。 |
| 替代路线 | 恢复 `NpkIndex.etc` 到 `f7ce82ac…` + 删除新增包 `sprite_interface2_hud_cn.npk`（有官方 `rollback` 子命令可走 `apply` 清单）。 |
| 守卫 | 回滚前后均 `sha256sum` 核对；`NpkIndex.before.etc` 为**逐字节**备份（== 现役）。 |

---

## 8. 交付物清单与哈希

| 文件 | 说明 | sha256 |
|---|---|---|
| `candidate\NpkIndex.add_hudimg_row.etc` | **M1 首选**（+1 行 hud.img） | `91e497a80385f1067fd2bdec5cacd993a9176d5409c8650c9e2de9f7be28b1ff` |
| `candidate\etc_addrows_m1.json` | M1 逐字段报告 | — |
| `candidate\sprite_interface2_hud_cn.npk` | 替代路线单条目新包 | `d8fc32995bcc09240466abf76940f34d949f7972478cac3dbfe141dd93251f1b` |
| `candidate\NpkIndex.alt_newpack.etc` | 替代路线 ETC 候选 | `bfb2aee8cd80186e510aebbdc4d4e115616072f54591fa1804168cfdb0211047` |
| `candidate\append_groups_report.json` | 官方 append-groups 清单 | — |
| `candidate\NpkIndex.before.etc` | 现役索引逐字节备份 | `f7ce82acade77960bda7a62087193277d03390d6816365242ec9e40e5c6805b4` |
| `_raw\verify_live_baseline.json` / `_raw\verify_m1_mirror.json` / `_raw\verify_alt_mirror.json` | 三份审计证据 | — |
| `_etc_explore.py` / `_etc_addrows.py` / `_etc_addrows_gen.py` | 探查与补行实现 | — |

---

## 9. 未闭合 / 建议

1. **建议**：给 `npkindex_sync.py` 增 `add-rows` 子命令（既有组尾部追加记录）+ 对应 `validate`，以复用其哈希守卫与原子替换；本册 §2 的算法可直接移植。
2. **未闭合**：本册补行候选**未运行实机**（无游戏启动）；「ETC 覆盖后客户端即能取到 `Interface2/hud/hud.img`」由机制侧依据 `NPK外部索引与资源加载.md` 定性，本册只保证**索引结构一致性**（官方 `plan`/`verify` 零失配、零未映射）。
3. **依赖**：M1 的「纯 PVF 复原」还需 xui 侧把按钮/槽位图集指向 `Interface2/hud/hud.img`（机制侧 `中央主HUD_复原方案.md`）。
