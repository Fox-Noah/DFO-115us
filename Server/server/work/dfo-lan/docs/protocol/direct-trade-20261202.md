# 面对面交易核对记录

现役 DFO.exe 基址 0x140000000。以下是本机只读反汇编与参考项目《组队/邀请/交易/拍卖》共同核对到的客户端通知。

| 通知 | 客户端入口 | 已核对内容 |
|---|---|---|
| N15 | 0x1452C7900 | 首段读取 181 字节物品实例，随后走模板相关的扩展读取 |
| N16 | 0x1452C6600 | 两个 u16 后读取 u8 和 u16 |
| N17 | 0x1452E8690 | u16 actor，u8 状态，处理器按 actor 区分己方和对方 |
| N18 | 0x1452D08C0 | 首个 u16 是数量，随后循环读取每条两个 u16。三个 u16 只对应单条记录。字段含义仍待和客户端操作对照 |

参考项目只标出了 C24 的名称。发起、放入、撤回、接受和最终确认的上行格式尚未闭环，现役网关没有接入交易包。

存档层已准备双角色事务入口 `CommitDirectTrade`。在同一事务内校验角色归属和存档版本，锁读双方状态，同时写入两份存档和幂等回执。SQLite 回归验证第二份状态错误时双方均不变，合法重试只提交一次。

现役装备索引包含 424400 条可定位脚本。候选 PVF 已修改 359627 条，其余 64773 条已有自由交易字段。回读核验了全部索引记录的交易字段及重建范围，sk.dat 哈希一致。普通随机掉落名单中原先因非自由交易而被过滤的 5250 个编号已登记到原有排除表，之外的装备池尚待对照。候选 PVF 未部署。

背包交换已复用既有实例转移和放入规则，先验证并扣除双方出价，再在腾出的空位放入对方物品。回归用双方仅有一格的背包验证互换，并验证数量超过当前堆叠时拒绝。

客户端发送端已交叉确认：0x146D746E0 设置命令号，0x146D75CC0 写入 u8。C24 发送点 0x145AFADA1、0x145AFB921、0x145AFBAC7、0x145AFBB61、0x1467B9D28 的请求正文都是单个状态字节。已证状态值为 0、1、2、3、5。还需要定位邀请和物品放入请求，并核对每个状态的 GUI 语义后才能接入。

C10 的交易邀请路径位于 0x145AFC5AE。它发送 u16 目标 actor、u8 模式 1、u32 客户端请求数据、保留 u32 为零。客户端在 N7 入口 0x14530F540 读取通用 u16 actor/u8 模式/u32 数据，再在 mode 1 分支读取两个 u32，进入邀请界面逻辑。独立编解码和回归已加入，普通组队的 mode 0 不共用交易字段。C11 的通用发送器 0x145F1715D 在命令头之后写 u16 邀请者、u8 模式、u32 响应数据。暂未用猜测值接入交易接受通知。

## 接入实现（2026-12-02 23:43）

- `cmd/wireprobe/direct_trade_flow.go` 已接入现役网关：`beforeClientTypeDispatch` 中先于普通组队处理 C10 mode1 邀请 / C11 mode1 应答 / C24 状态。C10/C11 的 mode0 仍交回原组队链。
- 邀请：`partyPeer` 按可见 actor 找目标，向目标发 N7 mode1（`DirectTradeInviteNotice`），向发起方回 C10 ACK `{1}`；邀请 60 秒过期。
- 应答：C11 的 `u16 inviter + u8 mode + u32 answer` 由 `DecodeDirectTradeAnswer` 原样解码；`answer=0` 接受并创建会话，非 0 拒绝并发 N16。会话用双方角色 ID 注册，双方 C24 都按同一 revision 定位。
- 确认：`directTradeSession.confirm` 要求双方在同一 revision 各确认一次；每次确认对各自存档 `inventory` 段做 SHA-256，`CommitDirectTrade` 在行锁内复核两侧哈希、角色归属与配置版本，同一事务写两份存档和幂等回执。成功后两方收到 N18 与 NOTI13 背包刷新；任一侧拒绝、取消或状态变化时关闭会话并发 N16。
- `unconfirm(0)` 清掉本方确认；C24 的 2/5 视作取消，1/3 视作确认。1/3 的合并是保守兼容：N17 处理器 `0x145afc740` 只以状态 1 表示“已确认”，而客户端另有发送 3 的按钮；没有实机双开前不把 3 解释成其它语义。
- 资产交换沿用 `inventory.ExchangeDirectTrade`：先锁双方报价并从各自背包扣除，再互相放入，单格互换和超额拒绝已有回归；`TakeMailItem/AddMailItem` 复用原生自由/不可交易规则。

