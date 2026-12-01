#pragma once
#include "conditional_skill_level.h"

namespace blood_sunset_skill {
using MaintenanceCost = float(__fastcall*)(void*, void*, int);
inline MaintenanceCost maintenanceCost{};

inline bool LowMpWithStone(void* actor) {
    if (!actor || actor != Native<void*(__fastcall*)()>(0x5efafb0)()) return false;
    auto* item = Virtual<void*(__fastcall*)(void*, int)>(actor, 0x1f08)(actor, 23);
    if (!item || Native<unsigned(__fastcall*)(void*)>(0x21b2820)(item) != 100350701) return false;
    const auto current = Native<int(__fastcall*)(void*)>(0x5c1aac0)(actor);
    const auto maximum = Native<int(__fastcall*)(void*)>(0x5c1ab30)(actor);
    return static_cast<std::int64_t>(current) * 2 < maximum;
}

inline float __fastcall Maintain(void* skill, void* actor, int level) {
    const auto value = maintenanceCost(skill, actor, level);
    if (!actor) {
        auto* control = Get<void*>(skill, 224);
        auto* reference = Get<unsigned char*>(skill, 232);
        if (control && Get<int>(control, 8) && reference) actor = reference - 48;
    }
    return LowMpWithStone(actor) ? value * 0.7f : value;
}
}
