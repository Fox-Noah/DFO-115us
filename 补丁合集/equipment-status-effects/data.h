#pragma once
#include <array>
namespace equipment_status_data {
struct AttackPowerStatus { unsigned item; unsigned block; float percent; };
struct Vulnerability { std::array<unsigned,13> members; unsigned minimum; double percent; unsigned maximum; };
inline constexpr std::array<AttackPowerStatus,3> AttackPowerStatuses{{
    {100310811,0,3.000000f},
    {100310552,0,3.000000f},
    {100322539,0,4.000000f},
}};
inline constexpr float ScarletBloodSetBleedMarker = 3.125f;
inline constexpr float ScarletBloodSetBleedPercent = 3.0f;
inline constexpr std::array<Vulnerability,1> Vulnerabilities{{
    {{{100310811,100310552,100320624,0,0,0,0,0,0,0,0,0,0}},3,5.000000,3},
}};
}
