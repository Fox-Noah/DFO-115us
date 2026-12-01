#pragma once

#include "companion_catalog.h"
#include "artifact_catalog.h"
#include "preview.h"
#include <MinHook.h>
#include <algorithm>
#include <atomic>
#include <cstdio>
#include <cstdint>
#include <cstring>
#include <intrin.h>
#include <iterator>
#include "gear_sets.h"
#include "../resource-events/runtime.h"
#include "../equipment-conditions/flow_data.h"

namespace monster_companion_native {

inline constexpr int FormCount = static_cast<int>(std::size(NormalSlot));
static_assert(std::size(NormalSlot) == std::size(OverSlot));
static_assert(std::size(NormalSlot) == std::size(Profiles));
inline constexpr std::uintptr_t CreatureLevelRva = 0x5e451a0;
inline constexpr std::uintptr_t GrowthRva = 0x5e349e0;
inline constexpr std::uintptr_t ChargeStateRva = 0x5e461e0;
inline constexpr std::uintptr_t FirstSkillKeyQuery = 0x5d186c0;
inline constexpr std::uintptr_t SecondSkillKeyQuery = 0x5d186e2;
inline constexpr std::uintptr_t MonsterHeadRva = 0x5db09b0;
inline constexpr std::uintptr_t ChargeDrawRva = 0x5e44300;
inline constexpr std::uintptr_t SpriteDrawRva = 0x5e8d880;
inline constexpr std::uintptr_t SetClipRva = 0x5ea25a0;
inline constexpr std::uintptr_t ResetClipRva = 0x598d4b0;
inline constexpr std::uintptr_t ChargeBackground = 0xe6cd618;
inline constexpr std::uintptr_t ChargeDouble = 0xe6cd628;
inline constexpr std::uintptr_t ChargeNormal = 0xe6cd638;
inline constexpr std::uintptr_t MonsterTickRva = 0x645f360;
inline constexpr std::uintptr_t MonsterAiRva = 0x5dbedc0;
inline constexpr std::uintptr_t ImmediateStateRva = 0x64613f0;
inline constexpr std::uintptr_t AttackCountRva = 0x5db2c20;
inline constexpr std::uintptr_t MonsterFactoryRva = 0x6467910;
inline constexpr std::uintptr_t NamedMonsterFactoryRva = 0x6467870;
inline constexpr std::uintptr_t GenericMonsterTable = 0xad28e78;
inline constexpr std::uintptr_t SceneManagerRva = 0xe66c090;
inline constexpr std::uintptr_t SceneModeRva = 0x59a90f0;
inline constexpr std::uintptr_t SceneCoreRva = 0x59a9080;
inline constexpr int ExperienceFlag = 0x40000000;
inline constexpr ULONGLONG NormalChargeMs = 8000;
inline constexpr ULONGLONG ExtraChargeMs = 14000;
inline std::uintptr_t base{};
inline std::atomic<bool> installed{};
inline std::atomic<bool> skillInstalled{};
inline std::atomic<bool> gaugeInstalled{};

template<class T> inline T& Field(void* object, std::uintptr_t offset) {
    return *reinterpret_cast<T*>(static_cast<unsigned char*>(object) + offset);
}

template<class T> inline T Native(std::uintptr_t rva) {
    return reinterpret_cast<T>(base + rva);
}

template<class T> inline T Method(void* object, std::uintptr_t slot) {
    return Field<T>(Field<void*>(object, 0), slot);
}

using LocalPlayer = void*(__fastcall*)();
using Pointer = void*(__fastcall*)(void*);
using Number = int(__fastcall*)(void*);
using Health = std::int64_t(__fastcall*)(void*);
using Predicate = bool(__fastcall*)(void*);
using TriggerAttack = bool(__fastcall*)(void*, int);
using Growth = void(__fastcall*)(void*, int, int);
using MonsterTick = std::intptr_t(__fastcall*)(void*);
using ResolveMonsterDamage = std::int64_t(__fastcall*)(void*, void*);
using MonsterFactory = void*(__fastcall*)(int, int, int, unsigned char);
using NamedMonsterFactory = void*(__fastcall*)(int, int, const void*, int, int, unsigned char);
using DrawFollower = void(__fastcall*)(void*);
using DrawFollowerName = void(__fastcall*)(void*, bool, int, int);
using DrawMonsterHead = std::intptr_t(__fastcall*)(void*, int, int);
using DrawCharge = std::intptr_t(__fastcall*)(void*, int, int);
using Log = void(*)(const char*, const char*);
inline Growth growth{};
inline Number chargeState{};
inline MonsterTick monsterTick{};
inline MonsterTick monsterAi{};
inline MonsterFactory monsterFactory{};
inline NamedMonsterFactory namedMonsterFactory{};
inline DrawFollower drawFollower[3]{};
inline DrawFollowerName drawFollowerName{};
inline DrawMonsterHead drawMonsterHead{};
inline ResolveMonsterDamage resolveMonsterDamage{};

struct EquippedEffects {
    int attack{}, physical{}, magical{}, automatic{}, skill{}, advance{};
    int taken{100}, normal{100}, over{100}, extra[5]{};
    int statusExtra[19][5]{};
    unsigned statusMask{};
};

struct Active {
    void* owner{};
    void* scene{};
    void* core{};
    void* unit{};
    void* pet{};
    int index{-1};
    int sceneSlot{-1};
    int level{};
    ULONGLONG nextSpawn{};
    ULONGLONG nextScan{};
    ULONGLONG normalReadyAt{};
    ULONGLONG overReadyAt{};
    EquippedEffects gear;
    ULONGLONG commandUntil{};
    ULONGLONG nextSkillAttempt{};
    int chargeSlot{-1};
    bool preserveOvercharge{};
    int setRequest{-1};
    std::array<ULONGLONG, GearSetRequests.size()> setCooldowns{};
};

inline thread_local Active active;

struct ChargeView {
    std::atomic<void*> unit{};
    std::atomic<ULONGLONG> normal{};
    std::atomic<ULONGLONG> over{};
    std::atomic<int> normalPercent{100};
    std::atomic<int> overPercent{100};
};
inline ChargeView chargeView;

inline unsigned WornId(void* owner, int slot) {
    using WornItem = void*(__fastcall*)(void*, int);
    using ItemId = unsigned(__fastcall*)(void*);
    auto* item = Method<WornItem>(owner, 0x1f08)(owner, slot);
    return item ? Native<ItemId>(0x21b2820)(item) : 0;
}

inline EquippedEffects ReadEffects(void* owner) {
    EquippedEffects effects;
    constexpr int slots[] = {12, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 25, 27, 28, 29};
    unsigned worn[std::size(slots)]{};
    int tactics{};
    for (std::size_t index = 0; index < std::size(slots); ++index) {
        const auto id = worn[index] = WornId(owner, slots[index]);
        if (!id) continue;
        const auto* end = std::end(GearEffects);
        const auto* gear = std::lower_bound(std::begin(GearEffects), end, id,
            [](const GearEffect& entry, unsigned key) { return entry.id < key; });
        if (gear == end || gear->id != id) continue;
        effects.attack += gear->attack;
        effects.physical += gear->physical;
        effects.magical += gear->magical;
        effects.automatic += gear->automatic;
        effects.skill += gear->skill;
        effects.taken = effects.taken * (100 - gear->reduction) / 100;
        effects.normal = effects.normal * (100 - gear->normal) / 100;
        effects.over = effects.over * (100 - gear->over) / 100;
        effects.extra[gear->element] += gear->extra;
        effects.advance += gear->advance;
        tactics += gear->tactics;
    }
    if (tactics == 5) {
        effects.attack += TacticsAttack;
        effects.taken = effects.taken * (100 - TacticsReduction) / 100;
    }
    for (const auto& gear : GearWornEffects) {
        if (std::find(std::begin(worn), std::end(worn), gear.id) == std::end(worn)) continue;
        if (gear.marker) {
            auto* manager = Method<void*(__fastcall*)(void*)>(owner, 0xbe0)(owner);
            if (!manager || !resource_events::Counter(manager, gear.marker)) continue;
        }
        effects.attack += gear.attack;
        effects.automatic += gear.automatic;
        effects.taken = effects.taken * (100 - gear.reduction) / 100;
        effects.normal = effects.normal * (100 - gear.normal) / 100;
        effects.over = effects.over * (100 - gear.over) / 100;
    }
    for (const auto& set : GearSets) {
        int pieces = 0;
        for (const auto id : worn) {
            const auto* piece = std::lower_bound(set.members, set.end, id,
                [](const GearSetMember& entry, unsigned key) { return entry.id < key; });
            if (piece == set.end || piece->id != id) continue;
            ++pieces;
            effects.attack += piece->attack;
            effects.taken = effects.taken * (100 - piece->reduction) / 100;
        }
        for (const auto* tier = set.tiers; tier != set.tierEnd; ++tier) {
            if (pieces < tier->pieces) continue;
            effects.attack += tier->attack;
            if (tier->attackPerStack) {
                auto* manager = Method<void*(__fastcall*)(void*)>(owner, 0xbe0)(owner);
                if (manager && resource_events::Counter(manager, tier->timer)) {
                    auto* counter = resource_events::Counter(manager, tier->counter);
                    if (counter) {
                        const auto maximum = pieces >= 6 ? 20 : pieces >= 4 ? 15 : 12;
                        effects.attack += tier->attackPerStack * (std::min)(maximum, resource_events::Count(counter));
                    }
                }
            }
            effects.automatic += tier->automatic;
            effects.taken = effects.taken * (100 - tier->reduction) / 100;
            effects.normal = effects.normal * (100 - tier->normal) / 100;
            effects.over = effects.over * (100 - tier->over) / 100;
            if (tier->targetStatus < 0) {
                effects.extra[tier->element] += tier->extra;
            } else {
                effects.statusExtra[tier->targetStatus][tier->element] += tier->extra;
                effects.statusMask |= 1u << tier->targetStatus;
            }
        }
    }
    effects.taken = (std::max)(10, effects.taken);
    effects.normal = (std::max)(20, effects.normal);
    effects.over = (std::max)(20, effects.over);
    return effects;
}

inline int PetLevel(void* pet) {
    return (std::clamp)(Native<Number>(CreatureLevelRva)(pet), 1, 100);
}

inline int ElementStrength(const Profile& profile, int level) {
    return profile.element >= 0 ? 5 * profile.stage + (level - 1) / 5 : 0;
}

inline void PublishCharge() {
    chargeView.unit.store(nullptr);
    chargeView.normal.store(active.normalReadyAt);
    chargeView.over.store(active.overReadyAt);
    chargeView.normalPercent.store(active.gear.normal);
    chargeView.overPercent.store(active.gear.over);
    if (active.normalReadyAt) chargeView.unit.store(active.unit);
}

inline void ResetCharge(ULONGLONG now, bool preserveOver = false) {
    active.normalReadyAt = now + NormalChargeMs * active.gear.normal / 100;
    if (!preserveOver) active.overReadyAt = OverSlot[active.index] >= 0
        ? active.normalReadyAt + ExtraChargeMs * active.gear.over / 100 : 0;
    PublishCharge();
}

inline void RefreshEquipment(ULONGLONG now) {
    const auto previous = active.gear;
    active.gear = ReadEffects(active.owner);
    if (previous.normal == active.gear.normal && previous.over == active.gear.over) return;
    const auto oldNormal = active.normalReadyAt;
    if (oldNormal > now)
        active.normalReadyAt = now + (oldNormal - now) * active.gear.normal / previous.normal;
    if (active.overReadyAt > now) {
        const auto oldStart = (std::min)((std::max)(now, oldNormal), active.overReadyAt);
        const auto newStart = now + (oldStart - now) * active.gear.normal / previous.normal;
        active.overReadyAt = newStart + (active.overReadyAt - oldStart) * active.gear.over / previous.over;
    }
    PublishCharge();
}

inline void ClearActive() {
    active = {};
    PublishCharge();
}

inline void* DungeonCore(std::uintptr_t image) {
    auto* manager = Field<void*>(reinterpret_cast<void*>(image), SceneManagerRva);
    // The native pet branch at 145EDF0D9 checks mode 3 and the same core.
    constexpr int dungeonMode = 3;
    if (!manager || reinterpret_cast<Number>(image + SceneModeRva)(manager) != dungeonMode) return nullptr;
    return reinterpret_cast<Pointer>(image + SceneCoreRva)(manager);
}

inline bool SceneGuards(std::uintptr_t image) {
    constexpr unsigned char mode[] = {0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8b,0xd9,0x48,0x8b,0x0d,0xf0,0xa8,0xcd,0x08};
    constexpr unsigned char core[] = {0x48,0x83,0xec,0x28,0xe8,0xf7,0x00,0x00,0x00,0x48,0x85,0xc0,0x74,0x0c};
    constexpr unsigned char manager[] = {0x48,0x8b,0x0d,0x86,0x3c,0x8e,0x08,0xe8,0x71,0x0d,0xc2,0xff};
    const auto matches = [image](std::uintptr_t rva, const unsigned char* bytes, std::size_t size) {
        const auto address = image + rva;
        const auto* entry = reinterpret_cast<const void*>(address);
        MEMORY_BASIC_INFORMATION memory{};
        return VirtualQuery(entry, &memory, sizeof memory) && memory.State == MEM_COMMIT
            && !(memory.Protect & (PAGE_GUARD | PAGE_NOACCESS))
            && address + size <= reinterpret_cast<std::uintptr_t>(memory.BaseAddress) + memory.RegionSize
            && std::memcmp(entry, bytes, size) == 0;
    };
    return matches(SceneModeRva, mode, sizeof mode) && matches(SceneCoreRva, core, sizeof core)
        && matches(0x5d88403, manager, sizeof manager);
}

inline int EquippedIndex(void* owner) {
    auto* pet = Field<void*>(owner, 0x114c8);
    return pet ? Native<Number>(0x5e450b0)(pet) - BaseSpecies : -1;
}

inline int ManagedPetIndex(void* pet) {
    if (!base || !pet) return -1;
    const int index = Native<Number>(0x5e450b0)(pet) - BaseSpecies;
    return index >= 0 && index < FormCount ? index : -1;
}

inline int CompanionCreationLevel(int species, int level) {
    const int index = species - BaseMonster;
    if (installed && index >= 0 && index < FormCount && active.index == index
        && !active.unit && active.nextSpawn) {
        auto* owner = Native<LocalPlayer>(0x5efafb0)();
        if (owner && owner == active.owner && Method<Pointer>(owner, 0x130)(owner) == active.scene
            && Field<void*>(owner, 0x114c8) == active.pet && EquippedIndex(owner) == index) {
            const int petLevel = PetLevel(active.pet);
            level = petLevel;
        }
    }
    return level;
}

inline void* __fastcall OnMonsterFactory(int species, int level, int rank, unsigned char flags) {
    return monsterFactory(species, CompanionCreationLevel(species, level), rank, flags);
}

inline void* __fastcall OnNamedMonsterFactory(int species, int level, const void* name,
        int nameMode, int rank, unsigned char flags) {
    return namedMonsterFactory(species, CompanionCreationLevel(species, level), name, nameMode, rank, flags);
}

inline bool HideFollower(void* pet) {
    if (!installed) return false;
    const int index = Native<Number>(0x5e450b0)(pet) - BaseSpecies;
    return index >= 0 && index < FormCount && DungeonCore(base);
}

template<std::size_t Pass>
inline void __fastcall OnDrawFollower(void* pet) {
    if (!HideFollower(pet)) drawFollower[Pass](pet);
}

inline void __fastcall OnDrawFollowerName(void* pet, bool anchored, int x, int y) {
    if (!HideFollower(pet)) drawFollowerName(pet, anchored, x, y);
}

inline bool IsGenericMonster(void* unit) {
    return unit && Field<void*>(unit, 0) == Native<void*>(GenericMonsterTable);
}

inline bool IsCompanionAttack(void* source) {
    if (!installed || !source || !active.unit || !active.owner) return false;
    if (source != active.unit) {
        const auto vtable = Field<std::uintptr_t>(source, 0);
        if (vtable != base + 0xa940a78 && vtable != base + 0xaa258c8) return false;
        const int object = Method<Number>(source, 0x100)(source);
        if (object < AttackRoot || (object - AttackRoot) / AttackStride != active.index) return false;
        auto* creator = Method<Pointer>(source, 0x538)(source);
        if (creator && creator != active.unit) {
            const auto creatorTable = Field<std::uintptr_t>(creator, 0);
            if (creatorTable == base + 0xa940a78 || creatorTable == base + 0xaa258c8)
                creator = Method<Pointer>(creator, 0x538)(creator);
        }
        if (creator != active.unit) return false;
    }
    return IsGenericMonster(active.unit)
        && Method<Number>(active.unit, 0x100)(active.unit) == BaseMonster + active.index
        && active.owner == Native<LocalPlayer>(0x5efafb0)()
        && Field<void*>(active.owner, 0x114c8) == active.pet
        && Method<Pointer>(active.owner, 0x130)(active.owner) == active.scene
        && EquippedIndex(active.owner) == active.index;
}

struct HitModifiers {
    int attack{}, actionDamage{}, element{-1}, strength{}, extra[5]{};
};

inline bool HasPoisonCommand() {
    auto* manager = Method<void*(__fastcall*)(void*)>(active.owner, 0xbe0)(active.owner);
    return manager && resource_events::Counter(manager, flow_data::PetPoison);
}

inline HitModifiers AttackModifiers(void* source, void* target, bool magic) {
    if (!IsCompanionAttack(source)) return {};
    HitModifiers mods{};
    const auto& profile = Profiles[active.index];
    mods.element = profile.element;
    mods.strength = ElementStrength(profile, active.level);
    const auto& gear = active.gear;
    mods.attack = gear.attack + (magic ? gear.magical : gear.physical);
    if (HasPoisonCommand()) mods.attack += 100;
    if (gear.skill || gear.automatic) {
        const auto slot = Method<Number>(active.unit, 0x1800)(active.unit);
        const bool usesSkill = slot >= 0 && (slot == NormalSlot[active.index] || slot == OverSlot[active.index]);
        mods.actionDamage = usesSkill ? gear.skill : gear.automatic;
    }
    std::copy(std::begin(gear.extra), std::end(gear.extra), std::begin(mods.extra));
    auto* statusTarget = gear.statusMask ? Native<void*(__fastcall*)(void*)>(0x50be260)(target) : nullptr;
    if (statusTarget) {
        const auto hasStatus = Native<unsigned char(__fastcall*)(void*, int)>(0x5c243b0);
        for (int status = 0; status < 19; ++status) {
            if (!(gear.statusMask & (1u << status)) || !hasStatus(statusTarget, status)) continue;
            for (int element = 0; element < 5; ++element)
                mods.extra[element] += gear.statusExtra[status][element];
        }
    }
    return mods;
}

inline std::int64_t __fastcall OnResolveMonsterDamage(void* unit, void* snapshot) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    const auto damage = resolveMonsterDamage(unit, snapshot);
    if (caller != 0x5ba84a6 || damage <= 0 || active.unit != unit || !IsCompanionAttack(unit)
        || active.gear.taken == 100) return damage;
    // The stock caller consumes this value for both HP and the hit result.
    return (std::max)(std::int64_t{1}, damage - damage * (100 - active.gear.taken) / 100);
}

