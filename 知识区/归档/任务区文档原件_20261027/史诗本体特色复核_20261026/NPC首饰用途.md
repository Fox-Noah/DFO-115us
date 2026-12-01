# NPC首饰用途独立判断

2026-10-26。本次仅复用首饰作者`jewelry-npc-purpose-review.json`、`首饰审定.md`和当前`Server/server/content/equipment-balance/epic-design-jewelry.json`，逐根回读32份精确EQU与已列出的39份AIC，不搜索全盘，不逆向、不测试、不启动游戏、不改生产或Git。**建议exclude17 / retain2 / pending13**；仅主控可决定正式普通随机资格，本报告与JSON没有执行剔除。

这里exclude指精确移出普通随机：保留EQU定义、NPC引用、已有存档及专属用途。retain只是目前没有足够NPC专用依据，保当前普通资格，不代表平衡/原技能消费者已经通过，更不授权修改共享NPC原件。pending保持待裁，不把未知归零，也不把原等级50/60视作准许重写NPC效果的理由。没有建议新增玩家clone。

## 判断标准与主要发现

- 明文“APC专用”是用途声明，结合指定技能配方或AIC实穿可建议精确排除；这与仅“装备和NPC同名”不同。无AIC引用的几件专用声明也如实保留缺口，不假称已找到消费者。
- AIC`equipment`与`quick item`只证明该NPC使用。低`attack damage rate`是整个角色系数，**不是某枚戒指内部补偿的单独证据**，不能拿0.01等值自动反算装备收益，更不能通过新技能通道放大后当正常玩家特色。
- 莫林三件存在明确整套快捷配方、面板抵消及定向技能/霸体组合；与600000加法等极端工程配方一起列可剔普通的建议。轻度单参数项与列义未证的负数项均留pending。
- 两件有明确职业、玩家式功能/代价说明且AIC共用的麦克阿瑟/道格拉斯戒指建议retain。没有把它们叫作NPC专用，也没有据本轮建议重作其原技能通道。

当前静态回读：32份EQU、39个独立AIC文件，**41条装备/快捷物品关联全部回读成立**（莫林三个ID共用同一AIC会产生多条）。本文没有另证明这些历史AIC目前实际出场，也不靠历史NPC退役来恢复普通玩家投放。原审计未给这32根world普通池之外的正常shop/box/reward正证；“尚无正证”不等于穷尽所有历史来源。world COS已注册同样不能推翻用途证据。

三项纠错：100322308是`at gunner252 [level]0 +600000`，**不是600000%**；旧JSON每根仅保存前8条技能调整，莫林项链/手镯实际各12条、小四实际14条；100322434不是无技能块，当前源有`fighter86 [dungeon type] level0 %100 / level3 %50`两条，旧摘要的all-only解析漏掉了它们。

## 逐根裁定

下表原文、完整技能行、AIC真实字段/行号与相交技能ID均在`NPC首饰用途建议.json`，不复制整套脚本。explicit组无AIC引用者是明确声明用途而非已证实穿。

