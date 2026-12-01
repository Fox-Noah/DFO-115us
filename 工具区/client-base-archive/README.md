# client-base-archive

DFO.exe 补丁基线归档与现状扫描。

## 文件

| 文件 | 说明 |
|---|---|
| `collect_exe_patches.py` | 主工具：读清单 → 比对现役字节 → 出 JSON/Markdown 报告 |

## 设计要点

1. **站点从清单读**，不写死任何 FOA/RVA。换客户端版本 = 换清单。
2. **三种状态**：`before`（原版）/ `after`（已打）/ `unknown`（前提不符，附原因）。
3. **守卫单独统计**：`guards` 是「相邻消费者字节」，用于判定补丁所依赖的上下文有没有被动过。
4. **可选代码洞粗扫**（`--caves`）：连续 `00`/`CC` 填充区，只作基线参考，**不是可写授权**。

## 输出

```json
{
  "schema": "dnf115-exe-patch-state-v1",
  "client": "...", "file_size": 246480896,
  "pe": { "optional_magic": "PE32+", "image_base": "0x140000000", ... },
  "summary": { "<清单名>": { "before": 1, "after": 109, "unknown": 3, "total": 113 } },
  "spans": [ { "name": "...", "foa": "0x...", "state": "after", "current_hex": "..." } ],
  "guards": { "total": 211, "failed": 1, "items": [...] }
}
```

## 已知用法

- 换新 EXE 后先跑一次，确认哪些段需要重打。
- 出现 `unknown` 不要直接回滚，先看 `current_hex` 判断是实现演进还是版本错配。
  115US 现役有 4 处这样的偏差，逐条解释见 [补丁总账](../../补丁合集/10-EXE补丁总账/patch-ledger.md)。
- 与 `unpacked-repatch/patch.py check` 的区别：那个会**抛错中止**（用于写前守卫），
  这个**只报告不中止**（用于盘点与归档）。

## 边界

只读文件，不写入、不启动、不结束任何进程。