### 未闭环边界（必须如实保留）

- C24 请求体已逐指令确证只有 1 字节状态（5 个发送点：2、2、dil、5、3），**没有物品清单**；DFO.exe 中也没有找到带 181 字节物品行的 C→S 请求。客户端拖入交易格的 UI 校验在 `0x145afaa20/0x145afaf50`，但该链路没有可识别的上行物品包。
- 因此本版会话的 `offers` 只能由服务端显式设置；未设置时交换双方金币/物品均为 0，事务本身与原子性由单测覆盖，但**交易窗里选哪件东西发给服务端仍未接通**。没有双开抓包证据前不猜这个包，也不伪造 N15 物品行反推玩家选择。
- 用户实机验收项：双开面对面邀请 → 应答 → 双方状态同步 → 各自放入道具后抓 `events.jsonl` 的 C10/C11/C24 与未知命令正文；拿到物品登记包后再补最后一环。

## 23:49 实机抓帧纠正：应答窗口不出现的根因

用户反馈点击交易没有应答窗口。新网关 `events.jsonl` 给出第一手明文：

| 帧 | 明文 | 含义 |
|---|---|---|
| C10 普通菜单 | `01000f0000…`（16B） | mode=0x0f，反复上报，非交易 |
| C10 交易邀请 | `010001702301000000000000`（12B） | u16 actor=1 + u8 mode=1 + u32 请求号 + u32 0 + **u8 0** |
| C11 应答 | `0200000000000000`（8B） | u16 actor=2（应答者自己）+ u8 mode=0 + u32 0 + **u8 0** |

早期只按 `0x145afc5ae` 的 11 字节布局解析 C10、按 7 字节解析 C11，并且用 C11 的 u16 当邀请者 actor 查表 → 邀请包被 `交易邀请请求格式无效` 拒绝，N7 没发，对方当然没有应答窗；随后 C11 也因长度被拒。

修正：`DecodeDirectTradeInvite` 接受 11/12/16 字节（实机 12B 为准，尾部保留字节全 0）；`DecodeDirectTradeAnswer` 接受 7/8 字节，mode 0 接受、`0xc` 拒绝（来自 N7 分支 `0x14530f8b5/0x14530f8e3`），`answer!=0` 也按拒绝；邀请查找改为按**被邀请方角色 ID** 遍历，不再按报文里的 actor 反查邀请者。N7 mode1 载荷保持 `u16 inviter actor + u8 1 + u32 请求号 + u32 peerData + u32 0`。

修正版网关 `bin/wireprobe-pvf.directtrade2.exe`（SHA `74198ec5…`），两份配置已切换，`dfolauncher check` Paths OK。用户需重启客户端/服务后复测。

## 23:58 实机第二轮：接受无反应 + 组队应答被吞的根因

用户复测 `events.jsonl`（15:53Z 会话）给出两组 C11：

| 时刻 | 发送方 | 明文 | 真实语义 |
|---|---|---|---|
| 15:53:56 | 被邀请方 | `020001f3c4000000` | **交易接受**：u16=2、mode=**1**、u32=0xc4f3（客户端回传数据，不是布尔） |
| 15:54:01 | 被邀请方 | `0200000000000000` | **组队接受**：mode=0，与 `DecodePartyPeerReply115` 的 7/8B mode0 完全同形 |

23:49 的修正把 mode=0 的组队应答误判成交易接受，又把 `answer!=0` 当拒绝：交易接受帧被当拒绝发 N16，组队接受帧被 `交易邀请已失效` 拒绝且再也到不了 `partyAccept`。这是「同意交易没反应 + 邀请组队/同意组队都没反应」的同一根因。

修正：

- C11 先按 mode 分流：只有 `mode=1`（接受）或 `mode=0xc`（拒绝）才可能是交易；`mode=0` 一律 `dispatchNext` 交回普通组队链。
- 即便 mode=1/0xc，也必须先由本角色查到未过期的交易邀请（`peekInviteByTarget`，只读）才消费；没有邀请就 `dispatchNext`，绝不抢组队 C11。
- 删除 `answer != 0` 判定；u32 只做记录，接受与否只看 mode。客户端 N7 拒绝分支写 `0xc`。
- C24 无会话时不再自行 ACK/拒绝，直接 `dispatchNext`，避免吞掉可能的同号请求。
- C11 成功回执由裸 `{1}` 改为原生 ACK11 形状 `01 + u16 actor + u8 mode + u32 0`（`DirectTradeAnswerAck`）；原裸 `{1}` 少于处理器读取字段。

