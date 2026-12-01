# APD外部载荷与装备计数

2026-10-19，样本为现役 `./DFO.exe`（246,480,896字节，ImageBase 140000000）。仅静态取证，没有启动客户端、启动器或服务端。

当前程序同时有外部APD读取和原生类型实现。2026-09-18“某份PVF没有.apd，因此注册表全部编译到EXE”的结论超出了目录观察。本轮沿当前机器码恢复了真实外部数据入口。

初始化函数 `145A21E40` 在 `145A22F4E` 解码字符串 `List/Appendage.lst`，`145A22F5D` 调用 `1471FC290`；后者把目录前缀与注册列表交给 `1470CD480`。APD解析器 `1471F99F0` 使用 `Appendage/` 前缀，并有真实的文件打开调用 `147095020`；大量现役装载器（含 `1459DD1E0` 的 `1459DDBB4`）调用它。

解析器的原字符串锚点包括：`1471F9EFC [type]`、`1471FA042 [duration]`、`1471FA4E6 [max overlap]`、`1471FA522 [int data]`、`1471FA561 [float data]`、`1471FA5DF [string data]`、`1471FA798 [renewal appendage]`、`1471FAA8C [renewal count]`，以及 `ERROR IN Appendage script - %s`。这证明载荷来自外部脚本，不是仅有一个同名目录。

原生类型映射工厂 `144BB0A90` 通过类型名建立实现：例如 `144BB0B07 change status`，`144BB1A53 special effect by overlap`。`CNChangeStatus` 的实现工厂是 `144B31380`，构造函数 `146055770`，本体虚表 `14A9C1DB8`。其状态项是24字节的“类型、百分比旗标、数值”三列受保护数据；`14605FC50` 在旗标非零时乘0.01再乘原量，否则作定额加法。原生实现类枚举（如type100）与 `appendage.lst` 的装备APD编号（如854）是两张表，不能互换。

## 状态枚举与文本单元类型（2026-11-02补证）

本轮核对的EQU状态变更与APD `change status` 通道中，物理、魔法和独立攻击力使用以下原生名称；不能从英文中的 `attack` 一词推断属性：

| 原生枚举 | 实际属性 |
|---|---|
| `equipment physical attack` | 物理攻击力 |
| `equipment magical attack` | 魔法攻击力 |
| `separate attack` | 独立攻击力 |
| `physical attack` | 力量 |
| `magical attack` | 智力 |

原生三攻载荷可交叉读取 `appendage/equipment/100lv_epic/weapon/beamspear/100lv_beamspear_elec_changestatus.apd` 与 `appendage/equipment/100lv_epic/special_equipment/truth_of_world_special_changestatus_statchange2.apd`：三项 `string data` 分别使用上表前三个枚举，`int data` 保存各项百分比旗标，`float data` 保存数值。结合前述 `14605FC50`，百分比旗标非零时，数值N表示N%，而非先自行换成N/100再写入。此结论限定于已核对的状态通道，不推广到SKL、ATK等同名字段。

文本中的数字拼法还决定编译单元类型。现役正式文本编译入口 [Pvf110Compiled.cs](../../pvfUtility/SourceLibraries/Pvf110.Core/Pvf110Compiled.cs) 先执行 `long.TryParse`，命中后写 `TagI32`；其后才执行 `float.TryParse` 并写 `TagF32`。它不会因为当前标签是 `[float data]` 就把整数字面量强制写成F32。因此原生APD要求F32的百分比数值应显式写小数，如 `20.0`；百分比旗标和真正的整数参数继续写整数。标签名称、读出的显示数字与编译后的单元类型应分别核对，不能因文本里“有数值”就认定类型已经正确。

上述枚举、原生样本及文本编译来源见 [本轮状态通道证据](../../任务区/装备旧强化全面纠正_20261102/direct-effects/README.md)。这里记录字段和类型合同，不承接该项目的装备平衡数值。

