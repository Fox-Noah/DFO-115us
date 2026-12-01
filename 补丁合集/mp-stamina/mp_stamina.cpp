#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "mp_stamina.h"
#include <MinHook.h>
#include <intrin.h>
#include <atomic>
#include <cstdio>
#include <cwchar>
#include "guards.h"
#include "runtime.h"
#include "../equipment-conditions/epic_jewelry_events.h"

void Tooltip90Log(const char* event, const char* detail);

namespace {
std::uintptr_t image{};
mp_stamina::Runtime runtime;

template<class Fn> Fn Native(std::uintptr_t rva) {
    return reinterpret_cast<Fn>(image + rva);
}
std::uint32_t Clock(void* actor) {
    return Native<std::uint32_t(__fastcall*)(void*)>(0x6e9f840)(
        static_cast<unsigned char*>(actor) + 0x138);
}
std::uint32_t PreviousTick(void* actor) {
    std::uint32_t value{};
    Native<void(__fastcall*)(void*, std::uint32_t*)>(0x6e920a0)(
        static_cast<unsigned char*>(actor) + 0x60d8, &value);
    return value;
}
int CurrentMp(void* actor) {
    return Native<int(__fastcall*)(void*)>(0x5c1aac0)(actor);
}
int MaximumMp(void* actor) {
    return Native<int(__fastcall*)(void*)>(0x5c1ab30)(actor);
}
bool EvaluateRule(const dnflua::MpRegenContext& event, double& amount) {
    // The forwarding DLL is loaded independently; DNFUI may initialize first.
    // Resolve lazily without loading modules or changing the import chain.
    using Evaluate = BOOL(WINAPI*)(const dnflua::MpRegenContext*, double*);
    static std::atomic<Evaluate> cached{};
    auto evaluate=cached.load();
    if(!evaluate){
        const auto module = GetModuleHandleW(L"DNFLua.dll");
        evaluate = module ? reinterpret_cast<Evaluate>(GetProcAddress(module,"DNFLuaEvaluateMpRegen")) : nullptr;
        if(evaluate)cached.store(evaluate);
    }
    return evaluate && evaluate(&event, &amount) != FALSE;
}
void __fastcall InitialSpend(void* actor, void* skill, unsigned char flags) {
    runtime.InitialSpend(actor, skill, flags);
}
std::uintptr_t __fastcall Regenerate(void* actor) {
    return runtime.Regenerate(actor);
}
int __fastcall EffectiveRate(void* stats) {
    // The same getter supplies the panel, pets and other actors. Only its
    // confirmed natural-MP-integration call receives the new unit and delay.
    return runtime.EffectiveRate(stats,
        reinterpret_cast<std::uintptr_t>(_ReturnAddress()) == image + 0x5c30151);
}

bool Host(HMODULE exe) {
    wchar_t executable[32768]{}, module[32768]{};
    const auto length = GetModuleFileNameW(exe, executable, 32768);
    HMODULE own{};
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
        GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
        reinterpret_cast<LPCWSTR>(&InstallMpStamina), &own)) return false;
    const auto ownLength = GetModuleFileNameW(own, module, 32768);
    if (!length || !ownLength || length >= 32768 || ownLength >= 32768) return false;
    auto* end = wcsrchr(executable, L'\\');
    auto* ownEnd = wcsrchr(module, L'\\');
    if (!end || !ownEnd || _wcsicmp(end + 1, L"DFO.exe")) return false;
    *end = 0;
    *ownEnd = 0;
    if (_wcsicmp(executable, module)) return false;
    const auto* dos = reinterpret_cast<const IMAGE_DOS_HEADER*>(exe);
    if (dos->e_magic != IMAGE_DOS_SIGNATURE || dos->e_lfanew <= 0 ||
        dos->e_lfanew > 0x100000) return false;
    const auto* pe = reinterpret_cast<const IMAGE_NT_HEADERS64*>(
        reinterpret_cast<const unsigned char*>(exe) + dos->e_lfanew);
    if (pe->Signature != IMAGE_NT_SIGNATURE ||
        pe->FileHeader.Machine != IMAGE_FILE_MACHINE_AMD64 ||
        pe->OptionalHeader.Magic != IMAGE_NT_OPTIONAL_HDR64_MAGIC) return false;
    for (const auto& guard : mp_stamina::Guards)
        if (guard.rva + guard.hex.size() / 2 > pe->OptionalHeader.SizeOfImage) return false;
    return true;
}

