#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "monster_level.h"
#include "../gbf-damagefont/element_bridge.h"
#include "../rarity-drop-effects/warmup.h"
#include <MinHook.h>
#include <intrin.h>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <cwchar>

#pragma intrinsic(_ReturnAddress)

void Tooltip90Log(const char*, const char*);

namespace {
constexpr DWORD EnterRva = 0x52ac840;
constexpr DWORD SummonRva = 0x5d883c0;
constexpr DWORD QueueRva = 0x80a6e70;
constexpr DWORD SummonQueueReturnRva = 0x5d88616;
constexpr DWORD GetDungeonRva = 0x59a9080;
constexpr DWORD GetContextRva = 0x59a9180;
constexpr DWORD ManagerRva = 0xe66c090;
constexpr DWORD CursorRva = 0x6ea1540;
constexpr DWORD WouldOverrunRva = 0x6ea40f0;
constexpr DWORD RemainingRva = 0xf1bf878;
constexpr std::uint32_t RunLevelMagic = 0x314c564c;

using EnterFunction = std::int64_t(__fastcall*)();
using SummonFunction = std::int64_t(__fastcall*)(std::uintptr_t, unsigned int*);
using QueueFunction = std::uintptr_t(__fastcall*)();
using ScopeFunction = std::uintptr_t(__fastcall*)(std::uintptr_t);
using CursorFunction = std::uintptr_t(__fastcall*)();
using WouldOverrunFunction = bool(__fastcall*)(int);

std::uintptr_t image{};
EnterFunction originalEnter{};
SummonFunction originalSummon{};
QueueFunction originalQueue{};
ScopeFunction getDungeon{}, getContext{};
CursorFunction packetCursor{};
WouldOverrunFunction wouldOverrun{};
bool installed{};
bool dropWarmupAvailable{};
bool Readable(const void* value, std::size_t length);

template<class T> T Read(std::uintptr_t pointer, std::size_t offset = 0) {
    T value;
    std::memcpy(&value, reinterpret_cast<const void*>(pointer + offset), sizeof(value));
    return value;
}

struct Scope {
    std::uintptr_t dungeon{};
    std::uintptr_t context{};
    bool operator==(const Scope& other) const {
        return dungeon == other.dungeon && context == other.context;
    }
};

Scope CurrentScope() {
    const auto manager = Read<std::uintptr_t>(image + ManagerRva);
    if (!manager) return {};
    const auto context = getContext(manager);
    if (!context) return {};
    const auto dungeon = getDungeon(manager);
    // GetDungeon obtains the current context again. Reject a mixed transition.
    if (!dungeon || Read<std::uintptr_t>(context, 0x118) != dungeon) return {};
    return {dungeon, context};
}

SRWLOCK cacheLock = SRWLOCK_INIT;
struct RunLevel {
    Scope scope;
    std::uint64_t generation{1};
    unsigned int level{};
} runLevel;

std::uint64_t Generation() {
    AcquireSRWLockShared(&cacheLock);
    const auto value = runLevel.generation;
    ReleaseSRWLockShared(&cacheLock);
    return value;
}


struct RunTrailer {
    unsigned int level{};
    int remaining{-1};
    const char* status{"missing_LVL1"};
};

RunTrailer ReadRunTrailer() {
    // The server appends LVL1 after a 41/48-byte native body, then the cipher
    // pads N28 to a 16-byte boundary. The final eight decrypted bytes can be
    // padding, so inspect the two producer layouts before native processing.
    if (wouldOverrun(8)) {
        return {};
    }
    const auto remaining = Read<std::int32_t>(image + RemainingRva);
    const auto cursor = packetCursor();
    if (!cursor) {
        return {0, remaining, "missing_LVL1"};
    }
    constexpr int nativeLengths[]{41, 48};
    for (const int nativeLength : nativeLengths) {
        const int padding = remaining - nativeLength - 8;
        if (padding < 0 || padding > 15) continue;
        const auto trailer = cursor + nativeLength;
        if (!Readable(reinterpret_cast<const void*>(trailer), 8 + padding) ||
            Read<std::uint32_t>(trailer) != RunLevelMagic) continue;
        const auto level = Read<std::uint32_t>(trailer, 4);
        if (!level || level > 255) continue;
        bool zeroPadding = true;
        for (int i = 0; i < padding; ++i)
            if (Read<std::uint8_t>(trailer, 8 + i)) zeroPadding = false;
        if (zeroPadding) return {level, remaining, "LVL1"};
    }
    return {0, remaining, "missing_LVL1"};
}

void CaptureRun(std::uint64_t generation, const RunTrailer& trailer) {
    const auto level = trailer.level;
    if (!level) return;
    const auto scope = CurrentScope();
    if (!scope.context) return;
    AcquireSRWLockExclusive(&cacheLock);
    const bool current = runLevel.generation == generation;
    if (current) {
        runLevel.scope = scope;
        runLevel.level = level;
    }
    ReleaseSRWLockExclusive(&cacheLock);
}

std::int64_t __fastcall Enter() {
    gbf_damagefont::ClearElementEvents();
    AcquireSRWLockExclusive(&cacheLock);
    runLevel.scope = {};
    runLevel.level = 0;
    const auto generation = ++runLevel.generation;
    ReleaseSRWLockExclusive(&cacheLock);
    // Snapshot this packet before native work can enter other packet readers.
    const auto trailer = ReadRunTrailer();
    const auto result = originalEnter();
    CaptureRun(generation, trailer);
    if (dropWarmupAvailable && CurrentScope().dungeon)
        rarity_drop_effects::PrepareForDungeon(image);
    return result;
}

struct SummonContext {
    std::uintptr_t owner;
    unsigned int* description;
    std::uint64_t generation;
    SummonContext* previous;
    SummonContext(std::uintptr_t ownerValue, unsigned int* descriptionValue);
    ~SummonContext();
};
thread_local SummonContext* summonContext{};

SummonContext::SummonContext(std::uintptr_t ownerValue, unsigned int* descriptionValue)
    : owner(ownerValue), description(descriptionValue), generation(Generation()),
      previous(summonContext) {
    summonContext = this;
}
SummonContext::~SummonContext() { summonContext = previous; }

std::int64_t __fastcall Summon(std::uintptr_t owner, unsigned int* description) {
    SummonContext context(owner, description);
    return originalSummon(owner, description);
}

bool IsEnemyMonsterSummon(const SummonContext& context) {
    // This descriptor is consumed by the native MOB factory route. Use the
    // final target team, including ACT's USE TARGET TEAM override. Owner type
    // or team would incorrectly exclude mechanisms or include friendly mobs.
    return context.description[1] == 100;
}

void NormalizeSummon() {
    const auto* context = summonContext;
    if (!context || !context->description || !IsEnemyMonsterSummon(*context)) return;
    const auto scope = CurrentScope();
    if (!scope.context) return;
    AcquireSRWLockShared(&cacheLock);
    if (runLevel.generation != context->generation || !(runLevel.scope == scope) ||
        !runLevel.level) {
        ReleaseSRWLockShared(&cacheLock);
        return;
    }
    const auto level = runLevel.level;
    context->description[2] = level;
    ReleaseSRWLockShared(&cacheLock);
}

std::uintptr_t __fastcall Queue() {
    // The global queue getter has other callers. Do not touch TLS for them.
    if (reinterpret_cast<std::uintptr_t>(_ReturnAddress()) == image + SummonQueueReturnRva)
        NormalizeSummon();
    return originalQueue();
}

bool Readable(const void* value, std::size_t length) {
    auto cursor = reinterpret_cast<std::uintptr_t>(value);
    const auto end = cursor + length;
    if (end < cursor) return false;
    while (cursor < end) {
        MEMORY_BASIC_INFORMATION page{};
        if (!VirtualQuery(reinterpret_cast<const void*>(cursor), &page, sizeof(page)) ||
            page.State != MEM_COMMIT || (page.Protect & (PAGE_NOACCESS | PAGE_GUARD))) return false;
        const auto next = reinterpret_cast<std::uintptr_t>(page.BaseAddress) + page.RegionSize;
        if (next <= cursor) return false;
        cursor = next;
    }
    return true;
}

struct Guard { DWORD rva; const char* hex; const char* name; };
const Guard guards[]{
    {EnterRva, "488BC4554154415541564157488DA8A8FDFFFF4881EC3003", "N28 entry"},
    {SummonRva, "405556574154415541564157488DAC2450FFFFFF4881ECB0", "summon entry"},
    {QueueRva, "40574883EC3048C7442420FEFFFFFF48895C24488B0DCE", "queue getter"},
    {GetDungeonRva, "4883EC28E8F70000004885C0740C488BC84883C428E936FB95FB48", "dungeon getter"},
    {GetContextRva, "40534883EC20488BD9E8521246FD4885C07431488BCBE8451246FD488BC8E8CD", "context getter"},
    {0x1308bd0, "488B8118010000C3", "context core field"},
    {CursorRva, "488B0529E33108C3", "packet cursor"},
    {WouldOverrunRva, "390D82B731080F9CC0C3", "packet remaining check"},
    {0x5d88611, "E85AE831024C8BF0488BB5E80000004533ED", "summon queue join"}
};
const Guard dropWarmupGuards[]{
    {rarity_drop_effects::ManagerGetterRva, "4883EC3848C7442420FEFFFFFF488B05F419EF0B4885C0", "drop effect manager getter"},
    {rarity_drop_effects::AnimationLoaderRva, "488BC448894808565741564883EC50", "drop effect animation loader"},
    {0x7b94fb0, "488BC455574156488D68A14881ECD0000000", "drop effect table reader"},
    {0x31a5640, "405556574154415541564157488D6C24E1", "drop effect phase selector"},
    {0xb8b910, "488974241057488B31488BFA4C8BD6", "drop effect tree lookup"}
};

unsigned Hex(char value) {
    return value <= '9' ? static_cast<unsigned>(value - '0')
                        : static_cast<unsigned>(value - 'A' + 10);
}
bool Match(const Guard& guard, DWORD imageSize) {
    const auto count = std::strlen(guard.hex) / 2;
    if (guard.rva >= imageSize || count > imageSize - guard.rva) return false;
    const auto* bytes = reinterpret_cast<const unsigned char*>(image + guard.rva);
    if (!Readable(bytes, count)) return false;
    for (std::size_t i = 0; i < count; ++i)
        if (bytes[i] != ((Hex(guard.hex[i * 2]) << 4) | Hex(guard.hex[i * 2 + 1]))) return false;
    return true;
}

bool Host(HMODULE executable) {
    wchar_t host[32768]{}, own[32768]{};
    HMODULE module{};
    const auto hostLength = GetModuleFileNameW(executable, host, 32768);
    if (!hostLength || hostLength >= 32768 ||
        !GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
            GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
            reinterpret_cast<LPCWSTR>(&InstallMonsterLevel), &module)) return false;
    const auto ownLength = GetModuleFileNameW(module, own, 32768);
    if (!ownLength || ownLength >= 32768) return false;
    auto* hostEnd = wcsrchr(host, L'\\');
    auto* ownEnd = wcsrchr(own, L'\\');
    if (!hostEnd || !ownEnd || _wcsicmp(hostEnd + 1, L"DFO.exe") ||
        _wcsicmp(ownEnd + 1, L"DNFUI.dll")) return false;
    *hostEnd = *ownEnd = 0;
    return _wcsicmp(host, own) == 0;
}

