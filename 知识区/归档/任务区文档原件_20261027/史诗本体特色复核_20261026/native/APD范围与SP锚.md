# APD 技能范围与 SP 锚定

> 当前实施状态：下文为发现缺口时的诊断。两类APD范围已由sp_anchor_apd.h接入同源SP选择器，首轮正式DLL构建成功；装备check skill level也已由sp_anchor_conditions.h接入，待本轮统一构建部署。见[APD范围修复回执](../APD范围修复回执.md)与[装备条件修复](装备条件与SP锚.md)。本文的未实施措辞仅指当时报告，不表示当前源码仍缺适配。

2026-10-26，现役明文、生成器、客户端 C++ 与当前 PE 定向静态调查。样本 `./DFO.exe`，246,480,896字节，ImageBase `0x140000000`。本轮没有打开 IDB、修改生产、运行测试或启动游戏。

## 结论

**存在两条真实遗漏：APD `skill data up` 的范围伤害/冷却参数，以及 `skill attack bonus rate` 的部分等级范围。** 两者都仍读取现役 SKL 的可学等级，且没有经过现有 SP hook。相邻 `all skill level` APD 属于已经接通的额外等级链，不能一起判失效。

这不是“所有 APD 失效”。指定技能 ID、无范围的全技能效果、按冷却毫秒区间筛选的效果，以及已覆盖的额外等级有不同消费者。部分范围下界大于1的效果可能漏选；下界为1的效果可能错误扩大到大量已统一可学等级1的技能，必须分别处理。

## 1. 现有 SP 适配实际覆盖

`Server/client-patchs/tooltip90/sp_anchor_rules.h:176` 只安装两个入口 hook：

* `145CF81C0` → `SkipBySP`，配合 `145A5DAA0` 两处候选范围枚举读数改零，处理普通装备/聚合/AllSkillLevelAppendage 额外等级。
* `140B4C960` → `ApplyLegacyBySP`，处理旧 combat info 的额外技能等级记录。

`sp_anchor_rules.h:26/32` 的 `Find/Matches` 和生成的 `sp_anchor_data.h` 是现有同源 SP 身份与范围谓词，应继续复用。它们已区分职业、实际SP费用、觉醒阶段及配置例外，不应另造一份“技能原始等级表”顶替 SP 身份。

生成器 `Server/server/content/talent-skills/sp_anchor_effects.py:9` 的 `RANGE_TAGS` 只有：

```
skill attack data rate     -> skill index attack data rate
skill cooltime reduce rate -> skill index cooltime reduce rate
```

`apply():207` 虽然扫描 equipment/appendage/etc 三个目录，但查询的是上述两种方括号范围标签、all skill item container、skill level up rate。**扫描目录含 appendage 不等于转换了 APD 类型内部语法。** `skill data up` 类型的 `[int data] lo hi` 和 `skill attack bonus rate` 类型的 `[string data] job lo hi` 均不在转换表里；`sp-anchor-effects.json` 也不是未知 APD 的运行时适配器。

## 2. APD skill data up：真实范围链

### 语法与特定样本

现役 `list/appendage.lst` 定向回读：

| APD | 文件/效果 | 范围 |
|---|---|---|
| 5570 | `equipment/100Lv_Epic/acc/around_dawn_necklace_skillcooltimespeed.apd`，冷却恢复 +30 | 35～45 |
| 5573 | 同目录 `around_dawn_ring_skillcooltimespeed.apd`，冷却恢复 +30 | 60～80 |
| 5576 | 同目录 `around_dawn_wrist_skillcooltimespeed.apd`，冷却恢复 +30 | 15～30 |
| 5656 | `100Lv_Epic/armor/heaven_dancer/heaven_dancer_cooltime_1to30.apd`，冷却百分比 -15 | 1～30 |
| 6506 | `100Lv_Epic/armor/ArmorPlate/100lv_Epic_plate_infinity_25Lv_skillcooltimespeed.apd`，冷却恢复 +100 | 25～25 |

5570 的实际载荷：

```
[type] skill data up
[string data]
 [all] `-1` [all] [cooltime recovery] `0` + `30`
[/string data]
[int data] 35 45 [/int data]
```

string data 是七字段动作组；第二字段 `-1` 表示按范围展开技能，而不是指定技能 ID。int data 的首两项是本类范围上下界，不能误当冷却毫秒；与下一节独立类型区分。

### 当前 PE 的生产→过滤→效果输入

