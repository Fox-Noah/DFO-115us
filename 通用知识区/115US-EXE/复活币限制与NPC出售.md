# 复活币限制与NPC出售

2026-10-21更新：当前史诗任务明确引用的521份DGN额度已由1改3，其他DGN保持本轮前值。现役通用复活资格门按DungeonDefinition.CoinLimit检查，成功次数属于同一RunID死亡状态，覆盖复活币及CERA回退；旧文所述564份包含历史同任务连接，不能作为当前QST明确选择的边界。旧规则和取证仍保留下述机制背景。

2026-10-28现行裁定：无币确认购买复活统一100点券，实际CMD41扣款、两个原生复活专用余额门及dstr39335与UI报价均为100。此前9月确认基线及上一轮部署中的15保留为历史值，已由本裁定覆盖。

## 配置与现役消费者

2026-10-04 官方PVF CLI定向读取确认：DGN原生 `[coin limit]` 后跟单一I32，`dungeon/act4/kingsruins.dgn` 原值3，位于顶层worldmap pattern配置之后。它独立于团队 `[party coin limit]`。本次只将现役全部史诗主线任务的实际DGN额度设1，没有修改征讨、奥德赛等非主线数据。

全部主线分类源是现役注册QST `[grade]=[epic]` 与其实际 `dungeon info`、任务迷宫/目标MAP引用。`normal-story-pacing.json` 的771个XP策略绑定只是巴卡尔以前的升级子集，不能代表全部主线。当前994个史诗任务引用564个实际DGN；额外223个后续任务包含177个scenario DGN，覆盖仙界至2026天空/终末剧情。筛选排除明确QST选择之外的历史同任务DGN；没有实际副本的城镇对话节点不凭名字补造副本。

服务端 `internal/catalog/dungeon_coin_limit.go` 解析该字段：缺失/-1不增加限制，0禁止，正数限制本角色本Run成功复活次数。`cmd/wireprobe/dungeon_revive.go` 在复活币和无币CERA回退的共同资格门检查，计数属于既有按RunID持有的死亡/复活状态；切房间不刷新，新Run重新拥有额度。重复请求不再次消耗资源，失败不占额度。数据已进入实际加载/资格检查，游戏界面和操作效果待用户实机确认。

## 赛利亚商店与币钱包

`npc/seria.npc` 的 `[role] [item shop] 15` 通过 `list/itemshop.lst` 引用 `ItemShop/EquipmentShop7.shp`；当前归档真实条目为 `itemshop/(r)equipmentshop7.shp`，其 `[NPC]` 为2。此次在普通商品页的第一组sell item list末尾追加item20/index1，保留原20条商品和分页。

复活币为 `stackable/coin.stk`，模板1、钱包slot1、持久化字段 `inventory.coin`，不占普通消耗品栏。原币定义没有价格；本次新增原生STK `[price] 100`，标签复用已存在的 `stackable/10000001/10000159.stk` 原生 `[price] 10` 标签。该样本证明字段和编码存在；购物UI消费成本数值并乘数量，但本次未完成STK字段到UI成本getter的全部EXE生产链，不能据此宣称显示/购买实机通过。

~~服务端正式 `configs/itemshop-candidate.json` 定向增加shop15源记录，币商品使用可选 `gold_price:100` 和 `purchase_amount:1`，由 `LoadItemShops` 读取~~ **（2026-10-13 撤回：现役为空路径；`itemshop-candidate.json` 无 15 号条目、`gold_price` 在源码里没有任何消费者，`internal/catalog.ItemShopOffer` 也没有该字段。当前真源是 PVF 直读 + `configs/pvf-item-shop-policy.json` 显式源路由，见下节。）**

~~当前CMD21发送者证明+08来自商店对象字段到全局0x14dc68b40，尚未闭合该字段的15/2身份生产；因此服务端仅针对明确源报价兼容shop15和NPC2~~ **（2026-10-13 已闭合：实机 CMD21 就带 `npc=15 actor=2`，15 是 shop id、2 是该 SHP 的 `[NPC]`；不需要为 NPC2 建别名。）**

