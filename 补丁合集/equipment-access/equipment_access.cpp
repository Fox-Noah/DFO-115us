#include "equipment_access.h"
#include "../awakening-access/awakening_levels.h"
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <iterator>

void Tooltip90Log(const char*, const char*);

namespace {
struct Site {
    std::uintptr_t rva;
    const char* before;
    bool tail;
};
// These three consumers belong to the oath configuration singleton. The native
// 140568C60 getter is shared with unrelated systems and must remain intact.
// Replace its pure return value at each oath call, retaining native conditions.
const Site sites[]{
    {0x045ccec, "e86fbf1000400fb6f6b9010000003bd8", false},
    {0x057b153, "e908dbfeffcccccccccccccccc405348", true},
    {0x5cf7b8e, "e8cd1087fa3bd87c2f488b06488bceff", false},
};

unsigned Nibble(char value) {
    return value <= '9' ? value - '0' : value - 'a' + 10;
}
void Decode(const char* source, unsigned char* target, std::size_t size) {
    for (std::size_t i = 0; i < size; ++i)
        target[i] = static_cast<unsigned char>((Nibble(source[i * 2]) << 4) | Nibble(source[i * 2 + 1]));
}
bool Readable(const void* address, std::size_t size) {
    MEMORY_BASIC_INFORMATION info{};
    return VirtualQuery(address, &info, sizeof(info)) && info.State == MEM_COMMIT &&
        !(info.Protect & (PAGE_NOACCESS | PAGE_GUARD)) &&
        reinterpret_cast<std::uintptr_t>(address) + size <=
        reinterpret_cast<std::uintptr_t>(info.BaseAddress) + info.RegionSize;
}
bool Write(unsigned char* address, const unsigned char* source, std::size_t size) {
    DWORD previous{};
    if (!VirtualProtect(address, size, PAGE_EXECUTE_READWRITE, &previous)) return false;
    std::memcpy(address, source, size);
    FlushInstructionCache(GetCurrentProcess(), address, size);
    DWORD ignored{};
    return VirtualProtect(address, size, previous, &ignored) != FALSE;
}
}

bool InstallEquipmentAccess(HMODULE host) {
    if (!host) return false;
    auto* image = reinterpret_cast<unsigned char*>(host);
    unsigned char before[std::size(sites)][16]{};
    for (std::size_t i = 0; i < std::size(sites); ++i) {
        Decode(sites[i].before, before[i], sizeof(before[i]));
        const auto* address = image + sites[i].rva;
        if (!Readable(address, sizeof(before[i])) || std::memcmp(address, before[i], sizeof(before[i]))) {
            char message[96]{};
            sprintf_s(message, "byte guard mismatch at rva %llx; no equipment edits applied",
                static_cast<unsigned long long>(sites[i].rva));
            Tooltip90Log("equipment_access", message);
            return false;
        }
    }
    unsigned char after[]{0xb8, 0, 0, 0, 0, 0xc3}; // mov eax, minimum; ret for the tail only
    const std::uint32_t level = awakening_access::EquipmentMinimumLevel;
    std::memcpy(after + 1, &level, sizeof(level));
    for (std::size_t i = 0; i < std::size(sites); ++i) {
        const std::size_t size = sites[i].tail ? 6 : 5;
        if (!Write(image + sites[i].rva, after, size)) {
            for (std::size_t j = 0; j <= i; ++j)
                Write(image + sites[j].rva, before[j], sites[j].tail ? 6 : 5);
            Tooltip90Log("equipment_access", "write failed; equipment edits reverted");
            return false;
        }
    }
    char message[96]{};
    sprintf_s(message, "installed: oath equipment minimum level=%u; 3 native consumers", level);
    Tooltip90Log("equipment_access", message);
    return true;
}
