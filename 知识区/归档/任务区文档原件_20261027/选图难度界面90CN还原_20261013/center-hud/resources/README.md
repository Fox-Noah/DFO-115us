# center-hud\resources — 中央主 HUD 90CN 还原：资源侧取证与候选

> 任务 `选图难度界面90CN还原_20261013` / 子任务 `center-hud` / **资源（NPK·IMG 帧）侧**
> 作者：hud90-resources　日期：2026-10-13
> **只读**现役 `ImagePacks2` / 未部署 / 未启动游戏 / 未改 EXE。所有写入均在任务区。

## 先读这几份

| 文件 | 内容 |
|---|---|
| [`ETC补行结论.md`](ETC补行结论.md) | **M1 硬前置（头号待办）**：`hud.img` 在 `NpkIndex.etc` 里的映射。含工具源码行号级判定、唯一可行补行办法、隔离镜像端到端证据、落盘/回滚 + 官方工具替代路线 |
| [`图集对照册.md`](图集对照册.md) | **任务 1+2**：两代 HUD 家族包清单；90CN 21 条目的逐条目对照表（存在性/帧数/变体/尺寸/逐帧 md5）；关键条目逐帧差异分类；`hud.img` 等价性复核 |
| [`候选与同步计划.md`](候选与同步计划.md) | **任务 3**：候选 NPK/ETC、校验证据、生成命令、`NpkIndex.etc` 同步要点、回滚 |
| `candidate/` | 候选产物与逐帧导出 |

## 核心结论（一句话）

90CN 21 条目中：**6 条与 115US 逐帧完全等价**（含我方此前新增的 `hud.img`）、**4 条在 115US 全库缺失**
（`hud_cn.img`、`level03.img`、`menu_iconver2_cn.img`、`menu_icon_cn.img`）、**11 条存在但不同**
（其中 8 条为内容/几何真实不同，3 条仅色深量化）。缺失 4 条已用 `npkutil add-entry` 补入候选包并验证通过。

## 候选产物（`candidate/`，**均已验证，未部署**）

| 候选 | 说明 | 条目 | `verify` | sha256 |
|---|---|:--:|---|---|
| `candidate_addonly.npk` | **首选**：现役包 + 补入 4 条 90CN 缺失条目（新增，非替换） | 28 | `hash_ok=true failed_imgs=0` | `6d2f377f…` |
| `candidate_classic_safeswap.npk` | 方案 B：补缺 + 替换 5 条「帧数相同」差异条目 | 28 | 同上 | `c7cc30f5…` |
| `candidate_fullswap_v2.npk` | **方案 C′（推荐换装）**：方案 B + 替换 `menu_iconver2`+`advhud`，**剔除 `hud02`** | 28 | 同上 | `e3f0ccd2…` |
| `candidate_fullswap.npk` | 方案 C：另替换 `hud02`（**不建议**，帧越界风险） | 28 | 同上 | `1af40277…` |
| `NpkIndex.add_hudimg_row.etc` | **M1 最小路线**：现役 NPK 0 改动，仅给 `hud.img` 补 1 条 ETC 映射 | — | 镜像 `verify` 后 hud 组 **0 未映射** | `91e497a8…` |
| `sprite_interface2_hud_cn.npk` + `NpkIndex.alt_newpack.etc` | **替代路线（官方 `append-groups`）**：单条目新包映射 `hud.img` | 1 | 官方 append-groups 通过 | `d8fc3299…` / `bfb2aee8…` |
| `NpkIndex.addonly_with_rows.etc` | 配套 A（23 条 offset+1056 + 补 5 新行） | — | 同上 | `2a1c29ac…` |
| `NpkIndex.safeswap_with_rows.etc` | 配套 B | — | 同上 | `071adcb2…` |
| `NpkIndex.fullswapv2_with_rows.etc` | 配套 C′ | — | 同上 | `24698232…` |
| `NpkIndex.before.etc` | 现役索引逐字节备份（回滚基线） | — | ==现役 | `f7ce82ac…` |

### 校验要点（详见 `候选与同步计划.md`）
- 首选候选：**现役 24 条逐条 `hash-entry` 全部不变**；**4 条新增 == 90CN 源逐字节相同**。
- `hud.img` 复核：整条目 sha `40234e11…` 两侧相同，**逐帧 187/187 像素 md5 相同** ⇒ 已新增条目正确。
- **ETC 既有包补行通道**（头号待办，已完成）：ETC 结构 = 组头 `count` + 记录块；自研 `_etc_addrows_gen.py` 在目标组尾部补行并 +count，前缀/后缀字节逐字节保持；官方 `plan` **零开关**通过、**0 未映射 / 0 失配**。
- 方案 C′ 依据机制侧裁定（`hud02.img` 被 AgitWar 函数疑似引用帧 216>169，剔除；`menu_iconver2` 无消费者、可换）。
- **M1 承重核对**（图集对照册 §4.2）：`hud.img` 对 `hud02.img` 的按钮族帧（5-19/30-32/52-59/68-75）**34/34 逐像素全同**；全量 **165/169 帧全同**，仅 77/78/79 内容不同、80 形状不同（35×35 小罗盘图标）。
- 机制侧 Q2 裁定：4 条缺失条目**当前无消费者** ⇒ `candidate_addonly.npk` 定位为 **M2（经典 `mainmenuwindowver2.xui`）前置件**，非当前必需。

## 目录

```
resources/
  图集对照册.md            候选与同步计划.md            README.md
  _scan_imginfo.py         imginfo 扫描
  _frame_cmp.py            逐帧像素 md5 比对
  _mad.py / _mad2.py       差异分类（几何/内容/量化）
  _sheets.py               cn|us 对照拼图
  _family.py               家族包清单
  _entry_table.py          21 条目主表
  _hud_vs_hud02.py         hud.img↔hud02.img 帧等价性核对（M1 承重）
  _etc_explore.py          只读探查 NpkIndex.etc 分组结构
  _etc_addrows.py          ETC 既有包补行（M1 + 候选A）
  _etc_addrows_gen.py      ETC 既有包补行（通用，A/B/C′）
  _build_bc.py / _build_cprime.py   生成方案 B/C/C′
  _verify_candidate.py/_verify_all.py   候选校验
  _raw/                    中间数据（imginfo/frame_cmp/mad2/entry_compare/entry_hashes/etc_addrows_*）
  candidate/
    candidate_*.npk        候选包（未部署）
    NpkIndex.*.etc         ETC 候选（补行）与现役备份；未 apply
    sync_plan.json / etc_addrows_*.json   逐字段与补行清单
    _blob/                 90CN 原条目字节（4 新 + 10 替换）
    _frames/<条目>/{cn,us}/ 逐帧导出
    _frames/_sheets/        cn|us 对照拼图
    _etcroot[_B|_C]        索引同步影子根（隔离，不碰现役）
```

## 未闭合项（依赖机制侧）

1. ~~消费者归属~~ → 机制侧给出 M1 纯 PVF 路线（xui 指向 `Interface2/hud/hud.img`），本册已配 `NpkIndex.add_hudimg_row.etc`。
2. ~~ETC 未映射新路径~~ → 已定性「必须覆盖」，本册 §6 补行通道已完成，官方 plan 零未映射。
3. ~~方案 C 帧索引~~ → 已剔除 `hud02`，修订为 C′。
4. 未闭合：`advhud` 事件动画变体是否引用 frame≥11（机制侧未逐条核完）。
