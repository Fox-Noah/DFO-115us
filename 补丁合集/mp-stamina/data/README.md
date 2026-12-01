> 2026-11-12第二阶段：`cube_mp_exceptions_20261112.json`在八成后的现值上记录284项独立纠正，不能当作新的全局倍率。通过correct_cube_costs.py apply/restore，随后显式打包。包含843份满级/+6/硬上限观测，数值、参照和未验边界见同一制作表。

> 2026-11-12：无色技能八成配方`cube_mp_20261112.json`由`../tools/scale_cube_mp.py`消费，使用现役17职业注册表及3037实际消耗条件。发动/维持MP两端×0.8，原精度四舍五入。重复应用或恢复用固定配方，再按本批paths显式打包；不要重算本批。详见[制作表](../../../知识区/维护记录/无色技能蓝耗八成_20261112/制作表.md)。

> 2026-11-01觉醒专项：`tools/scale_awakenings.py`以当前MP端点除以3，固定配方为`data/awakening_mp_20261101.json`。按17职业注册表中设计觉醒或原生`[awakening]`选择223份定义，215处非零发动／维持MP块（214份SKL）已调整，5处零MP保持。整数及小数各保留原精度、四舍五入；不按早期2／10配方或普通技能倍率重算。重复部署用 `python 补丁合集/mp-stamina/tools/scale_awakenings.py apply --work <任务材料目录>`，恢复将`apply`改为`restore`，随后按生成的paths.txt显式打包；第三种字段值或上下文漂移拒绝覆盖。持续记录见[觉醒等级调整](../../../知识区/维护记录/觉醒等级调整_20261101/实施与交付.md)。

> 2026-11-01满级MP端点：`python 补丁合集/mp-stamina/tools/adjust_mp.py apply 2 --upper-only --include-maintain`基于当次当前值，仅将发动与维持MP的第二端点乘2，第一端点原值保持；零保持零，中间等级继续原生插值。新增参数不改变无参数旧操作的两端／仅发动语义。每次apply为新批次，重试使用resume，恢复使用restore，均以固定配方守卫并显式打包。本轮先发动后维持分两批完成，切勿再执行新apply重复叠乘；具体配方与交付见[本轮记录](../../../知识区/维护记录/技能成长与冴手移除_20261101/实施与交付.md)。

> CD小于20秒的技能整组MP减半使用 `tools/scale_mp_cooldown.py plan <新批次目录>`，再 `apply <同目录>` 并按paths.txt显式打包；按基础CD第一端筛选，发动与维持均包含，无cool time不匹配，PvP不参与。

> 2026-10-29：现役技能发动耗蓝已在此前0.75结果上按本轮当前值再乘0.7。以下旧配方为历史记录，不可直接用于覆盖现役值。本轮固定配方、路径清单及恢复入口见 [本轮记录](../../../知识区/维护记录/全职业MP消耗七成_20261029/实施与交付.md)。

## 全职业发动MP：通用调整入口

直接运行 `python 补丁合集/mp-stamina/tools/adjust_mp.py apply 0.7`，将当前 `script/skill/**/*.skl` 的 `[consume MP]` 两端乘0.7；也可输入1.2等正倍率。程序自动生成固定前后值配方和清单、守卫写入源，并以显式清单打包现役根 `Script.pvf`，输出修改／新增／触达／缺失条数、耗时及批次路径。整数四舍五入，零保留，模式和reference按各自当前值处理。只调整发动消耗；`[maintain MP]` 持续消耗、MP恢复、冷却和其他字段不变。游戏实机仍由用户验收。

批次默认保存在 `任务区/技能MP调整/<批次>/`，含前后配方、清单、源回读和打包结果；不留PVF或sk.dat副本。如果中断或打包失败，使用 `python 补丁合集/mp-stamina/tools/adjust_mp.py resume "<批次路径>"` 继续原操作，不重新计算倍率。要撤销该批次，使用相同命令的 `restore "<批次路径>"`，工具根据配方恢复并打包；若目标字段后来被其他修改改变，守卫会拒绝覆盖。若恢复中断，同样用 `resume` 续跑恢复。

每次新执行 `apply` 都是新的调整，会在**当时源值**上再次乘倍率；重试旧批次必须用 `resume`。旧配方和旧命令仅供对应历史批次恢复，不能作为现在的默认生产入口。该工具不启动客户端或启动器。

# 历史技能发动 MP 数据配方（2026-10-20）

