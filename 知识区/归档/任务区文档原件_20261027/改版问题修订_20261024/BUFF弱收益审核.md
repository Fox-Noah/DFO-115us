# BUFF弱收益只读审核

已读取156份正式规则及对应当前SKL的说明、动态tooltip绑定、原生加成声明和等级表。未修改正式源、运行客户端、打包、构建或操作Git。骑士由父任务单独处理。

## 建议调整的主收益

| 技能 | 当前基础→末级 | 建议基础→末级 | 目标列 |
|---|---:|---:|---|
| 人剑合一（atswordman） | 2%→3.8% | 25%→43% | dungeon level列1 |
| 暴力抓取（fighter） | 4.5%→6.3% | 20%→38% | dungeon level列1 |
| 暴力抓取（atfighter） | 4.6%→6.4% | 20%→38% | dungeon level列1 |
| 死亡左轮（gunner） | 4.3%→8.2% | 30%→48% | dungeon level列1 |
| 死亡左轮（atgunner） | 4.3%→8.2% | 30%→48% | dungeon level列1 |
| 潜能爆发（gunner） | 3.5%→5.3% | 25%→43% | shared level列2 |
| 潜能爆发（atgunner） | 3.5%→5.3% | 25%→43% | shared level列2 |
| 光之兵刃（fighter） | 2%→2.9% | 20%→35% | dungeon level列0 |
| 黑暗释放（demonicswordman） | 10%→19% | 20%→35% | dungeon level列0 |
| 堕落之魂（priest） | 11%→20% | 25%→40% | shared level列0 |

每条完整旧值、目标值、表宽、scope、单位证据及理由在同名JSON。新增主伤害收益按整数百分点生成，raw值为百分点×10；保留各技能原始成长的相对形状。仅修改原生已绑定主收益列，PVP和其他技能参数不改。

## 需要避免的误判

- 人剑合一只有暴伤列1偏低。暴击列2是×1.0，已有20%-38%，保留。
- 女光兵的主增伤来自列0，`[increase all skill damage] 0`与工具统计同时指向该列，tooltip×0.1；固定列2不是主增伤。男版同名技能绑定×1.0，不能照搬。
- 生命源泉的自然回复说明使用列2×0.6，基础6156代表3693.6/分钟；且具有复活保护。保留其当前量，不把它当作肉食主义式0.1%微量回复。
- 机械改良主要增伤绑定列5，当前10%-19%；另有显著机器人移动/生命收益。元素点燃四标志为16%-25%，幻影化身还有多影/追加攻击价值，均不按一个首列盲改。

## 全覆盖归类

- parent_owned_knight_review: 9份。
- proposed_burst_gain: 10份。
- retain_existing_meaningful_gain: 95份。
- retain_hybrid_or_conditional_effect: 20份。
- retain_movement_utility: 16份。
- retain_original_permanent_mechanism: 5份。
- retain_resurrection_support: 1份。

逐项path、name与保留理由在JSON的coverage数组；总数156。保留理由是本轮对功能与当前收益的审核结果，不代表原生复杂行为或用户实机已经通过。实施与最终数值取舍由父任务和统一SKL owner完成。
