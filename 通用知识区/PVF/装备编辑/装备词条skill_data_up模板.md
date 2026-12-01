# 装备词条 skill data up 模板

## 文档用途

记录目标 PVF 中，装备 `.equ` 通过 `[skill data up]` 实现常见伤害词条的写法。

本文记录的是“效果与模板的对应关系”。数值只作为样本参考；实际写入时按设计目标换算。

## 关键原则

1. 不要只看字段名机械套用。装备词条应先确定目标效果，再选对应模板。
2. `[skill data up]` 一行通常是 7 列：职业 token、技能 ID、作用域 token、数据类型 token、数据索引、运算符、数值。
3. 当前装备全职业通用样本常使用职业 token `` `[all]` ``。
4. `169` 和 `254` 在当前 PVF 中都可作为装备伤害词条的数据通道使用；不要把它们当普通职业主动技能理解。
5. 说明文本如 `[basic explain]`、`[explain]`、`[parameter basic explain]` 只负责显示，不证明效果；效果以同块 `[skill data up]` 为准。

## 已确认模板

### 额外黄字 / 伤害额外提高

效果文本常见写法：

```txt
攻击时， 额外增加19%%的伤害增加量。
伤害额外提高18%%
```

对应模板：

```txt
[skill data up]
	`[all]`	169	`[dungeon type]`	`[level]`	1	`+`	190
[/skill data up]
```

样本：

| 文件 | 文本 | 模板 |
|---|---|---|
| `equipment/character/ancient/hell/3001266.equ` | `攻击时， 额外增加19%%的伤害增加量。` | `` `[all]` 169 `[dungeon type]` `[level]` 1 `+` 190 `` |
| `equipment/character/common/amulet/100310790.equ` | `伤害额外提高18%%` | `` `[all]` 169 `[dungeon type]` `[level]` 1 `+` 180 `` |

数值关系：样本中 `190` 对应 `19%`，`180` 对应 `18%`。写 18% 可用 `180`，写 19% 可用 `190`。

### 会冲突的黄字 / 普通伤害提升

效果含义：会与同类黄字冲突的伤害提升，不是额外黄字。

用户确认模板：

```txt
[if]
	[event attack success]
		1
[/if]

[then]
	[target]
		`enemy`	-1
	[increase damage]
		`%`	15
[/then]
```

说明：`[increase damage] `%` 15` 表示会冲突的黄字 15%。不要把它当作 `169 [level] 1` 的额外黄字。

### 额外爆伤 / 暴击时额外增加伤害

效果文本常见写法：

```txt
暴击时， 额外增加10%%的伤害增加量。
```

对应模板：

```txt
[skill data up]
	`[all]`	254	`[dungeon type]`	`[level]`	27	`+`	20
	`[all]`	254	`[dungeon type]`	`[level]`	28	`+`	20
[/skill data up]
```

用户确认的换算逻辑：暴击时对应两种暴击造成的伤害字段；若额外爆伤文本为 `19%`，则两行写 `38`，即 `19 → 38`。

样本：

| 文件 | 文本 | 模板 |
|---|---|---|
| `equipment/character/common/title/100332118.equ` | `暴击时， 额外增加10%%的伤害增加量。` | `` `[all]` 254 `[dungeon type]` `[level]` 27 `+` 20 `` 与 `` `[all]` 254 `[dungeon type]` `[level]` 28 `+` 20 `` |

### 会冲突的暴击伤害

效果含义：会与同类暴击伤害冲突的普通暴击伤害，不是额外爆伤。

用户确认模板：

```txt
[if]
	[event attack success]
		1
[/if]

[then]
	[target]
		`enemy`	-1
	[increase critical damage]
		`%`	30
[/then]
```

说明：`[increase critical damage] `%` 30` 表示会冲突的暴击伤害 30%。不要把它当作 `254 [level] 27/28` 的额外爆伤。

### 技能攻击力

效果文本常见写法：

```txt
技能攻击力 +10%%
```

对应模板：

```txt
[skill data up]
	`[all]`	169	`[dungeon type]`	`[level]`	0	`+`	100
[/skill data up]
```

样本：

| 文件 | 文本 | 模板 |
|---|---|---|
| `equipment/character/common/title/100332118.equ` | `技能攻击力 +10%%` | `` `[all]` 169 `[dungeon type]` `[level]` 0 `+` 100 `` |

数值关系：用户确认 `100` 对应 `10%`。

### 最终伤害

效果文本常见写法：

```txt
最终伤害 +5%%
```

对应模板：

```txt
[skill data up]
	`[all]`	169	`[dungeon type]`	`[level]`	3	`+`	50
[/skill data up]
```

样本：

| 文件 | 文本 | 模板 |
|---|---|---|
| `equipment/character/common/amulet/100300732.equ` | `最终伤害 +5%%` | `` `[all]` 169 `[dungeon type]` `[level]` 3 `+` 50 `` |

数值关系：样本中 `50` 对应 `5%`。

### 附加伤害：不要与额外黄字混淆

效果文本：

```txt
附加35%%的伤害。
```

当前样本写法：

```txt
[skill data up]
	`[all]`	169	`[dungeon type]`	`[static]`	5	`+`	35
[/skill data up]
```

样本：

| 文件 | 文本 | 模板 |
|---|---|---|
| `equipment/character/common/magicstone/100350577.equ` | `附加35%%的伤害。` | `` `[all]` 169 `[dungeon type]` `[static]` 5 `+` 35 `` |

该模板是附加伤害，不是额外黄字；不能用于替代 `169 [level] 1`。