本轮兼容设计保留既有APD编号及其层数/移除生命周期，攻击轴可由EQU的 `my appendage` / `my appendage count` 分档兑现，避免依赖新增类型。现役原生语料322、613、682按1、2、3等层数写累计值，例如322为智力16、32、48……，因此静态收益核算按一个层数状态选一档，不能把所有档位相加。随机叠层应对每个状态的最终乘区求期望；用平均层数代入多轴乘法只是近似，应同时保存满状态上界。


## 自定义词条调用与乘法（2026-10-21）

现役机器码逐函数与共享IDA数据库比对一致。skill attack bonus rate工厂144B73640创建CNSkillAttackBonusRate（构造1439F01B0、虚表149FC4B30）；int data中的整数N生成1+N×0.01，string data按职业／技能所需等级下限／上限三元组读取。不能把APD编号、技能编号或条件标志当作数值成长列。该类1439F0A00在被动汇总中对结果+92逐项相乘；1439F20B0对本次攻击结果+20逐项相乘，因此各个有效APD沿原生乘法合成，不是普通常驻攻击力百分比池。

1439F20B0的攻击上下文+8为目标、+16为攻击信息、+24为原始技能编号；145F736A0执行编号%10000。原生条件1439A66C0的type2／参数0是critical条件，沿攻击信息虚表+2848判定，不应自行另造暴击随机数。145F375E0（该虚表+0x478）返回1／2类标志，**不是外部APD编号**。角色虚表槽+3040取得appendage manager。145F34E20／145F34E90将外部编号加0x9BC（2492）作为注册键低32位，高32位可能编码装备来源，不能直接用外部编号查询。145F41490对manager+104做不拥有的equal-range；以无符号键0查询时，返回下界首节点，即使两个range端点相等也不能据此认定整棵树为空。manager+88为哨兵，节点+8为复合键、+40为appendage对象、+128起为树链接。适配按145F440A0相同迭代方法遍历，对低位解码并匹配对象身份，覆盖同一外部编号的不同装备来源，不持有原生对象或缓存卸装指针。

装备`[skill]`的147158750输出opcode33和多对职业／技能编号；消费者144F8B450比较绑定角色职业和145C16D70读取的角色+0x67CC，不读取本次命中事件的攻击来源。旧“任一技能命中”概括不足以证明延迟对象的命中来源。原生`[my attack skill]`由1471537A0输出opcode90，消费者144F88BE0从本次事件取攻击对象：PO读取对象virtual+1504的来源编号并取%10000，非PO回退角色+0x67CC。职业／技能多对按OR匹配；可与`[attack success]`同放一段`[if]`。职业名称取CHR的原生job字段（例如at fighter），不能将服务端路径stem atfighter直接写入。当前PE分支、装备对象默认来源及尚未闭合的最终赋值见[触发条件原证](../../知识区/维护记录/日轮及同类特效倍率_20261030/触发条件原证.md)；实际触发仍待用户实机。

本批固定附加已于2026-10-29改走自身[add absolute damage buff] -1 element + amount；天御雷罚战甲100070158沿现役对象9000042及其refit_v5动作链。英杰的HP百分比扣除使用原生负向restore与目标标记，是HP扣除的等价表达，不是已证明的独立固定伤害显示事件。各项实际触发、卸装、房间切换和死亡归属仍未由AI实机验证。

2026-10-24自定义攻击对象增量：当时词条冴手改用私有父9102001，在可见frame3即时创建9000043（88%武器物攻），原装备100070158及9000042不改。原`DELAY DO BEHAVIOR`经141E960A0→146B76190建立1458E1A00任务，持actor+30弱引用；1458E1CB0在控制块+8无效时不执行。actor移除／基类析构经146F92E80调用任务虚表+30的1458E20C0取消，context析构经146F92DF0调用+38的1458E1FE0清引用。因此延迟任务不延命320ms父对象，650ms延迟具有真实生命周期冲突。2026-10-30的专用子9102002与440%调整已回退，父对象重新引用9000043；五属性动态方案见[任务状态](../../知识区/维护记录/冴手动态特效_20261030/设计与状态.md)。

