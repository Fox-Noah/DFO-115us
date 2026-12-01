#pragma once
#include "dragon_series.h"
#include "flow.h"
#include "epic_jewelry.h"
#include "../tooltip90/final_hit_rules.h"
#include "../monster-companions/runtime.h"

namespace equipment_conditions {
inline float AttackInputScale(void* target, void* snapshot) {
    using namespace final_hit;
    auto* source = Source(snapshot);
    auto* actor = Character(source);
    if (!actor || !target || actor != Native<void*(__fastcall*)()>(0x5efafb0)()) return 1.0f;
    const auto input = dragon_native::AttackInput(actor, target) * flow_native::AttackInput(actor, target) *
        (monster_companion_native::IsCompanionAttack(source) ? 1.0f : epic_jewelry::AttackInput(actor));
    const auto item = monster_companion_native::WornId(actor, 16);
    switch (item) {
    case 100100791: case 100110738: case 100120684: case 100130696: case 100140512:
        return HasStatus(target, 11) ? input * 1.15f : input;
    default:
        return input;
    }
}
}
