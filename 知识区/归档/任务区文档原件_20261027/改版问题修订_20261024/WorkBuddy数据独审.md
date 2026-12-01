# WorkBuddy 数据独立审核（deepseek-v4.1-flash）

审核对象：两条冻结分支
A. APC 技能等级兼容（`Server/server/content/apc-balance/` + `script/aicharacter|contents`）
B. 装备攻击词条（`Server/server/content/custom-options/` + 30 ETC + 4 PO）

审核方式：只读正式源码／脚本／本任务报告；未启动 DNF_Start.exe／DFO.exe，未做游戏输入，未用 IDA，未打包／构建／Git 写入，未运行服务。
**限制声明**：本会话 PowerShell 被权限系统拒绝（无审批入口），因此无法执行 Python 复算、逐字节 diff、哈希或计数脚本。下文计数类断言只能做“报告间一致性 + 抽样与磁盘实际内容核对”，不能独立复算；凡此类均标 `unknown（未复算）`。

## 结论摘要

| 项 | 结论 | 阻断 |
| --- | --- | --- |
| A 技能等级兼容（映射／范围／幂等／不改 HP·AI） | pass（静态） | 否 |
| A 计数 1659／1412／18632／7670／4233／9195 | unknown（未复算，报告间自洽） | 否 |
| B 数量 1/2/3、单概率单 CD、偏移 −12/+12、−24/0/+24 | pass（逐档核对实际 ETC） | 否 |
| B 日轮 70% 私有 ATK、team100 保留、零伤根因保持未知 | pass（静态） | 否 |
| B 冴手 320ms 父动画 vs 650ms 延迟 → 可见帧立即生成 | pass（原件/改件逐行对照） | 否 |
| B 共享 8085／9000042／9000043 未改、私有 ID 注册 2 对 | pass | 否 |
| B 31 修改／4 新增／35 路径／重复预览 0/0／26 测试 | pass（与磁盘路径集合一致） | 否 |
| 实机效果（伤害／命中／数量表现） | **未验证**（按归属由用户实机） | — |

**未发现阻断项。** 未运行游戏，故以上任何 pass 均不代表实机效果通过。

## A. APC 技能等级兼容

### A1 映射源 = talent-skills samples（关键要求）— pass
`Server/server/content/apc-balance/skill_compat.py:71-72` 读取 `talent-skills/design.json`；
`:90-99` 用 `skill['samples']` 做“最近原始等级、等距取低 rank”（`:97` 的 `key=(abs(samples[rank-1]-level), rank)` 正是等距取低）。
未出现任何“学习等级上限／new_maximum”参与的映射；`samples` 为空才跳过（`:90`）。**满足“按 samples 旧 rank→新 rank，而不是学习 cap”。**

### A2 仅被 talent 管理的 (job,skillid) 可改 — pass
`:76` `managed={(r['job'],r['id'])}`；`:89-91` 非管理、`level<=0`、无 samples 一律 `continue`。
三个清单齐备：`WIDTHS={'skill':2,'quick skill':2,'custom skill level':4}`（`:18`）。
0／负数哨兵因此绝不进入编辑列表，与 `apon…aic-source-verification.json` 的 `zero_or_negative_sentinel_entries_preserved: 4233` 逻辑一致（数量未复算）。

### A3 重复应用必须 noop（不得 15→2 再 2→1）— pass
`project()` `:122-126`：`current==target` 直接 `continue`；`current!=source` 抛错。
即第二次 apply 时字段已是 after，直接跳过，不会二次映射。
佐证：`apc-skill-idempotence.json` `files_modified: 0`（同一冻结 plan 再跑）。逻辑上也无法出现 15→2→1，因为编辑按 (tag,ordinal,row) 定位，同一字段不会被两条编辑命中。

### A4 范围外原文一致 — pass
`apply()` `:150` 用 `masked()` 把被改 rank 数字替换成占位符后整文件比较，`!=` 即抛错；`:162-165` 写盘后**重新读盘**再反向投影必须 noop。
生成端 `:87-99` 只产生三类 tag 的等级 token 编辑，不触碰 `[additional character status]`、`[character status rate]`、`[skill correction]`、装备与 HP/AI 字段。**本分支不含任何 HP／攻击倍率／AI 字段写入。**