inline bool CanFight(void* unit) {
    return Method<Predicate>(unit, 0x570)(unit) && Method<Health>(unit, 0xbc0)(unit) > 0
           && Method<Number>(unit, 0x218)(unit) != 5;
}

inline void DrawChargeFrame(void* unit, int x, int y, void* frame) {
    using DrawSprite = void(__fastcall*)(void*, int, int, void**, float, float, float,
                                         int, float, float, bool, bool, float, float, float);
    auto* spriteBase = static_cast<unsigned char*>(unit) + 0x48;
    auto* renderer = spriteBase + Field<int>(Field<void*>(spriteBase, 0), 4);
    // The renderer consumes one intrusive reference, as in the stock gauge.
    ++Field<int>(frame, 8);
    Native<DrawSprite>(SpriteDrawRva)(renderer, x, y, &frame, 1, 1, 0, -1, 0, 0, false, true, 0, 1, 1);
}

inline std::intptr_t __fastcall OnDrawMonsterHead(void* unit, int x, int y) {
    const auto result = drawMonsterHead(unit, x, y);
    if (!gaugeInstalled || !unit || chargeView.unit.load() != unit) return result;
    const auto normal = chargeView.normal.load();
    const auto over = chargeView.over.load();
    const auto normalPercent = chargeView.normalPercent.load();
    const auto overPercent = chargeView.overPercent.load();
    if (!normal || chargeView.unit.load() != unit || !IsGenericMonster(unit) || !CanFight(unit)) return result;
    auto* background = *Native<void**>(ChargeBackground);
    auto* fill = *Native<void**>(over ? ChargeDouble : ChargeNormal);
    if (!background || !fill) {
        // Let the stock paint routine initialize and own its shared frames once.
        // Actual painting below uses the battle unit's timer and render anchor.
        static bool requested{};
        if (requested) return result;
        auto* owner = Native<LocalPlayer>(0x5efafb0)();
        auto* pet = owner ? Field<void*>(owner, 0x114c8) : nullptr;
        if (ManagedPetIndex(pet) < 0) return result;
        requested = true;
        Native<DrawCharge>(ChargeDrawRva)(pet, -32768, -32768);
        background = *Native<void**>(ChargeBackground);
        fill = *Native<void**>(over ? ChargeDouble : ChargeNormal);
        if (!background || !fill) return result;
    }
    const auto now = GetTickCount64();
    const auto normalSpan = NormalChargeMs * normalPercent / 100;
    const auto extraSpan = ExtraChargeMs * overPercent / 100;
    const auto normalLeft = normal > now ? (std::min)(normal - now, normalSpan) : 0;
    int pixels = static_cast<int>((over ? 40 : 64) * (normalSpan - normalLeft) / normalSpan);
    if (over && now >= over) {
        pixels = 64;
    } else if (over && !normalLeft) {
        const auto overLeft = (std::min)(over - now, extraSpan);
        pixels += static_cast<int>(24 * (extraSpan - overLeft) / extraSpan);
    }
    const int left = x - 30;
    constexpr int chargeBarOffset = 43; // Leave room for the native name below the bar.
    const int top = y - Method<Number>(unit, 0x340)(unit) - chargeBarOffset;
    DrawChargeFrame(unit, left, top, background);
    if (pixels > 0) {
        using SetClip = void(__fastcall*)(int, int, int, int);
        Native<SetClip>(SetClipRva)(left, -1000000, left + pixels + 1, 1000000);
        DrawChargeFrame(unit, left + 1, top + 1, fill);
        Native<void(__fastcall*)()>(ResetClipRva)();
    }
    return result;
}

