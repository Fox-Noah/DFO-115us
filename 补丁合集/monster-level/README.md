# 怪物召唤等级自适应

此组件合编进现役 `DNFUI.dll`，由 `InstallMonsterLevel(HMODULE)` 安装。服务端通过 N28 的 `LVL1` 扩展显式提供本次地下城实际等级；组件在原生召唤生成消息写出之前改正召唤描述的等级字段。初始怪物和换房名册继续由现有服务端自适应规则处理。

本轮问题来自现役 2022 新版诺斯玛尔内容：

- 模板 `109015017` 的 `script/contents/2022/new_scenario_renewal/season_2/northmyre/monster/normal/cityhallgate/action/last.act` 指定召唤 `109015022`、`LEVEL 44`、`LIMIT 10`、`USE TARGET TEAM`。
- 同目录 `attack_0.act` 召唤同一模板，指定 `LEVEL 0`、`TEAM 100`。
- `map/cataclysm/northmyre/02_astray_thief/3337_76253.map:178` 和 `3340_76284.map:160` 使用该市政厅模板。

## 等级与场次

固定整场等级的服务端N28生产者在保留原生41/48字节body后追加8字节扩展。艾尔文泪湖100003126的原生COS按层定级且换层不重发N28，因此2026-11-02起由服务端`Session.MonsterLevelOverride()`返回0，`WithDungeonRunLevel`不追加扩展；既有Enter清缓存使其保留原生17级等逐层召唤值。该例外不固定第一层等级，也不改变其他副本。当前实施与用户待验见[泪湖记录](../../知识区/维护记录/艾尔文泪湖数值奖励与装备说明_20261102/调查与交付.md)。

固定等级扩展：

| 字段 | 类型 | 值 |
| --- | --- | --- |
| magic | u32 | `0x314C564C`，字节为 ASCII `LVL1` |
| ActualRunLevel | u32 | 服务端选定的本次实际等级，范围 `1..255` |

N28处理器进入时清缓存并增加generation。N28加密按16字节零填充，帧只携带密文长度，故原生reader中的正文包含填充；普通41B正文+8B扩展=49B，补齐64B后原生消费41B还剩23B；Forest48B正文+8B扩展=56B，同样补齐64B，其中原生未读取7B、扩展8B、填充8B。不能要求remaining为8/15，也不能把解密缓冲区最后8B当扩展。

组件在原handler进入前快照读取：只在两个现役生产者布局的offset41/48检查LVL1、合法等级、0..15字节的全零填充；不推进共享cursor。原函数返回后取得本场context/core并绑定该快照。这样不依赖原函数内部调用后的共享reader状态。2026-10-29故障现场服务端49B实发正文明确包含LVL1+27；客户端日志remaining23被旧白名单拒绝，是此次无效的直接原因。

显式扩展是唯一等级来源。缺失扩展、余长不足、标记或等级非法、作用域不可用时跳过，不以旧 body 字段、怪物名册、MAP、玩家等级或脚本默认等级推测。首次进本为空名册、只含机关的房间因此无需先出现普通怪物。缓存通过 SRWLOCK 同步，召唤的线程局部上下文携带 generation，嵌套调用按 RAII 恢复。

不使用玩家等级重新推算，也不把结果固定为 26、100 或 200；服务端给出的特殊地下城实际等级照常保留。等级之外的模板、数量、时机、行为、位置、rank、个体倍率及原生奖励归属字段均不改写。

## 原生入口

所有地址均为现役 x64 `DFO.exe` 相对 RVA；原始证据位于 `任务区/怪物生成等级自适应_20261028/native_summon.txt` 及同任务的原生生成链记录。

| RVA | 职责 |
| --- | --- |
| `0x52AC840` | N28进入处理器；清场次缓存并读取当前包尾快照，原函数返回后绑定作用域 |
| `0x5D883C0` | 通用召唤入口；仅建立 owner/description 的线程局部上下文 |
| `0x80A6E70` | 原生队列 getter；只有返回地址为 `0x5D88616` 时才进入本组件逻辑 |
| `0x59A9180` | 当前地下城 context getter |
| `0x59A9080` | 当前 dungeon core getter |
| `0x1308BD0` | 原生 context 到 core 的 `+0x118` 读取 |
| `0x6EA1540` | 原生 packet cursor getter |
| `0x6EA40F0` | 原生余长检查；`true` 表示不足指定字节数 |
| `0xF1BF878` | 原生 remaining int32 数据位置 |