| ID / 名称 | 建议 | 独立理由 | 当前AIC精确来源代表 |
|---|---|---|---|
| 20235 APC专用项链 (持续之复苏者之缚) | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `本次既有精确引用无命中；仅专用声明与配方` |
| 20236 APC专用项链 (强化之冰霜钻孔车) | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `script/aicharacter/magician/sogno/sogno.aic:33 [equipment]` |
| 20237 APC专用项链 (巨大魔法) | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `script/aicharacter/_jojochan/magician/coni/coni.aic:28 [equipment]` |
| 22238 APC专用手镯 (双枪极舞刃) | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `script/aicharacter/atgunner/naen/naen.aic:26 [equipment]` |
| 22239 APC专用手镯 (疾空踏) | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `本次既有精确引用无命中；仅专用声明与配方` |
| 24256 APC戒指 (持续之复苏者之怨) | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `本次既有精确引用无命中；仅专用声明与配方` |
| 24257 APC戒指 (大量的玄武) | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `script/aicharacter/priest/lion_king/lion_king_abaddon.aic:35 [equipment]` |
| 24258 APC戒指 (大量的白虎) | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `script/aicharacter/priest/myungho/myungho.aic:33 [equipment]` |
| 24268 APC戒指 (无尽波动) | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `本次既有精确引用无命中；仅专用声明与配方` |
| 100300743 莫林项链 | exclude | 与另两件莫林构成同一AIC快捷配装配方，普通INT/SPI被-25/-63回抵，12条定向技能与key装备调用绑定，属于NPC调参组件而非单凭名字。 | `script/aicharacter/fighter/grief_nenmaster1/grief_nenmaster.aic:26 [quick item]` |
| 100312435 莫林手镯 | exclude | 与另两件莫林构成AIC快捷配装配方，普通STR/VIT被-25/-63回抵，12条定向技能与key装备调用绑定；flavor普通文案不能推翻实际整套配方。 | `script/aicharacter/fighter/grief_nenmaster1/grief_nenmaster.aic:26 [quick item]` |
| 100320849 神龙之纹 | exclude | 原文明确APC专用身份，且具对应定向技能载荷或当前AIC装备引用；属于直接用途声明与内容/消费者的组合证据。 | `script/aicharacter/_hikaru77/priest/chuzo/chuzo.aic:31 [equipment]` |
| 100321950 麦克阿瑟上尉的戒指 | retain | 有明确玩家式G系列强化与命中伪装说明、职业资格及真实3秒CD/10秒伪装。AIC穿戴本身不证明专用，建议保资格；原技能大改另有平衡风险，不等同通过审定或准许覆盖NPC共享原件。 | `script/aicharacter/_nelios/gunner/g3mech/g3mech.aic:29 [equipment]` |
| 100321953 道格拉斯中士的戒指 | retain | 有明确贯穿弹强化/伪装时长代价说明及双枪手资格，参数为100%与加-4000的显式交换；同名AIC穿戴不足以认定仅内部。建议保资格，但旧技能producer未闭合不因此翻新/清零。 | `script/aicharacter/_nelios/atgunner/sniper/sniper.aic:19 [equipment]` |
| 100322304 莫林戒指 | exclude | 同AIC quick item明确选择，另一版本直接equipment穿戴；8条技能调参再配5条指定技能霸体，作为莫林NPC配方组件精确排除，保原NPC。 | `script/aicharacter/fighter/grief_nenmaster1/grief_nenmaster.aic:26 [quick item]` |
| 100322305 库里欧戒指 | pending | 仅gunner63 static11加2；实际AIC装备和同技能quick skill确证共用，无法由0.005攻击率证明加2是内部补偿，保pending。 | `script/aicharacter/gunner/grief_mechanic1/grief_mechanic.aic:24 [equipment]` |
| 100322306 幻兽的亲和力戒指 | pending | mage82 level4百分比-100；缺该列真实属性语义，负号可能是减消耗/冷却等正收益，不能据负号和AIC率0.004判内部，pending。 | `script/aicharacter/magician/prey_summoner1/redimayne.aic:29 [equipment]` |
| 100322307 小四戒指 | exclude | 14条技能配方同时改多元素技能，含level16 col8加-1999、col11百分比-100及55 col0/1各-2；实际AIC装备并使用相应法师技能，强于同名关联的内部行为定制证据。 | `script/aicharacter/magician/grief_elementalmaster1/grief_elementalmaster.aic:31 [equipment]` |
| 100322308 尼尔斯派对戒指 | exclude | 唯一非防御本体为女枪252 level0加法600000；同名AIC实际装备、quick skill252等级1、attack damage rate0.01配套。精确超额参数工程组件。 | `script/aicharacter/atgunner/grief_spitfire1/grief_spitfire.aic:24 [equipment]` |
| 100322323 魔女露露戒指 | pending | mage97 level2/3各加-1500，AIC穿戴与调参角色吻合；未证两列业务单位或内部操作专属，不能只因绝对值大判NPC-only，pending。 | `script/aicharacter/magician/grief_witch4/grief_witch.aic:31 [equipment]` |
| 100322324 兰多兰德戒指 | pending | demonic lancer50 static3加20（当前SKL该静态项2）；虽AIC装备+对应技能，未证参数角色与玩家用途互斥，pending。 | `script/aicharacter/demoniclancer/grief_vanguard1/grief_vanguard.aic:31 [equipment]` |
| 100322325 石斑鱼别哭戒指 | pending | at mage61 static0加1（当前SKL初值2），实际AIC quick skill61；不靠NPC名或0.03伤害率将一个轻度技能定制判补偿，pending。 | `script/aicharacter/atmagician/grief_elementalbomber1/grief_elementalbomber.aic:32 [equipment]` |
| 100322326 人生破坏者戒指 | pending | mage97 level3加1500/115 level5加400；AIC装备成立，但数字所属单位/行为用途未证，pending，不按old数值大自动排除。 | `script/aicharacter/magician/grief_witch3/grief_witch.aic:31 [equipment]` |
| 100322327 霍利阿库娅戒指 | pending | priest84 level7加-9200及239 level0加-12；实际AIC穿戴明确，但不能由负参数直接推出无玩家收益或内部补偿，pending。 | `script/aicharacter/priest/grief_crusader2/grief_crusader.aic:54 [equipment]` |
| 100322328 黑暗舞者戒指 | pending | thief66 level0/1各百分比-60；AIC穿戴成立，但未证列义，负值不自动是削伤/废件，pending。 | `script/aicharacter/thief/masqueradenormal/masqueradenormal_c.aic:23 [equipment]` |
| 100322339 武神戒指 | exclude | 枪手37 level0百分比10000与一整组PO/霸体/位移/APD355技能改造，实际武神雷欧AIC装备、攻击率0.0075；属于专属战斗模式组件。 | `script/aicharacter/gunner/grief_ranger2/grief_ranger.aic:24 [equipment]` |
| 100322346 代号剑圣戒指 | pending | 实际AIC穿戴，两个随机PO和6条指定技能霸体；既可能是NPC行为装备，也可能是玩家剑圣主题共用，缺NPC专用/正常玩家独立来源正证，pending。 | `script/aicharacter/swordman/grief_weaponmaster3/grief_weaponmaster.aic:26 [equipment]` |
| 100322434 武艺者戒指 | pending | 当前完整EQU有fighter86 [dungeon type] level0百分比100、level3百分比50和两条技能触发PO；旧摘要漏掉非all模块技能块。AIC共用不等于专用，pending。 | `script/aicharacter/fighter/grief_striker3/grief_striker.aic:30 [equipment]` |
| 100322435 次元行者戒指 | pending | dimensionwalker143 level0/1/2百分比-60；列义未证，AIC穿戴+率0.01不足独立裁NPC-only，pending。 | `script/aicharacter/atmagician/grief_dimensionwalker1/grief_dimensionwalker.aic:31 [equipment]` |
| 100322436 真龙星君戒指 | pending | priest49/105 level6各百分比-100；不能未读列义便叫削伤或禁穿，AIC穿戴只证共用，pending。 | `script/aicharacter/priest/grief_exorcist1/grief_exorcist.aic:56 [equipment]` |
| 100322441 Lulu戒指 | exclude | elvenknight40 static3百分比2000，红叶AIC实际穿戴、相关职业技能与0.01攻击率配套；20倍级静态参数定制，精确内部配方候选可剔普通。 | `script/aicharacter/knight/grief_elvenknight2/grief_elvenknight.aic:29 [equipment]` |
| 100322447 差不多先生戒指 | pending | mage45 level2加4，真实AIC技能45等级4与装备同现；这是共用证据，未到内部工程补偿证据阈值，pending。 | `script/aicharacter/magician/grief_summoner2/grief_summoner.aic:30 [equipment]` |

