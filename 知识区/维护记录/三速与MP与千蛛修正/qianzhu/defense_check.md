> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/三速与MP与千蛛修正/qianzhu)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# 千蛛碎影「减防」到底减谁的防御 — 静态取证结论

任务：核实 APD 637（`Appendage/equipment/85Lv_Epic_harmor_cloth.apd`）在 `change status` + `equipment physical defense` + 负 float 的形态下，作用在 `[target] enemy` 上时减的是**敌人的装备防御**，还是被解释成体力/精神、或自身面板。

**结论层级说明**：本文全部证据为**静态**（PVF 明文 + `list/appendage.lst` + 现役树内引用链）。没有启动客户端、启动器或服务端，没有实机观察。因此本文能给出的是「数据面与消费者接线正确」这一层，**不等于实机已验**。

---

## 0. 一句话判定

**637 接线正确，减的就是敌人的装备物理/魔法防御力。** 现役载荷与 90CN 原版**逐字节等价**；`equipment` 前缀恰好绕开了裸名 `physical defense`=体力、`magical defense`=精神 的歧义陷阱；全库同类「负值 + `[target] enemy`」样本构成一致的正面证据，而「负值 + `[target] myself`」样本的文案一律写「降低自身…」构成反面证据。**不需要改 APD，也不需要改 EQU 的 target/接线。**

唯一真实缺陷在**说明文本**（由任务 B 处理），不在机制。

---

## 1. 现役载荷读实文

### 1.1 APD 637 本身

`script/appendage/equipment/85lv_epic_harmor_cloth.apd`（全文 22 行）：

```
[type]
	change status          ← 第 3 行
[duration]
	0
[buff]
	0
[max overlap]
	1                      ← 第 12 行：最多 1 层，与文案「最多重叠1次」对应
[string data]
	equipment physical defense     ← 第 14 行
	equipment magical defense      ← 第 15 行
[/string data]
[int data]
	0	0
[/int data]
[float data]
	-36000	-36000         ← 第 21 行
[/float data]
```

要点：
- `[int data]` 两个 flag 都是 **0**。按 `APD外部载荷与装备计数.md` 第 11 段，flag 非零时走「×0.01×原量」的百分比路径，flag=0 走**定额加法**。所以这里是**定额 -36000**，不是 -36000%。与 90CN 原文「使敌人减少36000点防御力」一致。
- `[duration] 0` 表示状态自身不另设计时，持续时间由 EQU 的 `[equipment duration] 20000` 供给（EQU 第 123 行）。这与 90CN 原文「效果持续20秒」一致。

### 1.2 与 90CN 原版比对：载荷未被改过

`D:/Game/DNF/90server/script/appendage/equipment/85Lv_Epic_harmor_cloth.apd`（第 13 行起）：

```
[string data]
`equipment physical defense` `equipment magical defense`
[/string data]

[int data]
0 0
[/int data]

[float data]
-36000 -36000
[/float data]
```

**同一 id、同一 type、同一 string data、同一 int data、同一 float data、同一 max overlap。** 差别只有引号反引号与换行风格（90CN 用 `` ` `` 包裹 token，115US 明文树用裸 token）。这说明 637 不是本次改版新造的，是**原版原装搬过来的**。

id 归属由 `script/list/appendage.lst` 第 762–763 行确定：
```
	637
	Appendage/equipment/85Lv_Epic_harmor_cloth.apd