`skill_mp_patch.json` 是2026-10-20的历史配方，覆盖当时1833个 SKL、2078个 `[consume MP]` 字段、4156个端点；当时只改2078个下限，上限全部保留。`paths.txt` 是相对115US根 `script/` 的历史显式清单。该历史配方只改发动耗蓝；141个 `[maintain MP]` 字段、138组零消耗、技能伤害、SP、冷却和MP池保持原值。

2026-10-20 用户最新裁定：下限倍率由3降至2，其他不变。**每个字段的原始下限×2，原始上限×10**。原始是首次 MP 体力化改造前保留的数值，不能拿已部署的消耗再乘。普通、觉醒、固定一级技能及每个模式、reference 子对象均独立按自己的两端计算；没有冷却插值或职业 MP 预算封顶。零端点仍为零，原本两端相同也分别乘2和10。

schema 2 的每组 `original` 永久保留上述原始端点，`old` 为本轮调整前实际端点，`new` 为本轮目标。例如 `original=22/132`、`old=66/1320`、`new=44/1320`；`restore` 回到本轮调整前的 `old`。恢复最初消耗时需另出以 `original` 为目标的守卫提案并打包，不能混淆两种基线。

## 源部署与恢复

`tools/skill_mp.py` 的 `apply`、`verify`、`restore` 只消费固定配方，不重新计算倍率：

- `apply`：old 时写既定 new，已经为 new 时跳过，因此重复执行不会叠乘。
- `verify`：所有目标都必须为 new。
- `restore`：new 时恢复 old，已为 old 时跳过，支持部分部署的恢复。

三个命令都核对字段 occurrence、模式、引用上下文与完整端点；出现第三种值时拒绝。修改前先检查全部文件，非目标内容保留。工具只修改 `script/skill/` 文本，不打包PVF、不启动游戏。

```powershell
$projectRoot = '.'
$patchRoot = '补丁合集/mp-stamina'
$taskRoot = '任务区/本次MP维护'
python "$patchRoot/tools/skill_mp.py" apply --root $projectRoot --manifest "$patchRoot/data/skill_mp_patch.json" --paths "$patchRoot/data/paths.txt" --output "$taskRoot/source_apply_idempotence_result.json"
python "$patchRoot/tools/skill_mp.py" verify --root $projectRoot --manifest "$patchRoot/data/skill_mp_patch.json" --paths "$patchRoot/data/paths.txt" --output "$taskRoot/source_verify_result.json"
```

恢复时将命令中的 `apply` 改为 `restore`，结果另写任务区。恢复命令会逐文件回读其写入值；`verify` 固定校验 new，不能用它宣称已恢复的 old 状态失败。无论 apply 或 restore 实际改源后，都必须由正常部署流程显式重新打包：

```powershell
& "$projectRoot/Server/server/work/dfo-lan/bin/pvf-sync.exe" sync-script script --paths "$patchRoot/data/paths.txt"
```

从115US根运行上述打包命令，并沿项目环境合同设置现役PVF路径。恢复不留PVF/sk.dat副本，仍以同一份现役归档注入交付。

## 新值归档回读与测试

```powershell
python "$patchRoot/tools/verify_skill_archive.py" --root $projectRoot --manifest "$patchRoot/data/skill_mp_patch.json" --paths "$patchRoot/data/paths.txt" --output "$taskRoot/archive_verify_result.json"
python "$patchRoot/tests/test_skill_mp.py"
```

归档回读先验证源为 new，再使用现役 `pvf-sync.exe batch-json-records` 比对每个目标的全部 typed cells，包括非MP字段、字符串、引用、RAW与F32位值。`tools/script_cells.py` 只解析源文本表示，不读取PVF二进制。结果属于源/归档技术检查，游戏实机效果由用户验收。

公式重算仅可显式执行 `skill_mp.py plan --output <全新提案.json>`；默认 `--lower-multiplier 2 --upper-multiplier 10`。它核对当前源与正式配方的 `new`，从保留的 `original` 计算提案；旧schema 1配方从 `old` 取得原始值。重新规划不会叠乘。提案不修改源、禁止直接覆盖正式配方；核对后再明确晋升为正式配方。正常重复部署均使用固定 `apply`。

技术检查：16项边界测试通过，覆盖从旧配方迁移、重复规划不叠乘、独立上下限、零端点、无预算截断、模式与reference、非目标保留、全文件前置守卫和恢复。
