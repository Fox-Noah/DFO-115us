#pragma once

#include <cstddef>
#include <cstdint>
#include <cstring>
#include <set>
#include <string>
#include <vector>

namespace rarity_drop_effects {
inline constexpr std::uintptr_t ManagerGetterRva = 0x2746940;
inline constexpr std::uintptr_t AnimationLoaderRva = 0x4724390;

namespace detail {
using Address = std::uintptr_t;
struct Range { Address begin, end; };
struct AnimationRef { void* object; void* control; };

template<class T> T Read(Address address, std::size_t offset) {
    T value;
    std::memcpy(&value, reinterpret_cast<const void*>(address + offset), sizeof(value));
    return value;
}

inline void CollectPaths(Address node, Address head, std::set<std::wstring>& paths) {
    if (node == head) return;
    CollectPaths(Read<Address>(node, 0), head, paths);

    // Native map node +40 holds the selected effect. 1431A5640 reads its
    // phase vectors. Each 40-byte entry starts with an offset and a wstring.
    constexpr std::size_t phaseOffsets[] = {8, 32, 56, 80, 104, 128, 152, 176, 200, 224};
    const auto effect = node + 40;
    for (const auto phase : phaseOffsets) {
        const auto rows = Read<Range>(effect, phase);
        for (auto row = rows.begin; row != rows.end; row += 40) {
            const auto length = Read<std::size_t>(row, 24);
            if (!length) continue;
            const auto path = Read<std::size_t>(row, 32) < 8 ? row + 8 : Read<Address>(row, 8);
            paths.emplace(reinterpret_cast<const wchar_t*>(path), length);
        }
    }
    CollectPaths(Read<Address>(node, 16), head, paths);
}
} // namespace detail

inline void PrepareForDungeon(std::uintptr_t image) {
    using namespace detail;
    static bool prepared = false;
    if (prepared) return;

    const auto getManager = reinterpret_cast<Address(__fastcall*)()>(image + ManagerGetterRva);
    const auto manager = getManager();
    if (!manager) return;
    // 147B91870 reads equipment category 1 at (manager + 8) + 24.
    const auto groups = Read<Range>(manager, 32);
    std::set<std::wstring> paths;
    for (auto group = groups.begin; group != groups.end; group += 64) {
        const auto head = Read<Address>(group, 32);
        CollectPaths(Read<Address>(head, 8), head, paths);
    }
    if (paths.empty()) return;
    prepared = true;

    const auto load = reinterpret_cast<AnimationRef*(__fastcall*)(AnimationRef*, const wchar_t*,
        unsigned char, unsigned char)>(image + AnimationLoaderRva);
    // Retain the native animation references for this client process. The
    // first real drop still owns its own instances and animation state.
    static std::vector<AnimationRef> preparedAnimations;
    preparedAnimations.resize(paths.size());
    std::size_t index = 0;
    for (const auto& path : paths) {
        try {
            load(&preparedAnimations[index], path.c_str(), 1, 0);
        } catch (...) {
            // Let the original consumer handle an unavailable asset if needed.
        }
        ++index;
    }
}
} // namespace rarity_drop_effects
