# DSH接续状态（会话3030db4a-5d5e-4afc-a922-edf4cbe11eca）

## 已读并核对的准确账（2026-10-26 21:5x）

读入：武器审定顶部冻结位置、设计与状态当前接续点、审核.md 最新三节、equipment-balance/README、
apply_epic_design.py / epic_scope.py / epic_skill_channels.py 实际规则、两份待合 aux、低阶对象续审。

机器核对（只读，直接读 JSON 与现役 script）：

- 武器 MAIN：2195 根 = keep 1100 / revise 950 / dependency 145，未变。
- 145 dependency 精确集合已列出；其中
  - 低技能续 48 全部在 145 内；
  - 低对象续 26 全部在 145 内（aux 为 26 dependency、changes 全空）；
  - 五件 hold：30011、31436、104030143、27154、27593 全为 dependency；
  - NoMore 501000013 为 dependency。
  → 48+26+5+1 = 80，正是"合 65 后剩 80"，无遗漏、无重复。
- 待合 65 根（epic-design-low-final 35 = 17keep/18revise；epic-design-fighter-gunner-originals 30 = 4keep/26revise）：
  逐根对 original-levels.json 与现役源核对，**scope 门全部可过**：
  - low-final revise 17 numeric（原 15~75，lt80）+ 1 refurbishment（39395 耀日雷旋臂铠 原40 poor=true）；
  - fighter-gunner revise 25 numeric（原 80~95，ge80）+ 1 consumer-repair（104000594 逆转大师 原95，带 original_feature_evidence 与 preserves_original_mechanism=true）。
- 待合 65 根每条 replace 的 before 在现役源中唯一命中（0 处非唯一 / 0 处缺失），append 无已存在冲突。
  epic-design-fighter-gunner-originals 的 3 份私有 APD 940162/940163/940164 未与 MAIN 现有 45 份冲突。

## 已确认还必须处理的玩家文案两项

1. 102020036 / 102020503《百鬼冤灵之咒》final_description 与 after 文案里带 `fighter技能效果持续6秒，at fighter技能效果持续7秒`：
   fighter = 女格斗家、at fighter = 男格斗家。这是技术 job token，玩家正文不可保留职业内部标识，
   改为按实际效果写"女格斗家 6 秒 / 男格斗家 7 秒"。
2. 104000541《金色闪光》853 → 940164 两处引用（EQU 的 [appendage] 与 [add absolute damage with check count appendage]），
   以及解释文案 9/7/5 → 3/2/1，已在该 aux 的 before/after 中正确落地，待合入后回读确认。

## 下一步执行顺序（不等批准，直接做）

1. 合 65 入 MAIN（脚本原子合并 + 逐条回读），同时改百鬼玩家称谓。
2. 五件 hold 分段回修（30011/31436/104030143/27154/27593）。
3. 六件已合反例修正（27716/31690/31709/32038/35353/35355）。
4. 低技能续 48、低对象续 26、NoMore、Sonic 收口。
5. 55→最终活动 spec 原分段终审 → 通道整份生成 → header → 正式 build。
6. 三工具提案 → 统一应用 → 合并清单 → 显式打包 → typed 回读。
7. 部署 + server-only 重载 + Git 精确提交与条件 tree 发布。

本文件持续更新，便于原聊天读取。

## 已完成（第一阶段，真实落地）

### 1. 武器 aux 65 根已合入 MAIN
脚本 `dsh_merge_aux.py`（本目录）：把 epic-design-low-final.json(35) 与 epic-design-fighter-gunner-originals.json(30)
原子并入 `epic-design-weapons.json`，35+30 全部命中、0 冲突、0 路径不符、0 非法 verdict；
新增私有 APD 940162/940163/940164（与既有 45 份无 ID/路径/撤回冲突）。
**合前逐根自检**：scope 门全过（low-final 17 numeric + 1 refurbishment(39395 原40 poor=true)；fg 25 numeric + 1 consumer-repair(104000594)），
每条 replace 的 before 在现役源唯一命中。
**玩家文案修正**：102020036/102020503《百鬼冤灵之咒》的 fighter/at fighter 技术标识改为"女格斗家/男格斗家"，
final_description 与 before/after 共 6 处。
合并后武器：2195 = keep 1122 / revise 994 / dependency 79。

### 2. Sonic 31170 资源阻断已按最小共享 ATK 路线解决
读实际链：rev_31170 → 48684(SonicCrash_ready.obj) → Action/Sonic_ready.act 在 frame0/1/2 以 125/250/375 生成 48212(SonicCrash2.obj)
→ attack info = PassiveObject/EquipmentPassiveObject/AttackInfo/jump_attack2_0.atk。
私有方案的 ACT 克隆仍以 `[CREATE PASSIVEOBJECT] INDEX 48212` 生成共享波体，私有 wave.obj 根本不会被创建，
故 109990102/103 无法兑现"400"。**整组私有资源撤回**（写入 withdrawn_documents 留证），
改走：保原 48684/48212/factory/ratio/weapon-apply，只加一条 `jump_attack2_0.atk` 的 absolute damage 70000→400，
via 链与理由进 extra_targets。main.resources 现只剩 weapon.snowwolf.avalanche。