OBJ标签team必须在真正14779CF00（同含object destroy condition／on end of animation）核用；其script+15C默认-1、显式值在所见PO循环生成路径可覆盖CreateParams.team。但EQU opcode17的最终owner继承未闭合，不能将同名活动建筑reader147B11A70套用，也不能据team100单独断言日轮零伤。日轮私有9102000保留原team和创建参数，2026-10-30其ATK由70%改为350%，数量随词条成长。两族均采用同THEN重复完整PO块，沿现役ring100322313等一触发多对象样本。当前PE原段与有界未证点见[对象核查](../../知识区/归档/任务区文档原件_20261027/改版问题修订_20261024/装备攻击词条/对象核查.md)，数据源／主控部署和用户待验见[本轮记录](../../知识区/归档/任务区文档原件_20261027/改版问题修订_20261024/装备攻击词条/实施记录.md)。

取证位于115US/知识区/归档/任务区必要原证/普通装备追加定制词条探查/GBF机制词缀设计/native_*.c；正式适配仅两个钩子，源码位于Server/client-patchs/tooltip90/gbf_rules.h，精确当前字节守卫位于server/content/custom-options/gbf_native_guards.json。静态查证和匿名页面夹具不等于游戏效果验收。

来源：`115US/知识区/归档/任务区必要原证/全装备翻新_20261017/work/balance_v4/apd_decode_anchors.py`、`apd_native_string_anchors.json`、`apd_native_callers.json`。字符串通过当前 `146E8C7D0 → 146E8C490` 的静态解码算法恢复（header长度、9A714CA0种子与1003F/107更新），没有运行游戏代码。原文数据与原生乘法是静态证据；实际触发/清理时序及表现仍由用户实机验收。

## 装备物体增幅与combat/simulator数据（2026-11-02补证）

`equipment object damage increase` 经工厂进入原生class759 `CNIncreaseEquipObjectDamageAppendage`，`140FA2AE0`把 `int data` 首格存入APD受保护字段+0x500。`increase equipment specificity object damage` 则进入class895 `CNIncreaseEquipSpecificityObjectDamageAppendage`；`14083C1D0`分别保存首个浮点增幅参数与 `int data` 中的PO ID向量。两者是对象增幅通道，不能把对象ID当伤害数值，也不能因装备旧说明出现“攻击强化”就删除正常增幅或将其改成另一份伤害基数。指定PO增幅的浮点参数仍须按自身消费者解释，不能仅凭数值外观判为百分比。

同名或近似名称的EQU字段还必须结合所在语块判定。当前原生解析分工如下：

| 字段及位置 | 已证读取与存储角色 |
|---|---|
| 根层 `[special object damage rate]` | `14718D150..14718D16C`读取float，写装备能力记录+0x914，并镜像combat记录+0x5C。这是实际对象伤害率通道，不能一概当作预览而删除。 |
| `[combat info]`内 `[special object damage]` | `147187090`的enum16711分支读取float写combat记录+0x58；属于该汇总记录的标量，不能将裸值机械解释为ATK倍率、绝对扣血或总攻击强化基数。 |
| `[combat info]`内 `[special object damage rate]` | 同一解析器enum16714分支读取float写combat记录+0x5C。与根层能力写入分开核对，不能只看相同标签便认定具有相同生产路径。 |
| `[combat info]`内 `[simulator object damage]` | enum16720分支逐项读取kind整数、base浮点、parameter浮点、名称及可选icon路径/帧，按每条88字节记录写入combat记录+0x108向量。它是命名模拟描述，不能把kind当APD编号，或将tuple中的数字拆开盲改成攻击力。 |

