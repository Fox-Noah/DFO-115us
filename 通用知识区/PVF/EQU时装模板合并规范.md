# EQU 时装文件结构与模板合并规范

## 适用区：通用

## EQU 文件结构

EQU 文件是 Type1 文本格式，关键标签：

| 标签 | 说明 | 合并策略 |
|------|------|---------|
| `[name]` | 时装名 | 使用原版 |
| `[icon]` | 图标引用+帧索引 | 使用原版 |
| `[grade]` | 稀有度（1-6） | 使用原版 |
| `[variation]` | 外观变体索引 | 使用原版 |
| `[layer variation]` | 图层动画绑定（可有多组，每组对应一个色款） | 使用原版，全部组 |
| `[equipment ani script]` | 动画脚本引用（与 layer variation 配对出现） | 使用原版 |
| `[avatar type select]` | 客户端选择项配置 | **使用模板**，必须单行格式 |
| `[part set index]` | 部件集索引 | **= grade 值** |
| `[usable job]` / `[animation job]` | 职业 | **使用模板** |
| `[equipment type]` / `[sub type]` | 部位类型 | **使用模板** |
| `[attach type]` | 交易类型 | **使用模板** |
| `[move wav]` / `[enable dye]` | 其他配置 | **使用模板** |
| `[avatar select ability]` | 属性数值 | **使用模板** |

## 关键陷阱

### [avatar type select] 必须单行

客户端要求所有数据在 `[avatar type select]` 和 `[/avatar type select]` 之间在同一行。
多行格式会导致客户端打开礼包时解析失败 → 发送 count=0 → 打开失败。

### [layer variation] 可能有多个

每个色款对应一组 `[layer variation]` + `[equipment ani script]`，合并时必须完整保留全部组。

### 模板选择

按 grade 选择对应的模板库：

| grade | 等级 | 模板目录 |
|-------|------|---------|
| 1 | normal | grade1_normal |
| 2 | advanced | grade2_advanced |
| 3 | rare | grade3_rare |
| 4 | unique | grade4_unique |
| 5 | legendary | grade5_legendary |

### socket 类型含义

| socket | 含义 | 适用部位 |
|--------|------|---------|
| `[A socket]` | 颜色 A（普通） | cap, hair |
| `[B socket]` | 颜色 B（普通） | face, neck |
| `[C socket]` | 颜色 C（普通） | coat, pants |
| `[D socket]` | 颜色 D（普通） | belt, shoes, skin |
| `[S socket]` | 特殊色 | 稀有/特殊时装 |

## STK 礼包文件模板

STK 模板已定型：`TEMPLATE_cera_package.stk`。标签顺序不可调换。

合并策略：以模板为基准，替换 name/explain/icon/icon mark/package data ID 来自原版。