### A5 实际落盘抽样（独立于报告）— pass
- `script/aicharacter/swordman/kagemaru/kagemaru.aic:14` `5 4 8 3 18 4 60 1 77 3 46 6`；`:17` `13 1 16 3 26 1 11 6 …`
  与 `skill_changes.json:1` 该文件 9 条编辑（`5:20→4`、`8:10→3`、`77:13→3`、`13:9→1`、`16:10→3`、`11:10→6`、`181/182:2→1`、`186:7→1`）逐条吻合；未编辑项 `26/29/80/28/25/184/173/179/187/178` 原值保留。
- `script/aicharacter/swordman/dale/dale.aic:14` `175→1`、`:17` `11→6`，与 `apc_skill_audit.json` 样本（old 7→1、13→6）一致。

### A6 原生边界正当前提 — pass（fixture 级）
`native_skill_bounds.json` `contract` = “level-1 >= vector length returns zero；有效 rank 读实际行”，cases 覆盖 rows=1/10/20 与 rank 0/边界/越界，`actual_code: 0x145ed2690 / 0x145ed30a5`。**与“不能夹到末行”一致，该项确属兼容修复而非夹取。**

### A7 计数类断言 — unknown（未复算）
`apc-skill-source.json`: 1412 / 18632 / unrelated 0 / readback true；`aic-source-verification.json`: 1659 注册、1412 唯一文件、48546 条目、7670→0、4233、9195、幂等。
发现两处**口径差**（不构成矛盾，但说明这些数字来自不同脚本，不能互相校验）：
- 注册 1659 与唯一文件 1412 差 1 个“同路径多注册 ID”别名（README 明示允许）。
- `apc_skill_audit.json` 为 1413 个 id / 7669 越界 / 48531 条目；其脚本 `apc_skill_audit.py:18` 在 `[minimum info]` 少于 2 行时整文件 `continue`，因此与验证脚本的 48546／7670 属不同分母。
结论：**内部自洽、无相反证据，但 18632／7670 等数字本会话无法独立复算**。

### A8 残留风险（非阻断，需后续定向）
`skill_compat.py:80` 容量只取**第一张** `level info` 表 `tables[0]`；`apc_skill_audit.py:8` 同样只看 `sizes[0]`。若某技能的客户端读取表不是第一张（或各表行数不等），clamp 上限可能与实际消费表不符。这是“按 tables[0] 推定容量”的假设，未在本次冻结源中证伪。

## B. 装备攻击词条

### B1 数量成长 1/2/3 — pass（逐档实测）
`attack_procs.py:28-31` `1+(level-1)//5` → 1-5:1、6-10:2、11-15:3，与 `plan.json:42-58` `quantity_levels` 一致。
磁盘核对：L1 `option_56084.etc`(8%/3000ms) 1 枚；L6 `option_10448.etc:17-24` 2 枚；L8 `option_56085.etc:17-24` 2 枚；L11 `option_10452.etc` 3 枚；L14 `option_10455.etc:17-28` 3 枚；L15 `option_56086.etc:17-28` 3 枚；冴手 L6 `option_28944.etc` 2 枚、L15 `option_28953.etc:2431-2442` 3 枚。

### B2 只一次概率/CD 门 — pass（含反例排查）
`attack_procs.py:41-54` 只重建一个连续 PO 块序列（`:46-47` 还强制块间无其他内容），概率与冷却只在 `[if]/[then]` 外层出现一次。
实测：`option_10448.etc:8-24` 单 `[cooltime] 2643`＋单 `[probability] 11`＋2 个完整 PO 块；`option_56086.etc:8-28` 单 2000/单 18/3 块。**未发现“每枚各自掷概率”或“每枚各自冷却”的反例。** `test_attack_procs.py:29-46` 对 30 个等级断言 `[cooltime]/[if]/[then]==1`、`[probability]==1(日轮)/0(冴手)`。
（冴手原生无 `[probability]`，实测 `option_28939.etc:2422-2434` 亦无，属保留。）