新网关 `bin/wireprobe-pvf.directtrade3.exe`（SHA `73673d93…`），两份配置已切换，`dfolauncher check --repair-profile configs/pvf-default.fixed.local.json` Paths OK。定向测试 `TestDirectTrade` 通过、`go build ./...` 通过。仍需用户重启服务/客户端后实机验收：组队邀请→接受恢复；交易邀请→接受应打开交易窗口并同步状态。物品登记包仍未接通，未改动。

## 00:10 实机第三轮：只有被邀请方弹窗 / 关窗后客户端卡死

用户复测（16:07Z 会话）：`.2` 发 C10 mode1 邀请（`010001702301…`），`.3` 回 C11 mode1 接受（`020001f3c4000000`）；只有 `.3` 出现交易窗，`.2` 无反应；`.3` 无法放物品，关窗后只剩心跳、无法重选角色/点击。

反查 N17 reader `0x1452e8690` → `0x145afc740`：

- 处理器把 packet 的 `u16 actor` 与**收包者自己的 actor**（`0x146e920a0` 读取、经 XOR 常量解码的本地 actor）比较：相等写本地槽 `[state+0xc]`，不等写对方槽 `[state+0x10]`。
- 只有两槽都为 1 才进入开窗分支（`0x145afc80b` 起）：找到对方对象 → `[state+0x68]=0` → 投递 UI 消息 `0x984`；否则投递带 `-1` 参数的提示。
- 被邀请者点同意时本地槽已由点击置 1，旧实现只给它发 `actor=邀请者` 的 N17（对方槽=1）所以窗口能开；邀请者没有任何本地点击，旧实现也只收到 `actor=被邀请者` 的 N17（对方槽=1，本地槽仍 0），所以永远不开窗。

修正：`directTradeStateNotices` 改为**把两个 actor 各发一包给双方**，双方都同时写满本地槽和对方槽；`directTradeAnswer` 后仍用 `invite.from/target` 作为两侧收件人。C24 的 `state=0` 也广播 N17，关窗 `2/5` 广播 N16 并移除会话。新增单测 `TestDirectTradeStateNoticesSetBothClientSlots` 锁住 actor 语义。

新网关 `bin/wireprobe-pvf.directtrade4.exe`（SHA `99f04f3e…`），两份配置已切换，`dfolauncher check --repair-profile configs/pvf-default.fixed.local.json` Paths OK。**物品登记包仍未找到**：本轮日志在交易接受后没有 C24，也没有任何带物品行的上行帧；放物品/关窗卡死的残余问题需在新网关复测后再按帧定位，不在本轮猜测。

## 00:20 实机第四轮：双 N17 后邀请者仍不开窗 —— 缺 N7 初始化对端 actor

`directtrade4` 复测（16:19Z 会话）仍只有被邀请方弹窗。继续反汇编确认开窗前的隐含前置条件：

- `0x145afc740` 在两槽都为 1 后，还会读 `[state+8]` 当**对端 actor**，调用 `0x145f0bfa0` 在玩家表里查对象；查不到就直接跳过开窗。
- 全代码里只有 `0x145afc710`（`mov [state+8], dx`）能写这个字段，调用者只有两个 `N7 mode1` 邀请通知 reader：`0x14530ff50` 与 `0x145292ff0`。N17 reader 完全不写它。
- 旧服务端只在发邀请时把 N7 发给被邀请者；邀请者自己的交易状态里对端 actor 一直是初始 `0xffff`，所以哪怕 N17 把两个槽都写满，开窗查找依然失败。

修正：`directTradeInviteNotices` 把 N7 mode1 同时发给双方——被邀请者收 `actor=邀请者`，邀请者收 `actor=被邀请者`，第三、四个 u32 分别是对应一侧的 `actor/角色ID`。新增单测 `TestDirectTradeInviteNoticesSetPeerActorOnBothClients` 锁住两侧 actor 方向。

新网关 `bin/wireprobe-pvf.directtrade5.exe`（SHA `5ee74984…`），两份配置已切换，`dfolauncher check --repair-profile configs/pvf-default.fixed.local.json` Paths OK；`go test ./cmd/wireprobe -run TestDirectTrade`、`go build ./...` 通过。待用户重启后实机验收。

