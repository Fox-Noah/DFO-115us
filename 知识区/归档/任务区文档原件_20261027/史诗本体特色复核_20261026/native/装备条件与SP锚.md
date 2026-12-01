# 装备条件与 SP 锚

2026-10-26。范围：现役 `script/equipment` 的使用技能／检查可学等级条件、当前 `DFO.exe` 与 Tooltip90 源码。仅静态取证、源码实现和文件回读；没有测试、构建、游戏操作、Git 或 PVF 写入。正式构建由主控统一执行。

## 裁定与修复

`[check skill level]` 检查本次使用技能的**技能定义可学等级**，不是已学等级。原始判断以技能定义 `+0xB8` 解码值为左操作数；当前 SKL 已统一可学等级为 1，原 `=35`／`=45` 条件不能靠已改成“2SP”的文案自行恢复。

已新增 `Server/client-patchs/tooltip90/sp_anchor_conditions.h`，只接管条件 opcode `0x5D` 的 handler `144F82520`，用既有 `Find(job, staticSkillID)` 和 `Matches(skill, lo, hi)` 改选同源实际 SP 费用与觉醒身份。`sp_anchor_rules.h` 已加入 include、安装前字节守卫及 MinHook 接线。已有 all-skill、旧 combat skill-level、APD skill-data-up 和 APD skill-attack-bonus 四个 hook 保留。

具体两根：

| 装备 | 原条件 | 新选择 | 保留的原链 |
|---|---|---|---|
| 100070704 气吞山河 | event use skill all -2；check skill level all =45 | 2SP 非觉醒技能 | 原使用事件、100000ms 门、20000ms APD4538；缔造者277独立分支 |
| 100120696 雷霆腿 | event use skill all -2；check skill level all =35 | 2SP 非觉醒技能 | 原使用事件、10000ms APD4541；缔造者135独立分支 |

该改动没有把实际已学等级条件转换为 SP，也没有修改这两件脚本、效果数值、职业／显式技能 ID 分支、冷却或持续时间。

## 原生引用链

当前 PE 身份和定向汇编见 `sp_conditions_native.json`／`sp_conditions_native.asm`，字符串 xref 见 `sp_conditions_tag_refs.json`。

1. `[check skill level]` 字符串锚 `14B2169F8`，当前 RIP 引用 `1471A0FB0`。所在条件 parser 为 `14719F2B0`；对应枚举 `0x304F`，分派 `1471A360A` 调用 `147149A00`。不要把相邻注册分支 `147147020`（opcode `0x5E`）误作本标签。
2. `147149A00` 定向 664B：首项输出 opcode `0x5D`，每条记录依次读取职业、比较符、整数阈值、可选整数标志（默认 0），得到 `[0x5D, job, comparison, requiredLevel, extraFlag, ...]`。
3. 条件注册 `144F95C76` 选择 `0x5D`，`144F95C82` 取 handler 地址 `144F82520`。相邻 `0x5E → 144F804D0` 是另一个条件，本次未接管。
4. `144F82520..144F82784` 共 612B：确认条件拥有者弱引用仍有效，经 `1450BE2C0` 得 actor。事件类型 7 时，从 `event+0x28` 的 int 向量首项取本次技能 ID（原生要求至少两项）；其他事件走 `145C16D70(actor)`。
5. 每个四整数记录先检查职业：`0x11` 为 all，否则必须与拥有者 vtable `+0x12E0` 的职业相等。通过 actor vtable `+0x2048` 取技能，`140E54E40(skill)` 取定义，`146E920A0(definition+0xB8, &value)` 解码可学等级；0 值不通过。
6. `144F82703` 调 `1401C1110(requiredLevel, comparison, threshold)`。该函数的七个比较符 1000..1006 依次是 `= > < >= <= != always`。匹配后还检查第四字段：若为 1 且 `145EE07F0(skill)` 为真，则返回 false；本次逐字保留这个原生排除调用，没有猜测其身份。多条记录维持原来的逐行 OR／首次匹配后的排除行为。

`event use skill` 的 parser `14714F960` 输出 opcode `0x23`，负责原生事件、职业和显式技能 ID 条件；本次不改。名称相近的 `14714F8D0` 输出 `0x24`，不能与它混同。

## 选择规则

已知身份使用同一张 `sp_anchor_data::Skills` 的实际费用；未知身份维持原可学等级整数比较。静态技能 ID 通过同一原生解码器读取定义 `+0`，不将事件 ID 当作另一项静态身份。

| 比较符 | 同源选择范围 |
|---|---|
| = N | `Matches(N,N)`，保留 48 被动、50／85／100 觉醒精确覆盖 |
| > N | `Matches(N+1,115)` |
| < N | `Matches(1,N-1)` |
| >= N | `Matches(N,115)` |
| <= N | `Matches(1,N)` |
| != N | `!Matches(N,N)` |
| always | true；仍须通过原生存在／职业／非零可学等级／额外排除门 |

空范围返回 false，使用 64 位边界运算再裁到 1..115，避免 `N±1` 整数溢出。当前实际目录只发现 `=、>=、<=、>`；另外三种按原生完整比较表实现。范围的觉醒身份沿既有 Matches：普通技能按实际 SP 费用筛选，觉醒按单独阶段／旧觉醒锚点。不会把阈值直接改成一个伪可学等级再比较。

## 当前目录定向盘点

`sp_conditions_equ_inventory.json` 保存逐文件原块。当前 `script/equipment/**/*.equ` 有 98 份文件、109 个 `[check skill level]` 块；98 份文件均另有 `[event use skill]`。这是当前文本文件数，不宣称全是有效投放根。

| 原条件（均 all） | 块数 |
|---|---:|
| >=35 | 26 |
| =45 | 22 |
| =35 | 11 |
| =40 | 11 |
| =60 | 10 |
| =70 | 10 |
| =50 | 7 |
| =85 | 7 |
| =100 | 2 |
| <=30 | 2 |
| >19 | 1 |

装备树中按 check／event 且包含 skill／level 的标签定向枚举只得到 `[event use skill]`、`[check skill level]`、`[check count of cooltime skill]`。最后一个是冷却技能数量条件，本次没有证据表明它比较可学等级，故不接管。没有扫描技能状态机，也没有扩展到其他无关条件。

## 安装守卫与交付层级

新增 hook RVA `0x4F82520`。`conditions::Guard()` 在安装任何 hook 之前核对三处当前 PE 字节；任一不符会沿现有安装失败路径返回 false，不部分安装。

| RVA | 原字节 |
|---|---|
| 4F82520（入口，34B） | `48 89 5C 24 08 48 89 54 24 10 55 56 57 41 54 41 55 41 56 41 57 48 83 EC 30 48 8B 02 49 8B D8 48 8B F2` |
| 4F82698（定义 +B8 读取，28B） | `48 8B C8 E8 A0 27 ED FB 48 8D 54 24 20 48 8B F0 48 8D 88 B8 00 00 00 E8 EC F9 F0 01` |
| 01C1110（比较表前置，9B） | `81 C2 18 FC FF FF 83 FA 06` |

当前源码静态回读完成，原生 handler、parser、注册与比较表的证据已落任务区。正式构建、DLL 部署与用户实机尚未执行，本任务没有将这些层级报为通过。主控构建后，用户可用两件装备使用 2SP 非觉醒技能观察原特色触发，同时比较 1SP／3SP 技能及各自缔造者显式分支；本次没有代替用户执行这些操作。
