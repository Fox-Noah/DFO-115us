# PVF 结构与命名编码

## 通用原则：所有显示名称都写在 `[name]` 标签内

**PVF 中所有带显示名称的东西，其名称都直接写在对应文件的 `[name]` 标签里，不存在任何外部字符串表或国际化文件。** 包括但不限于：

- 消耗品（`.stk`）的道具名
- 装备（`.equ`）的装备名
- 技能（`.skl`）的技能名
- 怪物/NPC 的名称

## STK 文件格式约定：标签内容必须单行

STK 所有标签下的数据必须写在**一**行内，不得跨行。跨行会导致客户端或服务端解析器只取第一行，其余内容丢失。

### 正确（单行）
```
[package data]
101550593 1 101560750 1 101570500 1
[/package data]

[icon]
`Item/stackable/cash_cn.img` 351
```

### 错误（多行 — 只取第一行）
```
[package data]
	101550593	1          ← 这行外的内容全部丢失
	101560750	1
[/package data]
```

### 常见字段格式

| 标签 | 格式示例 | 说明 |
|------|---------|------|
| `[name]` | `` `道具名称` `` | 单行，反引号引用 |
| `[explain]` | `` `说明文本` `` | 同上 |
| `[icon]` | `` `NPK路径` 帧索引 `` | 路径和帧号之间空格分隔 |
| `[stackable type]` | `` `[类型]` 0 `` | 类型标记和 0 之间空格分隔 |
| `[package data]` | `id1 数量1 id2 数量2 ...` | 所有物品写在一行，空格分隔 |
- 任务名称
- 套装属性名

编码统一为 **UTF-8 无 BOM**。韩文版用 EUC-KR，中文版直接用 UTF-8 中文。

```
# STK 文件内容示例
#PVF_File

[name]
`幸运魔锤`
[explain]
`    可以从12生肖锤子中...`
```

- 编码：**UTF-8**（不含 BOM）
- `.stk` = 消耗品（stackable），`.equ` = 装备（equipment）
- 每个道具 ID 对应一个独立的 `.stk`/`.equ` 文件
- 文件路径由 `stackable/stackable.lst` / `equipment/equipment.lst` 映射

## 类型

| 文件类型 | 后缀 | 路径索引 |
|---------|------|---------|
| 消耗品 | `.stk` | `stackable/stackable.lst` |
| 装备 | `.equ` | `equipment/equipment.lst` |
| 时装 | `.equ`（在 equipment/character 下） | `equipment/equipment.lst` |
| 宠物 | `.equ` | `equipment/equipment.lst` |

## STK 文件关键字段

```
[name]            `道具名`          ← 直接 UTF-8 中文
[explain]         `道具说明`
[grade]           品级              ← 1=普通, 2=高级, 6=神器
[rarity]          稀有度             ← 2=高级, 3=稀有, 4=神器
[stackable type]  `[consumable]` 数量  ← 类型标识
  [consumable]   消耗品
  [material]     材料
  [booster]      宝箱/礼盒（含 [booster info] 子区定义内含物）
  [quest]        任务道具
  [ammo]         弹药
[buy coin]       售价（点券）
[buy gold]       售价（金币）
[sell gold]      出售价
[weight]         重量
[attach type]    `[trade]` 可交易 / `[untrade]` 不可交易
[minimum level]  最低等级
[usable job]     `[all]` / `[swordman]` 等
[icon]           图标引用
```

## Booster（宝箱）子结构

```
[stackable type] `[booster]` 0
[booster info]
[etc] 类型 道具ID 权重/概率 数量
[/etc]
[/booster info]
```

`[etc]` 可重复，每行定义一个内含物。示例：
```
[etc] 1 10007367 1000 10    → 内含 10007367 号道具 x10
[etc] 1 10007368 1000 10    → 内含 10007368 号道具 x10
```

## [usable cera package] 礼包 STK 标准结构

时装礼包 STK 必须使用 `[usable cera package]` 类型。标签顺序严格如下：

```
#PVF_File
(空行)
[name]           礼包显示名
[explain]        礼包说明文本
[grade]          品级（1=普通）
[attach type]    [account]（账号绑定，防交易）
[rarity]         稀有度（2=高级）
[usable job]     可用职业
[/usable job]
[minimum level]  最低等级（1）
[icon]           NPK路径 帧号
[icon mark]      商城图标标记（可选）
[move wav]       音效
[stackable type] `[usable cera package]` 0  ← 必须在 [package data] 之前
[package data]   道具ID1 数量1 道具ID2 数量2 ...  ← 一行写完
[/package data]  ← 闭合标签必不可少
[suitable job]   限制职业（可选）
[/suitable job]
[impossible contents] `gift`  ← 防止赠送
[/impossible contents]
[stack limit]    1  ← 限持有一个
```

**关键约束：**
- `[stackable type]` 必须写在 `[package data]` **之前**，否则服务端/客户端解析器无法识别类型
- `[/package data]` 闭合标签**不可省略**
- `[stack limit] 1` 避免重复持有
- 产物的 `.equ`/`.stk` 文件必须在 PVF 中存在并在对应 LST 中注册

## Cerashop 商城配置

文件：`etc/cerashop.etc`

### 通用条目格式

```
序列号 道具ID 数量 金币价 未知 点券价 `显示名` 后缀1 后缀2
```

示例（幸运魔锤）：
```
102927 10007474 1 0 0 2380 `10个` 0 0
```
- 序列号 102927 = 0x0001920F（对应 0x0040 购买包的 bytes 7-10）
- 道具ID 10007474 对应 `.stk` 文件
- 2380 = 点券价

### [package] 段条目格式（礼包）

```
shopID stkID 0 0 ceraPrice `显示名` 0 0 -1 -1 jobCode
```

- `ceraPrice` 必须 > 0，否则客户端不显示价格
- `jobCode` 对应 `equipment/character.lst` 的索引顺序：0=男鬼剑,1=女格斗,2=男枪手,...,12=守护者(knight), 255=全职业
- 同一礼包多职业需分别建条目

标准条目示例（2015国庆守护者礼包，价格 28800 点券）：
```
104361 10007832 0 0 28800 `2015国庆不朽神话礼包 1 (守护者)` 0 0 -1 -1 12
```

## 0x0040 购买请求包

19 字节 body（来自客户端）：
| 偏移 | 大小 | 说明 |
|------|------|------|
| 0-1  | 2    | 0x0000 |
| 2-3  | 2    | 0x0001 |
| 4    | 1    | 0x00 |
| 5    | 1    | 0xFF |
| 6    | 1    | 0x00（首次购买）/ 0xFF（重复） |
| 7-10 | 4    | **商城序列号（uint32 LE）** |
| 11   | 1    | 0x01 |
| 12-18| 7    | 0x00 填充 |

服务器回显 body 并把 byte 0 置为 0x01 即表示购买成功。

## 道具 ID → STK 文件路径查表

从 stackable.lst 中查找目标 ID 对应的文件路径。
