#pragma once
#include "../tooltip90/final_hit_rules.h"

namespace equipment_conditions {
inline constexpr int NearbyBleedingFirst = -964120;
inline constexpr int NearbyBleedingLast = NearbyBleedingFirst + 3;

inline int NearbyEnemiesWithStatus(void* actor, int type, int radius, int maximum) {
    using namespace final_hit;
    auto* scene = Virtual<void*(__fastcall*)(void*)>(actor, 0x130)(actor);
    if (!scene) return 0;
    const auto count = Native<int(__fastcall*)(void*)>(0x5df0410)(scene);
    const auto getObject = Native<void*(__fastcall*)(void*, int)>(0x5df0390);
    const auto activeObject = Native<void*(__fastcall*)(void*)>(0x50be260);
    const auto enemy = Virtual<unsigned char(__fastcall*)(void*, void*)>(actor, 2680);
    const auto distance = Virtual<int(__fastcall*)(void*, void*, unsigned char)>(actor, 0x10);
    const auto hasStatus = Native<unsigned char(__fastcall*)(void*, int)>(0x5c243b0);
    int affected = 0;
    for (int i = 0; i < count; ++i) {
        auto* object = getObject(scene, i);
        if (!object || !activeObject(object) || !enemy(actor, object)) continue;
        if (Virtual<std::int64_t(__fastcall*)(void*)>(object, 0xbc0)(object) <= 0) continue;
        if (distance(actor, object, 0) <= radius && hasStatus(object, type) && ++affected == maximum)
            break;
    }
    return affected;
}
}
