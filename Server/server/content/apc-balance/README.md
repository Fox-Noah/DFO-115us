# APC技能数据与当前天赋体系兼容

全职业技能已将原生等级重新取样到紧凑等级表，AIC仍保留旧的20／30／70级技能会超出当前实际数据行。现役原生`145ED6CA0→145ED2690`按`level-1`访问向量，超过长度直接返回0，并不夹取末行。该修订将注册AIC的`skill`、`quick skill`及`custom skill level`等级接到同一正式`talent-skills/design.json`的`samples`映射。

仅处理正式天赋管理的(job,id)，按旧等级在samples中的最近点选择新rank，等距取较低rank，并限定实际地下城等级表容量；显式选择dungeon表或shared回退，不以文件第一张PvP表限定PvE。保留0／负数、未知原生技能／基础载体、技能ID、职业、AI、角色级别、HP／攻击倍率和装备。一个AIC路径有多个注册ID时只修改同一源文件一次；路径含空格和多重反斜杠的登记也保留消费。

`skill_changes.json`是这次旧→新字段的冻结计划，重复`apply`是noop，不从已映射等级重新生成。`restore`只反向恢复这些数字，其他AIC改动保持。`prepare`仅在新的、明确旧域源上制作新计划，不能对当前compact源反复准备。

```powershell
python -X utf8 Server/server/content/apc-balance/skill_compat.py apply --paths <清单.txt>
```

修改源之后由主控用现役pvf-sync按实际改动清单打包，工具内置回读；不自行启动、重启或重载正常服务，游戏实机由用户执行。以下为技能兼容原批次证据：1412份唯一AIC、18632个等级数字；全1659个登记的实际技能清单48546项中，原7670个受管越界条目修至0。4233个零／负数哨兵和9195个非受管原生条目原样保留。该批次的范围外原文、重放幂等和数值反向恢复，以及原生机器码14项片段检查均为当时证据，不代表后续修改的游戏效果。

`factory_compat.py`与`factory_changes.json`另外处理31个100000段克隆编号：移动到原职业的原生合法5000段，31条LST登记／30份MAP的55条模板引用一起修改，AIC文件名不改。候选跨41个LST均空闲，现役地图与剧情maze引用都有覆盖。所有非身份字段保持，逐目标冻结旧／新值，二次apply为noop，restore只还原该字段。

2026-11-01用户报告根特防御战任务3538无敌人：巴比伦MAP已改14982，房间ACT仍以100008判断APC存在／消失，提前触发清敌。扩大检查31个迁移身份后，补齐10份ACT的15处条件，涉及13个身份。`action-character-index`只定位`[TRIGGER]`中选择`[AI CHARACTER]`或`[CHARACTER]`的`[IS INDEX]`数字；选择器、条件项及数字序号和原值共同定位，不改CMT演员序号、同号怪物／道具或数值。冻结计划现在管理42份源；原31条LST、30份MAP与单个HP数据格均未再次改变。

```powershell
python -X utf8 Server/server/content/apc-balance/factory_compat.py apply --before-zip <目标前值.zip> --paths <实际改动清单.txt> --receipt <回执.json>
Server/server/work/dfo-lan/bin/pvf-sync.exe sync-script script --paths <实际改动清单.txt>
```

`--paths`只输出本次真正修改的文件，避免把已迁移的LST／MAP重新打包；已全应用时清单为空。`prepare`仅用于原始旧域源的新计划，现已沿MAP的`[basic action]`连同动作身份引用一起生成，仍禁止覆盖现有冻结计划。修复原因、全部目标、打包与用户实机状态见[当前维护记录](../../../../知识区/维护记录/根特防御战巴比伦卡关_20261101/修复与交付.md)。

唯一HP数据格是35012宗师500000→50000，与[APC本地属性包单位修复](../../../../补丁合集/apc-balance/README.md)共同部署。其已存在的异常高倍率会在补单位后越过DWORD；该格把新HP包保持为前态3198000128，而不是新增十倍血量。其他AIC血量／攻击倍率、友方与剧情机制均按各自原生值消费。

本模块不恢复旧技能伤害曲线，也不把静态结果当游戏实机通过。怪物数据结果见[民兵核查](../../../../知识区/归档/任务区文档原件_20261027/改版问题修订_20261024/怪物APC/民兵核查.md)，交付及native消费者证据见同任务区。
