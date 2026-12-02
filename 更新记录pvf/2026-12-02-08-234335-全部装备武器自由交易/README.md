# 2026-12-02 23:43 全部装备/武器改为可交易

## 改动

- 现役 `Script.pvf` 中 `list/equipment.lst` 索引的 **424400** 条 `.equ` 记录，全部把 `[attach type]` 设为 `[free]`。
- 改写前：`unchanged=64773 replaced=358833 inserted=794`（合计 424400）。`inserted` 是原本没有 `[attach type]`、按原生字段对补齐的条目。
- 未改动：条目身份、类型、名称表、哈希表、未登记加密组、全部数值/文案列；`sk.dat` 字节不变。
- 普通装备、武器、装扮武器、传说与太初等品质不做区分，一律按索引全量覆盖；2 条含多个 `[attach type]` 的装扮经回读全部为 `[free]`。

## 哈希

| 文件 | SHA-256 |
|---|---|
| 改前现役 PVF | `c79fa0e88180e015936c8ef3e0cf665337f0efe583c1a3942caa15f44343dc2d` |
| 改后现役 PVF | `c4e09e05474f7153b9ebd1d799208a0bb521d3183826bb473bcf14cc667dca65` |
| sk.dat（改前=改后） | `044754bb6afba9e1a447401302b7ce21a1819fe16d97caeeb68972a0066ffc4d` |

## 验证

- 改写前用现役哈希做守卫 `--check`，改写后用同一 CLI 内建校验：
  `all 442915 entries in edited groups; all 79688 untouched encrypted groups byte-identical; entry identity/type and name/hash unchanged; only declared edited lengths may differ`。
- 回读现役 `equipment-attach-audit`：`indexRows=424400 / indexPaths=424400 / indexedCounts={[free]:424398, multiple:2} / unresolved=0`；两条 `multiple` 逐条解编译确认每个 `[attach type]` 均为 `[free]`。
- 商城条目 `etc/cerashopoption.cos` 在改前/改后逐字节一致，12-02 商城改动未被覆盖。
- 现役 PVF 用 `File.Replace` 同卷原子替换；替换后哈希复核一致，`dfolauncher check -repair-profile` 全项 `Paths OK`。

## 工具与恢复

制作命令（`工具区/pvf-cli`，本机用 .NET 10 本地运行时）：

```
equipment-attach-rewrite <改前现役SHA256> <临时目录> --write
```

恢复方式：按前值清单 `equipment-attach-before.tsv` 对实际改动条目反向注入，不使用全量备份。本轮临时目录与清单只在 `E:/DNF/tests/face-trade/` 保留到交付核验，随后按临时文件约定清理。
