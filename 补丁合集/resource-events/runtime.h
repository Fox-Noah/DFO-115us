#pragma once
#include <cstdint>
#include "../tooltip90/final_hit_rules.h"
#include "data.h"

// The content table binds resource events to native check-count appendages.
namespace resource_events {
using final_hit::Get;
using final_hit::Native;
using final_hit::Virtual;
using CommitHp = std::int64_t(__fastcall*)(void*, std::int64_t, void*, unsigned char);
inline CommitHp commitHp{};

inline void* Counter(void* manager, unsigned id) {
    struct Range { void* first; void* last; } range{};
    const std::uint64_t key = static_cast<std::uint64_t>(id) + 0x9bc;
    Native<void(__fastcall*)(void*, Range*, const std::uint64_t*)>(0x5f41490)(
        static_cast<unsigned char*>(manager) + 104, &range, &key);
    if (range.first == range.last) return nullptr;
    auto* appendage = Get<void*>(range.first, 40);
    return appendage && Get<unsigned char>(appendage, 292) ? appendage : nullptr;
}

inline int Count(void* appendage) {
    return Virtual<int(__fastcall*)(void*)>(appendage, 0x550)(appendage);
}
inline void SetCount(void* appendage, int value) {
    Virtual<void(__fastcall*)(void*, int)>(appendage, 0x558)(appendage, value);
}

inline void HpDecreased(void* actor) {
    auto* manager = Virtual<void*(__fastcall*)(void*)>(actor, 0xbe0)(actor);
    if (!manager) return;
    const auto now = Native<std::uint32_t(__fastcall*)(void*)>(0x6e9f840)(
        static_cast<unsigned char*>(actor) + 0x138);
    for (const auto& listener : resource_events_data::HpLoss) {
        if (!Counter(manager, listener.gate)) continue;
        auto* signal = Counter(manager, listener.signal);
        if (!signal) continue;
        if (listener.cooldown) {
            auto* clock = Counter(manager, listener.clock);
            if (!clock) continue;
            const auto previous = static_cast<std::uint32_t>(Count(clock));
            if (previous && now - (previous - 1) < listener.cooldown) continue;
            SetCount(clock, static_cast<int>(now + 1));
        }
        SetCount(signal, 1);
    }
}

inline std::int64_t __fastcall Commit(void* actor, std::int64_t requested,
    void* reason, unsigned char flags) {
    auto* player = Native<void*(__fastcall*)()>(0x5efafb0)();
    if (actor != player) return commitHp(actor, requested, reason, flags);
    const auto before = Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0xbc0)(actor);
    const auto result = commitHp(actor, requested, reason, flags);
    if (Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0xbc0)(actor) < before)
        HpDecreased(actor);
    return result;
}
}