inline bool CurrentBattleUnit(void* unit) {
    if (!unit || unit != active.unit || active.index < 0 || active.index >= FormCount
        || !active.pet || !active.scene || !active.core || active.sceneSlot < 0) return false;
    auto* owner = Native<LocalPlayer>(0x5efafb0)();
    if (!owner || owner != active.owner || Field<void*>(owner, 0x114c8) != active.pet
        || EquippedIndex(owner) != active.index || Method<Pointer>(owner, 0x130)(owner) != active.scene
        || DungeonCore(base) != active.core) return false;
    // Input runs before the monster callback, so revalidate the scene's live
    // object before dereferencing the cached battle pointer.
    using SceneObject = void*(__fastcall*)(void*, int);
    return Native<SceneObject>(0x5df0390)(active.scene, active.sceneSlot) == unit
        && IsGenericMonster(unit) && Method<Number>(unit, 0x100)(unit) == BaseMonster + active.index
        && CanFight(unit) && Method<Number>(unit, 0xe00)(unit) != 5;
}

inline bool InterruptSkill(void* unit, int action) {
    struct Args { int* first; int* end; int* capacity; };
    using Enabled = bool(__fastcall*)(void*, int);
    using QueueState = void(__fastcall*)(void*, int, const Args*, int, bool, void*, bool, bool, bool);
    using SendState = void(__fastcall*)(void*, bool);
    using ClearState = void(__fastcall*)(void*);
    using ApplyState = void(__fastcall*)(void*, int, const Args*, unsigned char, bool);
    if (Field<unsigned char>(unit, 0x9920) != 1 || action < 0
        || action >= Native<Number>(AttackCountRva)(unit)
        || !Method<Enabled>(unit, 0x20e8)(unit, action)) return false;
    const Args args{&action, &action + 1, &action + 1};
    // Clear the previous attack/hit request before publishing this command.
    // Preserve the stock queue + sync packet, then consume it in this tick.
    Method<ClearState>(unit, 0xe08)(unit);
    Method<QueueState>(unit, 0xdd8)(unit, 8, &args, 3, false, nullptr, true, false, true);
    if (Method<Number>(unit, 0xe00)(unit) == 8) Method<SendState>(unit, 0xdf8)(unit, true);
    Method<ClearState>(unit, 0xe08)(unit);
    // BA8 exits the old ACT and installs the requested attack slot. Its final
    // flags reset both the state clock and animation, including a same-slot cast.
    Native<ApplyState>(ImmediateStateRva)(unit, 8, &args, 1, true);
    if (!CanFight(unit) || Method<Number>(unit, 0x218)(unit) != 8
        || Method<Number>(unit, 0x1800)(unit) != action) return false;
    // Old-action exit callbacks can enqueue a follow-up. It must not replace
    // the manually selected skill on the following native state pass.
    if (Method<Number>(unit, 0xe00)(unit) == 5) return false;
    Method<ClearState>(unit, 0xe08)(unit);
    return true;
}

