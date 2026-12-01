# instantly open 窄范围补核

`[instantly open]` 也是原生无参标志：当前 PE 中 rolling-XOR 宽字串 blob 为 `0x14B223690`，STK 装载函数 `0x147110790` 在 `0x1471199E7` 注册枚举 `0x7037`，命中分支 `0x14711D5B4` 执行 `mov byte ptr [r12+0x16B0],1`，之后直接读下一标签。证据为 `instantly_open_anchors.json`、`static_0x14711d5b4_0x22.json`；本次只查标签锚点与局部机器码，没有巨型 Hex-Rays 查询。

当前实际样本符合展开容器语义：

- `stackable/10400001/10400384.stk`：`[virtual]` 类型，名称为“史诗固定装备 (不实际发放礼盒， 以开封状态发放)”，含 `[smart drop group id]`、有效 `[booster info]` 与 `[instantly open]`。
- `stackable/10401001/10401461.stk`：“115级史诗装备袖珍罐”，`[upgradable legacy]` 类型，含三组 `[int data]` 产物、`[need material]` 与 `[instantly open]`。

现役服务器 `native_legion_settlement.go` 的 `nativeLegionRewardSource.RewardBox/Container` 明确先核 `RewardBoxSource.Container(id)`，再以该标志决定是否展开非根容器；普通 waste 道具不会因为单加此标志就变成有效奖励容器。`internal/catalog/item_joint_consumers.go` 的投影也先要求 booster/package/booster info，并取得非空产物池，才生成可展开的 BoosterDefinition；源码说明将 InstantlyOpen 用作“服务端代开”标志。

因此，应继续复用已有容器自动展开来处理真实奖励盒；当前四种 `[waste] 0` Cera 券没有箱内产物表，直接在原领取事务中兑现额度更贴合本次目标，不宜仅为套该标签而强改券类型。此处只证明 STK 标志解析及现役容器消费者边界，没有新增“任意入包会自动发 CMD44”的结论。