### B3 偏移 −12/+12、−24/0/+24，原 Z 与其余参数保留 — pass（字段位有原生样本佐证）
`:49-53` 仅改第 3 个数字，其余按族硬编码保留：
- 日轮 `9102000 0 X 50 55 0 DragonHeadEnergyBall.ptl`（`option_10444.etc:18`、`10448:18/22`、`56086:18/22/26`）；
- 冴手 `9102001 0 X 0 99 0`（`option_28939.etc:2432`、`28953:2432/2436/2440`）。
**“第 3 个数字=平面偏移”不是空推**：原生同样本 `script/equipment/character/common/ring/100322313.equ:104-138` 同一 `[then]` 内 9 个 140175 块，第 2 个数字按 70…495 递增（时序），第 3 个数字按 −40/+40/−15/+20… 正负交替（位置铺开），与本次改动位一致。
注：该原生样本把第 2 个数字当时序用，本次固定写 0 是“保留原 0”，不是丢失原值（原日轮行即 `8085 0 0 50 55 0`，见 `对象核查.md:16`）。
仍属推断的部分：第 3 个数字是否为纯 X（不含 Z）未被本会话证明；Z 主张依赖于 `50/55/0`、`0/99/0` 原位不变。

### B4 说明数字与 CD 约数不得反写 — pass（含反例排查）
`:55-62` 说明中的秒数由**真实 `[cooltime]` 毫秒**推导（`half()` 后若 `*1000 != cooldown` 才加“约”），概率同样从 body 读取。
实测自洽链：L1 3000→“3秒”（`56084`）；L2 2929→“约3秒”，8→9%（`10444:8,16,23`）；L6 2643→“约2.5秒”，11%（`10448`）；L14 2071→“约2秒”，17%（`10455`）；L15 2000→“2秒”，18%（`56086`）；冴手 L1 1500→“1.5秒”，L15 500→“0.5秒”。
插值核对：L2=3000+(2500−3000)/7≈2928.6→2929；L6=3000−500×5/7≈2642.9→2643；L14=2500−500×6/7≈2071.4→2071；概率 8→12 与 12→18 的同式插值同值吻合。**没有发现“把约数反写回 [cooltime]”的反例**；`test_attack_procs.py` 亦断言 body 不变、只改说明。

### B5 家族／等级 ID／非目标词条不变 — pass（静态）
`plan.json:59-94` 与 `design.json` 的 `growth.families.sun_projectile.ids=[56084,10444..10449,56085,10450..10455,56086]`、`gbf_lightning.ids=[28939..28953]` 一致（1/8/15 档锚点即 56084/56085/56086）。
`attack_procs.py:34-36` 对族外直接原样返回；`:100-116` 只重写两族的 `levels` 与对应 `definitions`；`test_attack_procs.py:19-27` 断言非目标族与 `definitions` 完全相等。`source-verification.json` `non_target_families_equal/untouched_effect_conditions_equal` 为 true（未复算）。

### B6 日轮：私有等价 70% 武器魔攻、team100 语义保留、零伤根因保持未知 — pass
`sun_projectile/fireball.atk:2-7` `[damage bonus new] 70` + `[magic]` + `[weapon damage apply] 1`；对照原件 `passiveobject/actionobject/spc/_burnfire/attackinfo/attack.atk:2-3` 旧 `[damage bonus] -30`，转换只此一处（`attack_procs.py:76`，并由 `test_attack_procs.py:48-61` 用“原件+单点替换==改件”反证无其他差异）。
`sun_projectile/root.obj:30-31` `[team] 100` 保留；`:12-15` 仅把相对 `Action/body.act`／`AttackInfo/attack.atk` 指向私有绝对路径，其余照抄原件。
零伤根因：`final-receipt.json:19`／`source-verification.json:11` `sun_zero_damage_root_cause_proven: false`，`实施记录.md:9`／`对象核查.md:20` 明确“不称已修”。**口径正确，未发现夸大。**

