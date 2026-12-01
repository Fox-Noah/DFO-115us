> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/三速与MP与千蛛修正/cashshop)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# 永久装扮商城 · 第二轮（礼包名冲突修复与最新候选落地）

本轮把命名套系礼包真正写进 `script/`，并修掉上一轮阻塞的口令：`build_catalog.py` 在 names 唯一性断言处报
`ValueError: package display names are not unique`。本轮产出 `paths-final.txt`（2,116 行）供 Lead 统一打包。

## 一、结论

| 项目 | 本轮之前（现役表） | 本轮之后（现役表） |
| --- | --- | --- |
| 散件（`[dont trade avatar]`） | 95,141 | **64,040**（撤卖 31,101） |
| 礼包（`[package]`） | 28,286 | **30,399**（新增 **2,113**） |
| 礼包显示名 | 28,286 个，全唯一 | 30,399 个，**全唯一** |
| 单件价格 | 500 | 500（64,040 / 64,040 全部） |
| 礼包价格 | 3,000 | 3,000（30,399 / 30,399 全部） |

- 单件 kind 分布：4 → 62,266，3 → 1,774。
- 既有 28,286 个礼包的模板 ID、商品 SKU 与 STK 正文原样保留；本轮只新增，不重分配。已核：28,286 个旧 `.stk` 的修改时间全部停在 10:07–10:54（上一轮），本轮只写了 2,113 个新 `.stk`（15:54:09–15:54:11）。
- 新礼包模板 2,113 个使用 199828286–199830398 段（紧接旧模板末尾 199828285），全部注册进 `list/stackable.lst`，`.stk` 全部落盘。
- 幂等：再次 `--apply` 得 `new_package_templates=0`、`source_changes` 为 `added 0 / modified 0 / index_appends 0 / noop true`，`paths.txt` 与 `stackable_index_append.txt` 均为空文件。

## 二、12 组重名怎么处理的

上一轮规划的 2,110 个新包里有 12 组显示名重复，阻塞了写入。两组来源不同、处理也不同，都按代码作者裁定执行，没有编造名字、没有按样式序号拆包。

### A. 590713408（2017盛夏）—— 9 组：同分类同槽同名原生替代件，合并为一包

原生 `stackable/cash/590713408.stk` 的 `[booster select category]` → `[avatar]` 行里，1-0 / 1-2 / 1-3 / 9-0 / 9-2 / 11-0 / 11-1 / 11-2 / 11-3 这 9 个分类的 coat 槽各列了**两个显示名完全相同**的替代件。典型：分类 1-0 的 `512502548`（variation 79,0）与 `512502552`（variation 81,0），名称都是「海上夏日黑色泳衣」；两者同在一条 `[avatar]` 行。上一轮把它们拆成两个包，于是出现两个同名包。

处理：把这 9 个分类的全部原生 ID 合成**一个包**，该槽承载两件原生替代件，其余槽各一件，忠实表达原生自选礼盒的内容。

- 候选记录：两个等价 ID 都进该槽 `looks`；`authoring.native_alternative_ids` 与 `native_series_evidence.native_alternative_ids` 携带这两件；`native_alternative_evidence` 写明 `slot`、`displayed_name`、`native_row_ids` 与"同一条 `[avatar]` 行列出这些件"的来源；`authoring.native_alternative_slots` 记录槽位与 ID 的对应，`natural_series_slots` 与 `avatar_ids` 保持等长平行。
- 生成器：新增 `native_alternative_slots()` 校验该证据（槽位、件数、ID 必须与实际投递一致），**仅在这些证据成立时**放宽该包的 `one_per_slot`；其余包仍走原严格校验。
- 结果：9 个六件包（原来会是 18 个五件同名包）。实际模板 `[package data]` 与 `[cs display only]` 均为 6 对 `(ID,1)`，两件替代件都在。

例：`2017盛夏·海上夏日黑色泳衣装扮礼包[女鬼剑士]`，模板 199830242，内容
`512552566, 512562528, 512522548, 512502548, 512502552, 512542539`。

### B. 590005475（人偶剧院）—— 3 组：共用 caption，用实际件 variation 颜色索引区分

`stackable/dfo/cash/2022/1220/21_avatar_collection/11_puppet_look.stk` 的 source caption 是「可爱装扮」，但多个分类共用同一 caption，件名是「鬼剑士·帽子·款式42·3型 / ·1号色·2型 / ·2号色」这种只有颜色不同的机械名。命名只用了 caption，于是 0-0 / 0-1 / 0-2 三个分类各产出同名「人偶剧院礼包」。

