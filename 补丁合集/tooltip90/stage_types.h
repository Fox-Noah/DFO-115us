#pragma once
#include <cstdint>
#include <cstddef>

namespace tooltip90 {
enum class Stage : unsigned char {
    Native, Common1, Common2, Speed, Common3, Ability, Description, Requirement, MagicSeal
};
struct StageEvent {
    Stage stage{Stage::Native};
    int nativeStart{};
    int nativeEnd{};
    std::uintptr_t sourceRecord{};
    unsigned producer{};
    std::size_t rowBegin{};
    std::size_t rowEnd{};
    bool cursorOwned{true};
    int nativePhase{-1};
    unsigned captureGroup{};
    unsigned enclosingProducer{};
};
}
