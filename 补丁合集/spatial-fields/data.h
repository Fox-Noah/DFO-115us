#pragma once
#include <array>
#include <cstddef>
#include <iterator>
namespace area_growth {
struct Stage { unsigned from; int radius; };
struct Profile {
    unsigned objectId;
    unsigned stackAppendage;
    unsigned presenceCondition;
    unsigned ownerCondition;
    unsigned maxStages;
    float radiusPerExtraStage;
    const Stage* stages;
    std::size_t stageCount;
};
inline constexpr Stage shadowStages[]{
    {0u, 135}, {1u, 160}, {2u, 185}, {3u, 220}, {4u, 260}, {5u, 310},
};
inline constexpr std::array<Profile, 1> profiles{{
    {109056037u, 6590u, 963142u, 963145u, 999u, 30.0f, shadowStages, std::size(shadowStages)},
}};

}
