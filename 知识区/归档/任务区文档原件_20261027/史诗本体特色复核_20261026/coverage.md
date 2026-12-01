# 史诗目录覆盖

来源：现役script明文。仅生成任务目录数据，不改EQU、PVF或掉落资格。

```json
{
  "candidate_ids": 8481,
  "included_ids": 8617,
  "ability_roots": 5165,
  "excluded_ids": 247,
  "unresolved_ids": 0,
  "global_ids": 7913,
  "exclusive_registered_ids": 321,
  "kinds": {
    "coat": 300,
    "pants": 295,
    "shoulder": 277,
    "waist": 269,
    "shoes": 296,
    "amulet": 217,
    "wrist": 203,
    "ring": 237,
    "weapon": 2197,
    "support": 483,
    "magic stone": 247,
    "earring": 144
  },
  "review_routes": {
    "complex-needs-review": 4234,
    "candidate-native-or-description-gap": 130,
    "baseline-needs-review": 418,
    "source-qualified-needs-design-review": 383
  },
  "review_statuses": {
    "pending": 5165
  },
  "qualified_current_source_ids": 383
}
```

## 当前入口边界

- all rarity4 IDs present in current localworldequipment.cos, irrespective of global flag
- registered rarity4 IDs in actual world-loot/exclusive-weapons.json, including explicit activity sources
- recursive ability imports; same names remain separate unless actual import points to one root

- No drop eligibility is changed.
- World-only disjoint/exclusive restrictions do not mean invalid content.
- Registry-only items with no current world/exclusive source are outside this entry universe; no claim of all registry epics reviewed.
- No automatic balance approval; every root starts pending unless an explicit decisions file supplies an adjudication.

## 审定

每件能力根保留review状态、disposition、rationale和evidence；可用--decisions读取按canonical ID登记的具体裁定。
native known_gain和unknown仅线索；速度、抗性等未标unknown也不是零价值。候选路线不等于要求修改。
通过实有import归并，不按同名合并。片段有源路径、起止行，截断片段必须回读源。套装源另在set_info。
五个catalog-*.json为设计分片，各含原身份、说明、实际载荷片段和审定入口。

未进行测试、游戏启动、Git操作或PVF读取。目录覆盖不等于效果审定全部通过。

## 全渠道来源复核与最小有效增量

原目录两表不能单独证明全渠道有效史诗覆盖。追加核对的是当前正式消费者的注册入口，不扫描全部EQU定义：

- 当前QST目录中可解析的固定物品奖励（选择奖励与非物品奖励不猜），以及真正的item-shop服务路由和显式别名。
- 从这些入口沿现役selection的ID/数量、booster池、lottery的闭合三元组、smart-drop实际组展开，保留完整entry_chain。
- Bakal只用bakal.etc实际结算触发选中的代表副本100003149及对应raidreward块，不把所有历史raid声明算现役结算。
- 对新增源再核正式NPC注册、NPC role中的实际商店ID，以及非活动城镇MAP落点/等级与未知任务门；仅有相同NPC名称或一份旧商店文件不合格。

```json
{
  "quest_fixed_reward_declarations_parsed": 708,
  "current_item_shop_sources": 1033,
  "bakal_selected_reward_blocks": 1,
  "reached_stackable_definitions": 18055,
  "epic_ids_in_reached_sources": 5108,
  "covered": 2302,
  "excluded": 1788,
  "missing_valid_candidates": 1018,
  "unmodelled_box_records": 8,
  "incremental_kinds": {
    "support": 428,
    "magic stone": 204,
    "amalgamation stone": 116,
    "amulet": 9,
    "wrist": 9,
    "ring": 9,
    "earring": 21,
    "primer": 12,
    "weapon": 210
  },
  "catalogued_but_now_excluded": 12
}
```

