# 怪物攻击与全局难度倍率

2026-10-24：普通／精英／BOSS三张现役基表各等级、各物魔攻击列均在各自当前值上乘0.8，取最近整数；不是从普通重新派生阶级，也不重新执行10月20日的0.8／1.2／1.4配方。覆盖1～200级，零起算列7／9共1200个I32单元。

19级物攻与魔攻各自均为：普通386→309、精英578→462、BOSS675→540。基表武器攻击并非最终扣血；MOB攻击百分比、动作系数、四维、玩家防御、随机等仍由原消费者参与。

唯一全局`monster/monsterapcdifficultybonus.tbl`首段234个F32单元中，零起算group8（索引40～44，第41～45格）为共享物理／魔法攻击倍率。五档设为1.0／1.1／1.3／1.4／1.5，实际改变4格，保留F32。HP组4、防御组9、AI组0～3、第二段对应的group21及其余所有类型单元保持原样；不改副本显式特殊难度或自定义表。

字段消费者依据在共享知识`115US-EXE/怪物攻击与AI动作间隔.md`及`属性数值链与定标.md`：reader14780009B/0BF将基表装备物魔攻击列写入stat398/3B8；难度group8共享PATK/MATK，group9共享防御。旧知识中的“double”指消费表达，当前脚本源实为type2/F32，不能据此重写类型。

HP、MP、防御、四维、末列、个体MOB、ATK招式、好战度、独立APC基表和显式特殊难度均不在本批修改范围。10月20日主线罗特斯Short／Long／Swing／Foward的80%／100%／95%／110%作为既有历史结果保留，本工具不再触达招式文件。

`changes.json`现为schema2的精确目标单元配方，只保存三表攻击目标的本批前后值及全局五档。`apply`接受整组before或after，目标已有其他修改则拒绝；未触达的HP等当前正文保持。它不再用旧整文件after覆盖现役源。`prepare`只用于从schema1迁移本轮前态；生成schema2后不能再次运行，防止重复乘0.8。未来新裁定需明确新配方与前态，不修改当前源以迎合旧快照。

```powershell
python -X utf8 补丁合集/monster-attack-balance/test_update.py
python -X utf8 补丁合集/monster-attack-balance/update.py apply
python -X utf8 补丁合集/monster-attack-balance/update.py verify-source
```

源校验严格对比本轮`before-scripts.zip`，断言只有1204个目标格改变、全31938个类型单元中无范围外数值或类型变化。若未来另有合法HP等修改，该本轮历史快照校验会失败；`apply`本身只修改目标列，不会回滚它们。

本轮四份脚本文本前态位于 `知识区/归档/任务区必要原证/怪物攻击与MP回复修订_20261024/怪物攻击/before-scripts.zip`；历史实施和交付见知识区归档。未来重新修改时应在本次任务区生成实际改动清单并显式打包，以下路径仅为示例：

```powershell
Server/server/work/dfo-lan/bin/pvf-sync.exe sync-script script --paths 任务区/本次怪物攻击维护/paths.txt
python -X utf8 补丁合集/monster-attack-balance/update.py verify
```

只有显式`verify`调用正式CLI回读PVF，`prepare`／`apply`／`verify-source`不打开PVF，不启停游戏或启动器。游戏实际受伤与难度体验由用户执行实机验收。本目录`deployment.json`若仍为2026-10-20数据，仅代表该历史批次，本批状态以新任务材料及主控部署回执为准。
