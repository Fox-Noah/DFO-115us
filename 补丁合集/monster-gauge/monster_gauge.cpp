#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "monster_gauge.h"
#include "guards.h"
#include "runtime.h"
#include "table.h"
#include <MinHook.h>
#include <cstdio>
#include <cwchar>

void Tooltip90Log(const char*, const char*);

namespace monster_gauge_native {
std::uintptr_t image{};
monster_gauge::Runtime runtime;
using Stats = void*(__fastcall*)(void*, int);
monster_gauge::ReadInteger readInteger{};
const monster_gauge::TableVector* const* tableAddress{};
using TournamentTarget = std::int64_t(__fastcall*)(void*, void*);
TournamentTarget tournamentTarget{};

bool EnemyAic(void* actor) {
    if (monster_gauge::Read<unsigned>(actor, 0xf10) != 100) return false;
    const auto* vtable = monster_gauge::Read<const unsigned char*>(actor, 0);
    using IsAic = bool(__fastcall*)(void*);
    return monster_gauge::Read<IsAic>(vtable, 0x90)(actor);
}

int CurrentStandard(void* actor) {
    const auto vtable = monster_gauge::Read<const unsigned char*>(actor, 0);
    const auto statsGetter = monster_gauge::Read<Stats>(vtable, 0x12c8);
    const auto* stats = static_cast<const unsigned char*>(statsGetter(actor, 3));
    int level{};
    readInteger(stats + 0x38, &level);
    // A line measures one ordinary monster of this actual level. Named,
    // boss and individual HP multipliers therefore remain visible as extra
    // lines instead of changing the denominator with the target's rank.
    return monster_gauge::StandardHp(*tableAddress, 0, level, readInteger);
}
std::int64_t __fastcall TournamentRefresh(void* window, void* actor) {
    const auto previous = monster_gauge::Read<void*>(window, 0x370);
    const auto result = tournamentTarget(window, actor);
    // The native setter accepts a changed target only in tournament mode 19.
    // Its target is independent of the ordinary gauge's +98/+A0 reference.
    if (!actor || previous == actor ||
        monster_gauge::Read<void*>(window, 0x370) != actor) return result;
    const auto flags = monster_gauge::Read<unsigned>(actor, 0x15c);
    const bool monster = (flags & 0x211) == 0x211;
    const bool enemyCharacter = (flags & 0x111) == 0x111 &&
        runtime.enemyAic && runtime.enemyAic(actor);
    if (!monster && !enemyCharacter) return result;
    const auto standard = CurrentStandard(actor);
    if (standard <= 0) return result;
    const auto* vtable = monster_gauge::Read<const unsigned char*>(actor, 0);
    using Hp = std::int64_t(__fastcall*)(void*);
    const auto maximum = monster_gauge::Read<Hp>(vtable, 0xbc8)(actor);
    const auto current = monster_gauge::Read<Hp>(vtable, 0xbc0)(actor);
    // Case 3 draws this cache in 266-pixel lines. Rebase both extents after
    // the native reference/name/timer setup so its HP animation starts in the
    // same units. Neither actor HP nor the player's separate bar is written.
    const auto maximumExtent = static_cast<int>(
        static_cast<double>(maximum) * 266.0 / standard);
    const auto currentExtent = static_cast<std::int64_t>(
        static_cast<double>(current) * 266.0 / standard);
    monster_gauge::Write(window, 0x368, maximumExtent);
    monster_gauge::Write(window, 0x250, currentExtent);
    return result;
}
void __fastcall Refresh(void* window) {
    runtime.Refresh(window);
}

unsigned Hex(char value) {
    return value <= '9' ? static_cast<unsigned>(value - '0')
                        : static_cast<unsigned>(value - 'a' + 10);
}
bool Matches(const monster_gauge::Guard& guard) {
    auto cursor = image + guard.rva;
    const auto end = cursor + guard.hex.size() / 2;
    while (cursor < end) {
        MEMORY_BASIC_INFORMATION page{};
        if (!VirtualQuery(reinterpret_cast<const void*>(cursor), &page, sizeof(page)) ||
            page.State != MEM_COMMIT || (page.Protect & (PAGE_NOACCESS | PAGE_GUARD))) return false;
        cursor = reinterpret_cast<std::uintptr_t>(page.BaseAddress) + page.RegionSize;
    }
    const auto* bytes = reinterpret_cast<const unsigned char*>(image + guard.rva);
    for (std::size_t i = 0; i < guard.hex.size(); i += 2)
        if (bytes[i / 2] != ((Hex(guard.hex[i]) << 4) | Hex(guard.hex[i + 1]))) return false;
    return true;
}

void InstallTournamentHook() {
    for (const auto& guard : monster_gauge::TournamentGuards) {
        if (!Matches(guard)) {
            char detail[160]{};
            sprintf_s(detail, "unavailable: %s at %08x; ordinary gauge retained",
                      guard.name, guard.rva);
            Tooltip90Log("tournament_gauge_install", detail);
            return;
        }
    }
    auto* target = reinterpret_cast<void*>(image + 0x522bc70);
    if (MH_CreateHook(target, reinterpret_cast<void*>(&TournamentRefresh),
                      reinterpret_cast<void**>(&tournamentTarget)) != MH_OK) {
        Tooltip90Log("tournament_gauge_install", "failed: tournament target detour creation");
        return;
    }
    if (MH_EnableHook(target) != MH_OK) {
        MH_RemoveHook(target);
        Tooltip90Log("tournament_gauge_install", "failed: tournament target detour enable; own hook removed");
        return;
    }
    Tooltip90Log("tournament_gauge_install", "ready: tournament opponent uses live common HP at actual level; native 266-pixel lines; actor HP unchanged");
}

bool InstallHooks(HMODULE executable) {
    image = reinterpret_cast<std::uintptr_t>(executable);
    for (const auto& guard : monster_gauge::Guards) {
        if (!Matches(guard)) {
            char detail[160]{};
            sprintf_s(detail, "failed: %s at %08x", guard.name, guard.rva);
            Tooltip90Log("monster_gauge_install", detail);
            return false;
        }
    }
    readInteger = reinterpret_cast<monster_gauge::ReadInteger>(image + 0x6e920a0);
    const monster_gauge::Guard aicIdentityGuard{
        "character-aic-identity", 0x5c70760,
        "40534883ec20488d99208a0100488bcb488d542430e826192201"};
    if (Matches(aicIdentityGuard))
        runtime.enemyAic = EnemyAic;
    else
        Tooltip90Log("monster_gauge_aic", "unavailable: native AIC identity byte guard; monster gauge retained");
    tableAddress = reinterpret_cast<const monster_gauge::TableVector* const*>(image + 0xf367c00);
    runtime.standardHp = CurrentStandard;
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) {
        Tooltip90Log("monster_gauge_install", "failed: MinHook initialization");
        return false;
    }
    auto* target = reinterpret_cast<void*>(image + 0x5229d30);
    const auto created = MH_CreateHook(target, reinterpret_cast<void*>(&Refresh),
                                       reinterpret_cast<void**>(&runtime.refresh));
    if (created != MH_OK) {
        Tooltip90Log("monster_gauge_install", "failed: refresh detour creation");
        return false;
    }
    if (MH_EnableHook(target) != MH_OK) {
        MH_RemoveHook(target);
        Tooltip90Log("monster_gauge_install", "failed: refresh detour enable; own hook removed");
        return false;
    }
    Tooltip90Log("monster_gauge_install", "ready: one line = one common monster's standard HP at current actor level; live native table; actual HP unchanged");
    if (runtime.enemyAic)
        Tooltip90Log("monster_gauge_aic", "ready: enemy AIC gauge uses the same common HP unit; player and friendly AIC unchanged");
    InstallTournamentHook();
    return true;
}
} // namespace monster_gauge_native

