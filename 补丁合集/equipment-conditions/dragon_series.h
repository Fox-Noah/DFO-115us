#pragma once
#include <Windows.h>
#include <algorithm>
#include <array>
#include <random>
#include "dragon_data.h"
#include "../resource-events/runtime.h"
#include "../tooltip90/final_hit_rules.h"

namespace dragon_native {
using namespace dragon_data;
using final_hit::Get;
using final_hit::Native;
using final_hit::Virtual;

inline int StatusType(const wchar_t* name) {
    const std::wstring value(name);
    return Native<int(__fastcall*)(const void*)>(0x70a51f0)(&value);
}

using final_hit::HasStatus;

inline bool HasAppendage(void* actor, int identity) {
    auto* manager = Virtual<void*(__fastcall*)(void*)>(actor, 0xbe0)(actor);
    return manager && resource_events::Counter(manager, identity);
}

inline const std::array<int, 4>& DamageStatuses() {
    static const std::array<int, 4> types{
        StatusType(L"bleeding"), StatusType(L"poison"), StatusType(L"lightning"), StatusType(L"burn"),
    };
    return types;
}

inline int OngoingDamageStatuses(void* target) {
    const auto& types = DamageStatuses();
    return static_cast<int>(std::count_if(types.begin(), types.end(),
        [target](int type) { return HasStatus(target, type); }));
}

inline int ChooseDamageStatus(void* target) {
    const auto& types = DamageStatuses();
    std::array<int, 4> missing{};
    const auto end = std::copy_if(types.begin(), types.end(), missing.begin(),
        [target](int type) { return !HasStatus(target, type); });
    const auto count = static_cast<int>(end - missing.begin());
    static thread_local std::minstd_rand random(GetTickCount());
    return count ? missing[std::uniform_int_distribution<int>(0, count - 1)(random)]
                 : types[std::uniform_int_distribution<int>(0, 3)(random)];
}

inline bool ControlImmune(void* target, int type) {
    // 145C20AF0 checks status immunity using type and probability only.
    struct StatusProbe { std::uint64_t header; int type; float probability; };
    const StatusProbe probe{0, type, 100.0f};
    int prevented = 19;
    return Native<unsigned char(__fastcall*)(void*, int*, const StatusProbe*)>(0x5c20af0)(
        target, &prevented, &probe) == 0;
}

inline bool ControlledOrImmune(void* hitTarget) {
    auto* target = final_hit::ActiveObject(hitTarget);
    if (!target) return false;
    static const std::array<int, 4> types{
        StatusType(L"freeze"), StatusType(L"stun"), StatusType(L"stone"), StatusType(L"hold"),
    };
    const auto hasStatus = Native<final_hit::ActiveStatusQuery>(0x5c243b0);
    return std::any_of(types.begin(), types.end(), [target, hasStatus](int type) { return hasStatus(target, type) != 0; }) ||
           std::all_of(types.begin(), types.end(), [target](int type) { return ControlImmune(target, type); });
}

inline void* NearestEnemy(void* owner, int radius) {
    auto* scene = Virtual<void*(__fastcall*)(void*)>(owner, 0x130)(owner);
    if (!scene) return nullptr;
    const auto count = Native<int(__fastcall*)(void*)>(0x5df0410)(scene);
    const auto getObject = Native<void*(__fastcall*)(void*, int)>(0x5df0390);
    const auto activeObject = Native<void*(__fastcall*)(void*)>(0x50be260);
    const auto enemy = Virtual<unsigned char(__fastcall*)(void*, void*)>(owner, 2680);
    const auto distance = Virtual<int(__fastcall*)(void*, void*, unsigned char)>(owner, 0x10);
    void* nearest = nullptr;
    for (int i = 0; i < count; ++i) {
        auto* object = getObject(scene, i);
        if (!object || !activeObject(object) || !enemy(owner, object) ||
            Virtual<std::int64_t(__fastcall*)(void*)>(object, 0xbc0)(object) <= 0) continue;
        const auto range = distance(owner, object, 0);
        if (range <= radius && (!nearest || range < radius)) {
            nearest = object;
            radius = range;
        }
    }
    return nearest;
}

inline bool InsideFire(void* actor, unsigned identity) {
    auto* scene = Virtual<void*(__fastcall*)(void*)>(actor, 0x130)(actor);
    if (!scene) return false;
    const auto* begin = Get<const unsigned char*>(scene, 0x58);
    const auto* end = Get<const unsigned char*>(scene, 0x60);
    for (auto* entry = begin; entry != end; entry += 24) {
        const auto* control = Get<const void*>(entry, 8);
        const auto alias = Get<std::uintptr_t>(entry, 16);
        if (!control || !Get<int>(control, 8) || !alias) continue;
        auto* object = reinterpret_cast<void*>(alias - 48);
        using Index = unsigned(__fastcall*)(void*);
        const auto index = Virtual<Index>(object, 0x100);
        if (index != Native<Index>(0x5ba4b20) || index(object) != identity) continue;
        if (Virtual<void*(__fastcall*)(void*)>(object, 0x120)(object) != actor) continue;
        if (Virtual<int(__fastcall*)(void*, void*, char)>(object, 0x10)(object, actor, 0) <= 300) return true;
    }
    return false;
}

inline void DrainHealth(void* actor) {
    const auto hp = Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0xbc0)(actor);
    if (hp <= 1) return;
    const auto maximum = Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0xbc8)(actor);
    const auto next = (std::max)(std::int64_t{1}, hp - maximum / 125);
    using Hp = void(__fastcall*)(void*, std::int64_t, std::uint64_t, std::uint64_t,
                                  char, std::uint64_t, std::uint64_t, char);
    Virtual<Hp>(actor, 0x14c8)(actor, next, 0, 0, 0, 0, 0, 0);
}