```json
{
  "wearable_roots_with_current_normal_source_witness": 383,
  "native_components_with_current_source_witness": 50,
  "registered_but_unproven": 585,
  "qualified_shop_sources": 6,
  "wearable_kinds": {
    "support": 238,
    "magic stone": 61,
    "weapon": 84
  },
  "component_kinds": {
    "amalgamation stone": 50
  }
}
```

确认最小增量：catalog-current-increment.json共383个成装能力根；current-extra-weapons为84，current-extra-special为299（support238、魔法石61），其余current-extra三个分片为0。成装在常驻NPC/MAP/role/盒链之外，再要求当前normal-story-pacing的直接NPC引用。
六条有正式NPC落点且role确实指向该店的非活动店源：雷米迪亚教堂马杰洛（NPC100000326→shop100000079，town89/0，Lv15）、杜罗西（100000379→100000304，town80/0，Lv68）、启示之夜米娅（100000606→100000350，town92/0，Lv74）、亡者之箱（100000778→100000365，town44/0）、学者萝拉（100002884→100000980，town235/0，Lv100）、阿斯拉韩升级原阵（100000834→raid shop100000844，town184/0，Lv100）。每个ID的完整盒链、NPC源与MAP源在source_qualification.witnesses。

成装真正成立的并集为马杰洛源299与启示之夜米娅源84。当前主线12124《光职者教团的邀请》Lv68直接指向NPC100000326；12355《伪圣痕》Lv74完成NPC为100000606。相关主线原QST引用已写进每条current_story_quest_witnesses。萝拉两件通宝虽有正式落点与role链，但对应22966不在当前主线编排，保留待核。
另有50个amalgamation stone在当前Bakal结算/阿斯拉韩商店找到实际源，单列catalog-current-components.json，仅按独立融合用途审核，不套成装25%本体预算。
剩余585仅有历史/隐藏活动/未证当前主线可达源，含未证当前落点的primer；保留acquisition-qualification.json.pending，不恢复活动、不恢复掉落、不触发本体新设计。侧线QST不在normal-story-pacing的记录不能仅凭注册提升为当前主线来源。

已证覆盖的点名参照源：epicproduction.etc的37件制作史诗全部在原目录；安徒恩罐10094738的52件、活动封印盒10320968的74件也全部在原目录。奥德赛创建支援盒10417791的实际装备链目前无r4。
equipmentupgradesystem.etc另外引用1103个原目录外r4，但当前未找到该表在服务端的实现消费者；仅源表引用不足以纳入本轮有效成装，不能借此重开升级/投放。

用途规则已接入world-loot/epic-purpose-exclusions.json的精确epic-purpose判据；融合/emancipate/星辰百变/空效果不作通用排除条件。原目录13个global无意义对象由主控统一刷新，增量383/50均无该精确表交集。
主控授权后已按rootID合并383、精确剔13，主catalog与原五分片用同目录临时文件原子替换。最终5165能力根／8617ID，作者JSON未覆盖；完整差异见catalog-diff.json。上述为源码/注册/静态落点证据，不代替客户端实机、当前任务完成状态或最终设计审核。

## 独立50组件的属性引用闭包

components-property-closure.json逐根保留入口、amalgamation part、固定属性family/ID及完整显式属性引用图。25件MachineRevolution加25件Asrahan，经各自LST解析75份parameter ETC，连同68 APD、6 OBJ、8 ACT、6 ATK共163份属性源；显式引用未解析0。50/50均有真实功能载荷，空属性容器0。

例如冰花上衣的原生属性为攻击使全敌人冰冻3秒／CD10秒，附生命、防御与回复；烈炎/雪境/流岚/大地等按各自Asrahan参数与层数、计数、APD、对象关联工作。APD中dummy/check appendage count是套装计数与生命周期依赖，不等于整件组件无效。

这证明源属性载荷存在且显式引用闭合；当前战斗执行、融合/穿戴后的完整实效仍非本次实机验收。服务端wear.go放行special槽36–43，与amalgamation part所述普通部位不等价。保留独立用途，不套25%成装预算，也不宣称战斗实效全部通过。
