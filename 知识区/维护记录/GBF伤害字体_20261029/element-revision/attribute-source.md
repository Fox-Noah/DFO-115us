> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/GBF伤害字体_20261029/element-revision)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# 本次攻击属性与原生结算来源（只读取证）

## 已证结论

当前客户端存在可用的“本次攻击元素”输入，不能从伤害皮肤 bank、普通暴击 flags 或玩家全局最高属强代替。

- `1470AE0B0(wcharToken)` 对原生解密 tag 的直接比较确定：`[fire element]` 返回 **0**，`[water element]` 返回 **1**，`[dark element]` 返回 **2**，`[light element]` 返回 **3**，其余返回 **4**。这是索引枚举，不能按猜测的 bit enum 使用。
- 当前 ATK parser `147823250` 在 `[elemental property]` 和 `[elemental property multi]` 的真实执行分支调用 `1470AE0B0`，再调用 `1474B3980(ATK, enum)`。`1474B3980` 的 enum 4 分支清空 `ATK+0x1C8`（十进制 456）集合；0..3 插入该集合。
- `1474B2BB0(ATK,outSet)` 复制 `ATK+456` 集合。`145D6C740(S,ATK)` 查询键 0、1、2、3，分别置位 `S+10`、`S+11`、`S+12`、`S+13`。因此可以从本次命中 snapshot S 取得四个实际活动元素输入，而非从装备面板估计。
- `145D62040(target,S)` 是命中 snapshot 的构建与伤害计算调用方。它取得本次 ATK，依次执行上述四元素输入复制、属性差值构建和最终计算。`145D61D10(S)` 调用 `146630410(S)`。
- `146630410(S)` 在基础伤害后调用 `146631390(&damage,S)`。另有 `145D59760` 在 `145D59CE3` 调用同一元素 helper，属于下文已单独还原的 contribution 路径。

## 原生多属性选择

`146631390` 在相应对象类型分支，对所有活动的 `S+10+i` 逐一计算候选，然后以 `fmaxf` 取最高伤害。候选形式为：

```text
d = min(S.int32[172 + 4*i], protectedInt(14EF40488))
candidate = ((protectedFloat(14EF403E0) - d * S.float[188])
             * protectedFloat(14E684DE8)) * inputDamage
winnerDamage = fmaxf(candidate, winnerDamage)
```

完整原文见 `0x146631390.c`，不能脱离原分支把它简化成“取最高属强”或“取最大差值”。`145D6E7D0` 的实际参数为 `S, source, target`：先读 target 的 `14721FD10`，再减 source 的 `14721FC00` / virtual+4816 等来源；对应差值方向是**目标属抗 − 攻击方属强**，并有来源对象、PVP、附属来源等分支。早期口头记录中“属强−属抗”的方向已撤回。

`146631390` 只回写伤害数值，不把赢家索引写回 S；原生浮点相等时也没有保存一个元素身份。显示若需要单色代表，必须从本次相同 snapshot 重演候选比较。本轮主控确定并列候选采用索引遍历顺序的首个同最大值（火0、冰1、暗2、光3），仅作显示选择，伤害保持原生结果；不能把该固定顺序说成原生保存的赢家记录。

## 已证边界

- `S+300` 从全局 `14E66C090 → 144D24C10()+4` 取得，`146630410` 仅在该索引恰好是活动元素时额外乘 1.05。它不是本次选优元素输出。
- `146630410` 还有 `S+436` raw bypass，直接返回基础伤害，不进入此元素 helper。
- 无活动元素不总等于没有元素参与：`146630410` 在没有活动四 flag 时，还存在 `S+14/+18/+22/+26` 四个 division 权重的分别计算与求和路径（ATK 的 `[elemental property division]`）。这一类本来就是四路合成，当前没有证据支持单一原生赢家。
- 暴击在元素 helper 后由 `14662FFD0` 决定并写 `S+291`，故普通/暴击不应自行改换元素取法。
- 结果 intVec 的具体消费分支 `145BB08F0(target,eventKind=1,vector*)` 已由协同取证核到同布局读取并转 `1447E7440`；完整 intVec 与 target 可作为其事件身份，不需要截断的16位随机匹配。它与 UDP 直接显示分支 `146644E83` 的覆盖关系仍在主控侧单独核定，不能因此宣称所有持续、追伤、他人伤害已覆盖。禁止用全局/TLS“最近一次元素”跨事件关联。

