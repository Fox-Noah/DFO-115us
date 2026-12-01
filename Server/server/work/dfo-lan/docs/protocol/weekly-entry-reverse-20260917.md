# 115US 客户端周入场/频道类型静态逆向（2026-09-17）

样本身份：`DFO.exe`，246,480,896 字节，SHA256
`8f69d9acd8733cfe24854b214870a6c615e45dc30acae21647e8489764c3bde0`，
PE32+ x64，ImageBase 0x140000000，`.text/.rdata/.data` raw==rva（FOA=RVA）。
时间戳 0x6A969118。本文所有地址为 VA。

## 方法与关键突破：运行时字符串去混淆层已静态破解

- 窄串 getter `0x146E8C7B0`（头字节 0xA1=明文，返回 rcx+4），宽串 getter `0x146E8C7D0`（头字 0x2CA1=明文，返回 rcx+4），解码器 `0x146E8C490`。
- 加密 blob 布局：`[b0][b1][u16 elen][data...]`。
  `len = int32((((b1&0xFE)<<7)|(b1&0xFE)) ^ u16[b+2]) * 2`；
  `key = (b1&0xFE)|0x9A714CA0`；
  前 `len>>2` 个 dword：`plain = key ^ enc32; key = key*0x1003F + plain`；
  尾 `len&3` 字节：`plain = (key&0xFF) ^ enc8; key = key*0x107 + plain`。
- 用该算法对全部 233,450 个解码调用点批量解码，得到 119,885 条明文串及其代码引用点（调用点 VA, blob VA）。本文结论大量依赖该索引。置信度：EXE实锚（算法来自反汇编并在样本 blob 上验证）。
- 副产品：模块源码路径、日志串、RTTI lambda 名（`.data` 内明文）、`ENUM_NOTIPACKET_*` 全表（见问题 4）。

---

## 问题 1：频道类型常量语义（144d998b0 及全部特殊处理值）

### 1.1 资格虚函数 0x144D998B0（EXE实锚，逐常量）

频道信息对象 vtable `0x14A63DF08`：slot0=析构 `0x144D98150`，slot1=`0x144D998B0`（即"资格"谓词，返回 bool）。类型 getter 为虚表 `[vt+0x1D0]`（slot 58）。

| 常量 | 十进制 | 位置 | 作用 |
|---|---|---|---|
| 0x1B | 27 | cmp @0x144D998DE | 直接返回 false |
| 0x24 | 36 | cmp @0x144D998F3 | 直接返回 false |
| 0x2C | 44 | cmp @0x144D99908 | 直接返回 false |
| 0x16 | 22 | cmp @0x144D9992C | 自动选择资格位 bpl=1（跳 0x144D99958） |
| 0x1C | 28 | cmp @0x144D9993D | 同上 |
| 0x21 | 33 | cmp @0x144D9994E | 同上 |
| 0x11 | 17 | cmp @0x144D99A73 | 末尾拒绝 |
| 0x15 | 21 | cmp @0x144D99A84 | 末尾拒绝 |
| 0x1C/0x1D | 28/29 | cmp @0x144D99A03/0x144D99A14/0x144D99A2F/0x144D99A44 | 条件门（见下） |

条件门（dil 位）：全局 dword `[0x14D3A77BC]`（读点 0x144D999EC）为 -1 时要求类型∉{28,29}；为 3 时要求类型∈{28,29}；其它值无约束。

其它并列条件：`[vt+0x30]` 须为 false（0x144D99917→0x144D99A58）；`[vt+0x10]` 须为 false（0x144D99A51）；sil 位 = 状态==0x11 ? `[vt+0x2E0]` : (`[vt+0x2E0]` ? 0 : `![vt+0x2D8]`)，状态来自 `0x1403F4FB0(单例[0x14E634230])`（0x144D999B7..0x144D999E6）。

### 1.2 22/28/33 之外被特殊处理的类型（EXE实锚）

频道列表/分类构建函数 `0x144474E30..0x144475A8D`（ChannelManager 模块，源路径串 `D:\Work\Jenkins5\src\DNFClient\RDAR\ChannelManager`，解码点 0x144D98AC2）逐频道按 `[vt+0x1D0]` 分派：

