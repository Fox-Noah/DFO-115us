# 装备异常效果规则

`rules.json` 是装备异常按攻击力计算和目标异常状态增伤的内容作者；运行 `python -X utf8 -B Server/server/content/equipment-balance/status_effects/generate.py` 生成客户端 `补丁合集/equipment-status-effects/data.h`。各装备的实际触发、状态等级和持续时间仍由所属装备作者维护。

当前规则服务瘟疫之源首饰：中毒和出血按触发攻击的物理或魔法攻击力取得整段预算；三件套按目标身上不同的有害异常种类提高所受伤害，最高三种。客户端按真实来源和目标接入原生状态和伤害路径，不新增攻击事件。游戏内表现由玩家确认。
