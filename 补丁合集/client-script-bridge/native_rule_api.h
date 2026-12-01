#pragma once
#include <cstdint>

// Versioned scalar-only ABI between the native consumer and the Lua VM.
// No actor, animation, Lua-state or engine-owned pointers cross this boundary.
namespace dnflua {
struct MpRegenContext {
    std::uint32_t size{sizeof(MpRegenContext)};
    std::uint32_t version{1};
    std::uint32_t elapsedMs{};
    std::uint32_t sinceInitialSpendMs{};
    std::uint32_t hasInitialSpend{};
    std::uint32_t gameTimeMs{};
    std::int32_t effectiveRegen{}; // MP shown by the native panel (raw * 3).
    std::int32_t currentMp{};
    std::int32_t maximumMp{};
};
static_assert(sizeof(MpRegenContext) == 36, "MP bridge scalar ABI layout changed");
} // namespace dnflua
