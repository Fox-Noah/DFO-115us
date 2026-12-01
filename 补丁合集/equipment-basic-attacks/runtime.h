#pragma once
#include <cstdint>
#include <cstring>
#include "data.h"

namespace equipment_basic_attacks {
template<class T> inline T Read(const void* p, std::size_t n) {
    T result{}; std::memcpy(&result, static_cast<const unsigned char*>(p) + n, sizeof result); return result;
}
template<class F> inline F Virtual(void* p, std::size_t offset) { return Read<F>(Read<void*>(p, 0), offset); }
inline float Factor(void* actor, std::uintptr_t caller, std::uintptr_t image) {
    bool configured = false;
    for (const auto& rule : Rules) configured |= rule.caller == caller;
    if (!configured) return 1.0f;
    if (!actor || actor != reinterpret_cast<void*(__fastcall*)()>(image + 0x5efafb0)()) return 1.0f;
    float multiplier = 1.0f;
    constexpr int slots[]{12,14,15,16,17,18,19,20,21,22,23,24,25};
    for (const auto slot : slots) {
        auto* item = Virtual<void*(__fastcall*)(void*, int)>(actor, 0x1f08)(actor, slot);
        if (!item) continue;
        const auto id = reinterpret_cast<unsigned(__fastcall*)(void*)>(image + 0x21b2820)(item);
        for (const auto& rule : Rules)
            if (rule.equipment == id && rule.caller == caller) multiplier *= rule.multiplier;
    }
    return multiplier;
}
}
