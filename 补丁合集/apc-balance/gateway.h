#pragma once
#include <array>
#include <cstdint>
#include <iterator>
#include <vector>

namespace apc_balance {
// These are the 38 scaled numeric cells of the native 91-byte character
// packet. BasePercent (86) and Extra (87) are not fixed-point values.
inline constexpr std::array<unsigned char, 5> DwordOffsets{0,4,62,70,82};
inline constexpr std::array<unsigned char, 33> WordOffsets{
    8,10,12,14,16,18,20,22,24,26,28,30,32,34,36,38,40,42,44,46,48,50,
    52,54,56,58,60,66,68,74,76,78,80};
inline constexpr unsigned char Prefix[]{
    0x48,0x89,0x04,0x24,                 // save RAX in outgoing shadow space
    0x48,0x89,0x4c,0x24,0x08,            // save RCX
    0x9f,0x0f,0x90,0xc0,                 // LAHF; SETO AL
    0x89,0x44,0x24,0x10,                 // save arithmetic flags, no RSP change
    0x48,0xb8};                          // MOV RAX, continuation (imm64 follows)
inline constexpr unsigned char PacketAddress[]{
    0x48,0x89,0x44,0x24,0x18,            // continuation in final outgoing home slot
    0x48,0x8d,0x4c,0x24,0x40};           // local packet = RSP + 0x40
inline constexpr unsigned char Suffix[]{
    0x8b,0x44,0x24,0x10,0x04,0x7f,0x9e, // restore OF, then SAHF
    0x48,0x8b,0x4c,0x24,0x08,
    0x48,0x8b,0x04,0x24,
    0x48,0x8b,0x07,0x48,0x8b,0xcf,      // replay MOV RAX,[RDI]; MOV RCX,RDI
    0xff,0x64,0x24,0x18};                // JMP [RSP+18], not a Windows tail epilog

inline std::vector<unsigned char> BuildGateway(std::uintptr_t continuation) {
    std::vector<unsigned char> code(std::begin(Prefix),std::end(Prefix));
    for (unsigned shift=0;shift<64;shift+=8)
        code.push_back(static_cast<unsigned char>(continuation>>shift));
    code.insert(code.end(),std::begin(PacketAddress),std::end(PacketAddress));
    for (const auto offset:DwordOffsets) {
        code.insert(code.end(),{0x6b,0x41,offset,0x0a,0x89,0x41,offset});
    }
    for (const auto offset:WordOffsets) {
        code.insert(code.end(),{0x0f,0xb7,0x41,offset,0x6b,0xc0,0x0a,
                                0x66,0x89,0x41,offset});
    }
    code.insert(code.end(),std::begin(Suffix),std::end(Suffix));
    return code;
}
} // namespace apc_balance
