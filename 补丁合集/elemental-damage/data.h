#pragma once
#include <array>
namespace elemental_damage_data {
struct Rule { std::array<unsigned,13> members; unsigned minimum; int targetStatus; unsigned element; double percent; };
inline constexpr std::array<Rule,1> Rules{{
    {{{100080143,100130137,100180127,100230127,100280114,0,0,0,0,0,0,0,0}},5,4,1,15.000000},
}};
}
