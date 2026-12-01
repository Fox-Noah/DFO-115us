#pragma once
#include "flow_data.h"
#include "dragon_series.h"
#include "target_status_count.h"
#include "vow.h"
#include "../core-buffs/runtime.h"

namespace flow_native {
using namespace flow_data;
using dragon_native::HasAppendage;
using dragon_native::HasStatus;
using dragon_native::StatusType;
using final_hit::Get;
using final_hit::Native;
using final_hit::Virtual;

struct ShieldBreak {
    void* owner{};
    void* scene{};
    std::uint32_t at{};
    bool waiting{};
};

inline thread_local ShieldBreak shield;

inline bool RelevantShield(void* actor) {
    return actor && actor == core_buffs::LocalPlayer() && HasAppendage(actor, ShieldSix);
}

inline bool CurrentShield(void* actor) {
    return shield.owner == actor && shield.scene == Virtual<void*(__fastcall*)(void*)>(actor, 0x130)(actor);
}

inline void AfterHit(void* target, bool hadShield) {
    if (hadShield && !vow::Shielded(target))
        shield = {target, Virtual<void*(__fastcall*)(void*)>(target, 0x130)(target), core_buffs::ActorTime(target), true};
}

inline void Release(void* actor) {
    if (!actor || shield.owner == actor) shield = {};
}

inline double DamageTaken(void* actor) {
    return RelevantShield(actor) && CurrentShield(actor) &&
           core_buffs::ActorTime(actor) - shield.at < 3000 ? 0.8 : 1.0;
}

inline bool HasDream(void* actor) {
    auto* manager = Virtual<void*(__fastcall*)(void*)>(actor, 0xbe0)(actor);
    auto* status = manager ? resource_events::Counter(manager, DreamStatus) : nullptr;
    if (!status) return false;
    const auto* data = Virtual<const unsigned char*(__fastcall*)(void*)>(status, 0x198)(status);
    int duration{};
    Native<void(__fastcall*)(const void*, int*)>(0x6e920a0)(data + 0x50, &duration);
    return duration > 0;
}

inline bool Selector(int identity) {
    return identity >= PoisonCount && identity <= ShieldRecover;
}

inline bool Check(void* actor, int identity) {
    if (identity == DreamActive) return HasDream(actor);
    if (identity == SafeHit)
        return HasAppendage(actor, DashGrace) || Virtual<unsigned char(__fastcall*)(void*)>(actor, 0x1010)(actor);
    if (identity == ShieldRecover) {
        if (!CurrentShield(actor) || !shield.waiting || core_buffs::ActorTime(actor) - shield.at < 5000)
            return false;
        shield.waiting = false;
        return true;
    }
    static const auto poison = StatusType(L"poison");
    return equipment_conditions::NearbyEnemiesWithStatus(actor, poison, 500, 4) == identity - PoisonCount + 1;
}

inline float AttackInput(void* actor, void* target) {
    static const auto burn = StatusType(L"burn");
    return HasAppendage(actor, BurnFour) && HasStatus(target, burn) ? 1.15f : 1.0f;
}

inline double SkillRate(void* actor, void* target, int attackKind) {
    const auto& types = dragon_native::DamageStatuses();
    double result = 1.0;
    if (HasAppendage(actor, BleedFour) && (HasStatus(actor, types[0]) || HasStatus(target, types[0])))
        result *= 1.16;
    if (attackKind >= 2 && HasAppendage(actor, ShockSix) && HasStatus(target, types[2]))
        result *= 1.18;
    return result;
}
}
