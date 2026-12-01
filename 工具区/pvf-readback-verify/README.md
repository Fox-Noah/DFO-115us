# pvf-readback-verify

`script/` 明文源 ↔ `Script.pvf` 归档的逐单元格回读校验。

## 为什么需要它

115US 的服务端直读 `script/` 明文树，客户端读 `Script.pvf` 归档 —— **两者必须是同一份内容**。
改完 `script/` 必须打包，打包完必须证明归档与源一致，否则改动不会生效或半生效。

本工具就是那条「证明」的入口。

## 判据

| 类型 | 判据 | 理由 |
|---|---|---|
| 非 `.str` 条目 | `batch-json-records` 的 typed cells 逐项比对（type + value/text/reference） | 官方 CLI 的类型化读取是唯一权威 |
| `.str` 条目 | `hash-index` 的 SHA-256 + 长度 | 它们是 RAW 落盘，只比原始字节 |

不自己解析 PVF 二进制，避免「解析器一错全对」的假通过。

## 源文本 → cells 的还原规则

按 Pvf110 `FromText` 的记法：
- `#PVF_File` 跳过；`RAW\t<hex>` 按 5 字节单元展开；
- 行首 TAB 开头的是值行，每格一个 cell；
- 反引号包裹 → type 6（字符串）；`{S08}` 前缀 → type 8（引用）；
- 纯整数 → type 0（int32）；小数 → type 2（float）；
- 顶格 `[...]` → type 3（标签）。

## 输出

`readback.json`：`counts`（文件/单元/各类型计数）、`errors`（逐条明细）、
`pvf_sha256`、`pvf_bytes`、`sk_sha256`、`elapsed_seconds`。

退出码：0 = 全一致；1 = 有错误（错误不清空结果，仍写 JSON）。

## 历史

来源是任务区 6 份几乎相同的 `verify_archive.py`（最早见于
`启动载入卡死_20261019` 的 `normalize_sources.py` 配套）。通用化时保留了两条关键经验：

1. **`cell.get('text')` 只对 type 3/6 用，type 8 用 `reference`，其余用 `value`** ——
   混用会得到大规模假差异。
2. **`.str` 必须走 hash 而不是 typed** —— 它们不是 type-1 文本条目。

## 边界

只读。前态保存、打包、回滚都不在本工具职责内。