inline thread_local void* conditionTarget{};

inline bool Selector(int identity) {
    return (identity >= FireNear && identity <= DiceEven) ||
           identity == EpicFireInside || identity == EpicDiceEven;
}

inline bool Check(void* actor, int identity) {
    if (identity == FireNear) return NearestEnemy(actor, 600) != nullptr;
    if (identity == FireInside || identity == EpicFireInside)
        return InsideFire(actor, identity == FireInside ? FireFloor : EpicFloor);
    if (identity == DiceEven || identity == EpicDiceEven) {
        const auto& members = identity == EpicDiceEven ? EpicDiceMembers : DiceMembers;
        constexpr int slots[]{14,15,16,17,18,19,20,21,22,23,25};
        const auto itemAt = Virtual<void*(__fastcall*)(void*, int)>(actor, 0x1f08);
        const auto identityOf = Native<unsigned(__fastcall*)(void*)>(0x21b2820);
        int pieces = 0;
        for (const auto slot : slots) {
            auto* item = itemAt(actor, slot);
            if (item && std::binary_search(std::begin(members), std::end(members), identityOf(item)) &&
                ++pieces == 6) return true;
        }
        return false;
    }
    return conditionTarget && OngoingDamageStatuses(conditionTarget) == identity - WhiteFirst + 1;
}

inline float AttackInput(void* actor, void* target) {
    const bool ordinary = HasAppendage(actor, GemTwo);
    const bool epic = HasAppendage(actor, GemTwo + EpicShift);
    if (!(ordinary || epic) || !ControlledOrImmune(target)) return 1.0f;
    return (ordinary ? 1.16f : 1.0f) * (epic ? 1.22f : 1.0f);
}

inline double SkillRate(void* actor, void* target) {
    double rate = 1.0;
    if (HasAppendage(actor, PuppetSix) && HasAppendage(target, PuppetMark)) rate *= 1.22;
    if (HasAppendage(actor, PuppetSix + EpicShift) && HasAppendage(target, PuppetMark + EpicShift)) rate *= 1.31;
    if (HasAppendage(actor, WhiteSix) && OngoingDamageStatuses(target) >= 3) rate *= 1.22;
    if (HasAppendage(actor, WhiteSix + EpicShift) && OngoingDamageStatuses(target) >= 3) rate *= 1.31;
    if (HasAppendage(actor, GemSix) && ControlledOrImmune(target)) rate *= 1.24;
    if (HasAppendage(actor, GemSix + EpicShift) && ControlledOrImmune(target)) rate *= 1.34;
    return rate;
}
}
