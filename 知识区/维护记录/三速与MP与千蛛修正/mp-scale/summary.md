> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/三速与MP与千蛛修正/mp-scale)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# 全技能 MP 消耗 ×0.75 — 实施与交付

任务：把 `script/skill/**/*.skl` 里每个 `[consume MP]` 字段的**两个端点**都改成当前值的 0.75 倍，精确脚本、可重复执行不叠乘。

状态：**源侧已写入并回读通过**。PVF 打包与归档回读按 Lead 计划**挂起**，由 Lead 统一执行。

---

## 1. 现役值核对结论（本轮最重要的一条）

现役值与旧配方 `data/skill_mp_patch.json` 的 `new` **不一致**，所以本轮基线取**现役值**。

| 项目 | 数值 |
| --- | --- |
| `.skl` 文件总数 | 4891 |
| 带 `[consume MP]` 的文件 | 1928 |
| `[consume MP]` 字段 | 2216（端点 4432） |
| `[maintain MP]` 字段（本轮不动） | 141 |
| 两端全 0 的字段（保持 0） | 138 |
| 旧配方覆盖字段 | 2078 |
| 现役值 == 旧配方 `new` | 1195 |
| 现役值 ≠ 旧配方 `new` | **883**（涉及 845 个文件） |
| 现役字段不在旧配方里 | 138（全是 0/0） |

偏差的性质：不是整批错位，而是**上界被后续改造动过**，旧配方停在 2026-10-20。

- 现役下限 == `original×2`：1834 / 2078（下限基本仍是配方口径）
- 现役上界 == `original×10`：只有 **1197 / 2078**
- 两端都 == `original×2`：66 个
- 现役上界典型值 24422 / 15219 / 4200 / 27423 / 1500 / 20305…，对配方 new 上界没有单一倍率，说明 10-22～10-26 期间被另一次改造改过
- 端点漂移分档（`live / recipe_new`）：下限 equal 639、`<=2` 61、`<=3` 8、`<=5` 12、`<=10` 77、`>10` 86；上界 equal 2、`<=0.5` 467、`<=1` 414

**已用 PVF 归档实测核对源 == 归档**（3 个样本，改前）：

| 文件 | 源文本 | 归档 typed cells |
| --- | --- | --- |
| skill/archer/air.skl | 2478 / 25994 | 2478 / 25994 |
| skill/archer/intuition.skl | 5086 / 9338 | 5086 / 9338 |
| skill/archer/campfire.skl | 170 / 1331 | 170 / 1331 |

结论：现役值就是生效值，不是源文本漂移。**883 处偏差不修、不对齐配方**（Lead 已确认），全量清单见 `drift_full.json`。

> ⚠️ 本次是**在现役值基础上乘 0.75**，不是「配方 new × 0.75」。两者对那 883 个字段结果不同，例如 skill/atfighter/cyclonecrash.skl：现役 1160/24422 → 本轮 870/18317；若按配方 new 45000 上界算会得到 33750。

---

## 2. 脚本

`补丁合集/mp-stamina/tools/scale_mp.py`（纯标准库、argparse、风格与 `skill_mp.py` 一致，直接复用它的 SKL 解析器）

```
python scale_mp.py              # 默认 dry-run：只读配方报告，不写任何文件
python scale_mp.py plan         # 一次性生成配方；已存在即拒绝（不能从现役值重新乘）
python scale_mp.py apply        # 写 after 到 script/skill
python scale_mp.py verify       # 全部字段必须已是 after
python scale_mp.py restore      # 写回 before
python scale_mp.py relabel      # 只补每字段 baseline/drift 判定，不重算目标值
python scale_mp.py compat       # 生成 schema-1 视图，供 verify_skill_archive.py 用
```

关键约束：

- **基线是配方里的 `before`（= 本轮前的现役值），永远不从现值再乘一次。** `plan` 有一次性门：配方或 `paths_scale.txt` 已存在就拒绝执行，杜绝误叠乘。
- **两端都乘**，`after` 由 `read_recipe` 用 `before × 0.75` 重算校验，配方被手改成别的目标值会直接报错。
- **取整**：四舍五入、0.5 向上（`ROUND_HALF_UP`），非负，0 保持 0，不夹上限、无预算截断。整数端点保持整数、不产生小数点（原生 cell 类型不变）。
- **写前全量预检 + 冲突即整体不写**：先逐文件、逐字段核对 occurrence / mode / context_path / 字段数，全部通过后才落盘；任一文件出现第三种值就整体拒写，不留半改状态。
- **写后回读断言**：写完立即回读；并做反向替换（把 after 换回 before）必须逐字节还原原文，证明除两个 MP token 外无任何字节变化。同一做法沿用 `skill_mp.py`。
- **部分已应用可处理**：字段是 `before` → 写；已是 `after` → 计入 `already_satisfied` 跳过；别的值 → 整体拒写。