1. `144BB13BA` 注册 `skill data up` 类型，callable `144B97700` 调用 `144B814C0`；后者构造 type `0xDF` 的原生 appendage。
2. `144B81542` 调用 `145A7B770(context, actor)`，准备当前 actor 的技能表。后者枚举 actor vtable+`2048` 的技能，通过 `140E54E40` 取静态 SKL；`145A7B97E/985` 从定义 `+B8` 解码可学等级，`145A7B9C6` 将其作为 int16 写进技能节点打包数据，最终节点 `+23` 就是该等级。原生已学/可授予条件和职业保留在这条生产链中。
3. `144B8154F` 调用 `1471F8590(context, apdScript)`；`1471F8721..1471F8762` 从 APD 的 int data 向量 `+150/+158` 取前两项，写 context `+19/+1D`。`-1,-1` 转成1～115。
4. `1471F842A` 调用范围展开器 `1471F7FF0(output, payload64B, context)`。当 payload 的技能 ID 为-1且类型需要范围展开时，`1471F80BD` 读取节点 `+23`，`1471F80C1/CB` 直接与 context `+19/+1D` 比较。**此处没有调用145CF81C0、145A5DAA0或SP谓词。**
5. 通过范围的技能将实际 ID 编码写进64字节 payload 副本，再调用 `1470A4210` 生成实际技能参数记录，经 `1454CC5A0` 追加输出；工厂随后在 `144B81562..571` 逐条调用 `1454CA650` 附入原生 appendage，保留原动作/数值/生命周期。

范围展开的 payload 类型码仅为 **2、5、9、10、11、12**；由 `1471F8288` 的11项跳表直接核对。其余类型/明确技能ID走原来的直接追加分支。修复不能机械处理所有 APD 的首两项 int data。

因此，5570等下界>1的范围对已改可学等级1的普通技能会漏选；5656的1～30则可能扩大到本来不属于其SP档位的技能。要修的是范围选择依据，不能只把所有下界改1。

## 3. APD skill attack bonus rate：另一条遗漏

具体样本：

* 6501：`100lv_Epic_plate_infinity_25Lv_skillbonusrate.apd`，int data **-30**，string data `all 25 25`。这是奔流对应的技能伤害代价，不能只修6506的冷却收益。
* 5693：`105Lv_Equipment/NewRandomOption/shoes/177_basic_down.apd`，int data **18**，string data `all 15 30`。

原生攻击链：`1439F20B0` → `1439F2300` 调用 `1439F1080(self, skill, optionRow)` → 通过后 `1439F2309..231A` 将该行倍率乘入本次攻击结果。另一实际调用者位于 `1439F0DF6`，两者应由同一个范围谓词承接。

`1439F1080` 先保留原生角色、技能已学、静态定义、显式 appoint skill 列表等条件；显式列表命中有优先通过分支。未由列表通过时：

* `1439F1185` 将静态 SKL 指针加B8；
* `1439F1194` 解码可学等级；
* `1439F11CB` 与 optionRow+8 下界比较；
* `1439F1213` 与 optionRow+C 上界比较；
* 随后保留原生技能类型资格检查。

这同样没有经过既有SP hook。全技能负范围跳过等级比较；具体部分范围仍会使用被统一为1的现役可学等级。

## 4. 已覆盖/不应误改的邻近类型

* 5571/5574/5577 的类型是 **all skill level**，分别带50～70、75～85、1～48范围；这是既有 `145A5DAA0/145CF81C0` 额外等级链的对象。是否显示旧范围文字与实际SP选择是两层问题，不能因原字符串仍是50/70判其失效。
* **skill data up 指定技能 ID**：显式 ID 不走本轮的 `-1` 范围展开；不能按int data看起来像范围就重写。包括部分职业技能/BUFF参数调整。
* **add skill cooltime recovery** 当前两份：APD文件585、586分别 `in cooltime range`，int20000～36000、35000～120000，float0.3/0.5。字符串锚 `CNAddSkillCooltimeRecoveryAppendage::setScriptData` 在 `141EDB2B0`；这里是冷却时长区间，不能转成SP。
* **skill attack bonus rate with data** 当前5份的所见范围均为all/-1/-1，没有本轮部分等级范围候选。不能据其类名把 int data 1/10当技能级别。
* `add skill damage by use skill`、`change prob skill attack bonus rate` 等还有次数/概率/技能ID输入，本轮没有把它们的int data误分类为等级上下界。若后续新增真正范围语法，再沿消费者补；不凭名称扩改。

## 5. 覆盖清单与可靠统计

为找同类实际目录，定向读取现役 `script/appendage` 的11964份APD，只保存涉及skill/cooltime类型的字段摘要，未导出PVF。`apd_sp_type_inventory.json` 是定位材料。

