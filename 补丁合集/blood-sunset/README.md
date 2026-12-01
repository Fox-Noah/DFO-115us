# 血色残阳客户端效果

`conditional_skill_level.h` 在原生装备技能汇总中按当前 HP 控制礼帽自身的全技能条目，并在 HP 跨过门槛后触发原生刷新；其他装备与词条仍按各自原规则汇总。`conditional_mana_cost.h` 接入发动和持续技能费用，根据当前 MP 对魔法石效果计算减耗。`conditional_critical.h` 在命中人形敌人时调用原生暴击计算，使两件套效果作用于当前攻击。

两件单装的人形增伤和套装暴击伤害由原生装备效果承担；资源条件共用 `../equipment-conditions/resource_predicates.h`。配方和更新入口见 `Server/server/content/equipment-balance/blood_sunset/`。
