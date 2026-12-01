#pragma once
#include "../equipment-conditions/epic_jewelry.h"
#include "../equipment-conditions/epic_healer.h"

#include <MinHook.h>
#include <intrin.h>
#include <algorithm>
#include <cstdint>
#include <cstring>
#include <iterator>
#include "../monster-companions/runtime.h"
#include "../equipment-conditions/dragon_series.h"

namespace pet_equipment_native {

// Private EQU dispatch identities, authored by pet-overhaul/pet_effects.py.
inline constexpr int OrdinaryRequest = 9109000;
inline constexpr int OverchargeRequest = 9109001;
inline constexpr int ChargeAdvanceMs = monster_companion_native::ChargeAdvanceMs;
inline constexpr std::uintptr_t CreateRva = 0x4fb4c80;
inline constexpr std::uintptr_t UpdateRva = 0x5e49960;
inline constexpr std::uintptr_t RechargeRva = 0x5e4c470;
inline constexpr std::uintptr_t CastRva = 0x5e47360;

using Create = std::intptr_t(__fastcall*)(void*, void*, int, int, int, int, unsigned, int, void*);
using Update = std::intptr_t(__fastcall*)(void*);
using Recharge = void(__fastcall*)(void*);
using Predicate = bool(__fastcall*)(void*);
using Cast = bool(__fastcall*)(void*, int);
using Elapsed = int(__fastcall*)(void*);
using SetElapsed = void(__fastcall*)(void*, int);
using LocalPlayer = void*(__fastcall*)();
using Scene = void*(__fastcall*)(void*);
using GroundItem = void*(__fastcall*)(void*);
using NearestDrop = void*(__fastcall*)(void*, void*);
using PickItem = bool(__fastcall*)(void*, void*, bool);

inline std::uintptr_t base{};
inline Create create{};
inline Update update{};
inline Recharge recharge{};
inline Predicate skipGroundDrop{};
inline PickItem pickGroundItem{};
inline GroundItem groundItem{};
inline NearestDrop nearestDrop{};

template<class T> inline T& Field(void* object, std::uintptr_t offset) {
    return *reinterpret_cast<T*>(static_cast<unsigned char*>(object) + offset);
}

template<class T> inline T Function(std::uintptr_t rva) {
    return reinterpret_cast<T>(base + rva);
}

template<class T> inline T Method(void* object, std::uintptr_t slot) {
    return Field<T>(Field<void*>(object, 0), slot);
}

inline void* __fastcall OnGroundItem(void* drop) {
    if (reinterpret_cast<std::uintptr_t>(_ReturnAddress()) == base + 0x65d773c) return nullptr;
    return groundItem(drop);
}

inline void* __fastcall OnNearestDrop(void* scene, void* actor) {
    if (reinterpret_cast<std::uintptr_t>(_ReturnAddress()) == base + 0x65d7e2f) return nullptr;
    return nearestDrop(scene, actor);
}

inline bool __fastcall OnSkipGroundDrop(void* drop) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    return caller == 0x4d41299 || caller == 0x4d791a1 || skipGroundDrop(drop);
}

inline bool __fastcall OnPickGroundItem(void* manager, void* drop, bool ordinary) {
    switch (reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base) {
    case 0x4d4171b:
    case 0x4d434c0:
    case 0x4d77991:
    case 0x65d8023:
        return false;
    }
    return pickGroundItem(manager, drop, ordinary);
}

struct Pending {
    void* owner{};
    void* pet{};
    void* scene{};
    ULONGLONG until{};
    bool ordinary{};
    bool overcharge{};
};

struct AutoOrdinary {
    void* pet{};
    void* clock{};
    ULONGLONG until{};
};

inline thread_local Pending pending;
inline thread_local AutoOrdinary automatic;

inline bool Dungeon() {
    return monster_companion_native::DungeonCore(base) != nullptr;
}

inline bool HasPetMethods(void* pet) {
    if (!pet) return false;
    if (monster_companion_native::ManagedPetIndex(pet) >= 0) return monster_companion_native::skillInstalled;
    return Method<Recharge>(pet, 0x12d8) == Function<Recharge>(RechargeRva)
        && Method<Cast>(pet, 0x1300) == Function<Cast>(CastRva);
}

inline bool ReadyContext(void* pet, void* owner, void* scene) {
    return Dungeon() && owner && scene && HasPetMethods(pet)
           && Method<Scene>(pet, 0x538)(pet) == owner
           && Method<Scene>(pet, 0x130)(pet) == scene
           && Method<Predicate>(pet, 0x570)(pet) && Method<Predicate>(pet, 0x148)(pet)
           && !Function<Predicate>(0x5e46480)(pet);
}

