# NPK 写入与技能图标同步手册

> 记录 NPK/IMG 资源写回策略与技能图标成对处理的方法论、决策依据和验证链。
> 格式细节见 `NPK格式手册.md`（摘要）与 `D:\Game\DNF\通用工具区\NPK工具\NPK格式手册.md`（完整权威）。
> 工具入口：`通用工具区\NPK工具\npkutil\`（格式层）与 `通用工具区\NPK工具\skillicon-sync\`（业务层）与 `通用工具区\NPK工具\npkindex-sync\`（外部索引层）。

## 1. 写回策略：全量 V2 转换回注

**结论（默认可用）**：修改任意版本 IMG（V2/V4/V5/V6）时，把整个 IMG 解码为帧列表后重建为经典 V2
（ARGB8888 + zlib）回注。依据：

- 游戏逐帧读取帧记录，V2 是最保守、被最广泛支持的子格式；
- V5 存在 KoishiEx 都不支持的 fixed64 新变体，图集追加写复杂且易错；
- 用户确认"NPK 格式实际没有影响，可以把 V5/V6 等转成 V2 注入回去"（2026-08-31）。

实现：`npkutil/imgfile` 的 `ExportFrames` + `BuildV2IMG`；只重建**有改动**的 IMG，
未触碰的 IMG 保持原字节不动。

## 2. 幂等性设计（必须保持）

- 未修改帧：V2 源直接复用原始压缩负载与原格式标签，重建后与原文件字节稳定一致；
- 已修改帧：新编码 ARGB8888 zlib，zlib 输出确定性，重跑产生相同字节；
- **教训**：复用负载时必须保留原始格式标签。实测把 ARGB1555 负载标成 ARGB8888
  导致解码尺寸不匹配（帧 28x28 期望 3136B 实得 1568B），整批帧解码失败；
- 验收标准：注入后重扫 `changed=0`（90CN 实测 6 张 NPK 全部通过）。

## 3. 空占位帧语义

- 1x1、dataSize=4 的帧是空占位：填充字节不是合法 zlib 流，解码必须合成全透明像素，
  且偏移累加仍按 dataSize=4 计（详见格式手册 §4）；
- 技能的**正常帧**指向空占位时，标记 unresolved——源数据缺图标原画，不可凭空生成
  （90CN 全量实测 600 条，集中在各职业 EX 被动技能）。

## 4. 冲突插帧的代价模型

目标帧被另一个技能的正常帧占用时（conflict），插入灰暗帧会顺延该 IMG 后续**所有**帧号，
PVF 侧 `[icon]` 必须同步重编号：

- 实测案例：mage `skillicon.img` 插 1 帧 → 161 个 .skl 需要帧号同步；
- **默认行为**：defer，标记 unresolved（该技能保持现状，无回归）；
- `-insert-on-conflict` 显式开启插帧路径，开启后必须配套 PVF 侧同步（经 PVFUT CLI 逐个
  修改受影响 .skl 并回读验证），否则会造成大范围图标错位；
- 正常注入流程应保证 inserts=0（90CN 2026-08-31 全量实测 3058 条映射仅 1 例冲突）。

## 5. 技能图标成对规则

1. PVF `[icon]` 段的 IMG 路径/帧号交替 token：前两个引用同 IMG 时构成（正常，不可用）显式对；
2. 单引用回退为"不可用 = 正常帧 + 1"；
3. 不可用目标判定：空占位、LINK 链、形状与正常帧不符、解码失败、或与正常帧像素相同 → 原位替换；
   目标已是**非空且不同**的图像 → already_valid，不改动；
4. 灰暗算法：ITU-R 601 亮度 × 0.42（`-darken` 可调），alpha 保留；
5. 注入全程 inserts=0 时不需要任何 PVF 侧修改；PVF 数据获取必须经 PVFUT CLI（绝对规则，
   见 PVF 操作手册 §5.0），`decompile`/`batch-decompile` 输出按 `=== 路径 ===` 分块，
   `[icon]` 段内跳过 `RAW` 行、路径与首个帧号配对。

## 6. 验证链（每轮注入必须完整执行）

1. `npkutil verify`：NPK 内部索引摘要 + 逐 IMG 解析 + 序列化回读 + 逐帧解码（注入前后各一次，注入后要求 failed_imgs=0）；
2. 注入工具自证：备份原始 NPK → 临时文件替换 → 回读比对；
3. 若目标目录有 `NpkIndex.etc`，用 `npkindex-sync verify` 对照外部 IMG 路径、offset、size；长度或偏移变化时按 [外部索引手册](NpkIndex外部索引与写回校验.md) 定向同步、安装并再次全量核对。NPK 内部 `verify` 不能替代这一步；
4. 独立重扫：报告模式重跑全量映射，要求 `changed=0`（幂等）；
5. L1 目检：导出替换帧 PNG，确认灰暗帧 = 正常帧去色；
6. 备份 SHA256 与注入报告 `old_sha256` 逐字节对照（回档可用性）。

## 7. 已验证证据（2026-08-31，90CN）

- 全量映射 3058 条：replace=1247 / already_valid=1210 / unresolved=601（600 空占位 +
  1 冲突暂缓）/ insert=0；
- 正式注入 6 张 NPK（fighter/gunner/knight/mage/priest/swordman effect），备份与回读齐全；
- 重扫 changed=0；证据文件：（已作废）
  下 `official_apply_v2.json`、`official_rescan_v2.json`、`test_apply_v2.json`、
  `test_rescan_v2.json` 及 `backup/` 目录。

## 8. 状态标记

- 本手册 §1–§5 的技能图标流程：**默认可用**（基于 90CN 全量实测）；§6 的外部索引校验基于 115US 样本静态与工具验证，客户端画面仍待用户验收；
- §4 的 `-insert-on-conflict` 路径：**需验证**（机制已实现并经副本验证的替代路径覆盖，
  插帧+PVF 同步组合尚未在正式环境执行过）。

## 9. 通用手法：手术式精准帧替换（2026-10-13 确立）

**任何"换图/汉化/跨版本对齐某张 IMG"的需求，默认手法都是：只精准替换该 IMG 的目标帧，不动无关帧，不整条目替换。**

链路（工具：`通用工具区\NPK工具\npkutil\npkutil.exe`）：

1. 定位：从消费侧 XUI/ANI 取到实际引用的 `ImagePack + imageIndex`，得到"哪张 IMG 的哪几帧"；
2. 取源：版本参照源（如 90CN）同语义索引的帧；**必须逐帧目视确认语义等价**，不能按索引盲替；
3. 生成候选 IMG：
   `npkutil copy-frames <源.npk> <源.img> -base-npk <目标.npk> -base-img <目标.img> -map map.json -out new.img -replace-live`
   - `-map` = `[{"source":N,"target":N}]`；
   - `-replace-live` 为 2026-10-13 新增：原 `copy-frames` 只允许填 1×1 透明空占位，加了它才允许覆盖既有 `direct` 活帧（`link` 帧仍拒绝）；
   - 未映射帧保留原像素、链接与放置，工具自报 `unchanged_base_pixels_and_placement_verified`；
4. 回注：`npkutil replace-entry <目标.npk> <img> new.img -out 候选.npk -expected-npk-sha256 H1 -expected-body-sha256 H2`
   （双守卫；拒绝覆盖已有输出；报告 `unrelated_entries_byte_equal`；条目数不变）；
5. 外部索引：`npkindex-sync plan → sync → apply`（目标包 img 尺寸变化会顺延同包后续条目 offset，必须同步）；
6. 验证：`npkutil verify`（`hash_ok=true failed_imgs=0`）+ 逐帧比对（目标帧与源一致、非目标帧被改动=0）+ `npkindex-sync verify`（`field_mismatch_rows=0`）。

**红线**：

- 参照一侧为**空占位（1×1/0×0）**、或为**另一语言/另一元素**（实测 90CN 部分帧是韩文）、或为**现役已移除的旧活动素材**时，一律**不替换**，保留现役并登记缺口；
- 现役高索引新增帧（参照版本没有的）必须保留，不能整条目换成旧图；
- 保留替换前目标帧 PNG 与原 NPK 作为回滚基线；`-replace-live` 之外的既有语义（`-replace-empty`）不得改动。

已落地样本：115US 选图页汉化（`sprite_worldmap.NPK` / `sprite_interface.NPK` 各替换 53/51 帧），
见 `任务区\选图难度界面90CN还原_20261013\方案与取证.md`。