这里的解析和存储角色已经定位，不等于每个汇总值都与某份当前ATK逐项相等，更不等于该字段单独证明了命中伤害来源。实际对象伤害仍沿EQU→APD/PO→ACT→ATK、所属者与后续结算消费者核对；不能用combat/simulator中的大数字反推存在旧攻击强化输入，也不能以字段读取成功代替游戏效果验收。

同轮还确认 `raid use appendage` 工厂 `144B81D20` 的class586以 `item damage`／`fixed item damage`选择mode0／1，保存int向量并可沿APD计数、raid上下文与CMD1742处理；这些字面值不自动表示攻击强化。协同伤害率及装备攻击计数也各有原生用途。未在某组EQU中找到直接引用，只能说明该直接引用集合未命中，不能据此宣布APD未使用或删除可能由COS、索引或原生生成路径消费的载荷。

证据见本轮 [原生字符串锚点](../../任务区/装备旧强化全面纠正_20261102/metadata/native-terms.json)、[当前PE字段与工厂原字节](../../任务区/装备旧强化全面纠正_20261102/metadata/supplement-native-proof.json)、[combat-info解析原段](../../任务区/装备旧强化全面纠正_20261102/metadata/0x147187090.c)及[逐类型裁决与边界](../../任务区/装备旧强化全面纠正_20261102/metadata/supplement-review.md)。这些是静态解析、工厂及已查消费分支的结论；全部叠加、动态生命周期和实战结果仍分别据实际验证登记。

## 受到攻击的属性转换（2026-10-31）

现役自然灵息露珠100353754与不败奖牌100353838使用APD类型`change element on damage`，string data分别为`dark`／`fire`。List/Appendage.lst的9203—9206对应火、冰、光、暗版本，载荷位于`appendage/equipment/105lv_equipment/newrandomoption/magicstone/`。装备以500ms周期、not my appendage、target myself -1及equipment duration0施加附加状态；抗性是装备另行提供的属性，复制该APD本身不会增加抗性。它改变佩戴者的受伤属性通道，不能用target enemy的elemental weapon替代。

本轮现役PE静态记录定位类型注册144BB5750→144B15680，函数对象14A589EC8的+10槽为144B920E0，后者调用144B9A050并传原生类型701。701是实现类型，不是外部APD编号9203／9206；地址及样本原文见[原始契约记录](../../任务区/旧史诗套装普查_20261031/native-contracts.md)。原生模板与类型工厂支持复用此通道，不等于已证明内部多元素替换顺序、多个转换APD优先级或所有特殊扣血种类的覆盖；本轮未启动客户端实测。

115US本地幽冥／古拉德及部分非史诗的私有编号、具体数值与部署状态由[正式作者](../../Server/server/content/equipment-balance/legacy-hit-design.json)及[维护记录](../../知识区/维护记录/原80以下受击效果翻新_20261031/设计与普查.md)拥有。后续修改沿现役模板保留装备来源的生命周期，不全局修改攻击者或共享原生APD。

## 固定追伤的技能范围（2026-10-29）

固定加法与百分比共用原生追伤增益，固定点数用`+`、比例用`%`。CNAddAbsoluteDamage由144B9A050的case503构造，脚本工厂144B76E20读取appendage control的字符串条件，147177BA0将skill attack映射为16，参数长度-1保留剩余字符串，147176450的case16按职业与技能号逐对追加整型向量；14349DE50接到记录，1439A66C0的case0x10以任一对匹配通过。故一组string 2+2*N可表达多个技能的OR，不应把它拆为多个互相AND的单技能条件。

工厂仍尝试识别后续字符串，实际输入职业名和数字不能与已注册条件名碰撞。本轮1206主动／92普攻列表的17职业名与316不同技能号，和28个完整解码条件名无交集。1439A66C0、144B76E20、147176450、147177BA0、14349DE50五个完整函数字节均与现役PE一致。15家族225词条已按本链部署，身份、成长点数、属性与范围保留；实际跳字、目标扣血与卸装仍由用户实机验收。证据与本轮结果在115US/任务区/固定追伤接通_20261029/。
