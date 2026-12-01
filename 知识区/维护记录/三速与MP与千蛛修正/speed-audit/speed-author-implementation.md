> 维护文档现位于知识区，后续在本文件动态更新。[原始材料目录](../../../../任务区/三速与MP与千蛛修正/speed-audit)；正文中未写成超链接的相对材料路径仍以该原目录为锚点。历史状态按文内时间理解。

# 批量作者入口

状态（2026-10-28 round2）：`speed-policy.json` 已 `status=ready`，`generator_tail.signed_transforms` 6 条；`render_policy_tail` 已接入 `apply_epic_design.py` 的写盘路径（`Document.result_bytes()` 前经 `settle_speed()` 调用）。本轮 apply 已落盘 17531 文件 / 20811 编辑，幂等 plan 为 noop。

其余会产出本轮命中片段的生成器尚未接同一收尾；未接入项**不得**当作已完成。

扫描从根 `script/list/equipment.lst`、真实 `import ability script` 与 `script/etc/equipmentpartset.etc` 出发；装备引用的 APD/对象继续追显式生产者。输出每个速度片段的准确路径、行、标签、父级上下文、目标、单位和原文。常驻允许，低值只决定待审排序。武器种类面板、衣装/宠物/装扮套装、BUFF/技能上下文和负值另行保护。

```powershell
python -X utf8 Server/server/content/equipment-balance/speed_author.py scan --root . --work ./任务区/三速与MP与千蛛修正/speed-audit
```

固定输出为 `speed-summary.json`、`speed-candidates.jsonl/tsv`、`speed-reference-graph.json`、`speed-unresolved.json` 和 `speed-config-impact.json`。后者只列五份正式主表可能生成速度的操作，供同步审定；工具不改主表。

`plan`/`apply` 接受显式清单，结构为 `{"status":"draft或ready","edits":[{"path":"equipment/...equ","before":"准确原片段","after":"准确改片段","reason":"理由","design_class":"R1","occurrence":1}]}`。`occurrence` 仅在原片段多次出现时必须提供。完整说明字符串使用独立替换项，不对中文速度词作全句删除。

```powershell
python -X utf8 Server/server/content/equipment-balance/speed_author.py plan --root . --work <本轮目录> --manifest <已审清单.json>
# 只有主控放行后才将status设为ready，并使用相同参数的apply。
```

修改以未重叠的准确源片段为边界，保持 BOM、换行与范围外原文；写前再次读取本批目标原字节，原文已变化则停止。恢复只保存本批目标脚本文本到 `speed-author-before.zip`，不复制整库或二进制归档。该阶段未执行 apply、测试、validator、PVF操作、游戏/启动器、进程控制或Git写入。

装备引用图不是全局消费者证明。APD原生数组、属性转换、光环多参和现代能力字段若未识别单位，列入 `unresolved_grammar`；不能用它们没有可读数字来声明无速度。LSA分段与LLA端点保持上下文，不求和成同时收益。

## 本轮新增的判定与写入口径

- `scope_system()`：称号(title name)/primer/charm/local_buffswap 是独立配装系统，产物记 `X` 类，不进入清理清单（`X` 13546 片段）。
- `trivial_trigger()`：`[piece set ability]`/`[level linear ability]`/`[buff option]` 是容器不是条件；只有 `then`/`multiple then` 才做分支检查。修正前套装内常值速度被误判为条件速度而落入 U。
- `payload_speeds()`：引用 APD/OBJ 载荷的说明不按本件字段清理裁剪（262 个文件）。
- `prune_pure_speed_text()` 按行 + 子句字节区间裁剪：删除子句同时吃掉引导分隔符，绝不留下悬空标点/空行；不能干净表达的行整行保留并记 `text_pending`（本轮 18 个文件因此整件未改）。
- `author()` 幂等：同一 `before` 的成对说明按出现次数计期望结果数，避免把 basic/detail 成对写法误判为不唯一。
- `render_policy_tail` 的 `native_speed` 选择器支持 `action` = `remove`/`replace`/`keep`；`keep` 只断言现役值等于设计值，不写任何字节。
