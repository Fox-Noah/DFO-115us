# 宠物系统制作源

`scope.json` 固化主本体、旧本体、物品模板、档位、原动画和暂停名单。`battle_design.py` 维护外观和招式的对应关系，每个攻击段有实际命中时间、空间覆盖、元素、伤害份额和反应。`pet_effects.py` 维护辅助技能、常规宠物的特色效果和通用装备。`apply.py` 生成 CRE、EQU、SKL、OBJ、ACT、ANI、ATK 与精确登记表差异。原本体的资产和玩家物品 ID 仍可从映射查到。

## 制作和回读

1. 在游戏根目录执行 `python -X utf8 -B Server/server/content/pet-overhaul/apply.py stage <任务区>`。读取 `summary.json`、`battle-results.json` 和 `paths.txt` 核对本轮变化。前值压缩包只保存有变更的明文条目。
2. 执行 `python -X utf8 -B Server/server/content/pet-overhaul/apply.py apply <任务区>`。按每份文件的前值和后值摘要保护并行修改。
3. 使用现役 Pvf110 CLI 的 `sync-script script --paths <任务区>/paths.txt` 正式同步，并用 `工具区/pvf-readback-verify` 逐单元回读。同步需要现役 `script/.pvf-sync/manifest.tsv`。累计 GAF 只发布已打包的归档及实际需要的运行配套。

只修命中数据可执行 `apply.py stage-attacks <任务区>`，仅暂存当前设计生成的私有ATK，不连带应用CRE、装备或登记表变化。2026-11-05补齐共用生成器的 `[hit info]`：打击类型、血液类型、整数毫秒停顿、浮点受击延迟倍率四项缺一不可；默认20毫秒与1.0。怪兽宠物显式从其combat-balance.json传入停顿值。旧脚本漏项会把下一个攻击间隔750误作停顿；现役原生reader复现见[动作续修](../../../../知识区/维护记录/全宠物筛选_20261104/移动预览与属性续修_20261105.md#存活确认后的动作卡顿续查)。

`prepare_scope.py` 用于从首轮审计材料建立基线，要求初始 CRE 注册、逐项分档和取证抽帧。日常调整招式维护 `scope.json`、`battle_design.py` 与 `pet_effects.py`，使用以上生成和同步入口。

可装备宠物的通用自动拾取已移除。`apply.py stage-pickup <任务区>` 按装备登记表清理旧通用效果及对应旧说明，完整制作也应用该清理。怪兽宠物生成器不再添加通用拾取效果。

宠物装备 EQU 可用 `apply.py stage-gear <任务区>` 定向制作。该入口和正式怪兽宠物生成器共用翻新作者，改变数值或候选名单后沿正式怪兽宠物入口同步生成客户端表和掉落策略。`pet_effects.py` 的两个私有请求编号由 `补丁合集/pet-overhaul/equipment_hooks.h` 消费，随 `DNFUI.dll` 和 PVF 一起部署。后续新的怪物支援和进化体系维护于[怪物支援单位](../monster-companions/README.md)。

技能释放沿原生宠物普通技与终结技入口。CRE 消费原动作和可用前后特效，攻击 SKL 在选定帧之后创建场内攻击对象。OBJ 的 ACT 按时间生成各攻击段。每段独立拥有攻击框和敌方目标 ATK。专职辅助的普通技使用原生增益或异常状态解除。常规技能的主人增益与攻击可在同一次施放中生效。旧本体和旧物品的身份映射以 `scope.json` 为准。最终玩家验证、逐项招式与装备条件触发的取证状态见 [宠物改版记录](../../../../知识区/维护记录/全宠物筛选_20261104/设计与制作.md)。
