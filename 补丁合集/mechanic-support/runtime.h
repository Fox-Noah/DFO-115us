#pragma once
#include <MinHook.h>
#include <array>
#include <cstdint>
#include <cstring>
#include <vector>
#include "../core-buffs/runtime.h"

namespace mechanic_support {
using core_buffs::Native;
using core_buffs::Read;
using core_buffs::Method;
using Number = int(__fastcall*)(void*);
using Pointer = void*(__fastcall*)(void*);
using Process = void(__fastcall*)(void*);
using Clear = std::intptr_t(__fastcall*)(void*);
using Robot = std::intptr_t(__fastcall*)(void*, void*);
using Create = std::uintptr_t(__fastcall*)(void*);
using Toggle = std::intptr_t(__fastcall*)(void*, int, void*);
inline Clear originalClear{};
inline Clear originalLightRefresh{};
inline Process originalActor{}, originalSummon{};
inline Robot originalRobot{};
inline Create originalCreate{};
inline Toggle originalLightToggle{};
inline bool installed{};

inline constexpr std::uint64_t LightEnchant = 0x11550247;
inline std::intptr_t __fastcall RefreshLight(void* action) {
    auto* actor = core_buffs::Owner(action, 0xa0, 0xa8);
    if (!actor || core_buffs::Job(actor) != 5) return originalLightRefresh(action);
    auto* manager = Method<Pointer>(actor, 0xbe0)(actor);
    if (!manager) return 0;
    auto* skill = core_buffs::GetSkill(actor, 247);
    const bool enabled = skill && core_buffs::skillLevel(skill, 1) > 0 && !Read<unsigned char>(action, 920);
    const auto count = Native<int(__fastcall*)(void*, std::uint64_t)>(0x5f43c00)(manager, LightEnchant);
    if (!enabled) {
        if (count) {
            struct List { void** begin{}; void** end{}; void** capacity{}; } list;
            Native<void(__fastcall*)(void*, void*, std::uint64_t)>(0x5f440a0)(manager, &list, LightEnchant);
            for (auto** it = list.begin; it != list.end; ++it)
                Native<void(__fastcall*)(void*, void*)>(0x5f491d0)(manager, *it);
            // This list was allocated by the EXE, so its native destructor owns it.
            Native<void(__fastcall*)(void*)>(0x17ac10)(&list);
        }
        return 0;
    }
    if (count) return 0;
    auto* factory = Native<void*(__fastcall*)()>(0xc6ecc0)();
    using Enchant = void*(__fastcall*)(void*, unsigned, int, bool);
    // Native equipment's own CNChangeWeaponElement builder: light=3,
    // permanent duration=0, ordinary additive elemental enchant.
    auto* appendage = Native<Enchant>(0x4b99c10)(factory, 3, 0, false);
    std::array<void*, 2> reference{};
    Native<core_buffs::RegisterAppendage>(0x5c01600)(actor, appendage, actor,
        false, reference.data(), LightEnchant, -1, nullptr, 0);
    return 0;
}
inline std::intptr_t __fastcall ToggleLight(void* action, int id, void* packet) {
    const auto result = originalLightToggle(action, id, packet);
    if (id == 247) RefreshLight(action);
    return result;
}

inline int Index(void* object) { return Method<Number>(object, 0x100)(object); }
inline void* Scene(void* actor) { return Method<Pointer>(actor, 0x130)(actor); }
inline unsigned UID(void* object) { return Native<unsigned(__fastcall*)(void*)>(0x5b8b0a0)(object); }
inline bool OwnedPlane(void* object, void* actor) {
    return object && Index(object) == 60041 && Method<Pointer>(object, 0x120)(object) == actor;
}
template<class Visit> void Planes(void* actor, Visit visit) {
    auto* scene = Scene(actor);
    if (!scene) return;
    const auto count = Native<int(__fastcall*)(void*)>(0x5df0410)(scene);
    // Borrow IDs before issuing native state changes: the scene owns the bodies.
    std::vector<unsigned> ids;
    for (int i = 0; i < count; ++i) {
        auto* object = Native<void*(__fastcall*)(void*, unsigned)>(0x5df0390)(scene, i);
        if (OwnedPlane(object, actor)) ids.push_back(UID(object));
    }
    for (auto id : ids) {
        auto* object = Native<void*(__fastcall*)(void*, unsigned, bool)>(0x5df3350)(scene, id, false);
        if (OwnedPlane(object, actor)) visit(object);
    }
}

struct Volley {
    void* actor{};
    void* scene{};
    void* stage{};
    unsigned plane{}, started{}, fired{};
    int x{}, y{}, z{};
};
inline std::vector<Volley> volleys;
struct Aim { void* plane{}; int x{}, y{}, z{}; };
inline thread_local Aim aim;
inline void StartVolley(void* action) {
    auto* actor = core_buffs::Owner(action, 0xa0, 0xa8);
    if (!actor || actor != core_buffs::LocalPlayer() || core_buffs::Job(actor) != 5 || !core_buffs::Dungeon()) return;
    auto x = Read<int>(action, 0x3b4), y = Read<int>(action, 0x3b8);
    if (x == 0xffff || y == 0xffff) {
        const auto direction = Method<Number>(actor, 0x2e0)(actor);
        x = Native<Number>(0x5b8c7d0)(actor) + (direction ? 200 : -200);
        y = Native<Number>(0x5b8c890)(actor);
    }
    Planes(actor, [&](void* plane) {
        const auto key = UID(plane);
        for (auto& row : volleys) if (row.plane == key && row.scene == Scene(actor)) row.actor = nullptr;
        volleys.push_back({actor, Scene(actor), core_buffs::CurrentScene(), key,
            core_buffs::ActorTime(actor), 0, x, y, 0});
    });
}
inline std::intptr_t __fastcall FinalizeDetonation(void* action) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - core_buffs::image;
    // Capture the submitted target and owner before the native action clears them.
    if (caller == 0x32e023) StartVolley(action);
    return originalClear(action);
}
inline std::intptr_t __fastcall DetonateRobot(void* action, void* object) {
    auto* actor = core_buffs::Owner(action, 0xa0, 0xa8);
    if (actor && core_buffs::Job(actor) == 5 && OwnedPlane(object, actor)) return 0;
    return originalRobot(action, object);
}
inline std::uintptr_t __fastcall CreateMissile(void* params) {
    const auto cast = epic_jewelry::Creating(params, _AddressOfReturnAddress(),
        reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - core_buffs::image);
    const auto id = Read<int>(params, 0x10);
    if (aim.plane && Read<void*>(params, 0) == aim.plane &&
        (id == 22302 || id == 109136948) && Read<unsigned>(params, 0x58) >= 6) {
        auto* payload = Read<unsigned char*>(params, 0x60);
        std::array<unsigned char, 6> saved;
        std::memcpy(saved.data(), payload, saved.size());
        const unsigned short target[]{static_cast<unsigned short>(aim.x), static_cast<unsigned short>(aim.y),
                                      static_cast<unsigned short>(aim.z)};
        std::memcpy(payload, target, sizeof target);
        const auto result = originalCreate(params);
        std::memcpy(payload, saved.data(), saved.size());
        epic_jewelry::Created(params, cast, result);
        return result;
    }
    const auto result = originalCreate(params);
    epic_jewelry::Created(params, cast, result);
    return result;
}
inline void __fastcall TickActor(void* actor) {
    originalActor(actor);
    if (actor != core_buffs::LocalPlayer()) return;
    epic_jewelry::Tick(actor);
    const auto stage = core_buffs::CurrentScene();
    const auto scene = Scene(actor);
    const auto now = core_buffs::ActorTime(actor);
    for (auto& row : volleys) {
        if (row.actor != actor || row.stage != stage || row.scene != scene || !core_buffs::Dungeon()) {
            row.actor = nullptr; continue;
        }
        auto* plane = Native<void*(__fastcall*)(void*, unsigned, bool)>(0x5df3350)(scene, row.plane, false);
        if (!OwnedPlane(plane, actor) || Method<Number>(plane, 0x218)(plane) == 19) {
            row.actor = nullptr; continue;
        }
        // The original volley contains six missiles, spaced by 150 ms.
        if (now - row.started >= row.fired * 150) {
            aim = {plane, row.x, row.y, row.z};
            Native<void(__fastcall*)(void*, int)>(0x596da0)(plane, row.fired++);
            aim = {};
        }
        if (row.fired == 6) row.actor = nullptr;
    }
    for (auto it = volleys.begin(); it != volleys.end();) {
        if (!it->actor) it = volleys.erase(it); else ++it;
    }
}
inline void __fastcall SummonTempester(void* action) {
    auto* actor = core_buffs::Owner(action, 0xa0, 0xa8);
    // +940 becomes nonzero when this action creates its new body. Later ticks
    // only finish the action and must not explode the replacement itself.
    if (!Read<int>(action, 940) && actor && actor == core_buffs::LocalPlayer() && core_buffs::Job(actor) == 5) {
        Planes(actor, [](void* plane) {
            if (Method<Number>(plane, 0x218)(plane) == 19) return;
            if (Method<Number>(plane, 0x218)(plane) == 10) {
                Method<void(__fastcall*)(void*, int, int)>(plane, 0xdd8)(plane, 11, 0);
                Method<void(__fastcall*)(void*, bool)>(plane, 0xdf8)(plane, true);
            }
            Method<void(__fastcall*)(void*, int, int)>(plane, 0xdd8)(plane, 19, 0);
            Method<void(__fastcall*)(void*, bool)>(plane, 0xdf8)(plane, true);
        });
    }
    originalSummon(action);
}