### 3. NoMore 501000013 用途裁定（非战斗事件物）
实测源：全职业空 LLA、无基础三攻/力智/技能/if/对象，只有 `[anti evil] 634`、事件强化不毁说明、
flavor `[事件] 冒险家的眼泪` → 判 event-only-non-combat，verdict 改 keep、changes 清空、
写 purpose_adjudication（普通随机 exclude，保定义/存档/专属发放），不给 unknown 编 50% 本体。

### 4. 首饰唯一 scope 违规已修（100301229 先知者的预言）
工具报 `numeric-topology-changed`。原因：该件 basic explain 在现役源是客户端字符串表引用
`{S08}<3::basic_explain_100301229>`（全库 1501 处同型，属于客户端字符串表，不在本任务写入范围），
候选却把它换成字面文本 → 拓扑改变。
处置：复用同族 100301467 的同一组 30 条单行原数值调整，重放到 100301229 自己源上，
字符串表引用原样保留；`numeric_shape` 相等已验证，`before` 与现役源逐字一致。
另 100312836/100322715 两件"keep 但带 changes"（实为空 basic explain 的展示修复）改判 revise/numeric 并写 scope basis。

### 5. 三工具提案已跑通（未 apply）
`decisions keep=2466 revise=2538 dependency=79 missing=0`；changes replace=10863 / append_block=230；
planned paths=2505。apply_gate 现只剩一条：**epic-design-weapons.json status=None**。

## 在途
- low-skills-48（48 根低技能武器）、low-objects-26（26 根低对象武器）、segment-fixes-11（11 根分段回修）三个作者并行；
  全部要求输出 ready aux + 逐根自检，禁止整技 SBR 通道复活。

## 第二阶段（同日晚续）：整技通道全撤、目录对齐、NoMore 落地（22:41）

### 1. 19 根曾持整技 SBR 的根全部按"现役真实载荷"重置
逐根用 SKL tooltip 属性表（`_dsh_propmap2.txt` / `_dsh_cols2.txt`：`[level] N` 是 level-info 第 N 列、
`[static] N` 是 static-data 表，两者不同桌）核对后判定：
- 原先候选把这些根的原生 `[skill data up]` 整块删掉再改玩家文本，实际是**隐藏数据里仍有效的效果**，方向错误。
- 现役源从未被写过（只有提案），所以"删除原生块"的 before 只是提案文本，不是真实前值。
处置：18 根改判 **keep**（不改任何源，`final_description` 逐字等于现役 `[basic explain]`），
仅 29098 千莲护元保留 **revise/refurbishment**（原50级、原只有 fighter/67 level1 +2、原说明的护花时间无载荷），
新增 `[fighter] 72 [level] 0 +
-10000`（= 重新盛开所需时间 -10 秒，tooltip 可证），保留原 +2。
14 个整技 `skill_channels` 全部移入 `withdrawn_partial_skill_channels`，MAIN 内 `skill_channels` 归零。

### 2. 三根空 `final_description` 修好，33405 的"清空玩家说明"撤回
- 33405 疯狂的鸭子：候选把 `[basic explain]` 改成空 `\`\``（原文是"物理攻击力 +68"），已撤掉该 change；
  只保留 add physical attack 42→61 的原数字调整，说明写成"物理攻击力 +68。\n攻击速度 +50%%"。
- 109010469 万古长夜、104030640 绝杀·无人生还：补写与现役源一致的说明
  （万古长夜：盗贼/暗星武器精通与终结之击 +2、弧光闪 +3、攻速 -8%%、物暴 +5%%；绝杀：物攻 +111、全属强 +35）。
  另全表扫描确认**没有**第二个"revise 根留空说明"或"把玩家说明清空"的情况。

### 3. 目录与主稿精确对齐
NoMore 501000013 判 event-only-non-combat 后：
- 主稿从 `roots[]` 移到 `excluded_roots[]`（带 `exclusion.kind/reason/evidence`）；
- 重新跑 `epic_catalog.py --merge-qualified`：5083/8455 → **5082/8454**，差量恰好只有 501000013，
  其余四片数量不变（鞋289／防具1118／首饰624／特殊857，武器 2194）；
- 三工具提案复核：`catalog_coverage entries=5082 design_roots=5082 matched=5082 unregistered=0`。

### 4. NoMore 沿正式 purge 真正落地（不是只加表）
`purge_restricted_drops.py --apply`（work = 任务区/.../purpose-nomore-apply）：
- `by_reason` 出现 `epic-purpose:event-only-non-combat: 1`；
- `removed_world=1`、`removed_featured_items=0`、`refilled_dungeons=[]`；
- 实读校验：`script/etc/localworldequipment.cos` 已无 501000013；`world_loot_data.h`、`browse_data.h` 已无该 ID；
  `local-drop-policy.json` excluded_equipment_ids 与 `pvf-drop-policy.json` excluded_loot_ids 均已含该 ID。
- 定义、存档、任务/盒子/指定发放不动（purge 只动掉落资格与预览）。

## 当前五份 MAIN 状态
| 片 | 根 | keep | revise | dependency | status |
|---|---:|---:|---:|---:|---|
| 鞋 | 289 | 137 | 152 | 0 | ready |
| 防具 | 1118 | 628 | 490 | 0 | ready |
| 武器 | 2194 | 1140 | 980 | 74 | 待收口 |
| 首饰 | 624 | 238 | 386 | 0 | ready |
| 特殊 | 857 | 339 | 518 | 0 | ready |

武器剩余 74 = 低技能续 48 + 低对象续 26，正在由两个作者按 Codex 口径(A) 收口。