bool Readable(const unsigned char* first, std::size_t length) {
    auto cursor = reinterpret_cast<std::uintptr_t>(first);
    const auto end = cursor + length;
    while (cursor < end) {
        MEMORY_BASIC_INFORMATION memory{};
        if (!VirtualQuery(reinterpret_cast<const void*>(cursor), &memory, sizeof(memory)) ||
            memory.State != MEM_COMMIT || (memory.Protect & (PAGE_NOACCESS | PAGE_GUARD)))
            return false;
        const auto next = reinterpret_cast<std::uintptr_t>(memory.BaseAddress) + memory.RegionSize;
        if (next <= cursor) return false;
        cursor = next;
    }
    return true;
}
unsigned Hex(char value) {
    return value <= '9' ? static_cast<unsigned>(value - '0')
                        : static_cast<unsigned>(value - 'a' + 10);
}
bool Match(const mp_stamina::Guard& guard) {
    auto* bytes = reinterpret_cast<const unsigned char*>(image + guard.rva);
    if (!Readable(bytes, guard.hex.size() / 2)) return false;
    for (std::size_t i = 0; i < guard.hex.size(); i += 2)
        if (bytes[i / 2] != ((Hex(guard.hex[i]) << 4) | Hex(guard.hex[i + 1]))) return false;
    return true;
}
struct Hook { std::uintptr_t rva; void* replacement; void** original; };
} // namespace

bool InstallMpStamina(HMODULE executable) {
    if (!Host(executable)) {
        Tooltip90Log("mp_stamina_install", "failed: host path or PE");
        return false;
    }
    image = reinterpret_cast<std::uintptr_t>(executable);
    for (const auto& guard : mp_stamina::Guards) {
        if (!Match(guard)) {
            char detail[160]{};
            sprintf_s(detail, "failed: %s at %08x", guard.name, guard.rva);
            Tooltip90Log("mp_stamina_install", detail);
            return false;
        }
    }
    runtime.api.localActor = Native<decltype(runtime.api.localActor)>(0x5efafb0);
    runtime.api.clock = Clock;
    runtime.api.previousTick = PreviousTick;
    runtime.api.currentMp = CurrentMp;
    runtime.api.maximumMp = MaximumMp;
    runtime.api.evaluateRule = EvaluateRule;
    runtime.api.scaleNatural = epic_jewelry::ScaleNaturalMp;
    const Hook hooks[]{
        {0x5d42240, reinterpret_cast<void*>(&InitialSpend),
            reinterpret_cast<void**>(&runtime.api.initialSpend)},
        {0x5c2fe90, reinterpret_cast<void*>(&Regenerate),
            reinterpret_cast<void**>(&runtime.api.regenerate)},
        {0x7221f50, reinterpret_cast<void*>(&EffectiveRate),
            reinterpret_cast<void**>(&runtime.api.effectiveRate)},
    };
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) {
        Tooltip90Log("mp_stamina_install", "failed: MinHook initialization");
        return false;
    }
    std::size_t created{}, enabled{};
    for (const auto& hook : hooks) {
        if (MH_CreateHook(reinterpret_cast<void*>(image + hook.rva), hook.replacement,
            hook.original) != MH_OK) break;
        ++created;
    }
    if (created == std::size(hooks)) {
        for (const auto& hook : hooks) {
            if (MH_EnableHook(reinterpret_cast<void*>(image + hook.rva)) != MH_OK) break;
            ++enabled;
        }
    }
    if (enabled != std::size(hooks)) {
        for (std::size_t i = 0; i < enabled; ++i)
            MH_DisableHook(reinterpret_cast<void*>(image + hooks[i].rva));
        for (std::size_t i = 0; i < created; ++i)
            MH_RemoveHook(reinterpret_cast<void*>(image + hooks[i].rva));
        Tooltip90Log("mp_stamina_install", "failed: own hooks rolled back");
        return false;
    }
    Tooltip90Log("mp_stamina_install", "ready: DNFLua mp_regen bridge; delay=1500ms and native panel MP rate per second (raw x3); native HP preserved");
    return true;
}