inline int SolarLevel(void* skill, int, int original) {
    if (!installed || !skill || core_buffs::SkillId(skill) != 263) return original;
    auto* actor = core_buffs::Owner(skill, 0xe0, 0xe8);
    if (!actor || core_buffs::Job(actor) != 5) return original;
    // Both native rank queries describe the VP-selected internal form; no
    // purchased passive rank participates. Learning is disabled in its SKL/tree.
    auto* factory = core_buffs::GetSkill(actor, 83);
    return factory && core_buffs::staticData(factory, 27, actor) == 1 ? 1 : 0;
}

inline bool Install(HMODULE, void(*log)(const char*, const char*)) {
    if (!core_buffs::installed) return false;
    struct Hook { std::uintptr_t rva; const char* bytes; void* replacement; void** original; };
    const Hook hooks[]{
        {core_buffs::ImageRva(0x14032f600ull), "\x48\x89\x5c\x24\x10\x48\x89\x74\x24\x18\x57\x48\x83\xec\x20\x48", reinterpret_cast<void*>(&FinalizeDetonation), reinterpret_cast<void**>(&originalClear)},
        {core_buffs::ImageRva(0x140330120ull), "\x48\x89\x6c\x24\x10\x48\x89\x74\x24\x20\x57\x48\x83\xec\x40\x48", reinterpret_cast<void*>(&DetonateRobot), reinterpret_cast<void**>(&originalRobot)},
        {core_buffs::ImageRva(0x14034ec60ull), "\x40\x55\x53\x56\x57\x41\x54\x41\x55\x41\x56\x41\x57\x48\x8d\x6c", reinterpret_cast<void*>(&TickActor), reinterpret_cast<void**>(&originalActor)},
        {core_buffs::ImageRva(0x14033b0e0ull), "\x40\x55\x53\x56\x57\x41\x54\x41\x56\x41\x57\x48\x8d\x6c\x24\x90", reinterpret_cast<void*>(&SummonTempester), reinterpret_cast<void**>(&originalSummon)},
        {core_buffs::ImageRva(0x145985c70ull), "\x48\x8b\xc4\x57\x41\x56\x41\x57\x48\x83\xec\x60\x48\xc7\x40\xc8", reinterpret_cast<void*>(&CreateMissile), reinterpret_cast<void**>(&originalCreate)},
        {core_buffs::ImageRva(0x14476f910ull), "\x40\x57\x48\x83\xec\x60\x48\xc7\x44\x24\x50\xfe\xff\xff\xff\x48", reinterpret_cast<void*>(&RefreshLight), reinterpret_cast<void**>(&originalLightRefresh)},
        {core_buffs::ImageRva(0x14476fbb0ull), "\x40\x53\x48\x83\xec\x20\x48\x8b\xd9\x3b\x91\x90\x00\x00\x00\x75", reinterpret_cast<void*>(&ToggleLight), reinterpret_cast<void**>(&originalLightToggle)}
    };
    // Core installation has already validated the PE header. Reuse its guarded
    // reader instead of dereferencing an unchecked image-relative address.
    const auto* dos = Native<const IMAGE_DOS_HEADER*>(0);
    const auto* pe = Native<const IMAGE_NT_HEADERS64*>(dos->e_lfanew);
    for (const auto& hook : hooks) {
        if (const auto* reason = core_buffs::GuardFailure({hook.rva, hook.bytes}, pe->OptionalHeader.SizeOfImage)) {
            char detail[128]{};
            std::snprintf(detail, sizeof detail, "RVA %08llx: %s",
                static_cast<unsigned long long>(hook.rva), reason);
            log("mechanic_support_install", detail); return false;
        }
    }
    std::size_t created{};
    for (const auto& hook : hooks) {
        if (MH_CreateHook(Native<void*>(hook.rva), hook.replacement, hook.original) != MH_OK) break;
        ++created;
    }
    if (created == std::size(hooks)) {
        std::size_t enabled{};
        for (const auto& hook : hooks) {
            if (MH_EnableHook(Native<void*>(hook.rva)) != MH_OK) break;
            ++enabled;
        }
        if (enabled == std::size(hooks)) {
            installed = true;
            core_buffs::extraSkillLevel = &SolarLevel;
            log("mechanic_support_install", "native Tempester missile command, summon replacement, light weapon enchant, factory VP selection");
            return true;
        }
    }
    while (created) { auto* entry = Native<void*>(hooks[--created].rva); MH_DisableHook(entry); MH_RemoveHook(entry); }
    log("mechanic_support_install", "hooks unavailable"); return false;
}
}