| 类型 | 分派点 | 分支行为 |
|---|---|---|
| 17 (0x11) | 0x1444751DE 附近 | 配合 `[vt+0x2D8]` 判定 |
| 23 (0x17) | cmp @0x14447530A | → 0x1444756E7：调 0x144F54990(0x321D)、0x1444F6A20(4)、0x145695000(0xB5) |
| 25 (0x19) | cmp @0x14447531F | 同 23 共用分支 |
| 33 (0x21) | cmp @0x14447520F/0x144475232 | 受 r15b 标志控制的过滤（仅33 / 排除33） |
| 36 (0x24) | cmp @0x144475247 | 查 0x145695000(0x12E) |
| 42 (0x2A) | cmp @0x144475334 | 调 0x1438CE7E0 |
| 48 (0x30) | cmp @0x14447536A | 调 0x14449E6A0 |
| 52 (0x34) | cmp @0x14447534F | 调 0x14305F620 |
| 64 (0x40) | cmp @0x14447538A→0x1444753AE | 0x145695000(0x9CA) |
| 65 (0x41) | cmp @0x144475407 | 0x145695000(0x9C9) |
| 200 (0xC8) | cmp @0x144475385 | 0x144F54990(0x213D) |
| 其它 | 默认 0x14447546F | 三张运行时分类表判定：0x144DA6F60 / 0x144DA7130 / 0x144DA6E10（管理器单例 [0x14E634418]，构造 0x144D97100，映射在 this+0x50，查找 helper 0x147C60F60） |

其它特殊化代码：
- 类型 22 专属"按负载自动选择"：`0x14505F0D0..0x14505F2C5`，负载阈值 esi=0x32 起步每轮 +0xA 至 0x5A（50%→90%），调 `[vt+0x270]`（float 负载比）比较。同模块日志串 `CNSelectChannelModule::AutoSelectChannel`（解码点 0x14550364F）。
- 类型 33 过滤器：函数 `0x140235AB0..0x14023607F`（cmp 0x21 @0x1402362D9/0x1402362F1），要求 `[vt+8]` 可用、`[vt+0x278]`<=2，随后随机抽取一个频道（0x14023639B..0x1402363DD）。
- 类型 28/29 排除过滤器：函数含 cmp 0x1C @0x144046FD1、cmp 0x1D @0x144046FE2（构建列表时剔除 28/29）。

### 1.3 2025 频道选择窗与分类（部分闭合）

- 新窗资源：`UI/Channel/SelectChannelByType.xui`（解码点 0x14543D30A，加载函数 0x14543D2D0，调用者 0x14543D107；配图 `Interface2/channel/channelselect/ChannelSlotInGame_cn.img`）；旧窗 `UI/Channel/SelectChannelWindow2017.xui`（0x1451CAF62）。窗口类 `InGameSelectChannelWindow`（明文 RTTI lambda：initControl / checkMoveChannel / notiAfterMoveChannel / onEscFunction，位于 .data 0xE15EC30..0xE15F116）。
- 中文分类名（ui.uv.str 标签）对应的"分类→类型值"映射是运行时注册进 0x14E634418 单例的三张映射表（catA/B/C），**静态未能定位其填充函数**——该表按标签键（运行时字符串）+类型注册。
- 可定的语义结论（EXE实锚 + PVF/中文 UI 佐证）：类型 22 = 征讨(每周)族，具备独立的按负载自动选择与资格位；类型 28/29 = 成对特殊周本（solidaris/dreamy 世代），且受全局 0x14D3A77BC 状态在 -1/3 两档间切换准入；类型 33 = 特殊频道过滤位（含/排除开关）。类型 23/25/42/48/52/64/65/200 的**常量角色已证明**，但游戏玩法名仅能标工作假设。

置信度分级：1.1/1.2 全部为 EXE实锚；1.3 映射表填充为未闭合（KNOWN-UNKNOWN：填充函数 pending，下一入口为 0x147C60F60 的 28 个调用者中非查询侧的插入点）。

---

## 问题 2：入场次数是本地拦截还是服务端下发

### 2.1 显示链（EXE实锚）

- 周次数文本函数 `0x14447BAB0..0x14447BD48`：解码控件名 `weeklyDungeonCount` → 调两个管理器 getter `0x142AB8CD0`（已用）与 `0x142AB89D0`（上限），**第二参数均为 0x1A（内容键 26）**，`"%d/%d"`（0x14447BB91）格式化后写入控件。调用者 0x144471C25（频道槽刷新函数 0x144470E30，含 `oldContentsPanel`）。
- getter 内部：单例 `[0x14E683C40]` 的 `map<int,provider>`（this+0x230）按键 26 查 provider，虚槽 `[vt+0x320]`（已用）/`[vt+0x328]`（上限）。**键不存在时直接跳过取值、显示 0/0，无任何拒绝分支**（0x142AB8D53..0x142AB8DA5 / 0x142AB8A53..0x142AB8AA5）。

### 2.2 数据来源（静态高可信，校准见问题 4）

