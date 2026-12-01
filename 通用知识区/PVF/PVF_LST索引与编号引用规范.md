# PVF LST 索引与编号引用规范

当前工具边界：本规范中的旧命令示例只描述历史方法；AI 读取、提取、解编译、校验和写回统一使用 `D:\Game\DNF\pvfUtility\` 的 CLI，用户才使用 GUI。`pvf-parser-ts` 和 `pvf_tool.js` 不再是当前入口。

## 适用场景
- 用户提到 `.lst`、lst 编号、编号引用、文件注册表、根据编号找文件、根据文件找编号、查外部引用时，优先阅读本文。

## 基本结构
- `.lst` 类文件通常是 PVF 内部对象的索引注册表。
- 通用结构为：左侧编号，右侧文件路径。
- 外部系统通常引用左侧编号，而不是右侧路径。
- `.lst` 通常位于相关区域文件夹根目录。
- 右侧路径通常是基于该区域根目录的相对路径。

## 查询原则
1. 根据文件查编号：先在对应区域 `.lst` 中定位右侧路径，再取得左侧编号。
2. 根据编号查文件：先在对应 `.lst` 中精确定位编号，再读取右侧路径。
3. 查外部引用：必须先确认左侧编号，再在完整解包区全局搜索该编号。
4. 不得只搜索右侧路径来判断外部引用，因为外部引用通常使用编号。

## 搜索性能规范
- `.lst` 类大型索引文件默认不得直接整文件读取到对话上下文。
- 必须优先使用脚本、grep 或专用筛选工具按 ID、路径、关键字输出命中行、计数或小范围上下文。
- 只有筛选结果不足以判断结构、需要确认邻近多行格式，或用户明确要求时，才读取 `.lst` 的小范围片段。

## 编号精确匹配规范
- 搜索编号引用必须精确匹配完整数字 ID。
- 只允许数字前后为非数字边界、行首或行尾。
- 不得使用普通包含匹配，避免短 ID 误命中长数字的一部分。

## 常见错误
- 只凭英文文件名判断技能或对象。
- 搜索右侧路径后认为没有外部引用。
- 用普通文本包含搜索短编号，导致误命中长编号。
- 直接读取超大 `.lst` 全文，浪费上下文并降低效率。

## 推荐流程
1. 明确当前任务对象属于哪个系统或区域。
2. 找到对应区域 `.lst`。
3. 用筛选工具定位编号或路径。
4. 建立编号与文件路径对应关系。
5. 如需查引用，使用左侧编号进行精确边界搜索。
6. 必要时读取小范围上下文确认格式。

## LST 修改/追加条目流程

### 标准流程
1. **提取**：使用 pvfUtility AI CLI 的 `extract <tmpDir> area` 从 Script.pvf 提取到临时目录。不要使用旧 Node 工具或旧编码参数。
2. **冲突检查**：确认待追加的编号在当前 lst 中不存在（精确匹配）
3. **追加**：使用 `[System.IO.File]::ReadAllText` + TrimEnd + 换行 + 新条目 + `WriteAllText(UTF8NoBOM)` 追加到末尾
4. **回读确认**：追加后读取末尾几行，确认新条目独立成行、未与上一行粘连
5. **注入**：使用 pvfUtility AI CLI 的 `write area/area.lst <localpath> <outdir>` 在输出目录生成 Script.pvf，校验并回读后再按授权写回。
6. **同步**：将修改后的 lst 复制到项目适配工作目录中的对应 PVF 相对路径

### 条目格式
各 lst 的条目格式为两行一组：
```
编号
`相对路径`
```
路径相对于 lst 所在目录，全小写。

### 常见错误
- 使用 PowerShell `Add-Content` 追加时不补前导换行，导致新编号粘在上一行路径末尾
- 追加后未回读确认就直接注入
- 只注入 PVF 但忘记同步解包区
- 路径大小写不一致（lst 路径约定全小写）

### 常用 lst 位置
| 名称 | PVF路径 | 内容 |
|------|---------|------|
| appendage.lst | `appendage/appendage.lst` | APD附加效果注册 |
| passiveobject.lst | `passiveobject/passiveobject.lst` | PO被动对象注册 |
| equipment.lst | `equipment/equipment.lst` | 装备注册 |
| equipmentpartset.etc | `etc/equipmentpartset.etc` | 套装注册（非lst但类似） |

### 115US 实址更正（2026-09-23 实测 .\Script.pvf）

115US 的注册表集中在 **`list/` 目录**（共 572 个 .lst），不在各区文件夹根：
`list/equipment.lst`（装备 id→.equ 路径，两行组）、`list/character.lst`（17 职枚举→.chr 路径）、`list/stackable.lst`、`list/npc.lst`、`list/map.lst`、`list/town.lst`、`list/monster.lst`、`<neg:-1>/itemname.lst`（名→id）等。`equipment/` 根下无 lst。chr `[pvp private create equipment list]` 的分槽编号（weapon/coat/shoulder/shoes/pants/waist → id）即经 `list/equipment.lst` 解析为 `equipment/.../<id>.equ`（id=文件名语义）；未注册的编号在原档即悬空，照实跳过不替补。