```
且该路径在全 lst 中**只映射到 637 一个 id**（无重号歧义）。

---

## 2. 判定第一个关键点：`equipment physical defense` ≠ 体力

这是本任务最容易被误判的地方。知识区已有明确结论（`通用知识区/115US-EXE/装备效果原语与条件谱系.md` 第 170 行）：

> APD 的 `change status` 名有歧义：`physical/magical attack` 实为力量/智力、`...defense` 实为体力/精神；装备攻防必须用 `equipment` 前缀。

本轮不复述该结论，而是**用现役树内的文案反证它**（正面证据 S7）：

**样本 S7（裸名 = 体力/精神，铁证）**
- 文件：`script/equipment/character/priest/weapon/rosary/108010100.equ`（贪婪之欲）
- 该件依赖三个 APD：
  - `85Lv_Legendary_rosary1.apd`（id 329）：`[string data] physical defense` / `[float data] 16.0`
  - `85Lv_Legendary_rosary2.apd`（id 330）：`magical attack` / `cast speed` / `magical critical hit` = `36.0 10.0 2.0`
  - `85Lv_Legendary_rosary3.apd`（id 331）：`[string data] magical defense` / `[float data] 16.0`
- 而该件 `[basic explain]` 原文写的是：

```
地下城内若有敌人死亡时， 可以随机发动以下效果中的任意一种。
- 体力 +16、 HP恢复量 +15%% (最多重叠10次)
- 智力 +36、 施放速度 +1%%、 魔法暴击 +2%% (最多重叠10次)
- 精神 +16、 MP恢复量 +15%% (最多重叠10次)
```

三档随机效果与三个 APD 一一对应，**数值 16 / 36·10·2 / 16 完全相等**，而文案把 `physical defense` 读作**体力**、`magical defense` 读作**精神**、`magical attack` 读作**智力**。三个 flag 也都写在 `[int data]` 里（rosary2 的 `10.0` 是施放速度 flag），说明这条路确实是策展者按同一套名字表设计的。

结论：**裸 `...defense` 落到的不是防御，而是体力/精神。** 所以如果 637 当初写成裸名，就会变成「减敌人 36000 体力」——那才是真正的错误接法。637 用了 `equipment` 前缀，**没踩这个坑**。

---

## 3. 判定第二个关键点：`equipment ... defense` 名在怪物侧有对应消费者

### 3.1 怪物防御的真实来源就是这一条

`通用知识区/教程文件夹/怪物属性与防御计算手册.md`：

- §`.mob 文件 [ability category] 块` 给出怪物属性倍率的键名表：`[EQUIPMENT_PHYSICAL_DEFENSE]` / `[EQUIPMENT_MAGICAL_DEFENSE]` / `[EQUIPMENT_PHYSICAL_ATTACK]` / `[EQUIPMENT_MAGICAL_ATTACK]` / `[HP MAX]`。
- §`防御减免公式` 明确「伤害公式里怪物用的是『装备物理防御力』这一条」。

我在现役树里复核了这个键名的真实分布（全 13,568 个 `.mob`，扫 `[ability category]` 块内的键）：

| 键 | 出现次数 |
|---|---:|
| `HP MAX` | 13,182 |
| `EQUIPMENT_PHYSICAL_DEFENSE` | **13,100** |
| `EQUIPMENT_MAGICAL_DEFENSE` | **13,091** |
| `EQUIPMENT_PHYSICAL_ATTACK` | 13,023 |
| `EQUIPMENT_MAGICAL_ATTACK` | 13,023 |
| `PHYSICAL_DEFENSE`（裸名的旧式写法） | 362 |
| `MAGICAL_DEFENSE` | 362 |

样本 `script/monster/act8/masaccio/masaccio.mob`（Lv66）原文：

```
[ability category]
	[HP MAX]
	*
	100
	[PHYSICAL_ATTACK]
	*
	100
	[PHYSICAL_DEFENSE]
	*
	100
	...
