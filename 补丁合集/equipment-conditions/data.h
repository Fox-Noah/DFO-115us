#pragma once
#include <array>

namespace equipment_conditions {
enum class ComboComparison { Equal, Multiple };
struct ComboSelector { int operand, value; ComboComparison comparison; };
inline constexpr std::array<ComboSelector, 3> ComboSelectors{{
    {2000000020, 20, ComboComparison::Multiple},
    {2000000030, 30, ComboComparison::Equal},
    {2000000100, 100, ComboComparison::Equal},
}};
}