用户补充确认：

```txt
[skill data up]
	`[all]`	169	`[dungeon type]`	`[static]`	5	`+`	25
[/skill data up]
```

表示附加伤害 `25%`。

### 属性附加伤害

效果含义：指定属性的附加伤害。例如水属性附加伤害 10%。

用户确认模板：

```txt
[if]
	[attack success]
		1
[/if]

[then]
	[target]
		`enemy`	-1
	[add absolute damage]
		`water`
		`%`	10
[/then]
```

说明：`[add absolute damage] water % 10` 表示水属性附加伤害 `10%`。属性 token 按目标属性替换，例如 `water` 表示水属性。

### 百分比三攻

效果文本常见写法：

```txt
物理、 魔法、 独立攻击力 +X%%
```

用户确认模板：对每个职业写 `254 [level] 8/9/10/11` 四行。示例值 `5` 表示百分比三攻 `5%`。

```txt
[skill data up]
	`[swordman]`	254	`[dungeon type]`	`[level]`	8	`+`	5
	`[swordman]`	254	`[dungeon type]`	`[level]`	9	`+`	5
	`[swordman]`	254	`[dungeon type]`	`[level]`	10	`+`	5
	`[swordman]`	254	`[dungeon type]`	`[level]`	11	`+`	5
	...其余职业同样写 8/9/10/11 四个 level...
[/skill data up]
```

完整职业组按当前模板包括：`[swordman]`、`[fighter]`、`[gunner]`、`[mage]`、`[priest]`、`[at gunner]`、`[thief]`、`[at fighter]`、`[at mage]`、`[demonic swordman]`、`[creator mage]`。

### 百分比力智

效果文本常见写法：

```txt
力量、 智力 +X%%
```

用户确认模板：对每个职业写 `254 [level] 0/1` 两行。示例值 `20` 表示百分比力智 `20%`。

```txt
[skill data up]
	`[swordman]`	254	`[dungeon type]`	`[level]`	0	`+`	20
	`[swordman]`	254	`[dungeon type]`	`[level]`	1	`+`	20
	...其余职业同样写 0/1 两个 level...
[/skill data up]
```

完整职业组按当前模板包括：`[swordman]`、`[fighter]`、`[gunner]`、`[mage]`、`[priest]`、`[at gunner]`、`[thief]`、`[at fighter]`、`[at mage]`、`[demonic swordman]`、`[creator mage]`。

### 减少所有冷却时间

效果文本常见写法：

```txt
所有技能冷却时间 -X%%
```

用户确认模板：对每个职业写 `254 [level] 26` 一行，数值为负数。示例 `-15` 表示减少所有冷却时间 `15%`。

```txt
[skill data up]
	`[swordman]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[fighter]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[gunner]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[mage]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[priest]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[at gunner]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[thief]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[at fighter]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[at mage]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[demonic swordman]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
	`[creator mage]`	254	`[dungeon type]`	`[level]`	26	`+`	-15
[/skill data up]
```

## 复合样本

`equipment/character/common/title/100332118.equ` 的说明文本同时包含：

```txt
攻击时， 附加10%%的伤害。
攻击时， 额外增加10%%的伤害增加量。
暴击时， 额外增加10%%的伤害增加量。
物理、 魔法、 独立攻击力 +10%%
力量、 智力、 体力、 精神 +10%%
技能攻击力 +10%%
最终伤害 +10%%
所有技能冷却时间 -18%%
```

其 `[skill data up]` 样本：

```txt
[skill data up]
	`[all]`	254	`[dungeon type]`	`[level]`	26	`+`	-12
	`[all]`	169	`[dungeon type]`	`[level]`	0	`+`	100
	`[all]`	169	`[dungeon type]`	`[level]`	1	`+`	100
	`[all]`	169	`[dungeon type]`	`[level]`	3	`+`	100
	`[all]`	169	`[dungeon type]`	`[static]`	16	`+`	10
	`[all]`	254	`[dungeon type]`	`[level]`	27	`+`	20
	`[all]`	254	`[dungeon type]`	`[level]`	28	`+`	20
	`[all]`	254	`[dungeon type]`	`[level]`	8	`+`	10
	`[all]`	254	`[dungeon type]`	`[level]`	9	`+`	10
	`[all]`	254	`[dungeon type]`	`[level]`	10	`+`	10
	`[all]`	254	`[dungeon type]`	`[level]`	11	`+`	10
	`[all]`	254	`[dungeon type]`	`[level]`	0	`+`	10
	`[all]`	254	`[dungeon type]`	`[level]`	1	`+`	10
	`[all]`	254	`[dungeon type]`	`[level]`	2	`+`	10
	`[all]`	254	`[dungeon type]`	`[level]`	3	`+`	10
[/skill data up]
```

## 写入检查清单

1. 先确定装备效果目标：会冲突黄字、额外黄字、会冲突暴击伤害、额外爆伤、技能攻击力、最终伤害、附加伤害、属性附加伤害、百分比三攻、百分比力智、冷却减少等。
2. 到本文选择对应模板，不要把 `[increase damage]`、`[increase critical damage]`、`[add absolute damage]`、APD、`169 [static] 5`、`169 [level] 1`、`254 [level] 27/28` 混为一谈。
3. 如果要写全职业通用装备，优先查当前 PVF 中 `` `[all]` `` 样本；不要无理由拆成 11 个职业 token。
4. 写说明文本时，文本应匹配实际模板。
5. 修改 PVF 时必须走项目适配工作目录，保持 PVF 相对路径，不得直接改写原始归档。