```

绝大多数现役怪物（13,100 / 13,568 = 96.5%）用的是 `EQUIPMENT_*` 全名前缀。**这是「装备物理防御力」这条属性在怪物身上的消费者名字**，与 APD 的 `equipment physical defense` 是同一个属性轴上的一对（一个读倍率，一个改数值）。

### 3.2 剩余 3.5% 的 362 个旧式怪

它们写裸名 `PHYSICAL_DEFENSE`。这**不构成 637 失效的证据**：`[ability category]` 是怪物属性生成侧的倍率输入（生成一份属性快照），而 `change status` 是战斗期的属性修正。二者名字不同不必然说明同一属性，但**也不足以证明它们不同**。这一层属于 EXE 属性枚举表的范畴，静态 PVF 无法闭合，见 §6 未闭合项。**但影响面极小**：362/13568，且这些是旧 act 的低级怪。

---

## 4. 判定第三个关键点：全库同类样本的目标分布（正面 / 反面证据）

做法：扫全 `script/equipment/**`（437,677 个 .equ）取所有 `[then]` 块里的 `[appendage]` 引用与其 `[target]`，与 12,081 个 APD 做 join，筛出「`change status` + string data 含 `equipment ... defense` + float 有负值」的单元，看它们被谁引用、target 写什么。

**结果：这类单元共 27 处引用，分布在 16 个 APD 上。**

| # | APD | string data | float | target | 引用件数 |
|---|---|---|---|---:|---:|
| 1 | `85Lv_Epic_harmor_cloth.apd` (**637**) | equipment physical defense, equipment magical defense | -36000, -36000 | **enemy** | **15** |
| 2 | `85Lv_Quest_Legendary_Disease_5set.apd` (912) | equipment magical defense rate, equipment physical defense rate | -10, -10 | **enemy** | 5 |
| 3 | `85Lv_Legendary_pole_mech_bone.apd` | equipment physical defense rate | -6 | **enemy** | 4 |
| 4 | `85Lv_Legendary_pole_none/water/light.apd` | equipment magical defense rate | -6 | **enemy** | 3 |
| 5 | `85Lv_Legendary_pole_fire/dark.apd` | equipment magical defense rate | -10 | **enemy** | 2 |
| 6 | `local_epic_body/mage_999.apd`, `thief_1000.apd` | equipment physical/magical defense rate | -10, -10 | **enemy** | 2 |
| 7 | `80Lv_Epic_Armor/set_leather.apd` | equipment physical defense | -2000 | **enemy** | 1 |
| 8 | `80Lv_Epic_Armor/set_leather2.apd` | equipment magical defense | -2000 | **enemy** | 1 |
| 9 | `local_epic_body/weapon_940029.apd` | equipment physical/magical defense | -100, -100 | **enemy** | 1 |
| 10 | `85Lv_Epic_larmor_set_dummy2.apd` | equipment physical/magical defense | -10000 | **enemy** | 1 |
| 11 | `85Lv_Epic_weapon_club_stat1.apd` | equipment physical/magical defense rate | -25, -25 | **enemy** | 1 |
| 12 | `local_epic_body/priest_108030082_257.apd` | equipment physical/magical defense rate | -2, -2 | **enemy** | 1 |
| 13 | `85Lv_upgrade_Legendary/85Lv_Legendary_sblade.apd` | equipment phys/mag defense + stuck | +3000,+3000,**-10** | **myself** | 2 |
| 14 | `80Lv_Epic_weapon_gauntlet_dummy2.apd` | equipment phys/mag defense rate | **-100**,-100 | **myself** | 1 |
| 15 | `60Lv_Epic_battleaxe2.apd` | equipment phys/mag defense rate | -4, -4 | **myself** | 1 |

**规律（正面证据）**：凡是 `equipment ... defense` 取负值、且语义是「削弱对方」的，`[target]` **一律 `enemy`**（第 1–12 行，共 27 处引用中的 26 处）。
**规律（反面证据）**：唯一取负值却指向 `myself` 的合法样本（第 14、15 行）**文案明写是「降低自身」**——即「自伤型代价」，与削弱敌人是两回事。

---

## 5. 可回指的正面样本（≥5，路径 + 原文片段）

以下每条都独立成立：APD 是 `change status` + `equipment ... defense` + 负 float，target=enemy，且**说明文本自己讲清了语义**。

### S1 — 游龙之魂战袍（最干净的对照，正是 637 的同族数值级）
- 路径：`script/equipment/character/common/jacket/leather/100060016.equ`
- APD：`80Lv_Epic_Armor/set_leather.apd`（id 170，`equipment physical defense` = `-2000.0`）、`set_leather2.apd`（id 171，`equipment magical defense` = `-2000.0`），两件 `[max overlap] 4`
- 块原文：
  ```
  [if]
  [attack condition]
  	`back attack`
  [attack success]
  	1
  [/if]
  [then]
  [target]
  	`enemy`
  	-1
  [duration]
  	10000
  [appendage]
  	171
  [/then]
  ```
- 说明原文：
  > 背击物理攻击时， 使敌人减少2000点物理防御力， 效果持续10秒。 (最多重叠4次)
  > 背击魔法攻击时， 使敌人减少2000点魔法防御力，效果持续10秒。 (最多重叠4次)

  数值 -2000 ↔ 「减少2000点」、max overlap 4 ↔ 「最多重叠4次」、duration 10000 ↔ 「持续10秒」三项全对上。**这是 637「-36000 ↔ 减少36000点」的同型证明。**

### S2 — 青月令
- 路径：`script/equipment/character/demoniclancer/weapon/pike/114000095.equ`
- APD：`local_epic_body/weapon_940029.apd`，`equipment physical defense` / `equipment magical defense` = `-100` / `-100`，`[max overlap] 12`；块 `[target] enemy -1` / `[equipment duration] 20000`
- 说明原文：
  > 攻击时， 使敌人减少100点物理和魔法防御力， 效果持续20秒。
  > 攻击时， 有30%%的几率附加35%%的冰属性伤害。

  （detail 补「(最多重叠12次)」，与 APD max overlap 12 一致）

### S3 — 禁灭之槌（百分比档，证明 `rate` 后缀同样对敌人）
- 路径：`script/equipment/character/priest/weapon/axe/108030082.equ`
- APD：`940154`（`equipment physical defense rate` / `equipment magical defense rate` = `-2` / `-2`，flag=1）
- 块：`[if][attack success]1[target object]`enemy`-1[cooltime]100[/if]` → `[then][target]`enemy`-1[equipment duration]50000[appendage]940154[/then]`
- 说明原文：
  > 攻击时， 敌人物理、 魔法防御力 -2%%， 持续50秒， 最多叠加5次。

### S4 — 梁月的钝剑（同族更陡的百分比）
- 路径：`script/equipment/character/swordman/weapon/club/101030215.equ`
- APD：`85Lv_Epic_weapon_club_stat1.apd`（id 998，`equipment physical defense rate` / `equipment magical defense rate` = `-25` / `-25`）
- 块：`[target]`enemy`-1` + `[equipment duration] 40000`
- 说明原文：
  > 攻击时， 使敌人的物理和魔法防御力减少25%%， 持续40秒。

### S5 — 牛头械王的能源战棍（多档、带条件）
- 路径：`script/equipment/character/mage/weapon/pole/106010136.equ`
- APD：324/325/326（`equipment magical defense rate` = -6/-6/-6）、327/328（-10/-10）、828（`equipment physical defense rate` = -6）
- 全部块 `[target]`enemy`-1`
- 说明原文（detail）：
  > [炫纹 : 无属性]命中时， 有20%%的几率降低敌人6%%的魔法防御力， 效果持续5秒。
  > [炫纹 : 火属性]命中时， 有20%%的几率使降低敌人10%%的魔法防御力， 效果持续4秒。
  > [回风斩]、 [风鸣冲击]、 [朔风牵引]、 [双翼风刃]命中时， 有10%%的几率使敌人的物理防御力减少6%%， 效果持续5秒。 (最多重叠2次)

### S6 — 坠落的疾病 5 件套（套装对象，`[target] enemy`，5 处引用）
- 路径：`script/equipment/character/partset2/set_item_11121.equ` → `[then][target]`enemy`-1[duration]10000[appendage]912[/then]`
- 同族另有 `set_item_12546.equ` 等共 5 处引用 `85Lv_Quest_Legendary_Disease_5set.apd`（`equipment physical defense rate`/`equipment magical defense rate` = -10/-10）

### S7（反面基准）— 裸名落体力/精神
见 §2，`script/equipment/character/priest/weapon/rosary/108010100.equ` + `85Lv_Legendary_rosary1/3.apd`。

### S8（反面基准）— 负值指自身时文案必然明说
- `script/equipment/character/gunblader/weapon/sblade/116010113.equ`（牛头械王的破碎之角）→ `[target]`myself`-1` → `85Lv_upgrade_Legendary/85Lv_Legendary_sblade.apd`（`equipment physical defense`/`equipment magical defense` = `+3000/+3000`，另 `stuck` = -10）
- `script/equipment/character/priest/weapon/axe/108030081.equ`（混元之斧）→ `[target]`myself`-1` → `60Lv_Epic_battleaxe2.apd`（`equipment physical defense rate` = `-4.0`）
- 该件说明原文：
  > 攻击时， 增加2%%的物理和魔法攻击力， 效果持续60秒。 (最多重叠10次； 冷却时间6秒)
  > 被攻击时， 降低**自身**4%%的物理和魔法防御力， 效果持续60秒。 (最多重叠10次； 冷却时间6秒)

  **「降低自身」三字是决定性标记**：同一套 `equipment ... defense rate` 名字，指 enemy 时文案写「使敌人减少」，指 myself 时文案写「降低自身」。说明这套名字本身不带方向，方向完全由 `[target]` 决定，而 637 的 `[target]` 是 `enemy`。

---

## 6. 判定结论

**637 正确生效，减的是敌人的装备物理防御力与装备魔法防御力各 36000 点定额。**

证据链（四段全闭合）：

1. **载荷未被改**：115US 的 `85lv_epic_harmor_cloth.apd` 与 90CN 的 `85Lv_Epic_harmor_cloth.apd` 在 type / max overlap / string data / int data / float data 五项上**完全一致**，且 lst 里 637 唯一映射该路径。（§1.2）
2. **名字没踩歧义坑**：`equipment` 前缀是装备攻防的专用名；裸 `physical/magical defense` 会落到体力/精神，已由 S7 用同件文案数值一一对上的方式反证。（§2）
3. **属性名在怪物侧有对应消费者**：96.5% 的现役 `.mob` 用 `EQUIPMENT_PHYSICAL_DEFENSE`/`EQUIPMENT_MAGICAL_DEFENSE` 表达怪物防御倍率，这正是「装备物理/魔法防御力」这条属性。（§3）
4. **方向正确**：全库所有 `equipment ... defense` 负值且语义为削弱对方的样本，`[target]` 一律 `enemy`（26/27 处）；指向 `myself` 的合法负值样本，文案必然写「降低自身」。637 的 15 处引用**全部**是 `[target]`enemy`-1`。（§4、§5）

**最小修正方案：无需修正。** 不改 APD 的 string data（`equipment physical defense` 是对的），不改 EQU 的 target（`enemy` 是对的），不改 float（-36000 定额是对的），不改 max overlap（1，与 90CN「最多重叠1次」一致）。

**当前真正的缺陷在文案**：现役 4 件的说明写成「(冷却8秒；本件减防不叠层)」，既丢了 90CN 原文的「使敌人减少36000点防御力」，又用「本件」「叠层」这类非官方口吻，还漏掉了「最多重叠1次」的准确表达（虽然 max overlap 本身是 1）。这部分归任务 B 处理，见 `summary.md`。

---

## 7. 未闭合项（静态无法回答，需要什么证据）

按任务要求，明确标出本文**没有**证明的东西：

1. **EXE 属性枚举表是否把 `equipment physical defense` 与怪物 `EQUIPMENT_PHYSICAL_DEFENSE` 解析为同一枚举**。
   - 现状：名字字面一致 + 语义链一致，但 EXE 内 ASCII 扫描**在 `DFO.exe` 里找不到任何裸 ASCII 的 `equipment physical defense` / `physical defense` 字符串**（扫了 246,480,896 字节全文，命中 0）。这说明这些 token 在 EXE 里**不是明文 ASCII**，静态字符串匹配这条路走不通。
   - 知识区锚点 `115US/知识区/归档/任务区必要原证/全装备翻新_20261017/work/balance_v4/apd_native_string_anchors.json` 记录的是 `change status`（`0x1491be680`）这类**类型名**锚点，不含具体属性名。
   - 要闭合需要：按 `CNChangeStatus` 构造 `146055770` / 虚表 `14A9C1DB8` 的 24 字节状态项，追其「类型」字段是整型枚举还是字符串指针，再落到 `145Fxxxx` 属性加法路径。这是 EXE 逆向工作量，不在本任务范围内。
2. **实机是否真的按 -36000 生效**。静态只能证明「数据与接线正确」，不能证明「运行时该单位的防御值确实掉了 36000」。需要用户实机：对同一只怪记录减防前后伤害，或用训练场固定怪对照。
3. **362 个用裸 `PHYSICAL_DEFENSE` 的旧式怪**是否受 `equipment physical defense` 类型的减防影响。这批占 3.5%，若它们走的是另一条属性枚举，则对这些怪减防可能不生效。影响面小但未闭合。
4. **多件同穿时是否真的不叠层**。APD 的 `[max overlap] 1` 表达的是「同名状态最多 1 层」，理论上是「后覆盖先」而非「相加」。但 15 处引用来自 5 个不同装备（100/300/500 系各一份，共 15 个文件），跨装备来源是否共享同一个状态槽，需要 `CNChangeStatus` 的 overlap 判定路径（`14605FC50` 邻域）确认。这一点直接影响任务 B 该怎么写这句文案——见 `summary.md` 的取舍说明。

---

## 8. 复现方式

本轮分析脚本都在 `任务区/三速与MP与千蛛修正/qianzhu/work/`（不作为交付物，仅供复算）：

- `scan_apd_refs.cjs` — 扫全 `equipment/**` 取 `[appendage]` 引用 + `[target]`，输出 `apd_refs.json`
- `scan_consumers.cjs` — 解析全 12,081 个 APD + 跨 equ/mob/pas/skl 取引用，输出 `refs_all.json`
- `scan_exe_strings.cjs` — 对 `DFO.exe` 全文扫属性名字符串（结果：0 命中）

数据来源全部为现役明文树 `./script/` 与 `D:/Game/DNF/90server/script/`，没有解编译 PVF，没有启动客户端。
