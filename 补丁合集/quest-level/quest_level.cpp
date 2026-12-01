#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "quest_level.h"
#include "quest_level_data.h"
#include <algorithm>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <iterator>

void Tooltip90Log(const char*, const char*);

namespace {
std::uintptr_t image{};
bool installed{};
using Format = std::uintptr_t(__fastcall*)(std::uintptr_t, const wchar_t*, unsigned);
using LocalActor = std::uintptr_t(__fastcall*)();
Format nativeFormat{};
LocalActor localActor{};

template<class T> T Read(std::uintptr_t pointer, std::size_t offset = 0) {
    T result;
    std::memcpy(&result, reinterpret_cast<const void*>(pointer + offset), sizeof(result));
    return result;
}

unsigned Level(std::uintptr_t source) {
    const unsigned original = Read<unsigned>(source, 0x2e0);
    if (!std::binary_search(std::begin(quest_level::DynamicQuests),
                            std::end(quest_level::DynamicQuests), Read<unsigned>(source)))
        return original;
    const auto actor = localActor();
    if (!actor) return original;
    const auto table = Read<std::uintptr_t>(actor);
    const auto getter = Read<std::uintptr_t>(table, 0xab8);
    const int current = reinterpret_cast<int(__fastcall*)(std::uintptr_t)>(getter)(actor);
    return current > 0 && current <= 255 ? static_cast<unsigned>(current) : original;
}

std::uintptr_t __fastcall FormatSideLevel(std::uintptr_t target, const wchar_t* format, std::uintptr_t owner) {
    return nativeFormat(target, format, Level(Read<std::uintptr_t>(owner, 0x6c8)));
}
std::uintptr_t __fastcall FormatQuestLevel(std::uintptr_t target, const wchar_t* format, std::uintptr_t owner) {
    return nativeFormat(target, format, Level(Read<std::uintptr_t>(owner, 0x8d8)));
}

struct Patch {
    DWORD rva;
    unsigned size;
    unsigned char before[5];
    unsigned char after[5];
};

bool Readable(const void* pointer, std::size_t size) {
    MEMORY_BASIC_INFORMATION info{};
    return VirtualQuery(pointer, &info, sizeof(info)) && info.State == MEM_COMMIT &&
        !(info.Protect & (PAGE_NOACCESS | PAGE_GUARD)) &&
        reinterpret_cast<std::uintptr_t>(pointer) + size <=
        reinterpret_cast<std::uintptr_t>(info.BaseAddress) + info.RegionSize;
}
bool Same(DWORD rva, const unsigned char* bytes, std::size_t size) {
    const auto* pointer = reinterpret_cast<const void*>(image + rva);
    return Readable(pointer, size) && !std::memcmp(pointer, bytes, size);
}
bool Write(DWORD rva, const unsigned char* bytes, std::size_t size) {
    auto* target = reinterpret_cast<void*>(image + rva);
    DWORD previous{};
    if (!VirtualProtect(target, size, PAGE_EXECUTE_READWRITE, &previous)) return false;
    std::memcpy(target, bytes, size);
    FlushInstructionCache(GetCurrentProcess(), target, size);
    DWORD ignored{};
    return VirtualProtect(target, size, previous, &ignored) != FALSE;
}
unsigned char* AllocateNear(DWORD imageSize) {
    auto pointer = (image + imageSize + 0xffff) & ~std::uintptr_t(0xffff);
    const auto end = image + 0x70000000;
    while (pointer < end) {
        MEMORY_BASIC_INFORMATION info{};
        if (!VirtualQuery(reinterpret_cast<const void*>(pointer), &info, sizeof(info))) break;
        if (info.State == MEM_FREE && info.RegionSize >= 4096) {
            if (auto* memory = static_cast<unsigned char*>(VirtualAlloc(reinterpret_cast<void*>(pointer),
                    4096, MEM_RESERVE | MEM_COMMIT, PAGE_READWRITE))) return memory;
        }
        const auto next = reinterpret_cast<std::uintptr_t>(info.BaseAddress) + info.RegionSize;
        if (next <= pointer) break;
        pointer = (next + 0xffff) & ~std::uintptr_t(0xffff);
    }
    return nullptr;
}
void Jump(unsigned char* code, std::uintptr_t target) {
    // A leaf tail jump retains the native call's stack and shadow space.
    // The actual formatter wrapper has normal compiler-generated x64 unwind.
    code[0] = 0x48; code[1] = 0xb8;
    std::memcpy(code + 2, &target, sizeof(target));
    code[10] = 0xff; code[11] = 0xe0;
}
}