次数数据由服务端包驱动：NOTI 537 `DUNGEON_ENTER_COUNT_INFO`、NOTI 706/707/708 `WEEKLY_DUNGEON_INFO(_RESETDAILY/_CONFIG)`、NOTI 1334 `WEEKLY_DUNGEON_INOUT_INFO`、NOTI 1943 `ACCOUNT_DUNGEON_WEEKLY_INCOUNT`、NOTI 1432 `RAID_WEEKLY_CLEAR_INFO`、NOTI 1577 `WEEKLY_RAID_ATTENDANCE`。

### 2.3 PVF 侧上限标签（EXE实锚）

`[limit weekly enter count]` 是 PVF 脚本标签：blob 0x1491B1798，注册点 0x140186E09（脚本解析器标签注册，哈希 0x183，注册 helper 0x140166070）、0x1401892C0、0x14742476D（宽串值匹配）、0x1473BBEFC。同类：`[total weekly usable count]` 0x147114FE5、`[enterable count]` 0x1454BF376/0x1454C07AC、`[account enterable max count]` 0x1454C00DE。即：**客户端会从 PVF 解析这些上限标签**——但征讨/军团/攻坚 .dgn（contents/2022-2026）没有任何此类标签（已有 PVF 事实），因此对这些副本客户端本地**没有上限数据源**。

### 2.4 结论

- 剩余次数显示 = 纯服务端数据（NOTI 537/706/1943 族）填充管理器后格式化显示；客户端本地只在 PVF 显式带 `[limit weekly enter count]` 类标签的内容上解析上限，不做本地"已用次数"记账。静态高可信。
- "没收到次数数据时客户端是否拒绝进图"：getter 键缺失路径只导致显示 0/0，未见与之绑定的进入拒绝分支；进入许可以服务端 DUNGEON_PERMISSION（NOTI 5）应答为准。静态高可信（显示侧）/ 工作假设（进入请求全路径未逐指令走完，登记 NEXT PROBE：CMD 申请进入→NOTI 5 分支）。
- 注：dnf.uv.str 100008095/096 立即数在本样本 0 命中；相邻 ID 命中于 0x1452492FD..0x145249594、0x14318692C/0x143187641、0x146D4AAAA/0x146D4AF83（后者就在 `txtWeeklyCount` 所在函数 0x146D4A870..0x146D4B2BF 内）。美服串表 ID 与 90CN 索引不同源，跨版本不可直接对号。

---

## 问题 3：[dungeon type] 字符串值在 EXE 中的比较/分支（EXE实锚）

巨型 PVF 解析函数 `0x147444B30..0x14746C8CD` 内，`[dungeon type]` 标签（哈希 0x1456）注册于 0x147448F60。其**合法取值以预计算 32 位哈希注册**进脚本标签表（helper 0x140166070），运行时按哈希匹配，不是逐字节 strcmp。全部取值字面量解码点：

| 字面量 | 解码调用点 | 注册哈希 |
|---|---|---|
| bakal | 0x1474625CA | 0x1613 |
| pre bakal | 0x147462A81 | — |
| pre asrahan | 0x147462AC8 | — |
| asrahan | 0x147462B0F | — |
| asrahan library | 0x14746234B | — |
| asrahan scriptorium | 0x147463245 | — |
| solidaris | 0x14746300D | — |
| dreamy white cloud valley | 0x14746347D | 0x17BC |
| dreamy solidaris | 0x1474634C4 | 0x17C3 |
| nabel field | 0x1474636B5 | 0x17F2 |
| nabel object | 0x1474636FC | 0x17F7 |
| nabel nightmare | 0x147463743 | — |
| nabel scenario | 0x147463818 | — |
| venus legion | 0x14746378A | — |
| delezie raid | 0x147463A09 | — |
| labyrinth of paradox | 0x147463ADE | — |

第二处映射链（下划线形式→枚举，函数 0x14154D440..0x14154DB8E）：`bakal`/`pre_bakal`（0x14154D78E 一带）、`solidaris` 0x14154D883、`pre_asrahan` 0x14154D8C9、`dreamy_white_cloud_valley` 0x14154D978、`dreamy_solidaris` 0x14154D99B、`venus_legion` 0x14154DA4A。

负发现：`the_final_trial` 在 119,885 条解码串中**无命中**——该值不是已注册的 [dungeon type] 字面量；相关内容仅以 `POPUP_WINDOW_TYPE_THE_FINAL_TRIAL_MAIN_WINDOW`（枚举名池 0x1411ECA69）与 `ApostateAndFinalTrial`（0x1474DE44E）存在。PVF 中带 "the_final_trial" 的副本，其 [dungeon type] 在客户端解析器中不匹配任何注册值（哈希查不到 → 走默认处理）。