inline void TrySkill(void* unit, ULONGLONG now) {
    const int slot = active.chargeSlot;
    if (slot < 0 || slot > 1 || now > active.commandUntil) {
        active.chargeSlot = -1;
        active.setRequest = -1;
        return;
    }
    active.nextSkillAttempt = now + 40;
    if (!CurrentBattleUnit(unit) || !active.normalReadyAt || now < active.normalReadyAt
        || (slot && (!active.overReadyAt || now < active.overReadyAt))) return;
    const int action = slot ? OverSlot[active.index] : NormalSlot[active.index];
    const bool accepted = active.preserveOvercharge
        ? Native<TriggerAttack>(0x6460ac0)(unit, action) : InterruptSkill(unit, action);
    if (!accepted) return;
    active.chargeSlot = -1;
    if (active.setRequest >= 0) {
        const auto index = static_cast<std::size_t>(active.setRequest);
        active.setCooldowns[index] = now + GearSetRequests[index].cooldown;
        active.setRequest = -1;
    }
    ResetCharge(now, active.preserveOvercharge);
}

inline std::intptr_t __fastcall OnMonsterAi(void* unit) {
    if (skillInstalled && active.chargeSlot >= 0 && unit == active.unit) {
        const auto now = GetTickCount64();
        if (now >= active.nextSkillAttempt) TrySkill(unit, now);
    }
    return monsterAi(unit);
}

