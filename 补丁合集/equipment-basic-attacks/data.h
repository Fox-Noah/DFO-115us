#pragma once
#include <array>
#include <cstdint>

namespace equipment_basic_attacks {
struct Rule { unsigned equipment; std::uintptr_t caller; float multiplier; };
inline constexpr std::array<Rule, 15> Rules{{
    {100250850, 0x5cda708, 4.0f},
    {100260824, 0x5cda708, 4.0f},
    {100270748, 0x5cda708, 4.0f},
    {100280755, 0x5cda708, 4.0f},
    {100290589, 0x5cda708, 4.0f},
    {100100702, 0x5cda708, 2.5f},
    {100110645, 0x5cda708, 2.5f},
    {100120604, 0x5cda708, 2.5f},
    {100130616, 0x5cda708, 2.5f},
    {100140434, 0x5cda708, 2.5f},
    {100250859, 0x5cda708, 4.5f},
    {100260833, 0x5cda708, 4.5f},
    {100270757, 0x5cda708, 4.5f},
    {100280764, 0x5cda708, 4.5f},
    {100290598, 0x5cda708, 4.5f},
}};
}