## 00:35 实机第五轮：邀请者的 C11 被组队链吞掉，卡在等 ACK

`directtrade5` 复测（16:34Z 会话）：双方都弹出应答窗，被邀请方点同意后弹物品窗，邀请方仍无窗。帧序列：

- `16:34:31.175 .2 C10 010001702301000000000000`（交易邀请）
- `16:34:33.183 .3 C11 020001f3c4000000`（交易接受）
- `16:34:34.307 .2 C11 0100017023010000`（**邀请方也回了 mode-1 C11**）
- 同刻 `party_request_refused unsupported party reply shape/mode` —— 这包被交回组队链丢弃。

根因：`directTradeAnswer` 用 `peekInviteByTarget(本角色)` 决定 C11 是否属于交易。邀请方不是 target，于是 mode-1 C11 落到 `dispatchNext`，被组队拒绝，邀请方客户端一直收不到 ACK；`0x145afc740` 的两槽虽已写满，状态机仍停在等 ACK，不开窗。此外服务端原本先发 N17 再回 ACK，客户端在等 ACK 时不会消费先到的通知。

修正：`directTradeAnswer` 对"本角色已在交易会话中、但没有待处理邀请"的 mode-1 C11 回原生 C11 ACK（`01 + u16 actor + u8 mode + u32 0`），并在 ACK 后按会话 peer 重新广播一次 N17；被邀请方接受分支也改成 ACK 先于 N17。这样两侧都在 ACK 之后收到完整状态通知。

新网关 `bin/wireprobe-pvf.directtrade6.exe`（SHA `aafc4cc2…`），两份配置已切换，`dfolauncher check --repair-profile configs/pvf-default.fixed.local.json` Paths OK；`go test ./cmd/wireprobe -run TestDirectTrade`、`go build ./...` 通过。物品登记上行包仍未定位，放物品问题需复测后再按帧查。

## 00:44 实机第六轮：撤回双向 N7 —— mode1 就是应答窗，不能发给邀请者

`directtrade6` 复测：邀请者依然弹出应答窗，交易窗仍未开。确认上一轮"给邀请者补 N7 mode1 初始化对端 actor"的方向错误：

- `0x1453101d9`：`cmp al,1; jne 0x145310579`，只有 mode==1 才进入写入 `0x145afc710` 的分支；mode 0/4 都在别处直接返回。
- `0x145293aa5`：`cmp byte [rsp+0x50],1; jne 0x145294818`，第二个 reader 同样只有 mode==1 才执行 setter，随后 `0x14668e7b0(r9b=1)` 发出客户端应答。
- 也就是说 N7 mode1 = "有人邀请你交易"的完整 UI 流程：弹应答窗 + 写对端 actor + 回 C11。没有"只写 actor 不弹窗"的 mode 可用。

修正：`directTradeInviteNotices` 恢复为**只发给被邀请者**；测试改为 `TestDirectTradeInviteNoticeGoesToInviteeOnly`，断言邀请者收不到 N7。C11 ACK 先于 N17、邀请方 C11 回 ACK 两条修正保留。

新网关 `bin/wireprobe-pvf.directtrade7.exe`（SHA `97e3928a…`），两份配置已切换，`dfolauncher check --repair-profile configs/pvf-default.fixed.local.json` Paths OK；`go test ./cmd/wireprobe -run TestDirectTrade`、`go build ./...` 通过。

**仍未解决**：邀请者不再弹应答窗，但它的交易窗是否能打开需实机确认。若仍不开窗，下一步不再猜 N7/N17，需要客户端侧断点取证：`0x145afc740`（开窗判定，看两槽与 `[rbx+8]`）和 `0x1452e8690`（N17 reader，看包内 actor 与本地 actor）。

## 交易栏的 C19

放入与撤回走现有 C19 移动格式，不走 C23。客户端 `0x145afb1c2` 以真实背包列表和槽位为来源，写物品编号与数量，再以列表 4 为目的地。目的槽位写 0，因此不能把请求中的目的槽位直接当作最终交易栏位置。撤回的 `0x145afbcda` 则把列表 4 和交易栏槽位写为来源。现有 `DecodeItemMove` 可复用，交易方向须在普通背包移动前分流。N15 的实例行首两个字节是对方交易栏槽位，模板编号 -1 走清格路径。待核对本地 ACK19 如何产生交易栏槽位，以及实例行的条件扩展。
