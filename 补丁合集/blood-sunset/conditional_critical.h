#pragma once
#include <limits>
#include "conditional_mana_cost.h"

namespace blood_sunset_skill {
using DamageBuild = std::int64_t(__fastcall*)(void*, void*);
using CriticalCheck = char(__fastcall*)(void*, float*, void*);
using SecondaryCritical = char(__fastcall*)(void*, void*, void*, float*);
inline DamageBuild damageBuild{};
inline CriticalCheck criticalCheck{};
inline SecondaryCritical secondaryCritical{};
inline thread_local bool forceCritical{};

inline bool WearingSet(void* actor) {
    if (!actor || actor != Native<void*(__fastcall*)()>(0x5efafb0)()) return false;
    auto* stone = Virtual<void*(__fastcall*)(void*, int)>(actor, 0x1f08)(actor, 23);
    return Hat(actor) && stone && Native<unsigned(__fastcall*)(void*)>(0x21b2820)(stone) == 100350701;
}
inline bool Human(void* target) {
    return Native<bool(__fastcall*)(void*, int)>(0x5d742a0)(target, 0);
}
struct CriticalScope {
    bool previous;
    explicit CriticalScope(bool value) : previous(forceCritical) { forceCritical = value; }
    ~CriticalScope() { forceCritical = previous; }
};
inline std::int64_t __fastcall Build(void* target, void* snapshot) {
    auto* source = final_hit::Source(snapshot);
    auto* actor = final_hit::Character(source);
    CriticalScope scope(WearingSet(actor) && Human(target));
    return damageBuild(target, snapshot);
}
inline char __fastcall Secondary(void* target, void* source, void* random, float* factor) {
    auto* actor = final_hit::Character(source);
    CriticalScope scope(WearingSet(actor) && Human(target));
    return secondaryCritical(target, source, random, factor);
}
inline char __fastcall Critical(void* snapshot, float* factor, void* random) {
    if (!forceCritical) return criticalCheck(snapshot, factor, random);
    const auto previous = Get<float>(snapshot, 35);
    final_hit::Put(snapshot, 35, std::numeric_limits<float>::infinity());
    const auto result = criticalCheck(snapshot, factor, random);
    final_hit::Put(snapshot, 35, previous);
    return result;
}
}
