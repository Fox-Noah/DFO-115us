> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/封印之锁代币券与斯卡萨血条/lock-revision-work)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# 封印之锁稀有灵魂费用：服务端回执

- 896 仅一次开一件，从该物品现役脚本 `[sealing removal item]` 读取一项费用；要求模板为 10099773，具体数量从数据读取。主控已写入 `10099773 100` 并完成最终单条显式打包（修改1／新增0／触达0／缺失0，20.180秒）；缺少有效字段时服务端拒开。
- 费用在事务内先检查普通背包残留（包括旧模板别名）和账号材料库，复用 `PayMaterialsWithStore`；账号材料库的正式槽位为 list35/371。材料不足、开箱或奖励处理失败时事务回滚，不提交扣费、扣锁或奖励。
- `CommitCharacterPremiumEventTx` 把账号材料、角色物品变更、奖励回执和可能的账号契约续期放在同一现有数据库事务。成功后先发送 CMD208 成功回执，再按 list35/list42/list0 和材料行及普通背包变动同步；896 不走 CMD160。当前 PE 路由确认成功头仅 01，正文为源槽、FFFF、数量 2、两条各 181 字节的 FFFF 展示行、末尾标志 0；失败头为 00 加 u16 错误码。实际客户端入口和材料提示由设计侧处理及用户实机验收。
- 修改：`Server/server/work/dfo-lan/cmd/wireprobe/booster_flow.go`、`Server/server/work/dfo-lan/internal/database/character_event.go`、`Server/server/work/dfo-lan/cmd/README.md`、`cmd/wireprobe/client_dispatch_inventory.go`，另新增 `internal/game/protocol/sealed_lock.go`；既有文件前态已逐项核对与Git父提交`2f5dc0a525e0115516cee980e056c89e1ce37f33`的blob一致，四份重复源码副本已逐文件回收，恢复沿Git。
- 执行者完成目标 Go 文件 gofmt 和源码回读。主控已完成正式构建、打包、正常部署与server-only加载，独立技术审核通过；未运行测试、未启动或操作游戏客户端。详细发布信息和用户待验项见上级`实施与交付.md`。