### 2026-10-13 商店路由与发币（实机买币被拒后）

现场：`events.jsonl` 的 `shop_buy_request` 明文 `01000000010000000f000000020000000714000000000000` = `template=1 count=1 npc=15 actor=2`；紧接 `shop_buy_refused: shop 2 does not currently offer template 1`。拒绝码 4 在客户端就是「物品栏空间不足」。三次请求同一原因。

路由真相：`list/itemshop.lst` 的 `15 → ItemShop/EquipmentShop7.shp`；现役归档**只有** `itemshop/(r)equipmentshop7.shp`（`[NPC] 2`、tab0 第 20 格 `[index] 1` = 复活币）与空占位的 `itemshop/(f)equipmentshop7.shp`，**裸名不存在**（`(r)`=英文版，现役客户端消费它）。`ImportItemShops` 走精确路径 `FindFile`，查不到即整条路由跳过（`PVF item shop 15 skipped`，`missing=1`）→ `ResolveShop(15,2)` 按「谁在商店表里」选到 2 号（`equipmentshop1.shp`，不含该商品）→ 拒绝。

修复：`configs/pvf-item-shop-policy.json` 增加显式源路由 `{"server_shop_id":15,"script_path":"itemshop/(r)equipmentshop7.shp"}`（与既有 295 条显式源路由同一写法）。修后 PVF 直读准备输出 `shops=1033 offers=18132 explicit service routes=296`，缺路由 0。

发币真相：复活币是**钱包**物品，`Bag.Add` 的 `id==1` 与 cashshop 的 `template==1` 都直接加 `inventory.coin`；但商店买币此前只调 `addStackable` 分配普通消耗品槽位 —— 会把币画进背包栏，且该类型段占满时同样以 `bag category is full` 拒买。现 `addStackable` 顶部同样按 `template==1` 入钱包并返回 slot 1。

协议：CMD21 ACK 的 `slot` 用 1，行数量用提交后的 `inventory.coin` 总数（钱包行 `OrdinaryItem(1,1,coin)`）；NOTI14 丢掉 slot ≤ 1 的货架行（商城侧已有同一空指针结论，`sub_1452E9810`/0xC0000005），货币由 ACK 同步。

机制维护于现役源码 `internal/inventory/shop.go`、`internal/inventory/bag_diff.go`（`WithoutWalletRows`）、`cmd/wireprobe/shop_flow.go`；本轮材料见 [复活币购买修复](../../知识区/归档/任务区文档原件_20261027/复活币购买修复_20261013/状态.md)。

## 客户端死亡窗口与次数消费（2026-10-09 纠正）

旧复查中的“客户端原生窗口全部生效、无需修复”结论撤回。`sub_140BE4A70` 属于周年小游戏 TitleScene 的 UseCoin 子控件，与死亡弹窗315无关；旧过程还混用了国服字符串地址，不能作为现役115US消费者证明。仅找到 `[coin limit]` 注册、Count XUI 和第一次复活成功，不能推出普通副本实际选中了次数窗口。历史过程保留于 [旧复查记录](../../知识区/04_成长任务与地区.md)，当前有效证据以 [本轮死亡窗口取证](../../知识区/04_成长任务与地区.md) 为准。

当前115US的 NOTI32 reader `1452AA080` 在死亡分支 `1452AA4F1` 调用真正的模式生产函数 `145596620`，后者在 `145596D29` 打开 Type315（USE_COIN_WINDOW_VER2）。真正的窗口 selector 是 `141AD5E70`，vtable `1497A22C0` 的 +28 槽；写入窗口+668后按 `141AD6718` 跳表选择XUI。模式0、4、5、10、12、13、14均使用 Normal；模式1使用 NormalCoinCount；8使用 NormalCoinCountFreeCoin，9使用 NormalFreeCoin，11使用 NormalPartyMemberCountLimit，15使用 RaidCoinCount，16使用 TimeLimitCoinCount。模式2、3、6、7各有CERA、金币和活动XUI。