inline void* ActiveClock(void* pet) {
    auto* clock = Field<void*>(pet, 0x2490);
    return clock && Field<unsigned char>(clock, 0x40) ? clock : nullptr;
}

inline int Remaining(void* clock) {
    const int duration = Field<int>(clock, 0x10);
    if (duration <= 0 || (Field<unsigned>(clock, 4) & 3) != 3) return 0;
    const int elapsed = (std::max)(0, Function<Elapsed>(0x6e9f840)(clock));
    return (std::max)(0, duration - elapsed);
}

inline void AdvanceOvercharge(void* pet, void* clock) {
    if (!clock || Field<int>(pet, 0x2424) != 0) return;
    void* over = static_cast<unsigned char*>(clock) + 0x20;
    const int remaining = Remaining(over);
    if (!remaining) return;
    const int newRemaining = (std::max)(0, remaining - ChargeAdvanceMs);
    Function<SetElapsed>(0x6e9fc90)(over, Field<int>(over, 0x10) - newRemaining);
}

inline std::intptr_t __fastcall OnEquipmentObject(void* executor, void* target, int mode,
    int id, int parameter, int x, unsigned y, int z, void* reference) {
    if (monster_companion_native::Dispatch(executor, id)) return 0;
    if (executor && monster_companion_native::DispatchSetRequest(Field<void*>(executor, 0x20), id))
        return 0;
    if (executor && epic_jewelry::Dispatch(Field<void*>(executor, 0x20), id)) return 0;
    if (executor && epic_healer::Dispatch(Field<void*>(executor, 0x20), id)) return 0;
    const bool drain = id == dragon_native::TrackerDrain || id == dragon_native::TrackerDrain + dragon_native::EpicShift;
    if (drain || id == dragon_native::FireFloor || id == dragon_native::EpicFloor) {
        auto* owner = Field<void*>(executor, 0x20);
        if (!owner || owner != Function<LocalPlayer>(0x5efafb0)()) return 0;
        if (drain) {
            dragon_native::DrainHealth(owner);
            return 0;
        }
        if (target != dragon_native::NearestEnemy(owner, 600)) return 0;
        return create(executor, target, 99, id, parameter, 0, 0, 0, reference);
    }
    if (id != OrdinaryRequest && id != OverchargeRequest)
        return create(executor, target, mode, id, parameter, x, y, z, reference);

    if (!Dungeon() || !executor || !target) return 0;
    auto* owner = Field<void*>(executor, 0x20);
    if (!owner || owner != Function<LocalPlayer>(0x5efafb0)()) return 0;
    auto* pet = Field<void*>(owner, 0x114c8);
    auto* scene = Method<Scene>(owner, 0x130)(owner);
    if (!scene || !HasPetMethods(pet)) return 0;
    const auto now = GetTickCount64();
    if (pending.pet != pet || pending.owner != owner || pending.scene != scene || now > pending.until)
        pending = {owner, pet, scene, now + 250, false, false};
    if (id == OrdinaryRequest) pending.ordinary = true;
    else pending.overcharge = true;
    return 0;
}

inline std::intptr_t __fastcall OnPetUpdate(void* pet) {
    const auto result = update(pet);
    monster_companion_native::OnPetTick(pet);
    if (pending.pet != pet) return result;
    const auto request = pending;
    pending = {};
    const auto now = GetTickCount64();
    if (now > request.until || request.owner != Function<LocalPlayer>(0x5efafb0)()
        || Field<void*>(request.owner, 0x114c8) != pet
        || Method<Scene>(request.owner, 0x130)(request.owner) != request.scene) return result;
    if (monster_companion_native::ManagedPetIndex(pet) >= 0) {
        monster_companion_native::OnEquipmentSkill(pet, request.ordinary, request.overcharge);
        return result;
    }
    if (!ReadyContext(pet, request.owner, request.scene)) return result;
    const bool legacyOrdinary = request.ordinary && monster_companion_native::WornId(request.owner, 28) == 64007;
    const bool legacyOvercharge = request.overcharge && monster_companion_native::WornId(request.owner, 29) == 100970221;

    auto* clock = ActiveClock(pet);
    if (legacyOvercharge) AdvanceOvercharge(pet, clock);
    const int action = Field<int>(pet, 0x2498);
    // Stage 1 is the manual normal-skill window. Stage 0 reserves the ready ultimate.
    if (!legacyOrdinary || !clock || action < 0 || action > 3 || Field<int>(pet, 0x2488) != 1
        || Field<int>(pet, 0x2420) != 0) return result;
    void* over = static_cast<unsigned char*>(clock) + 0x20;
    if (Field<int>(pet, 0x2424) == 0 && Remaining(over) == 0) return result;
    automatic = {pet, clock, now + 5000};
    if (!Method<Cast>(pet, 0x1300)(pet, 0)) automatic = {};
    return result;
}

