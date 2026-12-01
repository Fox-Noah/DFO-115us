#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include "MinHook.h"
#include "native_hooks.h"
namespace {
using Target = int(WINAPI*)(int);
Target original;
int WINAPI Detour(int value) { return original(value) + 100; }
}
bool InstallTooltip90(HMODULE exe) {
    wchar_t fail[2]{};
    if (GetEnvironmentVariableW(L"TOOLTIP90_TEST_FAIL", fail, 2)) return false;
    auto target = GetProcAddress(exe, "SyntheticHookTarget");
    if (!target || MH_Initialize() != MH_OK) return false;
    if (MH_CreateHook(target, reinterpret_cast<void*>(&Detour),
        reinterpret_cast<void**>(&original)) != MH_OK) return false;
    return MH_EnableHook(target) == MH_OK;
}