bool InstallQuestLevel(HMODULE host) {
    if (installed) return true;
    if (!host) return false;
    image = reinterpret_cast<std::uintptr_t>(host);
    Patch patches[]{
        // Pass the already-live native panel owner in R8. Keep the original
        // EBX level, source object, unlock comparisons and all other users.
        {0x199af81, 3, {0x44,0x8b,0xc3}, {0x4d,0x8b,0xc7}}, // r8 = r15
        {0x199af8c, 5, {0xe8,0x8f,0x1f,0x4f,0x05}, {0xe8}},
        {0x19ba621, 3, {0x44,0x8b,0xc3}, {0x4d,0x8b,0xc5}}, // r8 = r13
        {0x19ba62e, 5, {0xe8,0xed,0x28,0x4d,0x05}, {0xe8}},
    };
    const unsigned char actorGuard[]{0x48,0x8b,0x0d,0xd1,0x1a,0x03,0x09,0x45,0x33,0xc9,0x48,0x8b,0x15,0xcf,0x1a,0x03};
    const unsigned char formatGuard[]{0x4c,0x8b,0xdc,0x49,0x89,0x53,0x10,0x4d,0x89,0x43,0x18,0x4d,0x89,0x4b,0x20,0x53};
    if (!Same(0x5efafb0, actorGuard, sizeof(actorGuard)) ||
        !Same(0x6e8cf20, formatGuard, sizeof(formatGuard))) {
        Tooltip90Log("quest_level", "native character/formatter guard mismatch; skipped");
        return false;
    }
    for (const auto& patch : patches) {
        if (!Same(patch.rva, patch.before, patch.size)) {
            Tooltip90Log("quest_level", "native quest panel guard mismatch; skipped");
            return false;
        }
    }
    const auto* dos = reinterpret_cast<const IMAGE_DOS_HEADER*>(host);
    const auto* pe = reinterpret_cast<const IMAGE_NT_HEADERS64*>(image + dos->e_lfanew);
    auto* bridges = AllocateNear(pe->OptionalHeader.SizeOfImage);
    if (!bridges) return false;
    Jump(bridges, reinterpret_cast<std::uintptr_t>(&FormatSideLevel));
    Jump(bridges + 16, reinterpret_cast<std::uintptr_t>(&FormatQuestLevel));
    DWORD previous{};
    if (!VirtualProtect(bridges, 4096, PAGE_EXECUTE_READ, &previous)) {
        VirtualFree(bridges, 0, MEM_RELEASE);
        return false;
    }
    FlushInstructionCache(GetCurrentProcess(), bridges, 32);
    const auto first = static_cast<std::int32_t>(reinterpret_cast<std::uintptr_t>(bridges) - (image + patches[1].rva + 5));
    const auto second = static_cast<std::int32_t>(reinterpret_cast<std::uintptr_t>(bridges + 16) - (image + patches[3].rva + 5));
    std::memcpy(patches[1].after + 1, &first, sizeof(first));
    std::memcpy(patches[3].after + 1, &second, sizeof(second));
    nativeFormat = reinterpret_cast<Format>(image + 0x6e8cf20);
    localActor = reinterpret_cast<LocalActor>(image + 0x5efafb0);
    for (std::size_t index = 0; index < std::size(patches); ++index) {
        if (!Write(patches[index].rva, patches[index].after, patches[index].size)) {
            for (std::size_t restore = 0; restore <= index; ++restore)
                Write(patches[restore].rva, patches[restore].before, patches[restore].size);
            VirtualFree(bridges, 0, MEM_RELEASE);
            Tooltip90Log("quest_level", "panel writes failed; reverted");
            return false;
        }
    }
    installed = true;
    char detail[128]{};
    sprintf_s(detail, "installed: dynamic quests=%zu; 2 native level labels; original unlock levels retained", std::size(quest_level::DynamicQuests));
    Tooltip90Log("quest_level", detail);
    return true;
}
