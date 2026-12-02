# 城镇补给商店

`town_supplies.py` 维护赛利亚商店 15 与卡妮娜商店 84。赛利亚出售宠物改名卡 25、装备品级调整箱 15 和黄金品级调整箱 10404648，单价分别为 100、100,000 和 1,000,000 金币。金币报价写在原物品定义中。

2026-11-06增加原生稀有装扮属性调整箱2660452（`stackable/cash/avatar_optionchange1.stk`），赛利亚货架23，单价10,000金币，移除原材料报价；原生稀有装扮资格、属性选项及无期限定义保留。服务端沿现有CMD451付费属性选择事务消费该模板，不新增道具或替代用法。

卡妮娜出售原生新手、入门、普通、达人四档 HP 和 MP 药剂，HP 编号为 1106／1107／1108／1111，MP 编号为 1112／1113／1114／1117。恢复量依次为 15%／30%／50%／100%，售价依次为 100／500／1,000／10,000 金币，冷却时间依次为 15／30／60／120 秒，共用冷却组 1，品级颜色依次为白、蓝、紫、橙。称号自选礼盒由 `title-vending` 维护，该模块重新生成货架时共用这份药剂清单。

此前新增的八种药剂退出货架，旧模板编号 199990110～199990117 通过 `list/stackable.lst` 指向对应的原生药剂，用于读取已购存档。原有独立 STK 退役为无商品数据的占位条目。

```powershell
python -X utf8 -B Server/server/content/town-supplies/town_supplies.py 任务区/宠物命名与商店调整_20261104/shops
python -X utf8 -B Server/server/content/pet-overhaul/apply.py apply 任务区/宠物命名与商店调整_20261104/shops
```

以生成的 `paths.txt` 显式同步 PVF。改名卡入宠物用品栏、名字与消耗事务由服务端维护。

2026-11-05已补全两种调整箱的原生CMD81服务端事务：正式源为 `internal/game/protocol/equipment_quality.go`、`internal/workflow/equipment_quality.go` 及 `cmd/wireprobe/equipment_quality_flow.go`。黄金箱按原STK限制不能用于称号，以原生100%种子更新品级，保留附魔等其他实例数据；通用CMD44不消耗调整箱。通过 `Server/server/Build-Server.ps1 -UpdatePVFDefault` 正式构建部署，不需重新生成本模块PVF。[本批记录](../../../../知识区/维护记录/道具宠物觉醒与预览修复_20261105/调查与实施.md)。

商城商品 3000179 由现役 PVF 定价，50 点券发放 3 张宠物改名卡（模板 25）。商城通过原有扣款与发货事务写入宠物消耗品栏，界面沿 NOTI13 刷新。