`apd_sp_range_candidates.json` 保存每个候选的路径、类型、完整原始string/int/float字段、部分范围、能从当前appendage.lst回到的ID及逐目录计数：

| 类别 | 当前语料候选文件 | equipment目录 | 其余 |
|---|---:|---:|---|
| skill data up，部分范围且确有-1七字段组 | 467 | 445 | creature8、monster14 |
| skill attack bonus rate，部分范围三元组 | 401 | 386 | creature12、event3 |

其中按当前lst能直接回到注册ID的文件分别308/210。**这些是语料和注册候选计数，不是“本任务全部实际装备恰好受影响868件”**：还须由主控能力根→APD引用闭包判定真实使用；未登记文件也不能仅因此删除。

现役实际目录涉及100Lv_Epic、105Lv_Equipment/NewRandomOption及amalgamation、105Lv_upgradeticket、amalgamation_stone的110/115级、115Lv_Equipment/power_overwhelming、prey、siroco等，详细逐文件清单在JSON。修复宜针对已证通用消费者，不能只改晨曦三件而遗漏鞋、其他装备和其升级别名。

## 6. 最小正确修复方案（提案，未实施）

**推荐把两处遗漏接入既有 `sp_anchor_native::Find/Matches`，保留APD原始范围和原生资格。** 不改SKL可学等级，不恢复旧倍率，不把新SP费用近似成一个假等级。

1. **skill data up**：在 `1471F7FF0` 对上述六种类型码、技能ID=-1的范围展开分支接SP谓词。复用 context+4B 的真实job、节点+1C技能ID与现有SP身份；未纳入天赋目录的节点，继续比较其原生节点+23等级。选择通过后仍沿原64B复制、受保护ID写入、`1470A4210`和`1454CC5A0`生成输出；明确ID、其他类型码、未指定范围仍保留原生路径。可对708B局部函数做有精确字节守卫的替代/桥接，不需重写整个appendage类或改变动作参数。
2. **skill attack bonus rate**：在563B的 `1439F1080` 只替换范围判断，复用同一 `Find/Matches`；保留显式appoint skill优先、技能已学、职业与类型过滤、原条件及倍率组合。一个可行包装是对已识别SP技能建立80B行的栈上副本，仅调整副本范围以驱动原资格检查，不能临时改共享行。具体行桥接按当前原段实现，不能把原函数返回false一概改true。
3. 配套读取同一 `sp-anchor.json/sp_anchor_data.h`，在既有sp_anchor Install里注册这两处入口的精确字节守卫；动态说明继续复用 `RewriteText`。维护文档列清“额外等级、EQU范围攻击/冷却、APD范围参数、APD范围技攻”四条消费链，不能再用“已扫appendage目录”代替运行覆盖证据。

**可配置数据转换备选：** `skill data up` 已原生支持同一APD多个七字段组，第二字段可以为明确job/skill ID。可由 `sp_anchor_effects.Engine.members()` 生成SP成员，把有范围的`-1`七字段组展开成明确的职业/技能ID组，其余五字段/操作符/数值原样保留；元数据只存原组和范围，纳入现有再生成清单，不向运行脚本插注释。这样可不新增skill data up运行hook。但必须只处理上述已证类型码对应动作，并保留阶段/过滤；不能直接复制范围数值到另一个未经证明的字段。`skill attack bonus rate` 的 appoint skill 是“列表命中优先通过，未中仍检查范围”，因此**只追加列表并不能阻止1～30原范围继续错误扩大**，不推荐以伪造极端范围作为全数据通用修复。

实现时6501的-30代价与6506的+100恢复都按同一SP档位选择；只修正面会改变装备取舍。这里没有授权改其原有数值大小。

## 证据与交付边界

* `apd_sp_current_pe.asm`：8个当前PE有界函数/决定性原段，含节点等级生产、APD范围读取、展开器、SBR实际攻击消费者和范围谓词。
* `apd_sp_native_callers.json`：当前`.text`内逐条验证的direct-call引用；`1471F8590`另有原生公共工具调用者1401C7B7E，`1439F1080`有两个攻击/计算调用点。
* `apd_sp_type_anchors.json`、`apd_sp_type_inventory.json`、`apd_sp_range_candidates.json`：类型与现役字段定位；只支持各自记录的静态范围，不代表运行通过。
* 当前现代码/脚本读取已证明缺口；实际dll安装、穿脱刷新、技能伤害/冷却及用户实机均未执行。主控选择并实现提案后，按项目规定构建/部署和用户验收，不能把本报告当修复已经交付。