本轮执行结果：

| 步骤 | 结果 |
| --- | --- |
| plan | files 1928 / fields 2216 / endpoints 4432 / fields_changed 2053 / endpoints_changed 4067 |
| dry-run | 同上，未写盘 |
| apply | `files_written=1808`、`fields_written=2053`、`already_satisfied_fields=163`、`readback=passed` |
| verify | 2216/2216 已满足，0 写入 |
| 再跑 apply（幂等） | `files_written=0`、`fields_written=0` → **noop** |
| restore → re-apply 往返 | 回到 before 再写回，计数与首次一致（1808 / 2053） |

取整分布（4432 个端点）：exact 2774、half_up 1155、down 503。
163 个字段未变 = 138 组 `0/0`（保持 0）+ 25 个原值 `2/2` 的字段（`2×0.75=1.5`，half-up 后仍为 2，属预期）。

取整示例：`44/1320 → 33/990`（acrobaticraid）、`2478/25994 → 1859/19496`（air）、`170/1331 → 128/998`（campfire）、`5086/9338 → 3815/7004`（intuition）、`1/1 → 1/1`（backstep 下限 0.75 → 1）、`0/0 → 0/0`。

---

## 3. 配方

- `data/skill_mp_scale.json`（新增，schema 1，`kind=consume-mp-scale`）
  - 每字段 `before`（本轮前现役值）/ `after`（×0.75 half-up）/ `mode` / `scope` / `context_path`
  - 每字段额外记来源判定：`baseline: "live"` + `drift_from_recipe: true/false`，漂移字段另带 `recipe_new` 与 `recipe_new_x_scale`（另一种基线下会得到什么）
  - 顶层 `source`、`rounding: "half-up"`、`scale: "0.75"`、`policy`、`legacy_drift`（分档统计）
- `data/paths_scale.txt`（新增，1928 条相对 `script/` 的显式清单）
- `data/skill_mp_patch.json`（旧配方）**一个字节都没改**，`verify` 照旧可用

---

## 4. 打包与归档回读（挂起）

按 Lead 计划不执行，由 Lead 统一用本轮 `paths.txt` 参与并集打包：

```
Server/server/work/dfo-lan/bin/pvf-sync.exe sync-script script --paths "任务区/三速与MP与千蛛修正/mp-scale/paths.txt"
```

打包后归档回读可用本轮配方直接跑：`python tools/scale_mp.py compat --output <compat.json>`，再以该 compat 视图作为 `--manifest` 调 `tools/verify_skill_archive.py --paths <本轮 paths.txt>`（它会按 schema-1 的 old/new 结构读，字段与 `skill_mp_patch.json` 同形）。

---

## 5. 测试

- `tests/test_scale_mp.py`（新增，16 项，全过）：half-up 非银行家舍入（`6×0.75=4.5→5`）、零端点保持零、无上限夹取、浮点端点保位、负数拒绝、部分已应用、第三种值整体拒写、restore 往返、plan 一次性门、配方被篡改/清单漂移拒绝、漂移只标注不重算、无 `skill/` 目录拒绝、非 MP 内容（`[maintain MP]`/`[cool time]`/`字段名里的数字`/`reference skill`）逐字节不变、compat 视图与配方一致。
- `tests/test_skill_mp.py`（既有，16 项）**仍全过**，旧配方工具链未被破坏。

---

## 6. 未闭合项

1. **883 个字段的旧配方漂移**：本轮按现役值乘，不修不对齐；`drift_full.json` 有全量清单（883 条、845 文件），如需日后回收到配方口径，要另起一轮并显式用 `recipe_new_x_scale` 做目标。
2. **PVF 打包未做**，`script/` 已改而 `Script.pvf` 仍是旧值 → 在 Lead 统一打包前，客户端与服务端读到的还是旧 MP。**这是当前唯一的实际风险点**，打包前不要把本次改动当已生效。
3. **归档回读未做**，随打包由 Lead 一并处理。
4. **游戏实机未验**：技能面板显示的 MP 数值、实际扣蓝、MP 体力化等待/回复是否仍按预期，由用户实机验收。

---

## 7. 产出文件

| 文件 | 内容 |
| --- | --- |
| `report.json` | 改前/改后统计、取整分布、30 条端点前后样本、漂移分档、文件清单 |
| `paths.txt` | 1928 行打包清单（相对 `script/`） |
| `drift_full.json` | 883 条漂移全量清单（live / live_x_scale / recipe_new / recipe_new_x_scale） |
| `summary.md` | 本文件 |
| `plan_result.json` / `dryrun_result.json` / `apply_result.json` / `verify_result.json` / `restore_result.json` / `reapply_result.json` / `apply2_idempotence.json` / `relabel_result.json` | 各步骤原始结果 |
| `_survey_current.json` | 改前普查原始数据 |
