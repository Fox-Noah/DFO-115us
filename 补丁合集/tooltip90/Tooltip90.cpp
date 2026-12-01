#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <cstdio>
#include "native_hooks.h"
#include "client_install.h"
#ifndef TOOLTIP90_SYNTHETIC
#include "../mp-stamina/mp_stamina.h"
#include "../magic-seal/magic_seal.h"
#include "../soul-sidebar/soul_sidebar.h"
#include "../sealed-lock/sealed_lock.h"
#include "../custom-option-cost/custom_option_cost.h"
#include "../monster-gauge/monster_gauge.h"
#include "../monster-level/monster_level.h"
#include "../apc-balance/apc_balance.h"
#include "../skill-variation-access/skill_variation_access.h"
#include "../awakening-access/awakening_access.h"
#include "../equipment-access/equipment_access.h"
#include "../quest-level/quest_level.h"
#include "../cashshop/cashshop.h"
#include "../gbf-damagefont/gbf_damagefont.h"
#include "../gbf-damagefont/element_bridge.h"
#include "../core-buffs/runtime.h"
#include "../mechanic-support/runtime.h"
#include "custom_option_access.h"
#include "../character-utility/runtime.h"
#include "../title-recycling/runtime.h"
#endif

// A PE forwarder preserves the full DirectInput ABI and the existing logger/Lua chain.
#pragma comment(linker, "/export:DirectInput8Create=DNFLog.DirectInput8Create")

namespace {
volatile LONG status = 0;
volatile LONG workerThread = 0;
HMODULE moduleHandle;
DWORD WINAPI InstallWorker(void*) {
    HMODULE self = nullptr;
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS,
        reinterpret_cast<LPCWSTR>(&InstallWorker), &self)) {
        InterlockedExchange(&status, 4);
        return 0;
    }
    InterlockedExchange(&workerThread, static_cast<LONG>(GetCurrentThreadId()));
    InterlockedExchange(&status, 2);
    // Native owner checks host path, PE64 and every hook's exact bytes before install.
#ifdef TOOLTIP90_SYNTHETIC
    const bool installed = InstallTooltip90(GetModuleHandleW(nullptr));
#else
    const bool installed = InstallClientComponents(GetModuleHandleW(nullptr),
        InstallMagicSeal,InstallTooltip90,InstallMpStamina);
    InstallSealedLock(GetModuleHandleW(nullptr));
    InstallSoulSidebar(GetModuleHandleW(nullptr));
    InstallCustomOptionCost(GetModuleHandleW(nullptr));
    InstallMonsterGauge(GetModuleHandleW(nullptr));
    InstallMonsterLevel(GetModuleHandleW(nullptr));
    InstallApcBalance(GetModuleHandleW(nullptr));
    InstallSkillVariationAccess(GetModuleHandleW(nullptr));
    InstallAwakeningAccess(GetModuleHandleW(nullptr));
    InstallEquipmentAccess(GetModuleHandleW(nullptr));
    character_utility::Install(GetModuleHandleW(nullptr),Tooltip90Log);
    title_recycling::Install(GetModuleHandleW(nullptr),Tooltip90Log);
    InstallQuestLevel(GetModuleHandleW(nullptr));
    InstallCashshop(GetModuleHandleW(nullptr));
    // GBF verifies the native element-strength reader before core buffs hook it.
    InstallGbfDamagefont(GetModuleHandleW(nullptr));
    core_buffs::Install(GetModuleHandleW(nullptr), Tooltip90Log);
    mechanic_support::Install(GetModuleHandleW(nullptr), Tooltip90Log);
    if (installed) custom_option_access::Install(GetModuleHandleW(nullptr),Tooltip90Log);
#endif
    InterlockedExchange(&status, installed ? 3 : 4);
    FreeLibraryAndExitThread(self, 0);
}
}


void Tooltip90Log(const char* event, const char* detail) {
    wchar_t path[32768]{};
    const DWORD length = GetModuleFileNameW(moduleHandle, path, 32768);
    if (!length || length >= 32768) return;
    wchar_t* end = wcsrchr(path, L'\\');
    if (!end) return;
    *(end + 1) = 0;
    if (wcslen(path) + 20 >= 32768) return;
    wcscat_s(path, L"日志");
    CreateDirectoryW(path, nullptr);
    wcscat_s(path, L"\\装备说明.jsonl");
    char line[4096]{};
    SYSTEMTIME time{};
    GetSystemTime(&time);
    size_t used = static_cast<size_t>(sprintf_s(line,
        "{\"utc\":\"%04u-%02u-%02uT%02u:%02u:%02uZ\",\"pid\":%lu,\"tid\":%lu,\"event\":\"",
        time.wYear, time.wMonth, time.wDay, time.wHour, time.wMinute, time.wSecond,
        GetCurrentProcessId(), GetCurrentThreadId()));
    const auto appendEscaped = [&](const char* text) {
        for (const unsigned char* p = reinterpret_cast<const unsigned char*>(text ? text : "");
             *p && used + 8 < sizeof(line); ++p) {
            if (*p == '\\' || *p == '"') { line[used++] = '\\'; line[used++] = *p; }
            else if (*p < 32) {
                used += static_cast<size_t>(sprintf_s(line + used, sizeof(line) - used, "\\u%04x", *p));
            } else line[used++] = static_cast<char>(*p);
        }
    };
    appendEscaped(event);
    if (used + 16 >= sizeof(line)) return;
    used += static_cast<size_t>(sprintf_s(line + used, sizeof(line) - used, "\",\"detail\":\""));
    appendEscaped(detail);
    line[used++] = '"'; line[used++] = '}'; line[used++] = '\n';
    HANDLE file = CreateFileW(path, FILE_APPEND_DATA, FILE_SHARE_READ | FILE_SHARE_WRITE,
        nullptr, OPEN_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (file == INVALID_HANDLE_VALUE) return;
    DWORD written;
    WriteFile(file, line, static_cast<DWORD>(used), &written, nullptr);
    CloseHandle(file);
}

extern "C" __declspec(dllexport) LONG WINAPI Tooltip90NativeStatus() {
    return InterlockedCompareExchange(&status,0,0);
}
#ifdef TOOLTIP90_SYNTHETIC
extern "C" __declspec(dllexport) LONG WINAPI Tooltip90TestStatus() {
    return InterlockedCompareExchange(&status, 0, 0);
}
extern "C" __declspec(dllexport) DWORD WINAPI Tooltip90TestWorkerThread() {
    return static_cast<DWORD>(InterlockedCompareExchange(&workerThread, 0, 0));
}
#endif

BOOL WINAPI DllMain(HINSTANCE module, DWORD reason, LPVOID) {
    if (reason == DLL_PROCESS_ATTACH) {
        moduleHandle = module;
        DisableThreadLibraryCalls(module);
        InterlockedExchange(&status, 1);
        // Windows serializes DLL initialization: worker starts after loader callbacks finish.
        HANDLE thread = CreateThread(nullptr, 0, InstallWorker, nullptr, 0, nullptr);
        if (thread) CloseHandle(thread);
        else InterlockedExchange(&status, 4);
    }
    return TRUE; // A tooltip install failure must never deny logger/DirectInput loading.
}
