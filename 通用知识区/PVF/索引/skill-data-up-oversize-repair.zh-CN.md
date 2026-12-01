# Skill Data Up 越界失效与红字修正（115US 实测）

## 用途与边界

本专文记录 115US 客户端实测确认的 `[skill data up]` **结构性失效**判定与修正方法，
以及装备 tooltip「由于技能结构发生改变，不再适用特定技能专属的部分属性」红字的完整来源链。
历史修复与裁定见 `./知识区/归档/任务区文档原件_20261027/百科辞典文案与飘零图标_20261014/实现与交付.md` 第五至八节；归档记录不表示原过程工具与全部逐条产物均保留。
本专文只描述已实测的模型；运行时精确行为（越界 handler 的内存级处理）未反汇编闭合，按"安全跳过"处理。

## 一、索引语义模型（已实测）

`[skill data up]` 数据索引 = **目标数据数组的格子号**：

| 数据类型 token | 数组 | 空间 |
| --- | --- | --- |
| `[level]` | `[level info]` 的**列** | 首 token = 列数 cols；行数 =(总token−1)/cols 恒整数；`idx ≥ cols` 即越界 |
| `[static]` | `[static data]` 的**序号** | `idx ≥ 数据个数` 即越界 |
| `[skill attack data]` | `[damage info]` 轨道 | 现代标准写法 `[skill attack data] 0 % N` = 该技能攻击力 +N%（.apd 与 115 现代装备双源确认） |
| `[skill scale data]` | 技能大小/范围轨道 | `0` = 首轨道；例「自由律动 技能范围 +25%」 |
| `[cooltime]` / `[mp]` / `[casting time]` | 单值空间 | idx 恒 0 |

补充实测：

* 属性表有 **dungeon / pvp 双份**（`[dungeon]…[/dungeon]`、`[pvp]…[/pvp]`，或顶格块 = default）。
  同一 `idx` 可能在 dungeon 越界而在 pvp 合法（如无影脚 dungeon 5 列、pvp 15 列）。
  越界判定以 **dungeon 表**为主（PVE 语义）；pvp 域是否消费装备 SDU 未闭合。
* `.skl` 数据块三种版式：① `[dungeon]`+`[pvp]` 包裹；② 顶格（无包裹）= default；③ 外链 `[static and level data path] <100> <Name.etc>`（外链数据不计入 static/level 索引空间）。
* 行数校验恒等式（`(总token−1)/cols` 为整数）是识别"真实 cols"的可靠判据；多个因数可整除时以 property/tooltip 对位裁决。

## 二、旧语义还原工具（对新旧结构对照）

* `[level property]`（旧技能文件的设计语义表，90-CNC 版可见；115US 已并入 `[skill option tooltip]`）：
  `min max` + 字符串行（`\n` 分隔，每个 `<占位符>` 一条轨道）+ `flag idx coef` 三元组行。
  **flag：−1=level 空间、0=static 空间、−2=damage 空间、−9/正数=特殊轨道**。
  三元组的 `idx` 与数组格子号同一空间——可据此判"某死条目的旧语义"。
* `[skill option tooltip] [tooltip data]`：`<min> <max>` + 字符串 key + 重复 `<kind> <idx> <coef>`。
  **条目顺序 = 富文本 `<占位符>` 出现顺序**（线性对位，实测多组 100% 吻合）；
  kind 为 `damage`/`static`/`multihit count`/`hold chain score`/`level` 等，各自独立索引空间。

## 三、红字「由于技能结构发生改变，不再适用特定技能专属的部分属性」（115US EXE）

* 文案 id `101037722`；全 EXE 唯一引用在 tooltip 总装 `sub_1430CBD30` 内（`0x1430CC18A`）。
* 条件 = `sub_145A86890(176, 物品ID)`，即 **物品ID ∈ `Etc/EquipmentGrouping.etc` 第 176 组**（3170 件，最大组，跨职业/部位，含 67 个旧 5 位 ID）。
* 表装载 `sub_145A7D770`；两级 map `map<组, set<ID>>` 精确查找（`sub_14742BD70`）。
* 国服 115 同组逐 ID 零差异 = **原生设计**（原厂对旧装备的统一提示，非本端缺陷）。
* 删红字 = 从 `equipmentgrouping.etc` 删除该组整块（或换组号）；已实测部署（115US 293→292 组）。