有限额度两处生产指令 `1455968BC`、`1455969EA` 原值均为 `mov ebx,4`，因此沿该分支会打开普通窗口。第一处在primary -1时调用 `[character coin limit]` getter `1455953B0`，额度为-1时原生 `cmove ebx,r15d` 改为0；有限值保持4。第二处受 `[coin limit]` getter `1455959B0` 和 `145596120` 资格门控制，且有特殊场景标志入边；现役人偶玄关的coin limit1对应此主字段。军团、时间、活动等后继覆盖另有分支；不得全局把模式4改为1或把所有315窗口强制为次数窗口。两处有限分支补丁仍须以本轮结果的实际实施状态为准。

真正的次数文字刷新 `141AD6760` 只在计数控件+628存在时读取有效额度和已用次数，显示“额度减已用”。`1455959B0` 读当前副本actor+280快照的+460（定义+650 `[coin limit]`→actor+6E0），缺失时 `1455953B0` 读快照+464（定义+654 `[character coin limit]`→actor+6E4）；仍有活动、队伍与环境覆盖。字段身份由真实tag→byte/RVA jump table→case store证明，不能按邻接标签注册代码绑定：recommended level A6A实际写B64/B68，不是+650。`145595660` 按snapshot+7F8的coin usage mode选择次数：==1读保护整数+138，其余读+130；这个数据mode不是Count窗口mode1，它们也不是币钱包数量。NOTI32复活分支 `1452AB436` 调用 `145E949B0` 增加+130（state2跳过）；ACK41成功分支 `145247C3D` 调用 `145E93E50` 增加+138。保护整数必须经原生读写器，不能直接把字段机器值当次数。

2026-10-09用户人偶玄关ID12对应现役 `dungeon/act2/hallofdoll.dgn`；官方CLI定向回读 `[coin limit]`=1，正式会话实际目录同样为1。会话只覆盖一次死亡/开315/成功复活，用户截图仍为普通窗口；额度数据与成功资格门成立，不等于次数UI或超额边界已通过。修复后的计数显示、同Run第二次死亡及退出重进继续由用户执行实机验收。

## 证据与恢复

### 无币时的点券购买确认（2026-10-28）

现役原生按键`1466A6DA0`在无币时打开Type2399、dstr39335。确认类`1467B9DF0`在该类型把目标存入`+590`；Yes处理`1467B9200`的非零分支原来调`1408895B0`走商城CMD64/252，而非CMD41。非句柄分支先向key3购物车添加产品；目录缺失/空车/产品校验失败可在发包前返回。现役服务端CMD64只在城镇购买，此前15点券的无币CERA事务只由CMD41接入，二者未闭合。

定向适配见[revive-cera](../../Server/client-patchs/revive-cera/README.md)：保留原函数prologue与`+590==0`路径，将`1467B921C..9274`专用分支改为本地actor getter→wireID getter→原生CMD41写入器→原栈返回。外层`1467BAAB0`在Yes返回后调用`+108`关闭窗口；`1467B7AA0`清`+590`并解除busy，适配不重复关窗或重入按键入口。取消路径保留。

`145596A5A`与`1466A7452`均读取NOTI53维护的保护整数余额`14EF2CA08`并与共享常量`14DC66758`（200）比较；当前只将这两处复活专用比较改为100，不改共享常量及其他消费者。静态报价来自`string/ui.uv.str`的`use_coin_window_text_01`与dstr39335，现均为100点券，与实际扣款一致。此前15点券为历史实现值，不是当前规则。完整任务原证和部署/用户待验状态见[本次记录](../../知识区/维护记录/死亡无币购买复活修复/修复与交付.md)。

[本轮结果](../../知识区/04_成长任务与地区.md)连接主线筛选、566个修改条目前后哈希、原始条目恢复清单、官方CLI变更集验证、正式构建与用户待验项；[服务端机制正文](../../Server/server/work/dfo-lan/docs/life-token-rules.md)维护解析、事务和状态所有者。恢复只重新注入修改条目的前值，不复制或留存PVF/sk.dat/EXE备份。