manager 指针位于 `image+0xE66C090`。应用缓存时要求当前 context 和 core 均与 N28 扩展绑定时相同，并核对 context 的 `+0x118` core。退出地下城或失去该作用域时不套用旧等级。没有名册 hook 或名册采样回退。

N28 正常成功路径在 `0x52ACCB3` 根据 DGN 选择 manager 的当前模块，在 `0x52ACCC7` 取得该模块 context，随后 `0x52ACE0D` 调用 `0x5EA3120` 写入 `context+0x118=core`；因此原处理器返回后即可绑定本次作用域，无需等待怪物名册。

召唤入口会继续按 owner、队伍及特殊玩法改写 `description[2]`，所以本组件不在入口覆写。精确 queue 调用点位于这些原生等级修正之后、各种生成消息序列化之前；其他 queue 调用只转发原函数，不读取线程局部召唤数据。`description[1]` 是最终目标阵营，其值经原生 u16 writer 写出，接收端再调用目标的 `virtual+A40` 设置实际阵营；它不是对象 unique ID。`description[7]==2` 是生成消息分支，不是 APC 标志。

仅对最终目标阵营 `description[1]==100` 的 MOB 生成描述应用等级，不以 owner 阵营或 owner 类型判断。`USE TARGET TEAM` 的实际目标阵营与显式 `TEAM 100` 均覆盖，机关或 passive object 作为 owner 也不会被额外排除，敌方 owner 生成友军时保持原生等级。此通用召唤接收链按普通/自定义 MOB 脚本调用 `0x6467910/0x6467870`；固定名册的 rank `5..8` AIC/APC 则经 `0x5B20DC0`，不属于本组件的召唤 hook。

`[SUMMON MONSTER]` 的 processor `0xC94120` 调用 `virtual+E48`，当前市政厅 vtable 指向本组件的通用 MOB 入口 `0x5D883C0`。`[SUMMON APC]` 由 `0xC62A10` 注册独立 processor `0xC93A30`，在 `0xC940BB` 调用 `virtual+E50`，指向独立 APC sender `0x5D880C0`；本组件不 hook 该路径。

动态 MOB 描述没有已证的战斗/剧情区分位，不能套用 MAP 源记录的 dummy 字段解释它。若剧情脚本显式通过普通 MOB 召唤链生成 team `100` 对象，该对象也会跟随本次等级；现有证据不支持声称所有动态剧情对象都已排除。

## 安装、日志与恢复

组件只在同目录 `DFO.exe` 与 `DNFUI.dll` 的 x64 宿主组合安装，不新增 mod 或加载入口。安装前对所有入口、context/core helper 及精确 queue 调用点逐字节核对；地址不可读、字节不符或 MinHook 失败时记录原因，并只撤回本组件已创建的 hook。共享 MinHook 和其他 DNFUI 组件继续由各自所有者管理。

日志复用 `Tooltip90Log`，路径由 DNFUI 现有日志实现按 DLL 所在目录管理：

- `monster_level_install`：安装成功或失败原因。
- `monster_level_run`：最多 8 条 N28 扩展读取样本，包含作用域、generation、等级、进入处理器时的原始remaining及 `LVL1`/缺失/非法/作用域缺失状态；预检不足 8 字节时 remaining 记为未读的 `-1`。
- `monster_level_summon`：最多 16 条实际改写的模板及前后等级样本。

客户端组件只作运行期 detour，不写 `DFO.exe` 或 PVF；其服务端配套负责 N28 显式扩展。关闭或恢复客户端组件时撤回 `Tooltip90.cpp` 的该组件调用及 `build.ps1` 的该源文件，再通过现役 DNFUI 正式构建、正常部署恢复版本；不要移除承载其他功能的整个 DLL。正式构建、部署和客户端实机结果由主任务分别登记，源码本身不代表实机通过。
