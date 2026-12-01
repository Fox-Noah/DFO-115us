# 装备特效伤害 ATK 参考

[`standard-weapon-scaling.atk`](standard-weapon-scaling.atk) 是一份武器攻击参与的单次命中参考，不是自动发布的数据，也不是所有特效必须套用的数值。结构对照现役 `script/passiveobject/equipmentpassiveobject/115lv_equipment/weapon/katana/attackinfo/slash.atk`：原文件的 `[damage bonus new]` 为 2029；参考文件将其写为 100，便于辨认一倍的基础倍率，不能由此判断最终伤害或跨效果直接比较强度。

## 核对实际计算

- `[weapon damage apply] 1` 允许武器攻击进入普通武器伤害基础；还必须核实被动对象所属者、实际对象属性及命中快照。写了开关不证明有效值已经进入最终计算。`0` 可以是有意采用 `[damage]` 等固定基础的设计，不应一律改成 `1`。
- `[damage bonus new] N` 的普通基础倍率为 `N/100`；例如 75 是 75%，100 是 100%。旧 `[damage bonus] N` 为 `1+N/100`，两者进入同一个倍率槽，不是两个独立增伤。不要把旧 100 和新 100 当成同一含义。
- `[attack type]` 决定物理、魔法及其他伤害类型路径。参考沿现代武器使用 `[higher stat]`；具体效果可按原设计选择 `[physic]`、`[magic]` 或其他已证路径。需核实运行时实际类型和所取攻击属性，不只看文本。
- `[attack enemy] 1`、元素属性、命中反应、攻击方向和命中信息影响目标及表现，应按对象用途逐项配置；这些字段不是武器成长的替代。`[active status]` 等附加状态有自己的参数和结算，不可用主命中倍率代替。
- `[damage]` 是另一项基础输入；`[absolute damage]` 有独立结算路径。不得为了使数字变大而把固定伤害、额外伤害与武器倍率随意叠加或互换。
- 普通武器伤害还受力量／智力、其他攻击属性、属强、防御、暴击及具体攻击分支影响；每次命中间隔、触发概率、内置冷却、对象持续时间与攻击次数由装备、对象、动作和动画共同决定，不由 ATK 单独确定。

现役 115 级参照中，太刀 `slash.atk` 使用新倍率 2029、武器开关 1；斧头 `axe/attackinfo/explosion.atk` 使用新倍率 32、开关 1；弩 `bowgun/attackinfo/flame_explosion.atk` 使用 `[damage] 30.0`、新倍率 100、开关 0。它们的触发频率及对象行为不同，数值不可直接替换。修改具体效果前应检查 EQU → 被动对象注册 → OBJ → ACT／ANI／ATK → 命中及伤害的完整链，以实际现役文件为准。

现役客户端的解析与基础公式见 [技能与普攻伤害系数链](../../../../通用知识区/115US-EXE/技能与普攻伤害系数链.md)。此前深海熔岩战靴在75%倍率下的实际命中快照已确认武器攻击及力量进入，但结果仍为1～2点；文本声明`[magic]`，该次快照中的类型为0。后续元素、防御及其他共同计算环节仍需核对，不能把文件字段本身当作问题已修复的证明。

2026-10-30 此前针对两把斯卡萨武器的冰龙之息，`passiveobject/actionobject/monster/breath_item_for_scasa.obj` 改为引用专属 `attackinfo/breath_item_for_scasa.atk`：保留原魔法类型、受击反应与冰冻，当时改用新倍率75及武器开关1。原 `attackinfo/breath_item.atk` 仍供普通怪物对象使用，不一并修改。实际伤害仍待用户实机及共同低伤原因核对。

2026-10-30用户指定直接修改现役对应 ATK 的伤害倍率标签：深海熔岩战靴的 `passiveobject/equipmentpassiveobject/localepic/shoeslava/volcano.atk` 中 `[damage bonus new]` 由75改为350；斯卡萨的冰息之刃的 `passiveobject/actionobject/monster/attackinfo/breath_item_for_scasa.atk` 由75改为225。两者 `[weapon damage apply] 1` 保持，`[damage bonus new] N` 的基础倍率为 N/100，即分别为350%与225%；这不是最终扣血值，实际结算仍取决于攻击分支、对象和其他伤害因素。战靴对象也由深海火山战靴（18934）使用，冰息对象也由冰龙斯卡萨的战矛（33109）使用，因此其对应特效一并使用新倍率；两件装备原说明未写伤害倍率。改值及部署不代表低伤根因已解决，游戏内结果等待用户实机验收。
