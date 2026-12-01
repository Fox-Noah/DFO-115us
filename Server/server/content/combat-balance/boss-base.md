# BOSS基础属性

当前HP计划为 v6。在上版基础血量上提高至1.5倍，领主继续从同级Common按原阶级比例派生。历史 v5 的缩放记录见[数值基线](../../../../知识区/02_数值平衡基线.md)，当前重放入口仍为 apply_hp_growth.py。


2026-11-07用户最终要求：以当前同等级Common为基准，1级BOSS基础HP2倍、物防与魔防各1.5倍，平滑到30级接回HP6倍、双防3倍，30级以上保持；此前15级接入要求已撤销。Common、Named、Boss攻击及其余22列、个体倍率、五档难度、固定HP分支和每管Common单位保持。

唯一当前配置为`design.json.boss_base`。`column_multipliers`保存30级后的6／3／3，`level_ramp`保存1级起点2／1.5／1.5、完整接入等级30和smoothstep。200行×25列中，零基列5／8／10由共享`boss_base.py`计算：t=clamp((L−1)/29,0,1)，S=3t²−2t³；HP倍率2+4S、双防倍率1.5+1.5S。以有理数算倍率，仅在乘当前Common单元后作一次正数四舍五入。1级确为2／1.5；30级后严格6／3。整数舍入会使中间级的实际比例有极小误差。

在115US根运行，PVF环境明确指向本项目`Script.pvf`、`sk.dat`和`DFO.exe`，输出放本轮任务区：

```powershell
python Server/server/content/combat-balance/apply.py --boss-only --apply --work <本轮材料目录>
dotnet D:/Game/DNF/pvfUtility/cli/Pvf110.Cli/bin/Release/net10.0/Pvf110.Cli.dll sync-script script --paths <本轮材料目录>/paths.txt
```

作者保存目标条目前值`before-combat.zip`、生成单条`paths.txt`和`combat-result.json`；重复运行不叠乘。只重算Boss时不得调用默认全量`apply.py`或回放历史HP／冷却配方。

整体HP作者`apply_hp_growth.py --apply`消费相同的共享计算器，正式`hp-growth-cells.json`当前版本为`monster-base-hp-20261107-v4`：保留原始600个before、Common／Named全部后值及Boss30级后值，仅更新29个低级Boss HP后值。当前原值／本次前一版精确后值／本版后值作为允许状态，其他改动继续拒绝覆盖。`--restore`仍用于明确回退2026-11-02整批HP，不等同于回退本次低级改动；如回退整体HP后继续采用当前Boss设计，再运行`apply.py --boss-only`重新派生Boss。

客户端按原生rank和实际怪物等级读基表，再合成个体、难度及其他原生乘区；固定HP、招式等旁路保持。HP倍率不代表所有BOSS固定显示相同管数，双防倍率也不等于最终承伤的直接反比；每管分母仍取现役同等级Common HP。

本批恢复依靠`任务区/低级BOSS数值平滑_20261107/before-targets.zip`中的目标文本／源码前值，恢复相关作者后再按单条清单打包Boss表；不留PVF或sk.dat副本。当前结果及用户待验见[实施记录](../../../../知识区/维护记录/低级BOSS数值平滑_20261107/调查与实施.md)。