处理：用该分类**自身实际件**的 `[variation]` 颜色索引导出 `·N号色`（沿用既有 `colour_label` 机制）。

- 证据写入候选 `native_series_evidence.colour_disambiguation`：`shared_title`、`common_jobs`、`colour_index`、`colour_label`、`evidence`（"该分类实际件的 `[variation]` 颜色索引"）、`group_size` 与"颜色索引区分这些分类，遍历顺序或 ID 顺序不能"的注记。
- 只在**真的会撞显示名**时触发：分组键是「同来源 + 同 authored title + 同实际可用职业」；件上没有唯一颜色索引的组整组留在 review（本轮实际触发 0 组，`skipped` 里没有这个原因）。
- 结果：3 组 × 3 个分类 = 9 个包，名字分别为 `人偶剧院礼包·0号色` / `·1号色` / `·2号色`，后缀按职业括号区分。

例：`人偶剧院礼包·0号色[黑暗武士/男鬼剑士]`、`·1号色[男格斗家]`、`·2号色[守护者]`。

人偶剧院来源共 31 个新包（含其它职业原有的 ·A款/·B款/·C款 命名），全部名字唯一。

## 三、新包构成

| 自然件数 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 包数 | 581 | 306 | 252 | 296 | 291 | 162 | 215 | 9 | 1 |

合计 2,113。**没有凑八槽**：命名套系按其真实已有部位发布，缺的槽不补透明件。

- 炎热夏季：**66 个六件包**在（2015 盛夏泳装款 / 海滩外套款），全部 6 件。
- 2017 盛夏系列：显示名含「2017盛夏」的 **95 个**新包（86 个五件 + 9 个合并后的六件）。
- 显示名含「盛夏」的共 537 个（含上一轮已有的其它年份家族）；含「夏日」的共 155 个——139 个本轮新增、16 个改前就有；含「人偶剧院」的 31 个，全部本轮新增。

## 四、名称层分布（2,113 个新包）

| 层 | 数量 | 含义 |
| --- | --- | --- |
| caption | 15,736 | caption 本身已能区分（全店范围统计） |
| colour | 8,424 | 需加 `·N号色` |
| series | 1,103 | 用具名套系命名 |
| mainpiece | 606 | 用最显眼单件命名 |
| ordinal | 4,530 | 最后兜底按序数 |

（上表是生成器对**全店 30,399 个礼包**的层统计，不是仅新包的分布；新增的 2,113 个包全部走 `named_series` 分支，名字直接取自候选 `authoring.name`，不参与这几层的再分配。）

候选侧汇总：ready 2,756 组 → 643 组已被既有礼包覆盖（只撤等价散件，不重复建包）→ **2,113 组新建成包**。

## 五、review 余项：1,887 组未发布

按候选文件 `review` 里的**实际 blocker 分组统计**（一组可带多个 blocker，因此各原因相加 1,927 > 1,887 组）：

| blocker | 组数 | 说明 |
| --- | --- | --- |
| `multiple_non_equivalent_items_in_same_slot` | 1,856 | 同槽存在非等价外观，无法确定各自款式，不合并售卖 |
| `broad_seasonal_family_without_explicit_colour_edition` | 54 | 大季节家族但无明确颜色/款式版次 |
| `no_render_identity` | 14 | 无渲染身份字段，无法证明外观 |
| `accessories_only_series_requires_explicit_authoring` | 3 | 只有饰品，需要显式授权 |

- 有 1,847 组只带一个 blocker，40 组带两个以上。
- 涉及 15,007 个散件 ID，本轮不发布、不撤卖。
- 另有 69,233 个散件未归入任何候选（`unclassified_single_ids`），继续按散件出售。
- 注：旧 `summary.md` 里的 blocker 分布是上一轮口径（1,868 / 54 / 3，无 `no_render_identity` 项），本轮以现役 `series_candidates.json` 为准。差额来自本轮把原生候选按 `[variation]` 与等价字段重新归组后 review 从 1,899 变成 1,887。

## 六、校验做了什么、没做什么

已做（可复现的静态校验，脚本 `verify_round2.py`，`--stage plan` / `applied` 两档均 ALL CHECKS PASSED）。
脚本不依赖已被清理的临时快照：`catalog_plan.json` 为空时，它用 `paths-final.txt` + `package_skus.json` 重建本轮 2,113 个新包再复核；两者都缺时以 exit code 2 明确报"仅稳态检查"，不会伪装成完整通过。