inline void* FindUnit(void* scene, int index, int team, void* known, int& sceneSlot) {
    using Count = std::int64_t(__fastcall*)(void*);
    using Object = void*(__fastcall*)(void*, int);
    const auto getObject = Native<Object>(0x5df0390);
    const auto matches = [=](void* unit) {
        return (!known || unit == known) && IsGenericMonster(unit)
            && Method<Number>(unit, 0x100)(unit) == BaseMonster + index
            && Method<Number>(unit, 0xa48)(unit) == team
            && (known || Method<Number>(unit, 0x218)(unit) != 5);
    };
    if (known && sceneSlot >= 0) {
        auto* unit = getObject(scene, sceneSlot);
        if (matches(unit)) return unit;
    }
    const auto count = Native<Count>(0x5df0410)(scene);
    for (int i = 0; i < count; ++i) {
        auto* unit = getObject(scene, i);
        if (matches(unit)) {
            sceneSlot = i;
            return unit;
        }
    }
    sceneSlot = -1;
    return nullptr;
}

inline void Spawn(void* owner, int index, int team) {
    alignas(16) unsigned char desc[0xc0]{};
    using Init = void*(__fastcall*)(void*);
    using Release = void(__fastcall*)(void*);
    using Summon = std::int64_t(__fastcall*)(void*, void*);
    Native<Init>(0x5d53b50)(desc);
    Field<int>(desc, 0x00) = BaseMonster + index;
    Field<int>(desc, 0x04) = team;
    Field<int>(desc, 0x08) = active.level;
    Field<int>(desc, 0x0c) = Native<Number>(0x5b8c7d0)(owner);
    Field<int>(desc, 0x10) = Native<Number>(0x5b8c890)(owner);
    Field<int>(desc, 0x14) = Native<Number>(0x5b8c8c0)(owner);
    Field<int>(desc, 0x18) = Method<Number>(owner, 0x2e0)(owner);
    Field<int>(desc, 0x1c) = 2;
    Native<Summon>(0x5d883c0)(owner, desc);
    Native<Release>(0x6e8d630)(desc + 0xa0);
}

inline void Retire(void* unit) {
    struct Args { int* first; int* end; int* capacity; };
    using State = void(__fastcall*)(void*, int, const Args*, int, bool, void*, bool, bool, bool);
    using SetFlag = void(__fastcall*)(void*, bool);
    if (Method<Number>(unit, 0x218)(unit) == 5) return;
    int index = 0;
    const Args args{&index, &index + 1, &index + 1};
    Method<SetFlag>(unit, 0x1490)(unit, true);
    Method<State>(unit, 0xdd8)(unit, 5, &args, 3, false, nullptr, true, false, true);
}

inline void Tick(void* owner, int index) {
    auto* scene = Method<Pointer>(owner, 0x130)(owner);
    if (!scene || !Method<Predicate>(owner, 0x570)(owner)) return;
    auto* pet = Field<void*>(owner, 0x114c8);
    const auto now = GetTickCount64();
    const bool samePet = active.owner == owner && active.pet == pet && active.index == index;
    const bool sameScene = samePet && active.scene == scene;
    if (sameScene && now < active.nextScan) return;
    auto* core = DungeonCore(base);
    if (!core) {
        if (active.owner == owner) ClearActive();
        return;
    }
    const int team = Method<Number>(owner, 0xa48)(owner);
    if (team < 0 || team >= 100) return;
    const int level = PetLevel(pet);
    if (!sameScene || active.core != core || active.level != level) {
        if (active.owner == owner && active.scene == scene && active.unit) {
            if (auto* old = FindUnit(scene, active.index, team, active.unit, active.sceneSlot)) Retire(old);
        }
        const auto normal = samePet && active.core == core ? active.normalReadyAt : 0;
        const auto over = normal ? active.overReadyAt : 0;
        const auto gear = active.gear;
        ClearActive();
        active.owner = owner;
        active.scene = scene;
        active.core = core;
        active.pet = pet;
        active.index = index;
        active.level = level;
        active.gear = gear;
        active.normalReadyAt = normal;
        active.overReadyAt = over;
    }
    active.nextScan = now + 125;
    RefreshEquipment(now);
    if (auto* unit = FindUnit(scene, index, team, active.unit, active.sceneSlot)) {
        const bool changed = unit != active.unit;
        active.unit = unit;
        if (CanFight(unit)) {
            if (skillInstalled && NormalSlot[index] >= 0 && !active.normalReadyAt) ResetCharge(now);
            else if (changed) PublishCharge();
            return;
        }
        if (Method<Number>(unit, 0x218)(unit) != 5) return;
    }
    if (active.unit) {
        active.unit = nullptr;
        active.chargeSlot = -1;
        PublishCharge();
    }
    if (now >= active.nextSpawn) {
        active.nextSpawn = now + 2500;
        Spawn(owner, index, team);
    }
}

inline bool Dispatch(void* executor, int id) {
    // Reserve the retired IDs, so a transitional EQU cannot spawn an object.
    if (id >= CommandRequest && id < CommandRequest + FormCount) return true;
    const int index = id - EnsureRequest;
    if (index < 0 || index >= FormCount) return false;
    if (!installed || !executor) return true;
    auto* owner = Field<void*>(executor, 0x20);
    if (owner && owner == Native<LocalPlayer>(0x5efafb0)() && EquippedIndex(owner) == index)
        Tick(owner, index);
    return true;
}

inline int ReadySlot(ULONGLONG now) {
    if (!active.unit || !active.normalReadyAt) return -1;
    if (active.overReadyAt && now >= active.overReadyAt) return 1;
    return now >= active.normalReadyAt ? 0 : -1;
}

inline void QueueReadySkill(int slot, ULONGLONG now, bool fromEquipment, int setRequest = -1) {
    if (slot < 0 || (active.chargeSlot >= 0 && active.commandUntil >= now
        && (fromEquipment || !active.preserveOvercharge))) return;
    active.chargeSlot = slot;
    active.commandUntil = now + 2500;
    active.nextSkillAttempt = now;
    active.preserveOvercharge = fromEquipment;
    active.setRequest = setRequest;
}