---

## 问题 4：每周信息窗与周任务的数据来源（静态高可信）

### 4.1 NOTI 枚举名池与 ID 校准

EXE 内有一张按枚举序初始化的 `ENUM_NOTIPACKET_*` 名串池（连续 init 函数 0x14007500B..0x140082747，逐条 `g_names[i]=decode(blob)`），**池序号 = NOTI 线缆 ID**。四重独立锚校验，全部与本项目线缆实测一致：
- idx 1 = CHANNELINFO（频道目录刷新）
- idx 2 = USERINFO（USERINFO ID=2，见 entry-userinfo.md）
- idx 19 = SKILLINFO（self-skill NOTI19，见 dungeons.md）
- idx 36 = FATIGUE（FATIGUE 36，见 entry-userinfo.md）
另 idx 27 = ENTER_SELECT_DUNGEON 与"NOTI27 进选择列表"吻合。

### 4.2 相关包号（= 池序号）

| NOTI | 名称 | 用途 |
|---|---|---|
| 5 (0x005) | DUNGEON_PERMISSION | 进入许可应答 |
| 537 (0x219) | DUNGEON_ENTER_COUNT_INFO | 入场次数 |
| 643 (0x283) | DUNGEON_COUNTING_INFO | 次数统计 |
| 706 (0x2C2) | WEEKLY_DUNGEON_INFO | 每周地下城信息（周次数/周信息窗主数据） |
| 707 (0x2C3) | WEEKLY_DUNGEON_INFO_RESETDAILY | 每日重置 |
| 708 (0x2C4) | WEEKLY_DUNGEON_INFO_CONFIG | 配置 |
| 1088 (0x440) | DUNGEON_ENTER_COUNT_INFO_INACCOUNT | 账号维度次数 |
| 1334 (0x536) | WEEKLY_DUNGEON_INOUT_INFO | 周本进出 |
| 1432 (0x598) | RAID_WEEKLY_CLEAR_INFO | 攻坚周清(info board) |
| 1577 (0x629) | WEEKLY_RAID_ATTENDANCE | 攻坚周参与 |
| 1943 (0x797) | ACCOUNT_DUNGEON_WEEKLY_INCOUNT | 账号周入场 |
| 2114 (0x842) | WEEKLY_MISSION_RENEWAL_INFO | 旧周任务 |
| 2161 (0x871) | WEEKLY_MISSION_SYSTEM_INFO | 周任务系统（110 级 MainMissionSystem） |
| 2162 (0x872) | DAILY_MISSION_SYSTEM_INFO | 日任务系统 |

### 4.3 UI 侧消费链

- `tab_weeklydungeoninfo` 是冒险家信息窗内的一个页签（窗口函数 0x14392E390..0x1439324DD，同窗页签：tab_group/tab_info/tab_attribute/tab_expedition/tab_shop/tab_weeklydungeoninfo/tab_my_character_apc/tab_season_level；标签解码点 0x14392E66B）。
- `WeeklyDungeonInfo` 字符串与 `ChangeCharacter` 同函数 0x141AE63C0..0x141AE6C31；同模块资源 `UI/Adventurer2018/WeeklyDungeonCharacterManage.xui`（0x141AE1AE5）。
- 周任务窗 = MainMissionSystem（2022 110 级扩展）：数据 `Contents/2022/110LevelExtensionSystem/MainMissionSystem/Etc/WeeklyMissionSystem.etc`（0x147AF667B）与 `DailyMissionSystem.etc`（0x147AF6660），XUI `.../MainMissionSystem/Xui/*`；驱动包即 NOTI 2161/2162（系统名与包名一一对应，静态高可信；706/2161 的 recv 分发 handler 函数号未逐一落锚，登记 NEXT PROBE：以 NOTI 号在分发器建表处（0x2C2/0x871 常量或函数指针表）落 handler 地址）。

---

## 证据分级汇总

- EXE实锚：1.1、1.2 全部地址与常数；2.1 显示链；2.3 PVF 标签注册；问题 3 全部解码点；4.1 校准锚与 4.3 UI 消费函数。
- 静态高可信：去混淆算法本体；问题 4 的 NOTI 数值 ID（四重锚校准）；2.4 "次数显示纯服务端驱动、无本地记账"。
- 工作假设：2.4 "缺次数数据不拒绝进图"（进入全路径未闭合）；1.3 的 tab→类型完整表与 23/25/42/48/52/64/65/200 的玩法命名。
- 已登记未闭合（NEXT PROBE）：分类映射表填充函数（0x147C60F60 插入侧）；NOTI 706/2161 的 handler 函数地址；进入请求 CMD→NOTI 5 全路径。
