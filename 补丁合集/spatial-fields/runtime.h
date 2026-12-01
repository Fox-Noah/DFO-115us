#pragma once
#include <Windows.h>
#include <MinHook.h>
#include <algorithm>
#include <array>
#include <cmath>
#include <cstdint>
#include <cstring>
#include "../tooltip90/gbf_rules.h"
#include "../equipment-conditions/target_status_count.h"
#include "../equipment-conditions/hero_proof.h"
#include "../equipment-conditions/dragon_series.h"
#include "../equipment-conditions/vow.h"
#include "../equipment-conditions/flow.h"
#include "../equipment-conditions/epic_jewelry.h"
#include "../equipment-conditions/epic_healer.h"
#include "../equipment-conditions/supplements.h"
#include "../equipment-conditions/legacy_sets.h"
#include "data.h"

// A profile opts a passive-object template into growth;
// the native ACT remains responsible for rendering and distance selection.
namespace area_growth {
inline const Stage& NativeStage(const Profile& profile, unsigned count) {
    std::size_t index = 0;
    while (index + 1 < profile.stageCount && profile.stages[index + 1].from <= count) ++index;
    return profile.stages[index];
}

inline float GrowthScale(const Profile& profile, unsigned count) {
    const auto& last = profile.stages[profile.stageCount - 1];
    const auto extra = count > last.from ? count - last.from : 0;
    return 1.0f + extra * profile.radiusPerExtraStage / last.radius;
}

inline std::uintptr_t image{};
using Tick = std::intptr_t(__fastcall*)(void*);
inline Tick originalTick{};
using Condition = bool(__fastcall*)(void*, void*, void*);
inline Condition originalCondition{};

template<class T> inline T Read(const void* p, std::size_t n) {
    T value{}; std::memcpy(&value, static_cast<const unsigned char*>(p) + n, sizeof value); return value;
}
template<class T> inline void Write(void* p, std::size_t n, T value) {
    std::memcpy(static_cast<unsigned char*>(p) + n, &value, sizeof value);
}
template<class F> inline F Virtual(void* p, std::size_t offset) {
    return reinterpret_cast<F>(Read<std::uintptr_t>(Read<void*>(p, 0), offset));
}

inline unsigned CountStacks(void* owner, unsigned id) {
    auto* manager = Virtual<void*(__fastcall*)(void*)>(owner, 0xbe0)(owner);
    if (!manager) return 0;
    using Lookup = void*(__fastcall*)(void*, void*, const std::uint64_t*);
    auto lookup = reinterpret_cast<Lookup>(image + 0x5f41490);
    void* range[2]{}; const std::uint64_t key = 0;
    lookup(static_cast<unsigned char*>(manager) + 104, range, &key);
    auto* const sentinel = Read<unsigned char*>(manager, 88);
    gbf_native::TreePages pages;
    unsigned result = 0;
    for (auto* node = static_cast<unsigned char*>(range[0]); node && node != sentinel;
         node = gbf_native::NextNode(node, pages)) {
        if (!pages.Contains(node, 48)) break;
        const auto low = static_cast<std::uint32_t>(Read<std::uint64_t>(node, 8));
        auto* apd = Read<void*>(node, 40);
        if (low != id + 0x9bc || !apd || !Read<unsigned char>(apd, 292)) continue;
        if (!Virtual<unsigned char(__fastcall*)(void*)>(apd, 0x210)(apd)) ++result;
    }
    return result;
}

inline bool Contains(void* actor, const Profile& profile, bool ownerOnly = false) {
    auto* scene = Virtual<void*(__fastcall*)(void*)>(actor, 0x130)(actor);
    if (!scene) return false;
    const auto* first = Read<const unsigned char*>(scene, 0x58);
    const auto* last = Read<const unsigned char*>(scene, 0x60);
    for (auto* entry = first; entry && entry < last; entry += 24) {
        auto* control = Read<void*>(entry, 8);
        const auto alias = Read<std::uintptr_t>(entry, 16);
        if (!control || !Read<unsigned>(control, 8) || !alias) continue;
        auto* object = reinterpret_cast<void*>(alias - 48);
        using Getter = unsigned(__fastcall*)(void*);
        const auto getter = Virtual<Getter>(object, 0x100);
        if (getter != reinterpret_cast<Getter>(image + 0x5ba4b20) || getter(object) != profile.objectId)
            continue;
        auto* owner = Virtual<void*(__fastcall*)(void*)>(object, 0x120)(object);
        if (owner != actor) continue;
        if (ownerOnly) {
            return true;
        }
        const auto count = std::min(CountStacks(owner, profile.stackAppendage), profile.maxStages);
        const auto scale = Read<float>(object, 0x4d8);
        const int radius = static_cast<int>(NativeStage(profile, count).radius * scale);
        const int distance = Virtual<int(__fastcall*)(void*, void*, char)>(object, 0x10)(object, actor, 0);
        if (distance <= radius) return true;
    }
    return false;
}

inline bool QueryCondition(void* actor, unsigned id) {
    if (!actor) return false;
    const auto found = std::find_if(profiles.begin(), profiles.end(),
        [id](const Profile& profile) { return profile.presenceCondition == id || profile.ownerCondition == id; });
    return found != profiles.end() && Contains(actor, *found, id == found->ownerCondition);
}

inline bool __fastcall OnCondition(void* conditionOwner, void* values, void* context) {
    auto* vector = Read<void*>(values, 0);
    auto* begin = Read<unsigned char*>(vector, 0);
    auto* end = Read<unsigned char*>(vector, 8);
    if (begin && end && reinterpret_cast<std::uintptr_t>(end) >= reinterpret_cast<std::uintptr_t>(begin) &&
        reinterpret_cast<std::uintptr_t>(end) - reinterpret_cast<std::uintptr_t>(begin) == 8) {
        const auto id = Read<unsigned>(begin, 4);
        const auto found = std::find_if(profiles.begin(), profiles.end(),
            [id](const Profile& profile) { return profile.presenceCondition == id || profile.ownerCondition == id; });
        const auto operand = Read<int>(begin, 4);
        const bool bleeding = operand >= equipment_conditions::NearbyBleedingFirst &&
                              operand <= equipment_conditions::NearbyBleedingLast;
        if (found != profiles.end() || bleeding || hero_proof::Selector(operand) ||
            dragon_native::Selector(operand) || vow::Selector(operand) || flow_native::Selector(operand) ||
            epic_jewelry::Selector(operand) || epic_healer::Selector(operand) || supplements::Selector(operand) ||
            legacy_sets::Selector(operand)) {
            auto* control = Read<void*>(conditionOwner, 48);
            const auto alias = Read<std::uintptr_t>(conditionOwner, 56);
            if (!control || !Read<unsigned>(control, 8) || !alias) return false;
            auto* owner = reinterpret_cast<void*>(alias - 48);
            if (hero_proof::Selector(operand)) return hero_proof::Check(owner, operand);
            if (dragon_native::Selector(operand)) return dragon_native::Check(owner, operand);
            if (vow::Selector(operand)) return vow::Check(owner, operand);
            if (flow_native::Selector(operand)) return flow_native::Check(owner, operand);
            if (epic_jewelry::Selector(operand)) return epic_jewelry::Check(owner, operand);
            if (epic_healer::Selector(operand)) return epic_healer::Check(owner, operand);
            if (supplements::Selector(operand)) return supplements::Check(owner, operand);
            if (legacy_sets::Selector(operand)) return legacy_sets::Check(owner, operand);
            if (bleeding) {
                constexpr int bleedingStatus = 11;
                return equipment_conditions::NearbyEnemiesWithStatus(owner, bleedingStatus, 500, 4) ==
                    operand - equipment_conditions::NearbyBleedingFirst + 1;
            }
            return Contains(owner, *found, id == found->ownerCondition);
        }
    }
    // Native condition 66 ([not my appendage]) dispatches condition 40 and
    // negates it, so it reaches the same virtual presence query automatically.
    return originalCondition(conditionOwner, values, context);
}

inline void Resize(void* object, float requested) {
    const float old = Read<float>(object, 0x4d8);
    if (!std::isfinite(old) || old <= 0 || old == requested) return;
    // This profile family currently supports objects with no attached
    // sub-animation offsets. The native setter compounds those offsets; do
    // not silently distort other asset types when they are later configured.
    auto* first = Read<unsigned char*>(object, 0x1c0);
    auto* last = Read<unsigned char*>(object, 0x1c8);
    if (first != last) return;
    const auto nativeWidth = Read<int>(object, 0x4dc);
    Virtual<void(__fastcall*)(void*, float)>(object, 0x6f8)(object, requested);
    // The setter also stores scaled native width in a signed 16-bit field.
    // Saturation prevents large configured areas from wrapping that field.
    if (nativeWidth > 0 && static_cast<double>(nativeWidth) * requested > 32767.0)
        Write<short>(object, 0x2d4, 32767);
}

inline void Update(void* object) {
    if (!object) return;
    using Getter = unsigned(__fastcall*)(void*);
    auto getter = Virtual<Getter>(object, 0x100);
    if (getter != reinterpret_cast<Getter>(image + 0x5ba4b20)) return;
    const auto id = getter(object);
    const auto found = std::find_if(profiles.begin(), profiles.end(),
        [id](const Profile& profile) { return profile.objectId == id; });
    if (found == profiles.end()) return;
    auto* owner = Virtual<void*(__fastcall*)(void*)>(object, 0x120)(object);
    auto* local = reinterpret_cast<void*(__fastcall*)()>(image + 0x5efafb0)();
    if (!owner || owner != local) return;
    const unsigned count = std::min(CountStacks(owner, found->stackAppendage), found->maxStages);
    Resize(object, GrowthScale(*found, count));
}

inline std::intptr_t __fastcall OnTick(void* object) {
    Update(object);
    return originalTick(object);
}

using Log = void(*)(const char*, const char*);
inline bool Install(HMODULE executable, Log log) {
    image = reinterpret_cast<std::uintptr_t>(executable);
    const unsigned char tickBytes[]{0x48,0x89,0x5c,0x24,0x18,0x48,0x89,0x74,0x24,0x20,0x57,0x41,0x56,0x41,0x57,0x48,0x83,0xec,0x60};
    const unsigned char scaleBytes[]{0x40,0x57,0x48,0x83,0xec,0x30,0x0f,0x29,0x74,0x24,0x20,0x0f,0x57,0xc0,0x0f,0x28,0xf1};
    const unsigned char idBytes[]{0x8b,0x81,0xa8,0x29,0x00,0x00,0xc3};
    const unsigned char conditionBytes[]{0x48,0x89,0x5c,0x24,0x08,0x48,0x89,0x74,0x24,0x10,0x57,0x48,0x83,0xec,0x20};
    if (std::memcmp(reinterpret_cast<void*>(image + 0x5baaec0), tickBytes, sizeof tickBytes) ||
        std::memcmp(reinterpret_cast<void*>(image + 0x5b97470), scaleBytes, sizeof scaleBytes) ||
        std::memcmp(reinterpret_cast<void*>(image + 0x5ba4b20), idBytes, sizeof idBytes) ||
        std::memcmp(reinterpret_cast<void*>(image + 0x4f88790), conditionBytes, sizeof conditionBytes)) {
        if (log) log("area_growth", "native bytes differ");
        return false;
    }
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) return false;
    struct Hook { std::uintptr_t rva; void* replacement; void** original; };
    const Hook hooks[]{
        {0x5baaec0, reinterpret_cast<void*>(&OnTick), reinterpret_cast<void**>(&originalTick)},
        {0x4f88790, reinterpret_cast<void*>(&OnCondition), reinterpret_cast<void**>(&originalCondition)},
    };
    std::size_t created{}, enabled{};
    for (const auto& hook : hooks) {
        if (MH_CreateHook(reinterpret_cast<void*>(image + hook.rva), hook.replacement, hook.original) != MH_OK) break;
        ++created;
    }
    if (created == std::size(hooks)) for (const auto& hook : hooks) {
        if (MH_EnableHook(reinterpret_cast<void*>(image + hook.rva)) != MH_OK) break;
        ++enabled;
    }
    if (enabled != std::size(hooks)) {
        for (std::size_t i = 0; i < enabled; ++i) MH_DisableHook(reinterpret_cast<void*>(image + hooks[i].rva));
        for (std::size_t i = 0; i < created; ++i) MH_RemoveHook(reinterpret_cast<void*>(image + hooks[i].rva));
        return false;
    }
    gbf_native::spatialPredicate = &QueryCondition;
    if (log) log("area_growth", "configured native object scales");
    return true;
}
} // namespace area_growth
