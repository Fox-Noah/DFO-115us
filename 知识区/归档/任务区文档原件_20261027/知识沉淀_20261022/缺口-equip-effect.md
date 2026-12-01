> 分析员 gap-equip-effect，2026-10-22，只读分析。

## A. 未覆盖的可复用结论（按价值降序）

- SBR 判定锚字面量而非形态数：`skill attack bonus rate` 36,560 处、`[skill bonus rate]` 7,029 处（扫描面 432,783 个 .equ）必须双归零；最大漏删源是 A4 `[unique stat by condition] <int> skill attack bonus rate` ≈24,700 处，样例 archer/weapon/cbow/117020014.equ:101-105 | 来源:work/review/checklist_v2.md:13-24,90 | 落点:新建 通用知识区/115US-EXE/装备SBR清除口径.md | 类型:方法/机制
- F1/F2 只能按块深度判，不能文本匹配——文本匹配把 `[combat specific info]` 镜像块同名标签算进去，造成 187 件被数成 60 件 | 来源:work/renovation/sbr_strip_plan.md:15-18、work/renovation/effect_signature.md:213-224 | 落点:同上 | 类型:口径
- 三形态实测：F1 顶层 5,333件/5,579处、F2 镜像 1,450件、F3 条件壳 5,231件/11,172处（≈2.1处/件），并集 11,651件/18,201处；同件多处必须按区间从后往前删 | 来源:work/renovation/sbr_strip_plan.md:24-29,68-76 | 落点:同上 | 类型:数字/方法
- 三套分母不可混：catalog 子集 67,874 → 4,866 sbr件；全明文树 432,783 → 11,651件；字面量 18,201处。历史 F3 5,231 与本轮"纯壳"21,150 说的是两件事，后者含 18,412 件旧世代 `[time]` 形态 | 来源:work/effectlib/实证_效果机制.md:186-204 | 落点:新建 装备SBR清除口径.md | 类型:口径
- 真原版是 `D:/Game/DNF/Script.pvf`（761,719,127B、5,650,173 条目），与现役同 id 同路径 647/647 命中；读时设 `PVF_CLIENT_EXE=90-CNC/DNF.exe` 且不设 `PVF_SKDAT`；`90server/` 是 70/85 级版本，对 115 世代 0 命中 | 来源:work/renovation/effect_signature.md:203-211、work/uplift/classic_map.md:5-19 | 落点:新建 90CN装备对照与经典回归.md | 类型:方法
- 463 件逐块签名：原版 if/then 块 463/463 完整保留，现役每件恰好 +1 块，参数差异 0——还原 = 删那 1 个 `hp>0%` 壳块，不是恢复参数 | 来源:work/renovation/classic_samples.md:10-17 | 落点:同上 | 类型:机制
- 463 件三分：272 有经典结构（删壳后中位 −17.2pp）、191 原版零效果（−21.3pp）、60 原版顶层 sbr 数值不动 | 来源:work/renovation/classic_samples.md:57,78-83 | 落点:同上 | 类型:数字/边界
- `[combat info]`/`[combat specific info]` 内 sbr（1,130 件）是展示汇总，同 appendage 必同 sbr，删它实装零影响；顶层 3,490 才是实装字段，其中 2,853 件无 appendage | 来源:work/uplift/classic_map.md:33-47 | 落点:装备SBR清除口径.md | 类型:机制
- 全库效果结构（103,185 件）：零效果 63,227（61.3%）／纯壳 21,150（20.5%）／壳+真 7,803／纯真 11,005；含壳 28,953（28.1%） | 来源:work/effectlib/实证_效果机制.md:7-16 | 落点:新建 装备效果原语与条件谱系.md | 类型:数字
- 与 90CN 分组：A 可恢复 1,365 / B 原版零效果 15,726 / B′ 无此 id 4,059 / C 原版保留仅多壳 2,687 | 来源:work/effectlib/实证_效果机制.md:65-72 | 落点:90CN装备对照与经典回归.md | 类型:数字
- 文案与字段错位 6,827/17,102 = 39.9%（例 117020089 字段 25/文案 46）；改字段必须同批改 `basic_explain_*`，否则玩家看到的值仍是错的 | 来源:work/effectlib/实证_效果机制.md:207-222 | 落点:03_装备与掉落.md §效果 | 类型:数字/机制
- 单位实证：`[probability]` 1:1（2,773/2,886）、`[cooltime]` 毫秒（1,935/2,103）、`[duration]` 毫秒（660/767）、三速字段=文案×10（322/397，等于文案 0 例）、技攻 1:1、百分号全表 `%%`（61,241 条含 %%，单 % 为 0） | 来源:work/effectlib/实证_效果机制.md:158-166、work/renovation/text_table_evidence.md:24-46 | 落点:装备效果原语与条件谱系.md | 类型:数字
- APD `change status` 名歧义：`physical/magical attack` 是力量/智力、`...defense` 是体力/精神，装备攻防必须用 `equipment` 前缀；攻速/移速/施速 flag0 的 250=25pp、暴击 12=12pp，不能同用 ÷10 | 来源:work/balance_v4/apd_report.md:17 | 落点:APD外部载荷与装备计数.md（追加） | 类型:口径/边界
- APD 闭包：358 APD/1,070 引用、353 仍有应用者、494 APD-文件对/381 文件；64 份 dummy 三数组全空；373 只条件端、483/484 只移除端，不给第二份收益 | 来源:work/balance_v4/apd_report.md:5,29、apd_final_report.md:15 | 落点:同上 | 类型:数字/边界
- 计数生产者：853 按品级取最高 6 部位权重（6 史诗 54%／6 传说 42%／6 神器 30%），计数伤害只在调用者 `[then]` 计一次 | 来源:work/balance_v4/apd_report.md:31 | 落点:同上 | 类型:机制
- 特殊原生载荷：283 后跳后下一次冲撞 +600%（局部攻击，非全伤）；258 每 500ms 刷新 10s 印记、44444 固定伤害；317 第 10 层释放唯一沙尘根 9000226（30 柱×2=60 标准攻击，上界约 4.51%）；405 防具精通 17 职业 static data 全零 | 来源:work/balance_v4/apd_report.md:33、apd_final_report.md:11-13 | 落点:同上 | 类型:机制/数字
- 效果谱系按"玩家多出什么动作"互斥分 E00–E11，附 267 条 90CN 语料占比与现役可落地件数（E01 指令 1,393/`[use command]` 645、E02 槽 48/层 444、E03 PO 1,535/召唤 111…E11 `[weakness]` 73 件参数未证） | 来源:work/effectlib/效果库_v2.md:22-35、实证_效果机制.md:224-241 | 落点:装备效果原语与条件谱系.md | 类型:机制
- C 级禁用：`[summon]`/`[change skill]`（.equ 0 例）、`[piece set ability]`（只在 setitem）、`[change status on change hp]`（115 全库 0 例）；官方样例的绝对伤害/绝对防御/伤害修正/破甲/破武器 8 字段在 115 为 0 实例 | 来源:work/renovation/mechanics_library.md:239-246、effect_library_v1.md:57-64 | 落点:装备效果原语与条件谱系.md | 类型:边界
- 出处门：只有 `通用知识区/PVF/官方注释样例库/` 与 `字段词典/` 算出处，`mechanics_library.md` 等二手归纳不算；`[stat by condition]` 是 115 现役写法、不是经典语法；`final attack`/`mp regen last rate`/`combat specific info` 命中 0 不可溯源 | 来源:work/review/checklist_v2.md:142-192 | 落点:同上 | 类型:边界
- 提升率判据：只看 `uplift_vs_band_median`（同 band×slot leave-one-out）±10 绝对百分点，越界 ≤1pp 记 `pass_noise` 不处理；`combined` 面板分母是常数不得作判据；条件折扣真实触发 ×0.5、`hp>0%`/单人/`[time]` 恒真 ×1.0 | 来源:work/uplift/report.md:9-29、final.md:22-27、audit_fixes.md:415-417 | 落点:02_数值平衡基线.md §6 | 类型:方法/口径
- 目标模板 = 部位基值（武器 50/其余 25）× 稀有度系数（r0 .4/r1 .5/r2 .6/r3 .7/r4 1/r6 .8/r7 1.5/r8 1.3）→ 武器 r2 30/r3 35/r4 50/r6 40/r8 65；4,828 件中 4,825 件在 ±10pp 内，3 例外为 104040021（58.11% vs 47%）、100390013、100340348 | 来源:work/review/checklist_v2.md:211、设计与交付_v3.md:60,66 | 落点:02_数值平衡基线.md §6 | 类型:数字
- 115 世代集合定义式：catalog `min=115 & grade∈116..122` = 2,086 件，其中 /weapon/ 647（r2 44/r3 43/r4 86/r6 262/r8 212）；id 100370000（common/etc、rarity=0）是无阶梯边界件须排除 | 来源:work/uplift/final.md:50-54、checklist_v2.md:16 | 落点:03_装备与掉落.md | 类型:口径
- 属强分母：90CN 公式 `A/(220+H)`，220 是换算系数、470 是基准角色属强；现役写 `/470` 等价 H=0，比 H=470 高 1.47×（690/470）；实测换分母只让中位差 0.3%、跨中位 0 件，而"物攻计不计入"影响 18.8% 件 | 来源:work/review/review_1_preview_115.md:95-100 | 落点:02_数值平衡基线.md §6 | 类型:口径
- LLA 件必须取 100 级端点：`[equipment physical attack] 83 76 1036 946` 取首值 panel 1.66%、取 100 级列 34.26%；67,874 件里 66,047 件现役 `[minimum level]=1` 不得用于分带 | 来源:work/renovation/batch_1c_rationale.md:20-25、README.md:83 | 落点:02_数值平衡基线.md §6 | 类型:方法
- 702 条遗留 `[skill levelup]` 裁定：删 700 条、改号 2 条（at gunner 59→276，同在 ATGunner/MechaDrop.skl，104010043 +3/104010449 +2），涉 274 文件；660 条为失效 TP（原件有 `[feature skill type] 1`）；27 条 90CN 亦无注册不得猜名 | 来源:work/balance_v4/legacy_audit.md:7-14,24-44 | 落点:03_装备与掉落.md §效果 | 类型:方法/数字
- 90CN 80 级以上设计构成（1/10 抽样、746 件）：`[if]/[then]` 49.5%、`[cooltime]` 23.9%、`[probability]` 21.6%、`[appendage]` 12.9%、`[passive object]` 5.0%、顶层 `[skill bonus rate]` 0 件；r6 里纯面板件同样成立 | 来源:90CN装备设计观察.md:8-24,49-53 | 落点:90CN装备对照与经典回归.md | 类型:数字/方法
- 改造槽是独立加成层：件内只有 `[custom ability type] artificial weapon upgrade` + `[custom ability count] 1` 不带值；同为 r8 的 126 件不带槽与 84 件带槽内联技攻都是 37；选项表按品级平加 12/14/16/18 | 来源:work/renovation/upgrade_stack_evidence.md:6-52 | 落点:装备效果原语与条件谱系.md | 类型:机制

