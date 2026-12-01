#pragma once
#include <cmath>
#include "hero_proof_data.h"
#include "../core-buffs/runtime.h"
#include "../monster-companions/runtime.h"
#include "../tooltip90/final_hit_rules.h"

namespace hero_proof {
using final_hit::Get;
using final_hit::Native;
using final_hit::Virtual;
using namespace hero_proof_data;

inline constexpr int Standing = 0;
inline constexpr int Dashing = 14;

inline bool State(void* actor, int state) {
    return Native<unsigned char(__fastcall*)(void*, int)>(0x4f93970)(actor, state) != 0;
}

struct Position {
    int x, y, z;
};

inline Position PositionOf(void* object) {
    using ReadCoordinate = int(__fastcall*)(void*);
    return {Native<ReadCoordinate>(0x5b8c7d0)(object),
            Native<ReadCoordinate>(0x5b8c890)(object),
            Native<ReadCoordinate>(0x5b8c8c0)(object)};
}

struct Movement {
    void* actor{};
    void* scene{};
    Position position{};
    std::uint32_t checked{};
    bool dashing{};
};

struct GaleState {
    Movement last;
    std::uint32_t lastMoved{};
    std::uint32_t accumulated{};
    int stacks{};
};

inline thread_local GaleState gale;
inline thread_local Movement scout;

inline void Clear() {
    gale = {};
    scout = {};
}

inline void Release(void* actor) {
    if (gale.last.actor == actor) gale = {};
    if (scout.actor == actor) scout = {};
}

inline Movement Observe(void* actor) {
    return {actor, Virtual<void*(__fastcall*)(void*)>(actor, 0x130)(actor), PositionOf(actor),
            core_buffs::ActorTime(actor), State(actor, Dashing)};
}

inline bool Continues(const Movement& current, const Movement& previous) {
    return current.scene && current.actor == previous.actor && current.scene == previous.scene;
}

inline int GaleStacks(void* actor) {
    const auto step = Observe(actor);
    if (!Continues(step, gale.last)) gale = {step, step.checked, 0, 0};
    const auto elapsed = step.checked - gale.last.checked;
    if (elapsed == 0) return gale.stacks;

    const bool changedPosition = step.position.x != gale.last.position.x ||
                                 step.position.y != gale.last.position.y;
    const bool moving = step.dashing || (State(actor, Standing) && changedPosition);
    gale.last = step;
    if (step.checked - gale.lastMoved >= 3000) {
        gale.stacks = 0;
        gale.accumulated = 0;
    }
    if (moving) {
        gale.lastMoved = step.checked;
        gale.accumulated += std::min(elapsed, 100u);
        if (gale.accumulated >= 1000) {
            gale.accumulated -= 1000;
            gale.stacks = std::min(gale.stacks + 1, 5);
        }
    }
    return gale.stacks;
}

inline bool CrossesEnemy(void* actor) {
    const auto current = Observe(actor);
    const auto previous = scout;
    scout = current;
    if (!current.dashing || !Continues(current, previous) ||
        current.checked - previous.checked > 200 || current.position.x == previous.position.x)
        return false;

    const auto objectCount = Native<int(__fastcall*)(void*)>(0x5df0410)(current.scene);
    const auto objectAt = Native<void*(__fastcall*)(void*, int)>(0x5df0390);
    const auto activeObject = Native<void*(__fastcall*)(void*)>(0x50be260);
    const auto isEnemy = Virtual<unsigned char(__fastcall*)(void*, void*)>(actor, 2680);
    const bool movingRight = current.position.x > previous.position.x;
    for (int index = 0; index < objectCount; ++index) {
        auto* enemy = objectAt(current.scene, index);
        if (!enemy || !activeObject(enemy) || !isEnemy(actor, enemy) ||
            Virtual<std::int64_t(__fastcall*)(void*)>(enemy, 0xbc0)(enemy) <= 0) continue;
        const auto position = PositionOf(enemy);
        const bool facesRight = Virtual<int(__fastcall*)(void*)>(enemy, 0x2e0)(enemy) != 0;
        if (movingRight == facesRight) continue;
        const bool crossed = movingRight
            ? previous.position.x <= position.x && current.position.x > position.x
            : previous.position.x >= position.x && current.position.x < position.x;
        if (!crossed) continue;

        const auto progress = static_cast<double>(position.x - previous.position.x) /
                              (current.position.x - previous.position.x);
        const auto y = previous.position.y + progress * (current.position.y - previous.position.y);
        const auto z = previous.position.z + progress * (current.position.z - previous.position.z);
        // Stay within the enemy's lane when crossing its forward axis.
        if (std::abs(y - position.y) <= 35 && std::abs(z - position.z) <= 35) return true;
    }
    return false;
}

inline bool Selector(int identity) {
    return identity >= GaleFirst && identity <= ScoutCross;
}

inline bool Check(void* actor, int identity) {
    if (identity == ScoutCross) return CrossesEnemy(actor);
    return GaleStacks(actor) == identity - GaleFirst + 1;
}

inline bool DefenseReduced(void* target) {
    const auto manager = Virtual<void*(__fastcall*)(void*)>(target, 0xbe0)(target);
    const auto count = Native<int(__fastcall*)(void*, std::uint64_t)>(0x5f43c00);
    if (manager && count(manager, ScoutDefense + 0x9bc) > 0) return true;
    const auto* stats = Virtual<const unsigned char*(__fastcall*)(void*, int)>(target, 0x12c8)(target, 3);
    if (!stats) return false;
    const auto read = Native<void(__fastcall*)(const void*, float*)>(0x6e920a0);
    const auto lane = [&](std::size_t base, std::size_t rate, std::size_t buffs) {
        float a, b, c;
        read(stats + base, &a);
        read(stats + rate, &b);
        read(stats + buffs, &c);
        return a * b * c;
    };
    // These are the physical and magical multipliers in 147220900/147220500.
    return lane(0x3b0, 0x7a8, 0xc18) < 1.0f || lane(0x3d0, 0x7b0, 0xc20) < 1.0f;
}

inline double HitRate(void* actor, void* target, void* source, const void* snapshot) {
    if (!actor || !source || actor != core_buffs::LocalPlayer() ||
        monster_companion_native::IsCompanionAttack(source)) return 1.0;

    using monster_companion_native::WornId;
    double rate = 1.0;
    const bool support = WornId(actor, 22) == ScoutSupport;
    const bool earring = WornId(actor, 25) == ScoutEarring;
    if (support || earring) {
        auto* attack = Get<void*>(snapshot, 728);
        if (!attack) attack = Virtual<void*(__fastcall*)(void*)>(source, 2536)(source);
        const bool back = Native<unsigned char(__fastcall*)(void*, void*, void*)>(0x5d72440)(target, source, attack) != 0;
        if (support && back) rate *= 1.22;
        if (earring && (back || DefenseReduced(target))) rate *= 1.10;
    }
    return rate;
}
}
