#pragma once
#include "../tooltip90/final_hit_rules.h"

namespace equipment_conditions {
using ResourcePredicate = unsigned char(__fastcall*)(void*, void*, void*, void*, void*);
inline ResourcePredicate nativeResourcePredicate{};

inline unsigned char __fastcall ResourceCondition(void* condition, void* source,
    void* target, void* owner, void* appendage) {
    using namespace final_hit;
    if (Get<int>(condition, 0) == 14) {
        const auto operand = *Get<const int*>(condition, 8);
        if (operand == -100050) {
            const auto hp = Virtual<std::int64_t(__fastcall*)(void*)>(owner, 0xbc0)(owner);
            const auto maximum = Virtual<std::int64_t(__fastcall*)(void*)>(owner, 0xbc8)(owner);
            return hp * 2 < maximum;
        }
        if (operand == -200050) {
            const auto mp = Native<int(__fastcall*)(void*)>(0x5c1aac0)(owner);
            const auto maximum = Native<int(__fastcall*)(void*)>(0x5c1ab30)(owner);
            return static_cast<std::int64_t>(mp) * 2 < maximum;
        }
    }
    return nativeResourcePredicate(condition, source, target, owner, appendage);
}
}