## B. 已在正文、无需搬运
- .equ 标签流解析、行首 TAB 语义、LLA 白名单
- 90CN tooltip 排版、数值色与专属面板 hook
- 两套随机属性系统与 `[create random option]` 槽语义
- LLA(1,100) 归一与稀有度倍率权威表
- 掉落池/排除表与 CN 双条目闪退教训
- `[appendage]` A 级、`[summon]`/`[change skill]` 0 实例
- 装备形态 `[Temporary]` 双条目
- APD 外部读链（145A22F4E/1471F99F0）

## C. 已作废/被否决
- F1 3,490／F2 1,130／F3 463：实测 5,333／1,450／5,231；463 只是 115 世代 B1+B1b，铺量前分母必须先对齐
- "原版有 sbr 187 件"：把 `[combat specific info]` 镜像块重复计数，正确为 60 件
- 旧 A2/A3 样板方向（先补通用技攻壳到目标、再贴回原版效果）：被用户否决，原版效果沦为装饰且叠加强度未并核算
- A2 口径"主指标=六池、面板不计"与"±20% 相对带宽"：已被 combined + ±10pp 绝对带取代；README §8 裁定 A/G 仍写旧值，照执行会错
- "所有条件块一律 ×0.5"：把 `hp>0%` 恒真也折了一半，旧表数值系统性偏低约一半（r4 词条应为 29% 而非 14.5%）
- T04"115 已无 appendage.lst、APD 全部编译进 EXE"：已被 145A22F4E 解码 `List/Appendage.lst`、1471F99F0 读 `Appendage/` 前缀推翻
- "36.89% 技攻 ≈ 20% 收益"的换算：模型不成立，相关预算已重做
- "防具是空壳／115 防具偏低=解析缺口"：抽 40 件 r4 防具 19 件本带 sbr；全库 55 件 `[fix ability info list]` 全在 LLA 旧装层、115 世代 0 件