bool InstallMonsterGauge(HMODULE executable) {
    wchar_t host[32768]{}, module[32768]{};
    HMODULE own{};
    const auto hostLength = GetModuleFileNameW(executable, host, 32768);
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
        GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
        reinterpret_cast<LPCWSTR>(&InstallMonsterGauge), &own)) return false;
    const auto ownLength = GetModuleFileNameW(own, module, 32768);
    if (!hostLength || !ownLength || hostLength >= 32768 || ownLength >= 32768) return false;
    auto* hostEnd = wcsrchr(host, L'\\');
    auto* moduleEnd = wcsrchr(module, L'\\');
    if (!hostEnd || !moduleEnd || _wcsicmp(hostEnd + 1, L"DFO.exe")) return false;
    *hostEnd = *moduleEnd = 0;
    if (_wcsicmp(host, module)) return false;
    const auto* dos = reinterpret_cast<const IMAGE_DOS_HEADER*>(executable);
    if (dos->e_magic != IMAGE_DOS_SIGNATURE || dos->e_lfanew <= 0 || dos->e_lfanew > 0x100000) return false;
    const auto* pe = reinterpret_cast<const IMAGE_NT_HEADERS64*>(
        reinterpret_cast<const unsigned char*>(executable) + dos->e_lfanew);
    if (pe->Signature != IMAGE_NT_SIGNATURE || pe->FileHeader.Machine != IMAGE_FILE_MACHINE_AMD64 ||
        pe->OptionalHeader.Magic != IMAGE_NT_OPTIONAL_HDR64_MAGIC) return false;
    for (const auto& guard : monster_gauge::Guards)
        if (guard.rva + guard.hex.size() / 2 > pe->OptionalHeader.SizeOfImage) return false;
    return monster_gauge_native::InstallHooks(executable);
}
