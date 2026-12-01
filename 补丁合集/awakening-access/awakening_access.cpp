#include "awakening_access.h"
#include "awakening_levels.h"
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <iterator>

void Tooltip90Log(const char*, const char*);

namespace {
struct Site {
    std::uintptr_t rva;
    const char* before;
    unsigned stage;
    int adjustment;
};
// Native CMP instructions, including the surrounding branch and consumer.
// Only the one-byte immediate at +2 changes; all native conditions remain.
const Site sites[]{
    {0x560e094, "83fa320f8cf60000008b4718", 1, 0},
    {0x560e0e6, "83fa32e99600000083f80175", 1, 0},
    {0x560e135, "83fa4beb4a83f8027554488d", 2, 0},
    {0x560e181, "83fa647c0db001488b5c2430", 3, 0},
    {0x56212b1, "83f8327c1b837f18007515c7", 1, 0},
    {0x5621313, "83fa4b7c18837f18017512c7", 2, 0},
    {0x5621372, "83fa647c18837f18027512c7", 3, 0},
    {0x3557592, "83f8327c6ae8143a9a02488b", 1, 0},
    {0x355761b, "83f84b7c6ae88b399a02488b", 2, 0},
    // Native third-awakening preparatory guidance starts one level earlier.
    {0x35576a0, "83f8637c62e806399a02488b", 3, -1},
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
bool Write(unsigned char* address, unsigned char value) {
    DWORD previous{};
    if (!VirtualProtect(address, 1, PAGE_EXECUTE_READWRITE, &previous)) return false;
    *address = value;
    FlushInstructionCache(GetCurrentProcess(), address, 1);
    DWORD ignored{};
    return VirtualProtect(address, 1, previous, &ignored) != FALSE;
}
}

bool InstallAwakeningAccess(HMODULE host) {
    if (!host) return false;
    auto* image = reinterpret_cast<unsigned char*>(host);
    unsigned char before[std::size(sites)][12]{};
    for (std::size_t i = 0; i < std::size(sites); ++i) {
        Decode(sites[i].before, before[i], sizeof(before[i]));
        const auto* address = image + sites[i].rva;
        if (!Readable(address, sizeof(before[i])) || std::memcmp(address, before[i], sizeof(before[i]))) {
            char message[96]{};
            sprintf_s(message, "byte guard mismatch at rva %llx; no awakening edits applied",
                static_cast<unsigned long long>(sites[i].rva));
            Tooltip90Log("awakening_access", message);
            return false;
        }
    }
    for (std::size_t i = 0; i < std::size(sites); ++i) {
        const auto level = static_cast<unsigned char>(awakening_access::Levels[sites[i].stage - 1] + sites[i].adjustment);
        if (!Write(image + sites[i].rva + 2, level)) {
            for (std::size_t j = 0; j <= i; ++j) Write(image + sites[j].rva + 2, before[j][2]);
            Tooltip90Log("awakening_access", "write failed; awakening edits reverted");
            return false;
        }
    }
    char message[128]{};
    sprintf_s(message, "installed: first=%d second=%d third=%d; 10 native level operands",
        awakening_access::Levels[0], awakening_access::Levels[1], awakening_access::Levels[2]);
    Tooltip90Log("awakening_access", message);
    return true;
}