inline bool DispatchSetRequest(void* owner, int id) {
    const auto found = std::find_if(GearSetRequests.begin(), GearSetRequests.end(),
                                   [id](const GearSetRequest& request) { return request.id == id; });
    if (found == GearSetRequests.end()) return false;
    if (!skillInstalled || !owner || owner != active.owner || !active.unit || !active.normalReadyAt)
        return true;
    const auto now = GetTickCount64();
    const auto index = static_cast<std::size_t>(found - GearSetRequests.begin());
    if (now < active.setCooldowns[index]) return true;
    if (found->advance) {
        const auto overStart = (std::max)(now, active.normalReadyAt);
        if (active.overReadyAt > overStart) {
            active.overReadyAt -= (std::min)(active.overReadyAt - overStart, static_cast<ULONGLONG>(found->advance));
            active.setCooldowns[index] = now + found->cooldown;
            PublishCharge();
        }
    } else if (now >= active.normalReadyAt && NormalSlot[active.index] >= 0) {
        QueueReadySkill(0, now, true, static_cast<int>(index));
    }
    return true;
}

inline void OnEquipmentSkill(void* pet, bool ordinary, bool overcharge) {
    if (!skillInstalled || active.pet != pet || !active.unit || !active.normalReadyAt) return;
    const auto now = GetTickCount64();
    const auto overStart = (std::max)(now, active.normalReadyAt);
    if (overcharge && active.gear.advance && active.overReadyAt > overStart) {
        active.overReadyAt -= (std::min)(active.overReadyAt - overStart, static_cast<ULONGLONG>(active.gear.advance));
        PublishCharge();
    }
    if (ordinary && ReadySlot(now) == 0) QueueReadySkill(0, now, true);
}

inline int __fastcall OnChargeState(void* pet) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    if (!skillInstalled || (caller != FirstSkillKeyQuery && caller != SecondSkillKeyQuery)
        || ManagedPetIndex(pet) < 0 || !DungeonCore(base)) return chargeState(pet);
    // The native player has already resolved the configured key. Consume that
    // input here, before its legacy CRE charge gate and cast side effects.
    if (caller == FirstSkillKeyQuery && active.pet == pet) {
        const auto now = GetTickCount64();
        QueueReadySkill(ReadySlot(now), now, false);
        if (active.chargeSlot >= 0 && !active.preserveOvercharge) TrySkill(active.unit, now);
    }
    return 3;
}

inline void OnPetTick(void* pet) {
    if (!installed) return;
    auto* owner = Native<LocalPlayer>(0x5efafb0)();
    if (!owner || Field<void*>(owner, 0x114c8) != pet) return;
    const int index = EquippedIndex(owner);
    if (index >= 0 && index < FormCount) Tick(owner, index);
}

inline std::intptr_t __fastcall OnMonsterTick(void* unit) {
    if (installed && active.unit == unit && IsGenericMonster(unit)
        && Method<Number>(unit, 0x100)(unit) == BaseMonster + active.index) {
        auto* owner = Native<LocalPlayer>(0x5efafb0)();
        if (!owner || owner != active.owner || EquippedIndex(owner) != active.index) {
            ClearActive();
            Retire(unit);
        }
    }
    return monsterTick(unit);
}

inline void __fastcall OnGrowth(void* row, int experience, int level) {
    if (!installed || !(experience & ExperienceFlag) || level < 1 || level > 100) {
        growth(row, experience, level);
        return;
    }
    const auto cost = [](int step) { return 10 + 990 * step * step / (98 * 98); };
    int spent = 0;
    for (int step = 0; step < level - 1; ++step) spent += cost(step);
    const int actual = experience & ~ExperienceFlag;
    const int required = level == 100 ? 1 : cost(level - 1);
    Field<int>(row, 0x00) = actual;
    Field<int>(row, 0x04) = required;
    Field<int>(row, 0x08) = level == 100 ? 1 : (std::clamp)(actual - spent, 0, required);
    using Protect = void(__fastcall*)(const int*, void*);
    Native<Protect>(0x6e922e0)(&level, static_cast<unsigned char*>(row) + 0x0c);
    Field<unsigned>(row, 0x10) = Field<unsigned>(row, 0x0c) + level + 196;
}

struct Guard { std::uintptr_t rva; unsigned char bytes[12]; };
struct Hook { std::uintptr_t rva; void* target; void** original; };

template<std::size_t G, std::size_t H>
inline bool InstallGroup(Log log, const char* group, const Guard (&guards)[G], const Hook (&hooks)[H]) {
    for (const auto& guard : guards) {
        MEMORY_BASIC_INFORMATION memory{};
        auto* entry = Native<const void*>(guard.rva);
        if (!VirtualQuery(entry, &memory, sizeof memory) || memory.State != MEM_COMMIT
            || memory.Protect & (PAGE_GUARD | PAGE_NOACCESS)
            || base + guard.rva + sizeof guard.bytes > reinterpret_cast<std::uintptr_t>(memory.BaseAddress) + memory.RegionSize
            || std::memcmp(entry, guard.bytes, sizeof guard.bytes) != 0) {
            char detail[112]{};
            sprintf_s(detail, "%s guard rva=%08llx", group, static_cast<unsigned long long>(guard.rva));
            log("monster_companion_guard_failed", detail);
            return false;
        }
    }
    std::size_t count = 0;
    MH_STATUS status = MH_OK;
    std::uintptr_t failedRva = 0;
    for (; count < H; ++count) {
        const auto& hook = hooks[count];
        status = MH_CreateHook(Native<void*>(hook.rva), hook.target, hook.original);
        if (status != MH_OK) { failedRva = hook.rva; break; }
    }
    if (count == H) {
        for (const auto& hook : hooks) {
            status = MH_QueueEnableHook(Native<void*>(hook.rva));
            if (status != MH_OK) { failedRva = hook.rva; break; }
        }
        if (status == MH_OK) status = MH_ApplyQueued();
        if (status == MH_OK) return true;
    }
    while (count) MH_RemoveHook(Native<void*>(hooks[--count].rva));
    char detail[112]{};
    sprintf_s(detail, "%s rva=%08llx minhook=%d", group, static_cast<unsigned long long>(failedRva), int(status));
    log("monster_companion_install_failed", detail);
    return false;
}

