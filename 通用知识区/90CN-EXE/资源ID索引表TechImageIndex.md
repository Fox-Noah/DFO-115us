# 资源 ID 索引表（TechImageIndexFile）

## 样本与定位

- 样本：90CN `DNF.exe`（SHA-256 `8a7af614…aa4d`）与 `D:\Game\DNF\90-CNC\Script.pvf`。
- 定位：`ida_query strings techimageindex` → 调用点 `0x1252121`、`0x1252135` 均位于函数 `0x1252090`（`sub_1252090`）。PVF 全局搜索 `npcquest` → `etc/techimageindexfile2.etc`。

## 已证事实

- 函数 `0x1252090` 引用两个 XOR 字符串：`Etc/TechImageIndexFile1.etc`（调用点 `0x1252121`）与 `Etc/TechImageIndexFile2.etc`（调用点 `0x1252135`）。
- PVF `etc/techimageindexfile2.etc`（type=1，685,200 B）是“数字 ID 行 + 图像路径行”交替的列表，例如 `60001 → sprite/character/mage/equipment/weapon/rod/mg_rod2803d.img`、`104727 → sprite/common/etc/npcquest.img`。
- 90CN EXE 解码字符串中没有 `npcquest` 完整路径；常量 `104727` 也未直接出现在伪代码语料中。

## 推断

- `0x1252090` 负责装载这两份索引表，游戏用数字 ID 经此表换取图像路径，即“ID 查表”型引用方式。尚未逐行核对该函数的解析与存储逻辑。
- `npcquest.img` 的使用方持有 ID `104727`，该 ID 很可能来自其他 PVF 字段或运行期计算，而不是 EXE 常量。

## 未知与下一步

- 谁请求 ID `104727`、在什么条件下绘制 NPC 任务图标：沿 `0x1252090` 装载结果的存储位置找读取者（`xrefs`/`callers`），或在 PVF 中搜索引用 `104727` 的条目再回 EXE 找读取该字段的函数。阻断：NPC 任务图标的原版显示规则。

## 对复刻的意义

遇到“EXE 字符串里搜不到资源完整路径”时，先查该资源是否登记在 TechImageIndex 表中；若是，引用方式为“数字 ID → 本表 → 图像路径”，复刻应消费同一张表与同一 ID，不按名字直接指定图片。

## 证据入口

```
python D:\Game\DNF\通用工具区\逆向工具\ida_query\ida_query.py --profile D:\Game\DNF\环境\profiles\90CN.profile.json strings techimageindex
PVF_PATH=D:\Game\DNF\90-CNC\Script.pvf  dotnet Pvf110.Cli.dll search npcquest "" all
PVF_PATH=D:\Game\DNF\90-CNC\Script.pvf  dotnet Pvf110.Cli.dll decompile etc/techimageindexfile2.etc
```

记录来源：逆向环境完善走查（已作废）（2026-10-04）。