inline void __fastcall OnRecharge(void* pet) {
    const bool ordinaryEnded = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) == base + 0x5e4bcda
                               && Field<int>(pet, 0x2498) == 5;
    if (!ordinaryEnded || automatic.pet != pet || automatic.clock != ActiveClock(pet)
        || GetTickCount64() > automatic.until) {
        recharge(pet);
        return;
    }
    auto* over = static_cast<unsigned char*>(automatic.clock) + 0x20;
    automatic = {};
    const int elapsed = Function<Elapsed>(0x6e9f840)(over);
    recharge(pet);
    if (auto* clock = ActiveClock(pet); elapsed > 0 && clock) {
        over = static_cast<unsigned char*>(clock) + 0x20;
        const int duration = Field<int>(over, 0x10);
        if (duration > 0) Function<SetElapsed>(0x6e9fc90)(over, (std::min)(elapsed, duration));
    }
}

using Log = void(*)(const char*, const char*);
inline void InstallPickup(Log log) {
    constexpr std::uintptr_t skipRva = 0x5b51f40;
    constexpr std::uintptr_t pickRva = 0x5ae55a0;
    constexpr std::uintptr_t itemRva = 0x5b51590;
    constexpr std::uintptr_t nearestRva = 0x5df1400;
    const unsigned char petScan[] = {0x48,0x8b,0xcf,0xe8,0xa7,0x0c,0xe1,0x00,0x84,0xc0,0x0f,0x85,0x65,0x02,0x00,0x00};
    const unsigned char gearScan[] = {0x48,0x8b,0xcf,0xe8,0x9f,0x8d,0xdd,0x00,0x84,0xc0,0x0f,0x85,0x03,0x03,0x00,0x00};
    const unsigned char skipEntry[] = {0x0f,0xb6,0x81,0x79,0x2e,0x00,0x00,0xc3};
    const unsigned char pickEntry[] = {0x40,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57};
    const unsigned char petPick[] = {0xe8,0x85,0x3e,0xda,0x00};
    const unsigned char petActionPick[] = {0xe8,0xe0,0x20,0xda,0x00};
    const unsigned char autoRootPick[] = {0xe8,0x0f,0xdc,0xd6,0x00};
    const unsigned char alternateScan[] = {0x48,0x8b,0xc8,0xe8,0x54,0x9e,0x57,0xff,0x48,0x85,0xc0,0x0f,0x84,0x0d,0x03,0x00,0x00};
    const unsigned char alternateNearest[] = {0x48,0x8b,0xd7,0xe8,0xd1,0x95,0x81,0xff,0x48,0x85,0xc0};
    const unsigned char alternatePick[] = {0xe8,0x7d,0xd5,0x50,0xff};
    const unsigned char nearestEntry[] = {0x40,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57};
    const unsigned char getItem[] = {0x48,0x8b,0x81,0x68,0x2e,0x00,0x00,0xc3};
    const auto matches = [](std::uintptr_t rva, const auto& bytes) {
        auto* address = Function<const void*>(rva);
        MEMORY_BASIC_INFORMATION memory{};
        return VirtualQuery(address, &memory, sizeof memory) && memory.State == MEM_COMMIT
            && !(memory.Protect & (PAGE_GUARD | PAGE_NOACCESS))
            && base + rva + sizeof bytes <= reinterpret_cast<std::uintptr_t>(memory.BaseAddress) + memory.RegionSize
            && std::memcmp(address, bytes, sizeof bytes) == 0;
    };
    if (!matches(0x4d41291, petScan) || !matches(0x4d79199, gearScan)
        || !matches(skipRva, skipEntry) || !matches(pickRva, pickEntry)
        || !matches(0x4d41716, petPick) || !matches(0x4d434bb, petActionPick)
        || !matches(0x4d7798c, autoRootPick)
        || !matches(0x65d7734, alternateScan) || !matches(0x65d7e27, alternateNearest)
        || !matches(0x65d801e, alternatePick) || !matches(nearestRva, nearestEntry) || !matches(itemRva, getItem)) {
        log("pet_pickup_guard_failed", "native automatic routes");
        return;
    }
    struct Hook { std::uintptr_t rva; void* target; void** original; };
    const Hook hooks[] = {
        {skipRva, reinterpret_cast<void*>(OnSkipGroundDrop), reinterpret_cast<void**>(&skipGroundDrop)},
        {pickRva, reinterpret_cast<void*>(OnPickGroundItem), reinterpret_cast<void**>(&pickGroundItem)},
        {itemRva, reinterpret_cast<void*>(OnGroundItem), reinterpret_cast<void**>(&groundItem)},
        {nearestRva, reinterpret_cast<void*>(OnNearestDrop), reinterpret_cast<void**>(&nearestDrop)},
    };
    std::size_t installed = 0;
    for (; installed < std::size(hooks); ++installed) {
        const auto& hook = hooks[installed];
        if (MH_CreateHook(Function<void*>(hook.rva), hook.target, hook.original) != MH_OK) break;
    }
    if (installed == std::size(hooks)) {
        bool queued = true;
        for (const auto& hook : hooks) {
            if (MH_QueueEnableHook(Function<void*>(hook.rva)) != MH_OK) queued = false;
        }
        if (queued && MH_ApplyQueued() == MH_OK) {
            log("pet_pickup_disabled", "creature, appendage and alternate automatic routes");
            return;
        }
    }
    while (installed) MH_RemoveHook(Function<void*>(hooks[--installed].rva));
    log("pet_pickup_install_failed", "native automatic routes");
}