本轮主控据上述已证范围确定的显示口径：有活动四属性并经原生候选计算的伤害，按相同候选比较所得单一代表元素配色；无四 flag 的 division 四路合成属于“混合结算”，使用中性暖白；`S+436` raw bypass 未经四属性结算，同样保持中性，若后续消费者提供该攻击另有明确终态元素则以该直接证据为准。这是本轮显示选择，不是声称原生已经保存这两类伤害的单一元素枚举。

## Contribution 路径与已排除的假桥

`145D59760(vector36,source,target)` 遍历 36B contribution 记录。它取得该条对应的原型 ATK，用栈上局部 S 构建四元素和属性差值，再调用 `146631390` 修正 `entry+8` 的 float 基础伤害，最后回写 `entry+8` 并清 `entry+16` critical。`entry+0` 是原型缓存 key；`entry+4` 决定是否附加 owner 倍率，不能当成元素字段。

当前 PE 已闭合该 helper 与具体 contribution entry 的精确对应：

- 唯一 callsite `145D59CE3` 原字节 `e8a8768d00`，返回地址 `145D59CE8`。
- 调用前 `145D59CDE` 执行 `lea rcx,[rsp+20h]`，故 helper 的 `float* inputDamage` 指向 caller 的 `RSP+20h`。
- caller 当前循环 index uint32 固定保存在 `RSP+28h`，由 `145D59D4D` 的 `mov [rsp+28h],edi` 每轮更新；所以仅在该精确 caller 下，`*(uint32_t*)((byte*)inputDamage+8)` 就是当前记录 index。
- 当前 `R15=9*index`，`RSI` 保存 vector36 header；`145D59D32` 按 `[begin+R15*4+8]` 写回，证明 entry=`currentBegin+36*index`。

实现可以由 `145D59760` 的同步作用域保存 vector header，仅对返回地址 `145D59CE8` 的元素 helper 读取以上 index，并按当时 vector 当前 begin/end 确认记录。不能按伤害值匹配，因为重复伤害记录合法。原文与字节见 `contribution-element-entry.asm`。

源 contribution36→结果 contribution24 已核当前PE：`145BA8510..145BA85C7` 以原index遍历全部36B记录，无过滤、无排序；按 entry+4 的 relative 标志修正 entry+8 后写 +24 float，再由 `145BA8553..8566` 读取该 +24 转int64与 +16 critical，并逐条向结果24B vector追加（`145BA856E..8594`）。因此该阶段 index 保持一对一，原证 `contribution36-to-result24.asm`。这与最终数字构造中的24B绘制记录排序是两段不同的消费者关系，后者仍需按其原生排序保留对应元数据。

没有进入元素 helper 的 contribution 不能统一当成无属性：entry+17==1、原型创建失败、目标类型或owner条件不满足等会跳过，属于 Unknown。可以证明该源 Neutral 的具体分支是 ATK 元素集合count==0：caller `145D59B6F` 调 `1474B2BB0`、`145D59B75` 读返回set+8 count，`145D59BC8` 检查为0后跳过kernel。若实现需要捕获该分支，可仅在 `145D59760` scope 且 getter返回地址 `145D59B74` 下观察：outSet参数=`caller RSP+30h`，index=`*(uint32_t*)(outSet-8)`；集合非空者等待实际kernel裁定，其余未证skip保持Unknown。

该函数唯一代码调用点 `14665B8A0` 属 `14665B5D0(S)`。后者唯一代码调用点 `146643F28` 属 UDP dispatcher `14663EF80`，是一个具体事件的执行包装。`146643F28` 返回后析构 S 并跳 `14664941D`；显示入口 `146644E83` 位于另一个跳表分支，不能因为地址先后相邻就把它视为同一次同步 scope。

`14665B5D0` 末段调用的 `14665BF00(source,target,S+768ptr,critical,vector36)` 也不是结果 packet writer：它仅按 contribution 条数循环调用 `145E93ED0`，后者操作 combo/counter 与提示统计，不消费该条具体伤害或元素。该支不能作为显示的身份桥。

补充原证：`0x145d59760.c`、`0x14665b5d0.c`（整函数与当前 PE 相符）、`0x14665bf00.asm`、`0x145e93ed0.asm`。`S+0x2F4` 当前只证参与构建参数，未证是 serial，不能拿它当显示匹配键。

## 已证结果 intVec 构造合同

`145BA6A90` ABI：

```cpp
uint64_t __fastcall buildResult(
  void* target, IntVector* out, void* source, int64_t damage,
  int64_t hp, int x, int y, int z, int critical,
  Contribution24Vector* contributions);
```

它重置 out 的 end=begin，再写以下 int32 序列（没有已有元素字段）：