const IMAGE_NT_HEADERS64* Headers(HMODULE executable) {
    const auto* dos = reinterpret_cast<const IMAGE_DOS_HEADER*>(executable);
    if (!Readable(dos, sizeof(*dos)) || dos->e_magic != IMAGE_DOS_SIGNATURE ||
        dos->e_lfanew <= 0 || dos->e_lfanew > 0x100000) return nullptr;
    const auto* pe = reinterpret_cast<const IMAGE_NT_HEADERS64*>(image + dos->e_lfanew);
    if (!Readable(pe, sizeof(*pe)) || pe->Signature != IMAGE_NT_SIGNATURE ||
        pe->FileHeader.Machine != IMAGE_FILE_MACHINE_AMD64 ||
        pe->OptionalHeader.Magic != IMAGE_NT_OPTIONAL_HDR64_MAGIC) return nullptr;
    return pe;
}

struct Hook {
    DWORD rva;
    void* detour;
    void** original;
};

void RemoveOwnHooks(const Hook* hooks, std::size_t created) {
    for (std::size_t i = created; i; --i) {
        auto* target = reinterpret_cast<void*>(image + hooks[i - 1].rva);
        MH_DisableHook(target);
        MH_RemoveHook(target);
    }
}
} // namespace

bool InstallMonsterLevel(HMODULE executable) {
    if (installed) return true;
    image = reinterpret_cast<std::uintptr_t>(executable);
    const auto* pe = Headers(executable);
    if (!pe || !Host(executable) ||
        pe->OptionalHeader.SizeOfImage < RemainingRva + sizeof(std::int32_t)) {
        Tooltip90Log("monster_level_install", "failed: host identity or image bounds");
        return false;
    }
    for (const auto& guard : guards) {
        if (!Match(guard, pe->OptionalHeader.SizeOfImage)) {
            char detail[160]{};
            sprintf_s(detail, "failed: %s at %08x", guard.name, guard.rva);
            Tooltip90Log("monster_level_install", detail);
            return false;
        }
    }
    dropWarmupAvailable = true;
    for (const auto& guard : dropWarmupGuards) {
        if (!Match(guard, pe->OptionalHeader.SizeOfImage)) {
            char detail[128]{};
            std::snprintf(detail, sizeof(detail), "skipped: %s at %08x; native bytes differ",
                          guard.name, guard.rva);
            Tooltip90Log("drop_effect_warmup", detail);
            dropWarmupAvailable = false;
            break;
        }
    }
    getDungeon = reinterpret_cast<ScopeFunction>(image + GetDungeonRva);
    getContext = reinterpret_cast<ScopeFunction>(image + GetContextRva);
    packetCursor = reinterpret_cast<CursorFunction>(image + CursorRva);
    wouldOverrun = reinterpret_cast<WouldOverrunFunction>(image + WouldOverrunRva);
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) {
        Tooltip90Log("monster_level_install", "failed: MinHook initialization");
        return false;
    }
    const Hook hooks[]{
        {EnterRva, reinterpret_cast<void*>(&Enter), reinterpret_cast<void**>(&originalEnter)},
        {SummonRva, reinterpret_cast<void*>(&Summon), reinterpret_cast<void**>(&originalSummon)},
        {QueueRva, reinterpret_cast<void*>(&Queue), reinterpret_cast<void**>(&originalQueue)}
    };
    constexpr std::size_t hookCount = sizeof(hooks) / sizeof(hooks[0]);
    for (std::size_t i = 0; i < hookCount; ++i) {
        const auto& hook = hooks[i];
        if (MH_CreateHook(reinterpret_cast<void*>(image + hook.rva), hook.detour, hook.original) != MH_OK) {
            RemoveOwnHooks(hooks, i);
            Tooltip90Log("monster_level_install", "failed: hook creation; own hooks removed");
            return false;
        }
    }
    for (const auto& hook : hooks) {
        if (MH_EnableHook(reinterpret_cast<void*>(image + hook.rva)) != MH_OK) {
            RemoveOwnHooks(hooks, hookCount);
            Tooltip90Log("monster_level_install", "failed: hook enable; own hooks removed");
            return false;
        }
    }
    installed = true;
    Tooltip90Log("monster_level_install", "ready: N28 LVL1 run level before native summon serialization; dungeon/context/generation scope");
    return true;
}
