# 现役问题套装翻新

设计与范围见[全面翻新计划表](../../../../../任务区/装备重塑设计_20261112/全面翻新计划表_20261118.md)，交付状态见[制作记录](../../../../../知识区/维护记录/现役问题套装全面翻新_20261118/实施.md)。

| 模块 | 正式作者 |
|---|---|
| A | corruption.py、dimensional.py、dark_ghost.py、blood_mark.py |
| B | hero_proof.py |
| C1／C2 | dragon_pieces.py、dragon_series.py、epic_tyrant.py、vow.py |
| C3 | flow_sets.py |
| D1／D2 | epic_jewelry.py、epic_healer.py |
| E1／E2 | supplements.py、legacy_sets.py |

各作者输出本轮修改的明确路径。套装、APD 和原生对象沿相同注册表写入 Script.pvf。暗之腐蚀与尖角使用独立暗抗 APD，异常条件按有害状态枚举判断。怪兽宠物装备档沿相邻 monster-companions 的 renovation.json 和 production.py 生成。普通随机身份与预览沿相邻 world-loot 的 material-drop-exclusions.json 和 apply_material_drop_exclusions.py 维护。DNFUI 的正式构建入口为补丁合集下 tooltip90/build.ps1。
