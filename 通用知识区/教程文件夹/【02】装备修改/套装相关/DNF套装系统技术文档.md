# DNF 套装系统技术文档

## 文件架构表

| 文件路径 | 作用 | 适用范围 |
|---|---|---|
| `equipment/character/common/*/*.equ` | 装备文件，内可含 `[part set index]` 或旧式 `[set name]` 块 | 所有套装 |
| `equipment/character/partset2/set_item_XXXXX.equ` | 现代标准化套装属性定义文件 | 现代标准化套装 |
| `etc/equipmentpartset.etc` | 全局套装注册表，记录每个套装的部件组成与 set_item 路径 | 现代标准化套装 |

---

## 两种套装写法

### 旧式：内联套装（Inline Set）

套装定义直接写在**master 装备**的 `.equ` 文件中，无需外部注册。

**master 装备**（如项链）：
```
[set name]
`套装名称`

[set item]
100310786	100310528	100320591
[/set item]

[set ability]
[fullset basic explain]
`套装效果说明...`
[if]
...
[then]
...
[/then]
[HP MAX] 500
[/set ability]
```

**非 master 装备**（如手镯、戒指）：
- 文件中**不写**任何套装相关字段
- 仅靠 master 装备 `[set item]` 中列出的 ID 隐式关联

**特征**：
- `[set name]` 定义套装名称
- `[set item]` 列出所有成员装备 ID（空格分隔）
- `[set ability]` 定义套装属性触发条件和效果
- **不需要** `equipmentpartset.etc` 注册
- **不需要** 独立 `set_item_XXX.equ` 文件
- 只有 master 装备含套装块，通过 `[set item]` ID 列表关联其他成员

### 现代：partset2 标准化套装

套装属性独立为 `set_item_XXXXX.equ` 文件，通过 `equipmentpartset.etc` 全局注册。

**所有成员装备**（每个都要写）：
```
[part set index]
200002
```

**套装属性文件** `equipment/character/partset2/set_item_200002.equ`：
```
#PVF_File

[set name]
`套装名称`

[piece set ability]
3
[fullset basic explain]
`套装效果说明...`
[if]
[change status]
...
[/if]
[then]
[target] `enemy` -1
[add absolute damage] `all` `%` 20
[/then]
[/piece set ability]
```

**注册表** `etc/equipmentpartset.etc`：
```
[equipment part set]
200002	`character/partset2/set_item_200002.equ`
`装备名称A`
`[amulet]`
2	0	`装备名称B`
`[wrist]`
2	0	`装备名称C`
`[ring]`
2	0
[/equipment part set]
```

**特征**：
- 每个成员装备显式 `[part set index]` 指向套装编号
- `set_item_XXX.equ` 独立定义套装属性
- `equipmentpartset.etc` 注册所有套装
- 套装编号唯一，不得重复
- 格式：`编号	\`partset2/set_item_编号.equ\`` 后跟各成员名称和部位

---

## 套装标准化流程

旧式内联套装 → 现代 partset2 的迁移步骤：

1. **读取**：定位 master 装备，提取 `[set name]`、`[set item]` ID 列表、`[set ability]` 块
2. **创建** `set_item_XXX.equ`：将 `[set ability]` 内容改写为 `[piece set ability]` 格式
3. **注册**：在 `equipmentpartset.etc` 中添加对应 `[equipment part set]` 块
4. **修改 master 装备**：移除 `[set name]`/`[set item]`/`[set ability]`，添加 `[part set index]`
5. **修改其他成员**：为 `[set item]` 中列出的每个装备添加 `[part set index]`
6. **套装编号**：确认不重复，优先选最大编号之后的连续空位

---

## 注入操作规则

### 装备 `.equ` 文件
- 直接**覆盖** Script.pvf 中同路径文件（delete + upsert）
- 翻新后的文件已移除旧式块、已添加 `[part set index]`

### `set_item_XXX.equ` 文件
- 此文件在旧式内联体系中**从未存在**
- 对 Script.pvf 执行 delete + upsert：有则覆盖，无则新增

### `etc/equipmentpartset.etc`
- **绝不整文件覆盖**
- 以 Script.pvf 当前内容为基准，逐块操作：
  - 该编号已存在 → 定位并**替换**整个 `[equipment part set] ... [/equipment part set]` 块
  - 该编号不存在 → 在最后一个 `[/equipment part set]` 之前**插入**新块
- 不得追加重复块，不得修改不相关块

---

## 重要澄清

- **旧式内联套装**：`[set name]`/`[set ability]` 直接写在 master 装备中，游戏读取该装备时激活套装。不需要 etc 注册。
- **现代 partset2**：每个成员通过 `[part set index]` 查 etc → 加载 set_item 文件。装备中不应同时存在旧式块和 `[part set index]`。
- **标准化后的 set_item 文件**：对原 Script.pvf 而言是"新增"（旧体系无此文件）；etc 注册块也是"新增"（旧体系无此编号）。这不是错误判断，而是结构迁移的必然结果。
- **etc 增量操作**：无论插入还是替换，都不能整文件覆盖——会丢失其他任务/线程同时写入的内容。
