#define WIN32_LEAN_AND_MEAN
#include "custom_option_cost.h"
#include <MinHook.h>
#include <intrin.h>
#include <cstdint>
#include <cstring>

void Tooltip90Log(const char*, const char*);

namespace {
std::uintptr_t image;
using GroupFn = int(__fastcall*)(void*, unsigned);
using CheckFn = int(__fastcall*)(void*, void*, void*, int, std::uintptr_t, std::uintptr_t);
using EquipmentFn = const unsigned char*(__fastcall*)(unsigned);
GroupFn originalGroup;
CheckFn originalCheck;
EquipmentFn equipment;
thread_local bool checkingChange;

int __fastcall Check(void* owner, void* item, void* slots, int mode,
                     std::uintptr_t arg5, std::uintptr_t arg6) {
    const bool previous = checkingChange;
    checkingChange = mode == 0;
    const int result = originalCheck(owner, item, slots, mode, arg5, arg6);
    checkingChange = previous;
    return result;
}

int __fastcall Group(void* manager, unsigned itemId) {
    const int group = originalGroup(manager, itemId);
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress());
    if (group < 0 || (caller != image + 0x203b1df &&
        !(caller == image + 0x202ad9d && checkingChange))) return group;
    const auto* definition = equipment(itemId);
    if (!definition) return -1;
    int rarity;
    std::memcpy(&rarity, definition + 0x14, sizeof(rarity));
    switch (rarity) {
    case 2: return 100;
    case 3: return 101;
    case 6: return 102;
    case 4: return 103;
    default: return -1;
    }
}

struct Guard { std::uintptr_t rva; const unsigned char* bytes; size_t length; };
bool Install(std::uintptr_t base) {
    static constexpr unsigned char groupBytes[] = {0x4c,0x8b,0x01,0x49,0x8b,0xc8,0x49,0x8b,0x40,0x08,0x80,0x78,0x19,0x00,0x75,0x17,0x39,0x50,0x1c,0x7d,0x06,0x48,0x8b,0x40};
    static constexpr unsigned char checkBytes[] = {0x4c,0x89,0x44,0x24,0x18,0x48,0x89,0x4c,0x24,0x08,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8b,0xec};
    static constexpr unsigned char displayCall[] = {0xe8,0x31,0xf7,0x35,0x05};
    static constexpr unsigned char checkCall[] = {0xe8,0x73,0xfb,0x36,0x05};
    static constexpr unsigned char equipmentBytes[] = {0x48,0x8b,0x05,0xf9,0x32,0xc1,0x08,0x48,0x85,0xc0,0x74,0x12,0x83,0xf9,0xff,0x74,0x0d,0x8b,0xd1,0x41,0xb0,0x01,0x48,0x8b};
    const Guard guards[] = {{0x739a910,groupBytes,sizeof(groupBytes)}, {0x202ad10,checkBytes,sizeof(checkBytes)},
        {0x203b1da,displayCall,sizeof(displayCall)}, {0x202ad98,checkCall,sizeof(checkCall)},
        {0x5a70830,equipmentBytes,sizeof(equipmentBytes)}};
    for (const auto& guard : guards) {
        if (std::memcmp(reinterpret_cast<void*>(base + guard.rva), guard.bytes, guard.length)) {
            Tooltip90Log("custom_option_cost_install", "native byte guard failed");
            return false;
        }
    }
    image = base;
    equipment = reinterpret_cast<EquipmentFn>(image + 0x5a70830);
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) return false;
    struct Hook { std::uintptr_t rva; void* replacement; void** original; };
    const Hook hooks[] = {{0x739a910,reinterpret_cast<void*>(&Group),reinterpret_cast<void**>(&originalGroup)},
                          {0x202ad10,reinterpret_cast<void*>(&Check),reinterpret_cast<void**>(&originalCheck)}};
    unsigned created = 0;
    for (const auto& hook : hooks) {
        if (MH_CreateHook(reinterpret_cast<void*>(base + hook.rva),hook.replacement,hook.original) != MH_OK) break;
        ++created;
    }
    bool ok = created == 2;
    if (ok) for (const auto& hook : hooks)
        if (MH_QueueEnableHook(reinterpret_cast<void*>(base + hook.rva)) != MH_OK) { ok = false; break; }
    if (ok) ok = MH_ApplyQueued() == MH_OK;
    if (!ok) for (unsigned i = 0; i < created; ++i) {
        MH_DisableHook(reinterpret_cast<void*>(base + hooks[i].rva));
        MH_RemoveHook(reinterpret_cast<void*>(base + hooks[i].rva));
    }
    Tooltip90Log("custom_option_cost_install", ok ? "rarity material routing installed" : "hook install rolled back");
    return ok;
}
}

bool InstallCustomOptionCost(HMODULE executable) {
    return executable && executable == GetModuleHandleW(nullptr) && Install(reinterpret_cast<std::uintptr_t>(executable));
}