## D. 明确未闭合、不可当结论
- `[weakness] 75 20` 两参数含义（73 件实例，首用须实机验 1 件）
- `[add absolute damage buff]` 首参 -1/0 的语义差异
- `[summon monster]` 上限与回收、`[item aura]` 是否参与实际战斗数值（363 件无文案）
- `artificial weapon upgrade` 类型定义不在 PVF（1,735 个 customability 文件只定义 5 个类型），是否叠乘未证 → 83 件标 `upgrade_stack_pending`
- 力智基准 H 实测值缺失，H=115 口径无法定稿；"物攻/魔攻计不计入提升率"未裁
- `mp regen last rate` 在 647 件中无带文案样本，"MP 回复量 +100%%"属推断
- 258 印记刷新与到期交互、317 柱命中与叠层过期：只有静态上界（4.51%/19.75%），非实测
- 405 防具精通"17 职业 static data 全零 → 原乘数无非零输入"属静态推断，未实机

补充说明：`work/renovation/batchA_ds/sbr_strip_plan.md` 与 `work/renovation/sbr_strip_plan.md` 内容逐字相同（重复副本），C 类第 1 条对两份都适用。任务区根目录的 `效果库_v2.md`/`实证_效果机制.md` 与 `work/effectlib/` 版本只差一行"历史设计已覆盖"的表头，引用任一份即可。全部路径相对 `./任务区/全装备翻新_20261017/`。
