# 复活币钱包、原生副本限制与NPC售币

副本定义由 `internal/catalog/dungeons.go` 读取现役DGN；`dungeon_coin_limit.go` 解析原生 `[coin limit]` 单整数。缺失或 -1 不加新限制，0 禁止，正数为本角色本次Run成功复活上限。`[party coin limit]` 是独立的团队额度，不能替换角色额度；本次主线只用角色限制，未新增团队复活状态。

`cmd/wireprobe/dungeon_revive.go` 在钱包扣币与无币CERA回退共同的资格门判断上限。现有 `odysseyDeath` 按 `RunID` 持有死亡序号与成功复活帧；切房间保留，进入新Run后的第一次死亡重新初始化。成功才增加次数；失败不占额度；旧复活帧重放不消费资源、不复活后继死亡。奥德赛测试信用路径保持原合同，不由本次主线scope扩大覆盖。

原生复活币是template1、slot1、存档 `inventory.coin`。`internal/inventory/shop.go` 将NPC购买直接写入币钱包，拒绝超过客户端int32范围的数量，不占消耗品格子。金币扣款与发币由 `internal/loot/shop.go` 的现役角色锁事务同时提交；余额不足、整数溢出和数据缺失整笔拒绝。

`internal/catalog/item_shop.go` 的 `ItemShopOffer.gold_price` 为可选u32指针，用来区分显式源报价与历史未携带金价的目录。template1必须有明确报价。主控从现役SHP/STK定向投影赛利亚shop15的template1单价100、购买量1；目录的源hash和路径继续承担来源身份。带显式金价的源报价可用SHP `[NPC]` 作为窄别名，不为未列商品建立别名；同NPC/商品存在冲突报价时loader拒绝。

`cmd/wireprobe/shop_flow.go` 将CMD21真实传输帧hash连同进程启动标记、session序号、账号与角色组成持久事件键。相同帧重复请求不再扣款或发货；另一次新帧正常购买。成功ACK通过钱包/背包统一 `RowAt` 投影真实总量，而非单次购买增量。

维护入口：主线额度改DGN，售币报价改正式STK/SHP与对应源目录；通用机制无需硬编码主线ID、赛利亚ID或100金价。测试见 `dungeon_coin_limit_test.go`、`shop_coin_test.go`、`item_shop_gold_test.go` 及 `shop_coin_sql_test.go`。客户端商店显示、购买操作与第二次死亡后复活受限仍由用户执行实机验收。
