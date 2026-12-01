#pragma once
#include <cstdint>
namespace resource_events_data {
struct Listener { unsigned gate, signal, clock, cooldown; };
inline constexpr Listener HpLoss[] = {
    {963306, 963300, 0, 0},
    {963307, 963302, 963303, 1000},
};
}