- 2,113 个新包：`[package data]` 与 `[cs display only]` 同序同 ID 同计数（`(ID,1)` 对），无空包，`avatar_ids` 全部在 audited eligible 清单内，包内无重复 ID。
- 每包只发同一套 `usable job`，无跨职业混装；`[suitable job]` 全部非空。
- `grade=1`、`[stack limit]=1`、`[explain]` 件数与实际内容一致。
- `list/stackable.lst` 能解析出每个新模板到其 `.stk` 路径；`.stk` 全部存在。
- 既有 28,286 个礼包的 SKU、模板 ID、名称、包内内容逐条比对未变（本轮 0 处改动）。
- 无任何已包进礼包的 ID 仍在散卖；散件 64,040 与 `retained_single_ids` 集合完全一致。
- 价格 500 / 3,000 全量核对；商品 SKU 与模板 ID 在两张表内及跨表均唯一。
- 幂等复跑 `noop=true`。

**没有做**：没有启动 `DNF_Start.exe` / `DFO.exe`，没有打包 PVF，没有运行任何测试 / validator / lint，没有 git 操作。因此**礼包页渲染、搜索、预览、实际购买发放均未经实机验证**，不得声称已通过——本轮只保证 `script/` 数据面正确且自洽，待 Lead 打包后由用户实机验收。

## 七、产出物与过期说明

本轮真增量（`paths-final.txt`，2,116 行绝对路径）：

- 2,113 个 `script/stackable/cash/wardrobe_sets/199828286.stk` … `199830398.stk`
- `script/etc/(r)cerashop.etc`、`script/etc/cerashopfilter.dat`、`script/list/stackable.lst`

`script/etc/mileageshop.etc` 本轮**未改动**（不在变更清单内）。

复跑与复核：`python -X utf8 verify_round2.py --stage applied` 可直接重跑上面第六节的全部静态检查（约 3 分钟，要读 30,399 个 STK 与 23 万个装备定义）。

正式策略 owner：`Server/server/content/wardrobe/catalog_policy.json`（1,619,357 字节，schema 1，`named_series` 2,756 条、等价别名组 20,861、`unpublished_review_candidates` 1,887）。后续正常重建默认读它，不需要再传 `--series-candidates`。

作者入口同步更新：`Server/server/content/wardrobe/build_catalog.py`（新增原生替代槽证据校验，仅在证据成立时放宽 `one_per_slot`）与同目录 `README.md`（记录 A/B 两类原生例外）。候选作者 `build_series_candidates.py` 增加了合并与颜色区分两段逻辑。

### 四份报告各自是什么（别混用）

生成器每次运行都覆盖 `build_report.json`，并按是否 `--apply` 再覆盖 `apply_report.json` 或 `dry_run_report.json`。因此本轮三次运行后留下的状态是：

| 文件 | 现在装的是 | 是否代表本轮增量 |
| --- | --- | --- |
| `dry_run_report.json` | 本轮 **apply 之前**的规划：`added 2,113 / modified 2 / unchanged 1 / index_appends 2,113 / sync_paths 2,116` | **是**，与 `paths-final.txt` 的 2,116 行一致 |
| `apply_report.json` | 本轮**幂等复跑**（第二次 `--apply`）：`added 0 / modified 0 / index_appends 0 / noop true` | 否（这是幂等证据） |
| `build_report.json` | 与 `apply_report.json` 同一份幂等复跑结果（哈希相同） | 否 |
| `report.json` | **上一轮**更早的 noop 规划：95,141 散件 / 28,286 礼包 | 否，**已过期** |
| `paths.txt` | 被幂等复跑覆盖成 0 字节空文件 | 否，看 `paths-final.txt` |
| `stackable_index_append.txt` | 同上，被覆盖成 0 字节 | 否 |

`modified: 2` 指的是 `script/etc/(r)cerashop.etc` 与 `script/etc/cerashopfilter.dat`；`unchanged: 1` 是 `script/etc/mileageshop.etc`（本轮未改）。

已知过期的还有：`summary.md`（上一轮交付说明，口径 95,141 / 28,286）。上一轮曾出现过 65,552 散件 / 30,112 礼包 / 1,826 新包的规划口径，那份报告已被本次运行覆盖，不再留存，也**已作废**。

现役权威口径以本文件与现役 `script/` 表为准。