### B7 冴手：320ms 父动画取消 650ms 延迟 → 可见帧立即生成 — pass（逐行对照原件）
原件 `refit_v5/48610/cf38643c_power_beam2.act:13-29`：`[FRAME] 3 3` + `[DELAY DO BEHAVIOR] ME 0 650` + 行为创建 9000043/level1/pos 0,0,0 + `[DESTROY]`。
改件 `local_custom_options/lightning/strike.act:13-29`：同帧、同 INDEX/LEVEL/POS/DESTROY，仅 `[DELAY DO BEHAVIOR] ME 0 650`→`[DO BEHAVIOR] ME 0`，且无 `650` 残留（`:15-17`）。父 OBJ `root.obj:10-11` 指向新 act，`[on end of animation]` 与 5000ms 保留。
子攻击 88%：`refit_v5/48610/4a16d1f3_echeverralightning2.atk:3,22-25` `[physic]` + `[damage bonus new] 88` + `[weapon damage apply] 1`，与 `final-receipt.json:36-44` 的 `child_id 9000043 / immediate_frame 3` 一致。
生命周期结论的证据在 `对象核查.md:62-74`（弱引用任务、`1458E1CB0`/`1458E20C0`/`146F92E80` 回收契约），本次未复核 IDA，仅核对“改法确实去掉了延迟依赖”。

### B8 共享来源未改 — pass
- `script/list/passiveobject.lst:11736` 8085 仍指 `PassiveObject/ActionObject/SPC/_BurnFire/Body.obj`；`script/passiveobject/actionobject/spc/_burnfire/body.obj:13-15` 仍为相对路径原件；共享 `attack.atk:2-3` 仍 `[damage bonus] -30`。
- 9000042/9000043 在 `list/passiveobject.lst:166554-166557` 原样；两份 OBJ/ACT/ATK 均**不在** `paths.txt`，未被写入（`装备攻击词条/paths.txt` 只列 30 ETC + `list/passiveobject.lst` + 4 个私有文件）。

### B9 私有 PO 注册 — pass
`list/passiveobject.lst:166938-166941`：`9102000→…/sun_projectile/root.obj`、`9102001→…/lightning/root.obj`，仅两对、位于文件末尾，与 `receipt.json:95-98` 的 `appended_utf8` 完全一致；`attack_procs.py:86-96` 只在缺失时追加，重复应用不会重复注册（`plan.json` 0/0 佐证）。

### B10 交付计数 — pass（与磁盘一致）
`paths.txt` 35 行 = 30 ETC + `list/passiveobject.lst` + 4 新对象文件；`final-receipt.json:3-8` 31 修改／4 新增／重复预览 0/0／26 测试；`定向测试.log:3` `Ran 26 tests … OK`；`test_attack_procs.py` 实为 5 个用例（幂等/身份、单触发多发、日轮契约、冴手帧、私有 ID 注册），与 26 总数的其余部分来自 `test_content`／`test_precision` 的说法一致（未复跑）。

### B11 保留推断（非缺陷，需实机/后续）
1. `[damage bonus new] 70` 是否**数值等价**于旧 `-30`（=0.70 倍武器魔攻）属项目已证字段含义的沿用，本次未在客户端复核；字段本身在 115 语料中真实使用（如 `refit_v5/140017/*.atk` 等）。
2. 冴手 `root.obj` 无 `[team]`，即沿用创建链 team；`对象核查.md:80-82` 已把 EQU opcode17→owner/team 继承列为未闭合，本分支未越界宣称。
3. 多枚落点是否同时命中、日轮是否仍零伤，均属实机项。

## 阻断项

无。两条冻结分支在静态层面与各自报告一致；未发现映射、排序、offset 位、重复概率、说明数字或 CD 约数反写的具体反例。

## 未验证 / 交回主控与用户

- 全部计数（18632、7670、4233、9195、48531/48546、31/4）本会话未能独立复算（PowerShell 被拒，无法执行 Python）。
- PVF 打包、服务加载、客户端伤害与命中表现、日轮零伤根因 —— 均未验证，也不在本次静态审核范围内。
