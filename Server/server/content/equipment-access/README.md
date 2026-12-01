# 装备统一1级可穿戴

`apply.py`读取现役`script/list/equipment.lst`，按装备定义的`minimum level`将注册装备统一为`../talent-skills/awakening-levels.json`的`equipment_minimum_level`（当前1）。缺少最低等级的有类型定义补齐为1；只有`import script`的别名从实际注册父定义继承，不把别名当成缺少类型的独立装备。装备`grade`、成长数值、职业／转职／技能条件、稀有度、品质与槽位匹配保持；现役负数`correction equipped level`只会降低门槛，保留原机制。

```powershell
python Server/server/content/equipment-access/apply.py --work 任务区/<本轮>
# 已有经注册表筛选的明确修改范围时，避免再次遍历全部装备：
python Server/server/content/equipment-access/apply.py --work 任务区/<本轮> --paths <装备相对路径清单>
python Server/server/content/talent-skills/apply_awakening_levels.py --work 任务区/<本轮>
$env:PVF_PATH='Script.pvf'
Server/server/work/dfo-lan/bin/pvf-sync.exe sync-script script --paths 任务区/<本轮>/paths.txt
```

作者在任务材料目录保存实际改动文件的前值ZIP、合并显式路径清单和汇总；不保存PVF／sk.dat副本。恢复时只回写前值中实际目标，再显式打包，避免覆盖后续作者改动。

三槽、光环幻化、宠物幻化的默认开启位由`internal/inventory/expand_slots.go`的`DefaultEquipSlotFlags`维护，`ReadBag`、`SaveBag`、原始JSON角色详情与建角入口共同消费。位值1／2／8／16／32合计59；以OR累加，其他已有位保持。新角色即使没有初装也保存默认开启位，旧角色不必完成解封任务。

`apply_awakening_levels.py`注销中央配置列出的旧三槽解封及关联赠装任务：本轮实际移除649／650／676／2636／2711，旧674／675／2635已不在注册表；QST文件保留。两版LevelAcceleration动作移除解封及关联赠装，三槽入口级别为1；觉醒仍30／60／90。客户端誓约全局最低等级由[同名DNFUI组件](../../../../补丁合集/equipment-access/README.md)接通，固定提示沿`awakening-access/patch_text.py`维护。

用户要求的当前角色数据库修正属于有界维护：只累加`inventory.expand_equip_flags`，只清理已注销且仍处于accepted的解封任务，不清空物品、已完成任务或角色其他进度。SQLite的`characters.state`必须写为BLOB：JSON函数的返回值是TEXT，定向SQL须用`CAST(json_set(CAST(state AS TEXT),...) AS BLOB)`保存，或在程序中将最终JSON以字节参数绑定；不能只核`json_valid`与槽位数字。入场仓库事务的`LockCharacter`将该列Scan到`json.RawMessage`，TEXT会在选角后触发`vault_entry_rejected`。本轮这一写入错误已通过仅改变存储类型的即时事务修正，JSON字节保持，槽位59保留；原始写入脚本已同步纠正。本轮前值及SQL守卫见任务材料，持续状态见[知识记录](../../../../知识区/维护记录/装备槽位一级全开_20261101/实施与交付.md)。游戏效果等待用户验收。
