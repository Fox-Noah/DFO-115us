# NKPI PVF 注入操作手册

> 适用于 Neople 格式（NKPI）的 Script.pvf 注入场景。
> 基于 pvf-parser-ts 逆向分析和实测验证总结。
> `pvf-parser-ts` 只表示本规范的历史格式证据来源，不是当前 AI 工具。当前读取、解编译、校验、重建和写回统一使用 `D:\Game\DNF\pvfUtility\` 的 AI CLI。

NKPI/ProtectedNKPI 归档不使用外部 `sk.dat`。本机 `D:\Game\DNF\国服115.pvf` 是已转换为 90CN/ProtectedNKPI 的 115 内容参考 PVF，不能套用原始 Pvf110 样本的密钥记录。

## 核心原则

1. **LST 不得有空引用** — 每个 LST 条目的路径必须指向 PVF 中实际存在的文件
2. **哈希表必须重建** — 新增文件时，哈希表必须用所有文件的 nameOffset/pathOffset 重建
3. **comp_len 是解压大小** — 名称表的 comp_len 字段存储的是**解压后**的 strA/strW 大小，不是压缩大小
4. **源文件内容不可修改** — 从旧 PVF 提取的源文件内容（道具名、说明、图标引用、属性数值等）是设计意图的唯一载体。目标环境缺失关联资源（sprite/NPK/图标/音效等）时，**不修改源文件内容来迁就缺失资源**。缺失资源由用户单独补齐，修改源文件等于篡改设计。这是"环境依赖不绕路"原则在 PVF 内容层面的延伸。

## NKPI 格式总览

PVF 文件各部分在磁盘上的顺序：

```
[Header (0x30)] [FileTable] [HashTable] [NameTable] [GRPI] [Body]
```

各段加密方式：
| 段 | XOR 密钥 | magic 常数 |
|----|----------|-----------|
| Header | `HeaD` | 0x269EC3 + guard rotation XOR 0x55 |
| HashTable | `HASH` | 0x269EC3 |
| NameTable | strA=`sTrA`, strW=`sTrW` | 0x269EC9（`decrypt_name`） |
| GRPI | `GRPI` | 0x269EC3 |
| Body | `BodY` | 0x269EC3 |

## 名称表（NameTable）结构

```
[8B prefix（保留原始）]
[4B strA enc_field = (compressed_len ^ 0xAA74472E)]
[4B strA comp_len = decompressed_size（解压后 strA 长度，非压缩大小）]
[strA encrypted data（zlib 压缩后 XOR sTrA）]
[4B strW enc_field = (compressed_len ^ 0x9A82F037)]
[4B strW comp_len = decompressed_size（解压后 strW 长度）]
[strW encrypted data（zlib 压缩后 XOR sTrW）]
```

**重点：** `comp_len` 必须是解压后的 strA/strW 大小。游戏引擎会分配 `comp_len` 字节的缓冲来解压，写压缩大小会导致缓冲区溢出崩溃。

## 哈希表（HashTable）结构

```
[4B fileCount]
[fileCount 个条目，每个 8B: nameOffset(int32) + pathOffset(int32)]
[4B 独立字符串偏移数]
[按字符串排序的唯一 offset 列表，每个 4B]
```

- 新增文件后必须完全重建，不能复用旧哈希表
- 排序依据：`resolve_string(strA, strW, offset)` 返回的字符串字典序
- `pathOffset < 0` 的条目不加入偏移集合

## 文件表项（FileItem）结构

```
每个 24B: nameOffset(int32) + pathOffset(int32) + chunkIndex(int32) + dataOffset(int32) + dataSize(int32) + dataType(int32)
```

- `nameOffset` = 文件名在 strA/strW 中的 magic offset
- `pathOffset` = 目录路径对应的 magic offset（根目录文件为 0）
- `dataType` = 1(Type1脚本) / 2(二进制) / 3(UTF16文本)

## LST 文件注入要点

- LST 的路径**相对于 LST 自身所在目录**
  - `stackable.lst` 中用 `cash/xxx.stk` 而非 `stackable/cash/xxx.stk`
  - `equipment.lst` 中用 `character/knight/avatar/cap/xxx.equ` 而非 `equipment/character/...`
- LST 二进制条目格式：`[00][ID(int32)][06][str_offset(int32)]`，每条 10B
- 新增条目只追加，不改动已有条目的顺序
- 只修改目标 LST 文件，不动其他 name-related LST

## 注入操作流程

1. 解包区定位目标文件
2. 备份原版 Script.pvf（`Script.pvf.bak_inject`）
3. 注入：
   a. 加载 NKPI Archive
   b. 修改/追加 LST 条目（更新解密后的 chunk 数据，重新压缩加密）
   c. 添加新文件（更新文件表+名称表，分配新 chunkIndex）
   d. 重建名称表（`zlib.compress` + `decrypt_name` XOR）
   e. 重建哈希表（收集所有文件的 nameOffset/pathOffset，排序写入）
   f. 重写文件表、GRPI、Header
4. 验证：所有新文件在 `file_keys` 中存在，LST 条目无空引用

## cerashop.etc 商城格式

商城配置文件为 `etc/cerashop.etc`。

条目格式（在同一行内，空格分隔的 Type1 token 序列）：

```
shopID  stkID  0  0  goldPrice  `displayName`  0  0  -1  -1  jobCode
```

| 字段 | 说明 |
|------|------|
| `shopID` | 商城展示ID，取当前 `[package]` 段最大ID + 1 |
| `stkID` | 礼包 STK 的道具ID（`stackable.lst` 中注册的那个） |
| `goldPrice` | 金币价格，商城礼包一般填 0 |
| `` `displayName` `` | 显示名称（UTF-8 中文） |
| `jobCode` | 职业代码，对应 `character.lst` 的索引顺序（从0开始）：0=男鬼剑 1=女格斗 2=男枪手 3=女魔法师 4=圣职者 5=女枪手 6=暗夜使者 7=男格斗 8=男法师 9=女鬼剑 10=缔造者 11=暗黑骑士 12=守护者(knight)。不限职业填 `255` |

修改入口在 `equipment/character.lst`——职业顺序决定 jobCode。

## 回档方法

```
Script.pvf.bak_inject → 覆盖 DXF/Script.pvf
```
