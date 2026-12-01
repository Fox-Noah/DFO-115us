#pragma once
#include <cstdint>
#include "../tooltip90/final_hit_rules.h"

namespace blood_sunset_skill {
using final_hit::Get;
using final_hit::Native;
using final_hit::Virtual;

using SkillItems = std::int64_t(__fastcall*)(void*, void*);
using HpChange = std::int64_t(__fastcall*)(void*, std::int64_t, char,
    std::uint64_t, char, void*, std::uint64_t, char);
inline SkillItems skillItems{};
inline HpChange hpChange{};

inline void* Hat(void* actor) {
    auto* item = Virtual<void*(__fastcall*)(void*, int)>(actor, 0x1f08)(actor, 22);
    return item && Native<unsigned(__fastcall*)(void*)>(0x21b2820)(item) == 100341617
        ? item : nullptr;
}
inline bool LowHp(void* actor) {
    const auto hp = Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0xbc0)(actor);
    const auto maximum = Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0xbc8)(actor);
    return hp * 2 < maximum;
}
inline std::int64_t __fastcall Collect(void* entries, void* actor) {
    auto* player = Native<void*(__fastcall*)()>(0x5efafb0)();
    if (actor == player) {
        auto* item = Hat(actor);
        if (item && !LowHp(actor)) {
            auto* definition = Virtual<unsigned char*(__fastcall*)(void*)>(item, 1048)(item);
            if (entries == definition + 1224) return 0;
        }
    }
    return skillItems(entries, actor);
}
inline std::int64_t __fastcall SetHp(void* actor, std::int64_t hp, char a3,
    std::uint64_t a4, char a5, void* a6, std::uint64_t a7, char a8) {
    const bool owns = actor == Native<void*(__fastcall*)()>(0x5efafb0)() && Hat(actor);
    const bool wasLow = owns && LowHp(actor);
    const auto result = hpChange(actor, hp, a3, a4, a5, a6, a7, a8);
    if (owns && wasLow != LowHp(actor)) {
        static_cast<unsigned char*>(actor)[83908] = 1;
        Native<void(__fastcall*)(void*)>(0x5d19f70)(actor);
    }
    return result;
}
}
