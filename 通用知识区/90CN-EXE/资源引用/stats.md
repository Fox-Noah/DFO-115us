# 90CN EXE 资源引用目录 统计

## 概览

| 指标 | 数值 |
| --- | --- |
| 总提取引用行数 | 28,700 |
| 唯一资源路径数 | 23,920 |
| 唯一引用点函数数（成功映射） | 8,129 |
| 成功映射到函数的引用行数 | 20,547 |
| 未能映射到函数的引用行数 | 8,153 |
| functions.tsv 函数总数 | 144,938 |
| strings_all.tsv 数据行数 | 135,417 |

## 按扩展名统计（Top 30）

| 扩展名 | 引用行数 |
| --- | ---: |
| .ani | 17,148 |
| .h | 5,136 |
| .img | 2,852 |
| .ptl | 1,226 |
| .xui | 853 |
| .(无) | 455 |
| .etc | 348 |
| .equ | 213 |
| .evt | 180 |
| .nut | 83 |
| .avi | 38 |
| .als | 30 |
| .atk | 24 |
| .co | 24 |
| .lst | 12 |
| .sd | 10 |
| .act | 10 |
| .mob | 9 |
| .chr | 7 |
| .glist | 5 |
| .tbl | 5 |
| .cbt | 5 |
| .hsp | 4 |
| .rep | 3 |
| .dat | 3 |
| .lua | 2 |
| .jpg | 2 |
| .cre | 2 |
| .gdata | 2 |
| .map | 2 |

## 按资源顶层目录统计（Top 40，路径第一段）

| 顶层目录 | 引用行数 |
| --- | ---: |
| .. | 9,354 |
| monster | 4,003 |
| character | 3,620 |
| passiveobject | 2,620 |
| ui | 1,869 |
| effect | 1,353 |
| interface2 | 1,342 |
| interface | 909 |
| common | 773 |
| particle | 448 |
| etc | 441 |
| animation | 321 |
| aicharacter | 308 |
| event | 236 |
| %s | 159 |
| sprite | 106 |
| map | 104 |
| equipment | 83 |
| (空) | 81 |
| npc | 78 |
| appendage | 58 |
| worldmap | 56 |
| creature | 56 |
| clientonly | 41 |
| video | 38 |
| skill | 30 |
| item | 29 |
| start | 10 |
| loop | 9 |
| n_quest | 8 |
| decoration | 7 |
| ai | 6 |
| action | 6 |
| p2 | 6 |
| town | 6 |
| after | 6 |
| intension | 5 |
| replay | 5 |
| 03_finish | 5 |
| titleanimation | 5 |

## 数据来源与生成方法

- 字符串索引：（已作废）
- 函数表：`D:/Game/DNF/90-CNC/逆向库/corpus/functions.tsv`
- 生成时间：2026-10-14 10:52:20
- 生成脚本：（已作废）

### 提取规则

1. 文本含 `/` 且以常见资源扩展名结尾（.img/.xui/.ani/... 等，大小写不敏感）；或
2. 文本首段为已知客户端资源根目录（Interface2/UI/sprite/Character/character/SoundPacks/WorldMap 等）；或
3. 文本以 `Sprite/` 或 `sprite/` 开头。

排除：空串、`http(s)://` URL、含盘符的源码绝对路径（如 `C:\CDNF\...`）。
同一资源路径被多个引用点引用时，保留每条引用行。

### 字段说明（exe-res-refs.tsv）

| 列 | 含义 |
| --- | --- |
| res_path | 资源路径文本 |
| full_path_va | 字符串数据地址（blob_va） |
| ref_va | 引用/解码代码位置（va 列） |
| func_start | 所在函数起始 VA，找不到为 `-` |
| func_name | 所在函数名，找不到为 `-` |
| res_ext | 扩展名（小写），无则为 `-` |
| mode | evidence 列原值 |

## 用法示例

### 1) 查「某个资源被谁引用」（ripgrep）

```bash
# 精确查某个资源路径的全部引用行
rg -F "Interface2/Channel/channelselect/channelbase/ChannelBase.img" "通用知识区/90CN-EXE/资源引用/exe-res-refs.tsv"

# 模糊查某目录下所有资源及其引用点
rg -i "Interface2/NowLoading/" "通用知识区/90CN-EXE/资源引用/exe-res-refs.tsv"

# 统计某个资源根目录被引用次数
rg -i "^Character/" "通用知识区/90CN-EXE/资源引用/exe-res-refs.tsv" | wc -l
```

### 2) 查「某函数引用了哪些资源 / 用 ida_query 定位」

```bash
# 按函数名过滤：某函数引用的全部资源
awk -F"\t" '$5=="sub_3409100"' "通用知识区/90CN-EXE/资源引用/exe-res-refs.tsv"

# IDA 中按 ref_va 反查（ida_query）：直接跳转 ref_va / func_start
#   例如 ref_va = 0x34091b4，func_start = 0x3409100
```

> 提示：`ref_va` 为引用/解码字符串的代码地址；`func_start`/`func_name` 由 functions.tsv 按区间二分映射得到。

## 附加表（2026-10-14 追加）

- `exe-res-refs-bare.tsv`：**裸文件名引用 487 行**（不含 `/` 的资源名，如 `%s_Start.ani`、`PreloadMonster.etc`——运行时拼接片段；过滤口径同主表：以资源扩展名结尾、长度 <80）。
- 生成脚本：（已作废）。