## 四、修正判据（2026-10-14 用户裁定后的现行口径）

**核心问题只有一个：每条词条提升的 SKL 参数对不对、有没有随技能迭代失效。** 判据按技能与参数的存活状态分层：

1. **技能存活 + 参数表存在（缩水/重编号）→ 纠正参数序号**。
   把死条目重定向到当前正确的 idx。证据链优先级：
   ① `[tool AttackRate Level Data]` 的**首字段 = level 列号**（旧版文件常在轨道行下附韩文注释直接点名参数，
   如 TN-80 旧版 `2.…多段攻击力(%)` / `9.…射击攻击力(%)`，新版对应 `0`/`1` —— 序号重编号的直证）；
   ② 列值**形态族**对照（同族列同步增长，如 robotez8ex 两攻击列 ×6.54 同步、两个显示列单独走）；
   ③ 装备文案逐字核对（如「[缪斯之声]技能攻击力 +35%%」「[EZ-10反击者]攻击力 +10%」）。
   实测例：TN-80 {2,9}→{0,1}、无影脚 {6,13}→{1,3}（补全 5 条攻击轨道）、天启之光 11→7（Buff 时间→持续时间）。
2. **技能删除/合并 → 移除，或合并到存活后继技能**。
   **不得折算成 `[skill attack data] 0 % N` 充数**——用户裁定：技能消失后其真实等效值约为原值的 1/10，
   折算出的百分比与原文案数值不等价，是伪造。（`[at gunner] 54` 属删除、效果由 `[gunner] 54` 承载 → 移除；
   `[mage] 5-9` 并入 `[mage] 320` → 合并。）
3. **参数随改版消失且无对应 → 移除**（不伪造）。
4. **唯一允许 SAD 折算的情形**：技能**存活**、但其 `[level info]` 为空/无该轴参数，且**装备文案原文即
   「技能攻击力+N%」** → `[skill attack data] 0 % N`（N 取文案值）。实测例：冻心寒猎（117000082）文案
   「[缪斯之声]技能攻击力 +35%%」、缪斯之声 level info 为空 → `[skill attack data] 0 % 35`。
5. **「技能强化」类**（无具体数值、量纲混杂）只删不折算——避免编造效果。

### 实测结构补充（2026-10-14）

* **缺闭合的 `[level info]`**：`skill/priest/holymace.skl` 全库唯一（US 与国服同源，紧邻 `[/dungeon]` 收束）。
  解析器应把 `[/dungeon]`/`[/pvp]` 也作为 level info 的收束边界，否则整段被记 `NO-LEVELINFO`（假异常）。
  实解析 cols=8、30 行；其 5 条装备词条 `[level] 1` 全部有效保留。
* **空 `[skill data up]` 段的正规形态 = 零 token**（`[skill data up]` 紧邻 `[/skill data up]`，同 `[static data]` 惯例）。
  源文本里留空行会被编译器编码为**一个空 S6 字符串 token**（回读显示为 `` ` `` 一行）——不要留空行。
* 参数（level）增加率类的 `%` 运算：对轨道源参数即「轨道伤害 +N%」；`+` 运算为常量增量（如时间 `+ -9200` ms）。

## 五、验证要求（写回 PVF 前）

* 修正前后 **token 级 diff**（逐 7 元组增删清单）；
* **全死审核**：按 `(job, sid, dtype)` 统计活/死，确认无「全死未补」遗漏；
* batch-write 后**逐条回读**（字节级一致）+ 未编辑组抽样一致；
* token 类型抽查（`batch-json-records`）：`[skill data up]`/`[/skill data up]` = type3，值 token = type6，数字 = type0；
* 不触碰同文件其他块（一 `.equ` 可含多个 `[skill data up]` 块，逐块处理）。