inline void Install(HMODULE module, Log log) {
    base = reinterpret_cast<std::uintptr_t>(module);
    InstallPickup(log);
    if (!monster_companion_native::SceneGuards(base)) {
        log("pet_equipment_guard_failed", "scene manager");
        return;
    }
    struct Guard { std::uintptr_t rva; unsigned char bytes[12]; };
    const Guard guards[] = {
        {CreateRva,   {0x40,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57}},
        {UpdateRva,   {0x48,0x8b,0xc4,0x56,0x57,0x41,0x56,0x48,0x81,0xec,0x90,0x00}},
        {RechargeRva, {0x40,0x56,0x57,0x41,0x56,0x48,0x83,0xec,0x40,0x48,0xc7,0x44}},
        {CastRva,     {0x48,0x8b,0xc4,0x57,0x48,0x81,0xec,0x90,0x00,0x00,0x00,0x48}},
        {0x5efafb0,   {0x48,0x8b,0x0d,0xd1,0x1a,0x03,0x09,0x45,0x33,0xc9,0x48,0x8b}},
        {0x5e46480,   {0x48,0x89,0x5c,0x24,0x08,0x57,0x48,0x83,0xec,0x20,0x48,0x8b}},
        {0x6e9f840,   {0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8b,0xd9,0x8b,0x49,0x04}},
        {0x6e9fc90,   {0x48,0x89,0x5c,0x24,0x08,0x57,0x48,0x83,0xec,0x20,0x8b,0x41}},
        {0x5d186b0,   {0x49,0x8b,0x8f,0xc8,0x14,0x01,0x00,0x48,0x8b,0x01,0xff,0x90}},
        {0x5e4bcce,   {0x48,0x8b,0x07,0x48,0x8b,0xcf,0xff,0x90,0xd8,0x12,0x00,0x00}},
    };
    for (const auto& guard : guards) {
        MEMORY_BASIC_INFORMATION memory{};
        auto* entry = Function<const void*>(guard.rva);
        if (!VirtualQuery(entry, &memory, sizeof memory) || memory.State != MEM_COMMIT
            || memory.Protect & (PAGE_GUARD | PAGE_NOACCESS)
            || std::memcmp(entry, guard.bytes, sizeof guard.bytes) != 0) {
            log("pet_equipment_guard_failed", "native entry");
            return;
        }
    }
    struct Hook { std::uintptr_t rva; void* target; void** original; };
    const Hook hooks[] = {
        {CreateRva, reinterpret_cast<void*>(OnEquipmentObject), reinterpret_cast<void**>(&create)},
        {UpdateRva, reinterpret_cast<void*>(OnPetUpdate), reinterpret_cast<void**>(&update)},
        {RechargeRva, reinterpret_cast<void*>(OnRecharge), reinterpret_cast<void**>(&recharge)},
    };
    std::size_t installed = 0;
    for (; installed < std::size(hooks); ++installed) {
        const auto& hook = hooks[installed];
        if (MH_CreateHook(Function<void*>(hook.rva), hook.target, hook.original) != MH_OK) break;
    }
    if (installed == std::size(hooks)) {
        bool queued = true;
        for (const auto& hook : hooks) {
            if (MH_QueueEnableHook(Function<void*>(hook.rva)) != MH_OK) queued = false;
        }
        if (queued && MH_ApplyQueued() == MH_OK) {
            log("pet_equipment_installed", "normal cast; overcharge");
            return;
        }
    }
    while (installed) MH_RemoveHook(Function<void*>(hooks[--installed].rva));
    log("pet_equipment_install_failed", "native hooks");
}

} // namespace pet_equipment_native