## 主控可直接使用的边界

可建议精确排除的17根分三组：10根明确声明APC专用；莫林三件共同NPC快捷配方；小四/尼尔斯派对/武神/Lulu四件具有具体工程参数或专属行为组合的内部配方。仍需主控正式裁定后才接用途表，不直接改COS。

13根pending没有被强行归为成装弱件：库里欧、幻兽亲和、魔女露露、兰多兰德、石斑鱼、人生破坏者、霍利阿库娅、黑暗舞者、代号剑圣、武艺者、次元行者、真龙星君、差不多先生。现证据确立NPC共用/定制，却不足逐根确定“仅内部、无合理玩家成装用途”。此时不能为了迅速收口将所有数值很大/很小、没有普通四维、同名或被AIC使用的装备一并下架。

若主控选择保持pending原普通资格，这不是放行新通道把它们的旧工程配方无条件应用到玩家；新真实技能通道与原共享定义的启用边界需由相应实现owner按精确ID/用途承担。本次没有开新逆向或改该通道。若主控另有当前正常玩家发放证据，则可回到对应根复核，而不是批量复制一套玩家版。

完整可机读建议：`NPC首饰用途建议.json`的`exclude_ids`、`retain_ids`、`pending_ids`及32条`entries`。该JSON保留精确源路径、源SHA256、完整当前技能调整、已证AIC引用、原玩家来源证据与每根建议理由。