inline void Install(HMODULE module, Log log) {
    base = reinterpret_cast<std::uintptr_t>(module);
    monster_companion_preview::image = base;
    const Guard previewGuards[] = {
        {monster_companion_preview::DrawRva, {0x48,0x8b,0xc4,0x56,0x57,0x41,0x54,0x41,0x56,0x41,0x57,0x48}},
        {0x18a7e7a, {0x48,0x8b,0x4f,0x28,0xe8,0x7d,0x5f,0x19,0x04,0x90,0x48,0x8b}},
        {0x58aa50a, {0x48,0x8b,0x8e,0xc8,0x04,0x00,0x00,0xe8,0xea,0x38,0x19,0x00}},
        {0x672b652, {0x0f,0x28,0xca,0x49,0x8b,0x4f,0x70,0xe8,0xa2,0x27,0x31,0xff}},
        {0x69372ae, {0x41,0x0f,0x28,0xca,0x48,0x8b,0xcf,0xe8,0x46,0x6b,0x10,0xff}},
        {0x6b63d1a, {0x44,0x0f,0x2e,0x81,0x88,0x04,0x00,0x00,0x75,0x16,0x0f,0x2e}},
        {0x6b63d4b, {0xf3,0x0f,0x11,0xb9,0x90,0x04,0x00,0x00,0x48,0x8b,0x81,0x28}},
    };
    const Hook previewHooks[] = {
        {monster_companion_preview::DrawRva, reinterpret_cast<void*>(monster_companion_preview::OnDraw),
         reinterpret_cast<void**>(&monster_companion_preview::draw)},
    };
    if (InstallGroup(log, "inventory pet preview", previewGuards, previewHooks))
        log("monster_companion_preview_installed", "inventory-only fit");
    if (!SceneGuards(base)) {
        log("monster_companion_guard_failed", "scene manager");
        return;
    }
    const Guard coreGuards[] = {
        {GrowthRva, {0x48,0x83,0xec,0x28,0x44,0x8b,0xd2,0x41,0x83,0xf8,0x01,0x7c}},
        {MonsterTickRva, {0x48,0x8b,0xc4,0x55,0x57,0x41,0x56,0x48,0x8d,0x68,0xa1,0x48}},
        {MonsterFactoryRva, {0x48,0x8b,0xc4,0x44,0x88,0x48,0x20,0x55,0x41,0x54,0x41,0x55}},
        {NamedMonsterFactoryRva, {0x40,0x57,0x48,0x83,0xec,0x50,0x48,0xc7,0x44,0x24,0x40,0xfe}},
        {0x5d53b50, {0x48,0x89,0x4c,0x24,0x08,0x57,0x48,0x83,0xec,0x30,0x48,0xc7}},
        {0x5d883c0, {0x40,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57}},
        {0x5e450b0, {0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8d,0x99,0x94,0x21,0x00}},
        {CreatureLevelRva, {0x48,0x89,0x5c,0x24,0x10,0x48,0x89,0x74,0x24,0x18,0x57,0x48}},
        {0x5efafb0, {0x48,0x8b,0x0d,0xd1,0x1a,0x03,0x09,0x45,0x33,0xc9,0x48,0x8b}},
        {0x5df0410, {0x48,0x8b,0xc1,0x48,0x8b,0x89,0x90,0x01,0x00,0x00,0x48,0x2b}},
        {0x5df0390, {0x4c,0x8b,0x89,0x88,0x01,0x00,0x00,0x48,0xb8,0xab,0xaa,0xaa}},
        {0x5b8c7d0, {0x48,0x8b,0x89,0x70,0x01,0x00,0x00,0x33,0xd2,0xe9,0x62,0xc1}},
        {0x5b8c890, {0x48,0x8b,0x89,0x70,0x01,0x00,0x00,0xba,0x01,0x00,0x00,0x00}},
        {0x5b8c8c0, {0x48,0x8b,0x89,0x70,0x01,0x00,0x00,0xba,0x02,0x00,0x00,0x00}},
        {0x6e8d630, {0x83,0x79,0x08,0x00,0x7f,0x2e,0x48,0x8b,0x09,0xb8,0xff,0xff}},
        {0x6e922e0, {0x48,0x89,0x6c,0x24,0x20,0x56,0x57,0x41,0x56,0x48,0x83,0xec}},
        {0x21b2820, {0x8b,0x81,0x58,0x03,0x00,0x00,0xc3,0xcc,0xcc,0xcc,0xcc,0xcc}},
        {0x5cdca30, {0x45,0x33,0xc9,0x45,0x33,0xc0,0xe9,0xa5,0xfe,0xff,0xff,0xcc}},
        {0x5ba4b20, {0x8b,0x81,0xa8,0x29,0x00,0x00,0xc3,0xcc,0xcc,0xcc,0xcc,0xcc}},
        {0x5ba4c20, {0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8b,0x81,0xb0,0x21,0x00}},
        {0x5e49790, {0x48,0x8b,0xc4,0x57,0x48,0x83,0xec,0x60,0x48,0xc7,0x40,0xd8}},
        {0x5e42800, {0x40,0x57,0x48,0x83,0xec,0x60,0x48,0xc7,0x44,0x24,0x40,0xfe}},
        {0x5e449d0, {0x40,0x57,0x48,0x83,0xec,0x50,0x48,0xc7,0x44,0x24,0x30,0xfe}},
        {0x5e42a60, {0x48,0x8b,0xc4,0x41,0x54,0x41,0x56,0x41,0x57,0x48,0x81,0xec}},
    };
    const Hook coreHooks[] = {
        {GrowthRva, reinterpret_cast<void*>(OnGrowth), reinterpret_cast<void**>(&growth)},
        {MonsterTickRva, reinterpret_cast<void*>(OnMonsterTick), reinterpret_cast<void**>(&monsterTick)},
        {MonsterFactoryRva, reinterpret_cast<void*>(OnMonsterFactory), reinterpret_cast<void**>(&monsterFactory)},
        {NamedMonsterFactoryRva, reinterpret_cast<void*>(OnNamedMonsterFactory), reinterpret_cast<void**>(&namedMonsterFactory)},
        {0x5e49790, reinterpret_cast<void*>(OnDrawFollower<0>), reinterpret_cast<void**>(&drawFollower[0])},
        {0x5e42800, reinterpret_cast<void*>(OnDrawFollower<1>), reinterpret_cast<void**>(&drawFollower[1])},
        {0x5e449d0, reinterpret_cast<void*>(OnDrawFollower<2>), reinterpret_cast<void**>(&drawFollower[2])},
        {0x5e42a60, reinterpret_cast<void*>(OnDrawFollowerName), reinterpret_cast<void**>(&drawFollowerName)},
    };
    if (!InstallGroup(log, "summon", coreGuards, coreHooks)) return;
    installed = true;
    log("monster_companion_installed", "summon, appearance and growth");

    const Guard damageGuards[] = {
        {0x645ce70, {0x48,0x89,0x5c,0x24,0x08,0x57,0x48,0x83,0xec,0x20,0x48,0x8b}},
        {0x5ba84a0, {0xff,0x90,0xe8,0x0e,0x00,0x00,0x48,0x89,0x45,0x7f,0x0f,0x57}},
    };
    const Hook damageHooks[] = {
        {0x645ce70, reinterpret_cast<void*>(OnResolveMonsterDamage), reinterpret_cast<void**>(&resolveMonsterDamage)},
    };
    if (InstallGroup(log, "pet damage reduction", damageGuards, damageHooks))
        log("monster_companion_defense_installed", "local battle pet incoming hit");

    const Guard skillGuards[] = {
        {ChargeStateRva, {0x8b,0x81,0x88,0x24,0x00,0x00,0xc3,0xcc,0xcc,0xcc,0xcc,0xcc}},
        {FirstSkillKeyQuery - 12, {0x14,0x01,0x00,0x48,0x8b,0x01,0xff,0x90,0xe8,0x12,0x00,0x00}},
        {SecondSkillKeyQuery - 6, {0xff,0x92,0xe8,0x12,0x00,0x00,0x83,0xf8,0x01,0x75,0x54,0x49}},
        {MonsterAiRva, {0x48,0x8b,0xc4,0x55,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57}},
        {0x6460ac0, {0x48,0x8b,0xc4,0x89,0x50,0x10,0x57,0x48,0x83,0xec,0x70,0x48}},
        {0x64613f0, {0x48,0x8b,0xc4,0x55,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57}},
        {0x6461435, {0x80,0xb9,0x20,0x99,0x00,0x00,0x01,0x0f,0x85,0x12,0x0c,0x00}},
        {0x6461622, {0x88,0x5c,0x24,0x20,0x45,0x0f,0xb6,0xcf,0x4d,0x8b,0xc5,0x41}},
        {0x5dd3330, {0x48,0x8b,0xc4,0x44,0x88,0x48,0x20,0x4c,0x89,0x40,0x18,0x89}},
        {0x5c5c2e0, {0x48,0x8b,0xc4,0x55,0x53,0x56,0x57,0x41,0x54,0x41,0x55,0x41}},
        {0x5db2c20, {0x48,0x8b,0xc1,0x48,0x8b,0x89,0x60,0x76,0x00,0x00,0x48,0x2b}},
        {0x5d711a0, {0x40,0x53,0x48,0x83,0xec,0x30,0x48,0x8d,0x99,0x58,0x0f,0x00}},
        {0x5d61670, {0x48,0x83,0xec,0x38,0x48,0x8d,0x81,0x5c,0x0f,0x00,0x00,0xc7}},
        {0x5d6167b, {0xc7,0x81,0x58,0x0f,0x00,0x00,0xff,0xff,0xff,0xff,0x48,0x81}},
        {0x5d57940, {0x40,0x53,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41}},
        {0x5d6b180, {0x48,0x8b,0xc4,0x55,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57}},
        {0x14dea0, {0xb0,0x01,0xc3,0xcc,0xcc,0xcc,0xcc,0xcc,0xcc,0xcc,0xcc,0xcc}},
        {0x645d720, {0xe9,0x0b,0x7b,0x7b,0xff,0xcc,0xcc,0xcc,0xcc,0xcc,0xcc,0xcc}},
        {0x5c15230, {0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8d,0x99,0xd8,0x64,0x00}},
    };
    const Hook skillHooks[] = {
        {ChargeStateRva, reinterpret_cast<void*>(OnChargeState), reinterpret_cast<void**>(&chargeState)},
        {MonsterAiRva, reinterpret_cast<void*>(OnMonsterAi), reinterpret_cast<void**>(&monsterAi)},
    };
    const struct { std::uintptr_t slot, rva; } skillMethods[] = {
        {0xba8, ImmediateStateRva}, {0xdd8, 0x5d57940}, {0xdf8, 0x5d6b180},
        {0xe00, 0x5d711a0}, {0xe08, 0x5d61670}, {0x1800, 0x645d720}, {0x20e8, 0x14dea0},
    };
    MEMORY_BASIC_INFORMATION skillTableMemory{};
    const auto tableAddress = base + GenericMonsterTable;
    bool skillTableMatches = VirtualQuery(reinterpret_cast<const void*>(tableAddress),
        &skillTableMemory, sizeof skillTableMemory) && skillTableMemory.State == MEM_COMMIT
        && !(skillTableMemory.Protect & (PAGE_GUARD | PAGE_NOACCESS))
        && tableAddress + 0x20e8 + sizeof(std::uintptr_t)
            <= reinterpret_cast<std::uintptr_t>(skillTableMemory.BaseAddress) + skillTableMemory.RegionSize;
    if (!skillTableMatches) log("monster_companion_guard_failed", "ai skill vtable unreadable");
    for (const auto& method : skillMethods) {
        if (!skillTableMatches) break;
        if (Field<std::uintptr_t>(Native<void*>(GenericMonsterTable), method.slot) != base + method.rva) {
            char detail[112]{};
            sprintf_s(detail, "ai skill vtable slot=%08llx", static_cast<unsigned long long>(method.slot));
            log("monster_companion_guard_failed", detail);
            skillTableMatches = false;
            break;
        }
    }
    skillInstalled = skillTableMatches && InstallGroup(log, "ai skill", skillGuards, skillHooks);
    if (skillInstalled) log("monster_companion_skill_installed", "manual input immediately switches the native battle action");

    const Guard gaugeGuards[] = {
        {MonsterHeadRva, {0x40,0x57,0x48,0x83,0xec,0x30,0x48,0xc7,0x44,0x24,0x20,0xfe}},
        {0x5d66ce6, {0xff,0x90,0xa0,0x0f,0x00,0x00,0x80,0xbb,0xba,0x08,0x00,0x00}},
        {ChargeDrawRva, {0x48,0x8b,0xc4,0x44,0x89,0x40,0x18,0x55,0x56,0x57,0x41,0x54}},
        {SpriteDrawRva, {0x4c,0x8b,0xdc,0x4d,0x89,0x4b,0x20,0x57,0x48,0x81,0xec,0x10}},
        {SetClipRva, {0x48,0x83,0xec,0x38,0xb8,0x40,0x42,0x0f,0x00,0xc7,0x44,0x24}},
        {ResetClipRva, {0x48,0x83,0xec,0x38,0x48,0x8b,0x0d,0xe5,0x38,0x83,0x09,0xba}},
    };
    const Hook gaugeHooks[] = {
        {MonsterHeadRva, reinterpret_cast<void*>(OnDrawMonsterHead), reinterpret_cast<void**>(&drawMonsterHead)},
    };
    gaugeInstalled = InstallGroup(log, "charge gauge", gaugeGuards, gaugeHooks);
    if (gaugeInstalled) log("monster_companion_gauge_installed", "native charge at the summoned monster anchor");
}

} // namespace monster_companion_native