| int32 索引 | 内容 |
|---|---|
| 0、1 | damage 64 位低、高部分 |
| 2、3 | HP 64 位低、高部分 |
| 4、5、6 | x、y、z；特定 actor flag 下 x/y 可在构造内偏移 |
| 7 | source virtual+1304 对象经 `145B8A420` 取得的 uint16 身份；无 source 为 65535 |
| 8 | 同 source 对象经 `145B8C670` 取得的身份值；无 source 为 65535 |
| 9 | critical 参数 |
| 10 | `1447EA880(source)` skin；无 source 为 1 |
| 11 | `14662F300(nullptr)` 随机 uint32 |
| 12 | contribution24 条数 |
| 13 起，每 3 个一条 | contribution 伤害64低、高部分、记录 byte+8 critical |

随机数函数为时间掺种的 LCG 组合，不能声称它是递增或唯一的命中 ID，更不能只以截断的低16位跨事件匹配。构造原文 `0x145ba6a90.c` 整函数1102B、`0x14662f300.c` 120B均与当前PE相符，确认结果见 `result-vector-identity-summary.json`。生产调用点包括普通链 `145BA873B`（所属 `145BA83A0`）及另7处；全量已限于该具体 constructor 的代码引用，不以 PRNG 的一般引用扩大调查。

可用于构造入口核对的当前PE首34B（完整指令边界）：`40555356574156488bec4883ec30488b05632910084833c4488945f8488bda4c8bf1`。同一S选优仍须由实际上层调用scope携带，constructor本身没有足够信息重新推断本次元素。

## Pending 元数据的最小生命周期

共同 actor 析构入口 `145D54910(void* actor)` 的当前 PE 明确在 `145D54F98` 取 `actor+F68`，随后调用 `1401574A0` 释放原生event intVec。已核两条实际析构调用链，this均无偏移尾传：

- player deleting wrapper `145C65860 → 145C64680 → 145C8F4F0 → 145BFCCF0 → 145D54910`。
- 通用表首 `1491D5080` 的 deleting wrapper `14025C2D0 → 145B9C100 → 145D54910`。

因此可在 `145D54910` 入口删除该target的pending事件元数据。完整原段 `actor-common-destructor.asm`，入口首36B guard已写 `element-hook-guards.json`。此前错误推测的 `1491D4778` 不是表首，已弃用；当前 `1491D5080` 的首函数及 D50/DD8/DF8/EE8 各槽均已从PE实际指针确认。

地下城进入无需重复新建hook：现役 `补丁合集/monster-level/monster_level.cpp` 已hook RVA `52AC840` 的N28 `Enter()`，进入前清run cache并增加generation，可以在该既有回调复用pending全清。现有作用域为 `GetContext(manager= image+E66C090)` RVA59A9180 与 `GetDungeon` RVA59A9080，且 `context+118==dungeon`。该接口与N28属于既有monster-level组件所有者，不能对同RVA另装冲突的MinHook。这里仅处理pending，已绑定数字对象的生命周期仍归数字自己的析构消费者。

## 调用引用与下一取证点

`145D62040` 的当前直接代码引用：

| 调用点 | 包含函数 |
|---|---|
| 141853D0A | 141853CE0 |
| 143D6DBCD | 143D6DBC0 |
| 1456E7127 | 1456E7120 |
| 1456E715D | 1456E7130 |
| 145DA2AFD | 145DA2AF0 |
| 1462A7707 | 1462A7700 |
| 1462AECE4 | 1462AECA0 |

还存在众多虚表数据引用，不能把这些数据地址列为代码调用。完整查询保存在 `attribute-chain-callers.json`；继续应通过上述包装器定位本次命中事件的目标/来源/serial，再追其发送或延迟执行对象，而非扩大到任意攻击入口。

## 原证与当前字节

读取现役 `./DFO.exe` 与用户指定库 `DFO.exe.i64`。库的输入路径记录为 `F:/projects/agents/reverse/115us/单机补丁/DFO.exe`，并未因旧路径替换现役文件。所有下列伪代码的决定性整个函数原段均已与当前 PE 字节逐字节相符：

- `145D62040`、`145D6C740`、`145D6E7D0`、`145D6C450`、`145D6E640`
- `145D61D10`、`145D89960`、`146630410`、`146631390`
- `1474B2BB0`、`14721FD10`、`14721FC00`

相符结果见 `attribute-query-summary.json`、`attribute-helpers-summary.json`、`attribute-selection-summary.json`。枚举 mapper 与 setter 则直接从当前 PE 输出 `0x1470ae0b0.asm`、`0x1474b3980.asm`，mapper 的四个 XOR tag 按现役解码器解码并附在实际 call 后。

本次仅导出目标函数和局部证据；未改源码、EXE、PVF、资源，未启动游戏。
