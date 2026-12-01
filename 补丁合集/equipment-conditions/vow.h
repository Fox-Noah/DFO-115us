#pragma once
#include "vow_data.h"
#include "epic_tyrant_data.h"
#include "../resource-events/runtime.h"
#include "../tooltip90/gbf_rules.h"

namespace vow {
using final_hit::Get;
using final_hit::Native;
using final_hit::Virtual;

inline bool Armored(void* actor) {
    auto* manager = Virtual<void*(__fastcall*)(void*)>(actor, 0xbe0)(actor);
    if (!manager) return false;
    void* range[2]{};
    const std::uint64_t start = 0;
    Native<void(__fastcall*)(void*, void*, const std::uint64_t*)>(0x5f41490)(
        static_cast<unsigned char*>(manager) + 104, range, &start);
    auto* sentinel = Get<unsigned char*>(manager, 88);
    gbf_native::TreePages pages;
    for (auto* node = static_cast<unsigned char*>(range[0]); node && node != sentinel;
         node = gbf_native::NextNode(node, pages)) {
        if (!pages.Contains(node, 48)) break;
        auto* status = Get<void*>(node, 40);
        if (status && Get<std::uintptr_t>(status, 0) == final_hit::image + 0xa9d27d8 &&
            Get<unsigned char>(status, 292) &&
            !Virtual<unsigned char(__fastcall*)(void*)>(status, 0x210)(status)) return true;
    }
    return false;
}

inline bool Shielded(void* actor) {
    return Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0x14d8)(actor) > 0;
}

inline bool Selector(int identity) {
    return identity >= vow_data::Armor && identity < vow_data::DefenseFirst + 24;
}

inline bool Check(void* actor, int identity) {
    if (identity == vow_data::Armor) return Armored(actor);
    if (identity == vow_data::Shield) return Shielded(actor);
    if (identity == vow_data::GuardWindow) return Shielded(actor) || Armored(actor);
    auto* stats = Virtual<void*(__fastcall*)(void*, int)>(actor, 0x12c8)(actor, 3);
    using Defense = int(__fastcall*)(void*);
    const auto physical = Native<Defense>(0x7220900)(stats);
    const auto magical = Native<Defense>(0x7220500)(stats);
    const auto step = (std::min)(24, (std::min)(physical, magical) / 1000);
    return step == identity - vow_data::DefenseFirst + 1;
}

inline double Incoming(void* actor) {
    auto* item = Virtual<void*(__fastcall*)(void*, int)>(actor, 0x1f08)(actor, 18);
    if (!item) return 1.0;
    const auto id = Native<unsigned(__fastcall*)(void*)>(0x21b2820)(item);
    return std::binary_search(vow_data::Belts.begin(), vow_data::Belts.end(), id) && Armored(actor) ? 0.85 : 1.0;
}

inline double SolarDamage(void* actor) {
    using namespace epic_tyrant_data;
    auto* manager = Virtual<void*(__fastcall*)(void*)>(actor, 0xbe0)(actor);
    if (!manager || !resource_events::Counter(manager, Timer)) return 1.0;
    auto* stacks = resource_events::Counter(manager, Stack);
    if (!stacks) return 1.0;
    const auto maximum = resource_events::Counter(manager, Six) ? 20 :
                         resource_events::Counter(manager, Four) ? 15 :
                         resource_events::Counter(manager, Two) ? 12 : 10;
    return 1.0 + 0.012 * (std::min)(maximum, resource_events::Count(stacks));
}
}
