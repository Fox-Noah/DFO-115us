#pragma once
#include "supplements_data.h"
#include "epic_healer.h"
#include <vector>

namespace supplements {
using namespace supplements_data;
using final_hit::Get;
using final_hit::Native;
using final_hit::Virtual;

inline bool Selector(int identity) { return identity == COLD_READY; }

inline bool Check(void*, int) {
    auto* target = dragon_native::conditionTarget;
    return target && !dragon_native::HasAppendage(target, COLD_RECENT);
}

inline bool ColdShoes(void* actor) {
    const auto id = monster_companion_native::WornId(actor, 17);
    return std::find(std::begin(SeasonShoes), std::end(SeasonShoes), id) != std::end(SeasonShoes);
}

inline bool ColdTarget(void* actor) {
    static const auto slow = dragon_native::StatusType(L"slow");
    static const auto freeze = dragon_native::StatusType(L"freeze");
    return dragon_native::HasStatus(actor, slow) || dragon_native::HasStatus(actor, freeze);
}

inline double AttackRate(void* actor, void* target) {
    return ColdShoes(actor) && ColdTarget(target) ? 1.20 : 1.0;
}

struct Field {
    void* owner{};
    void* scene{};
    unsigned uid{0xffff};
    unsigned lastScan{};
    std::unordered_map<unsigned, unsigned> marked;
};
inline thread_local Field field;

inline void UpdateField(void* actor);
inline double FieldDamage(void* actor, void* target) {
    if (field.owner != actor || field.marked.empty() || !epic_jewelry::Battle(actor) ||
        !dragon_native::HasAppendage(actor, IVY)) return 1.0;
    const auto found = field.marked.find(epic_healer::Identity(target));
    return found != field.marked.end() && field.scene == Virtual<void*(__fastcall*)(void*)>(target, 0x130)(target) &&
        epic_jewelry::state.now - found->second < IVY_LINGER ? 1.0 + IVY_DAMAGE : 1.0;
}

inline double Incoming(void* actor, void* source) {
    if (!source || !ColdShoes(actor)) return 1.0;
    auto* owner = Virtual<void*(__fastcall*)(void*)>(source, 0x7c0)(source);
    if (owner && epic_healer::Enemy(actor, owner)) source = owner;
    return ColdTarget(source) ? .85 : 1.0;
}

inline int BestElement(void* actor, int actual) {
    if (!dragon_native::HasAppendage(actor, STAR_THREE)) return -1;
    const std::array strength{epic_jewelry::Element(actor, 0), epic_jewelry::Element(actor, 1),
                              epic_jewelry::Element(actor, 2), epic_jewelry::Element(actor, 3)};
    const auto chosen = std::max_element(strength.begin(), strength.end());
    return actual >= 0 && actual < 4 && strength[actual] == *chosen
        ? actual : static_cast<int>(chosen - strength.begin());
}

inline void ReplaceBremen(void* actor, unsigned uid, bool createdByGear) {
    auto* scene = Virtual<void*(__fastcall*)(void*)>(actor, 0x130)(actor);
    if (!scene) return;
    const auto* start = Get<const unsigned char*>(scene, 0x58);
    const auto* end = Get<const unsigned char*>(scene, 0x60);
    std::vector<unsigned> replaced;
    for (auto* entry = start; entry != end; entry += 24) {
        const auto* control = Get<const void*>(entry, 8);
        const auto alias = Get<std::uintptr_t>(entry, 16);
        if (!control || !Get<int>(control, 8) || !alias) continue;
        auto* body = reinterpret_cast<void*>(alias - 48);
        using Template = unsigned(__fastcall*)(void*);
        const auto identity = Virtual<Template>(body, 0x100);
        if (identity != Native<Template>(0x5ba4b20) ||
            Virtual<void*(__fastcall*)(void*)>(body, 0x120)(body) != actor) continue;
        const auto kind = identity(body);
        const auto id = epic_healer::Identity(body);
        if ((kind == IVY_FIELD || (createdByGear && kind == 20013)) && id != uid) replaced.push_back(id);
    }
    const auto lookup = Native<void*(__fastcall*)(void*, unsigned, bool)>(0x5df3350);
    for (auto id : replaced)
        if (auto* body = lookup(scene, id, false))
            Virtual<void(__fastcall*)(void*, int)>(body, 0x5a8)(body, 0);
    if (field.owner != actor || field.scene != scene) field = {actor, scene};
    field.uid = createdByGear ? uid : 0xffff;
}

inline void NewAilment(void* target, void* request) {
    auto* actor = core_buffs::LocalPlayer();
    if (!actor || !core_buffs::Dungeon() || !dragon_native::HasAppendage(actor, IVY) ||
        !epic_healer::Enemy(actor, target)) return;
    auto* source = Get<void*>(request, 48);
    if (!source) source = Get<void*>(request, 64);
    if (!source) source = Get<void*>(request, 24);
    if (!source || final_hit::Character(source) != actor ||
        monster_companion_native::IsCompanionAttack(source) || !epic_healer::Chance(20)) return;
    auto* executor = Get<void*>(actor, 0x14630);
    if (!executor) return;
    using Create = std::uintptr_t(__fastcall*)(void*, void*, int, int, int, int, unsigned, int, void*);
    const auto uid = Native<Create>(0x4fb4c80)(executor, actor, 10, IVY_FIELD, 0, 120, 0, 0, nullptr);
    if (uid < 0xffff) ReplaceBremen(actor, static_cast<unsigned>(uid), true);
}
}
