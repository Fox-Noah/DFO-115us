#pragma once
#include <random>
#include <unordered_map>
#include "epic_jewelry_data.h"
#include "epic_jewelry_events.h"
#include "dragon_series.h"
#include "hero_proof.h"

namespace epic_jewelry {
using namespace epic_jewelry_data;
using final_hit::Get;
using final_hit::Native;
using final_hit::Virtual;
using monster_companion_native::WornId;

inline constexpr int Necklace = 19, Wrist = 20, Ring = 21;
inline constexpr int Support = 22, Stone = 23, Earring = 25;
inline constexpr int LandscapeNecklace = 100300946, LandscapeWrist = 100312640, LandscapeRing = 100322533;
inline constexpr int CycleSupport = 100344897, CycleStone = 100353080, CycleEarring = 100390020;
inline constexpr int SageNecklace = 100300953, SageWrist = 100312647, SageRing = 100322540;
inline constexpr int CubeSupport = 100344904, CubeStone = 100353087, CubeEarring = 100390027;

struct Window {
    unsigned start{};
    unsigned duration{};
    bool Active(unsigned now) const { return duration && now - start < duration; }
};

struct State {
    void* owner{};
    void* stage{};
    unsigned now{};
    Window tipsy, surfHit, surf, moodHealing, phase, repeat, rewindCooldown, nextDrain;
    unsigned dwell{};
    bool atEase{}, riding{};
    int mood{}, currentPhase{}, priming{};
    std::int64_t rewindLoss{};
    unsigned rewindAt{}, rewindTicks{};
    Cast cast{};
};
inline thread_local State state;

struct Summon {
    void* scene{};
    unsigned objectId{};
    Cast cast{};
};
inline thread_local std::unordered_map<unsigned, Summon> summons;
inline thread_local std::minstd_rand random(GetTickCount());

struct BehaviorCreation {
    std::array<std::uintptr_t, 4> subjectReaders;
    std::array<std::uintptr_t, 2> objectCreators;
    const void* frame{};
    void* subject{};
};
inline thread_local BehaviorCreation behaviorCreations[]{
    {{0xc77f41, 0xc7847f}, {0xc79cf4, 0xc79d0d}},
    {{0xc79fa1}, {0xc7b0d1, 0xc7b0ea}},
    {{0xc7b393}, {0xc7b815}},
    {{0xc830e0}, {0xc84d52}},
    {{0xc851a9, 0xc8643a}, {0xc8650f}},
    {{0xc970b2, 0xc970d6, 0xc97309, 0xc974d9}, {0xc9790a}},
    {{0xc97e00}, {0xc97f24}},
    {{0xd85364, 0xd85371, 0xd85fa4}, {0xd8656e}},
    {{0xd9cf04}, {0xd9d0a5}},
    {{0x1dfd834}, {0x1dfe05d}},
    {{0x1dff29c}, {0x1dff901}},
};
using SubjectReader = void*(__fastcall*)(void*);
inline SubjectReader nativeSubjectReader{};

inline void* __fastcall BehaviorSubject(void* context) {
    auto* subject = nativeSubjectReader(context);
    if (state.cast.Active() || !summons.empty()) {
        const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - final_hit::image;
        for (auto& route : behaviorCreations) {
            if (std::find(route.subjectReaders.begin(), route.subjectReaders.end(), caller) != route.subjectReaders.end()) {
                route.frame = _AddressOfReturnAddress();
                route.subject = subject;
                break;
            }
        }
    }
    return subject;
}

inline void* Creator(void* params, const void* frame, std::uintptr_t caller) {
    for (auto& route : behaviorCreations) {
        if (route.frame == frame &&
            std::find(route.objectCreators.begin(), route.objectCreators.end(), caller) != route.objectCreators.end()) {
            return route.subject;
        }
    }
    return Get<void*>(params, 0);
}

inline bool Wearing(void* actor, int slot, unsigned item) {
    return WornId(actor, slot) == item;
}

inline bool FullLandscape(void* actor) {
    return Wearing(actor, Necklace, LandscapeNecklace) && Wearing(actor, Wrist, LandscapeWrist) &&
           Wearing(actor, Ring, LandscapeRing);
}

inline bool FullSage(void* actor) {
    return Wearing(actor, Necklace, SageNecklace) && Wearing(actor, Wrist, SageWrist) &&
           Wearing(actor, Ring, SageRing);
}

inline bool FullCube(void* actor) {
    return Wearing(actor, Support, CubeSupport) && Wearing(actor, Stone, CubeStone) &&
           Wearing(actor, Earring, CubeEarring);
}

inline std::int64_t HP(void* actor) {
    return Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0xbc0)(actor);
}

inline std::int64_t MaxHP(void* actor) {
    return Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0xbc8)(actor);
}

inline int MP(void* actor) { return Native<int(__fastcall*)(void*)>(0x5c1aac0)(actor); }
inline int MaxMP(void* actor) { return Native<int(__fastcall*)(void*)>(0x5c1ab30)(actor); }

inline void SetMP(void* actor, int value) {
    Virtual<void(__fastcall*)(void*, int, char)>(actor, 0x14e0)(actor, value, 0);
}

inline void Heal(void* actor, std::int64_t amount) {
    const auto hp = HP(actor);
    if (hp <= 0 || amount <= 0) return;
    const auto next = std::min(MaxHP(actor), hp + amount);
    if (next > hp)
        Virtual<void(__fastcall*)(void*, std::int64_t, std::uint64_t, std::uint64_t, char,
            std::uint64_t, std::uint64_t, char)>(actor, 0x14c8)(actor, next, 0, 0, 0, 0, 0, 0);
}

inline void Restore(void* actor, int hp, int mp) {
    Heal(actor, MaxHP(actor) * hp / 100);
    if (mp) {
        const auto maximum = MaxMP(actor);
        SetMP(actor, std::min(maximum, MP(actor) + maximum * mp / 100));
    }
}

inline void Clear() {
    state = {};
    summons.clear();
    for (auto& route : behaviorCreations) {
        route.frame = nullptr;
        route.subject = nullptr;
    }
}

inline bool Battle(void* actor) {
    if (actor != core_buffs::LocalPlayer()) return false;
    if (!core_buffs::Dungeon()) {
        if (state.owner) Clear();
        return false;
    }
    auto* stage = core_buffs::CurrentScene();
    if (state.owner != actor || stage != state.stage) {
        Clear();
        state.owner = actor;
        state.stage = stage;
    }
    state.now = core_buffs::ActorTime(actor);
    return true;
}

inline void ChangeMood(int mood) {
    const auto previous = state.mood;
    state.mood = mood;
    if (previous && previous != mood && !state.moodHealing.Active(state.now) && FullLandscape(state.owner)) {
        state.moodHealing = {state.now, 5000};
        Restore(state.owner, 5, 5);
    }
}

inline bool Surfing(void* actor) {
    return Wearing(actor, Wrist, LandscapeWrist) &&
           (state.surfHit.Active(state.now) || (state.riding && state.surf.Active(state.now)));
}

inline bool Tipsy(void* actor) {
    return Wearing(actor, Necklace, LandscapeNecklace) && state.tipsy.Active(state.now);
}

inline void Landscape(void* actor) {
    const bool relaxed = Wearing(actor, Necklace, LandscapeNecklace) &&
                         hero_proof::State(actor, hero_proof::Standing);
    if (!relaxed || state.tipsy.Active(state.now)) state.atEase = false;
    else if (!state.atEase) {
        state.atEase = true;
        state.dwell = state.now;
    } else if (state.now - state.dwell >= 2000) {
        state.tipsy = {state.now, 10000};
        state.atEase = false;
        ChangeMood(1);
    }
    if (!Wearing(actor, Necklace, LandscapeNecklace)) state.tipsy = {};

    const bool travel = Wearing(actor, Wrist, LandscapeWrist) &&
        (hero_proof::State(actor, 14) || hero_proof::State(actor, 15) ||
         hero_proof::State(actor, 6) || hero_proof::State(actor, 7));
    if (travel && !state.riding) {
        state.surf = {state.now, 6000};
        ChangeMood(2);
    }
    state.riding = travel;
    if (!Wearing(actor, Wrist, LandscapeWrist)) state.surfHit = {};
}

inline void Roll(void* actor) {
    if (!Wearing(actor, Stone, CubeStone)) return;
    const auto next = std::uniform_int_distribution<int>(1, 3)(random);
    if (state.currentPhase == next && FullCube(actor))
        state.repeat = {state.now, 20000};
    state.currentPhase = next;
    state.phase = {state.now, 12000};
}

inline bool Dispatch(void* actor, int action) {
    if (action != CUBE_REROLL) return false;
    if (actor && Battle(actor)) Roll(actor);
    return true;
}

inline bool Selector(int id) { return id >= TIPSY && id <= NOT_DASHING && id != -964399; }

inline bool EligibleCooldown(void* actor) {
    using Lookup = void*(__fastcall*)(void*, int, bool);
    const auto lookup = Virtual<Lookup>(actor, 0x2048);
    const auto learned = Native<int(__fastcall*)(void*, int)>(0x5ed23a0);
    const auto awakening = Native<unsigned char(__fastcall*)(void*)>(0x5ede9c0);
    const auto remaining = Native<int(__fastcall*)(void*, unsigned char)>(0x5ecb6b0);
    for (int id = 1; id <= 480; ++id) {
        auto* skill = lookup(actor, id, false);
        if (!skill || learned(skill, 1) <= 0 || awakening(skill)) continue;
        const int time = std::max(remaining(skill, 0), remaining(skill, 1));
        if (time > 0 && time <= 15000) return true;
    }
    return false;
}

inline bool Check(void* actor, int id) {
    if (!Battle(actor)) return false;
    if (id >= CUBE_ONE && id <= CUBE_THREE)
        return state.currentPhase == id - CUBE_ONE + 1 && state.phase.Active(state.now);
    switch (id) {
    case TIPSY: return Tipsy(actor);
    case SURFING: return Surfing(actor);
    case MOOD: return Tipsy(actor) || Surfing(actor);
    case AMULET_READY: return !dragon_native::HasAppendage(actor, DREAM_SUPPRESSED);
    case CUBE_ACTIVE: return state.phase.Active(state.now);
    case CUBE_REPEAT: return state.repeat.Active(state.now);
    case REINCARNATION_CANDIDATE: return EligibleCooldown(actor);
    case NOT_DASHING: return !hero_proof::State(actor, 14) && !hero_proof::State(actor, 15);
    default: return false;
    }
}

inline float AttackInput(void* actor) {
    return Battle(actor) && Tipsy(actor) ? 1.15f : 1.0f;
}

inline double Incoming(void* actor) {
    if (!Battle(actor)) return 1.0;
    double rate = 1.0;
    if (Tipsy(actor) && state.now - state.tipsy.start >= 5000 && state.now - state.tipsy.start < 6000)
        rate *= 1.10;
    if (Wearing(actor, Stone, CubeStone) && state.currentPhase == 3 && state.phase.Active(state.now))
        rate *= .80;
    if (FullSage(actor) && static_cast<std::int64_t>(MP(actor)) * 2 < MaxMP(actor))
        rate *= .85;
    return rate;
}

inline void OnHealthLost(void* actor, std::int64_t lost) {
    if (lost <= 0 || !Battle(actor) || !Wearing(actor, Earring, CycleEarring) ||
        state.rewindCooldown.Active(state.now) || HP(actor) <= 0 || lost * 100 <= MaxHP(actor) * 15)
        return;
    state.rewindCooldown = {state.now, 20000};
    state.rewindLoss = lost;
    state.rewindAt = state.now;
    state.rewindTicks = 0;
}

inline bool MatchFireIce(void* actor) {
    return actor && actor == core_buffs::LocalPlayer() && Wearing(actor, Ring, LandscapeRing);
}

inline int Element(void* actor, int element) {
    const auto stats = Virtual<void*(__fastcall*)(void*, int)>(actor, 0x12c8)(actor, 3);
    return Native<int(__fastcall*)(void*, int)>(0x721fc00)(stats, element);
}

inline void OutgoingHit(void* source, void* target, const void* snapshot) {
    auto* actor = final_hit::Character(source);
    if (!actor || !Battle(actor) || !Wearing(actor, Wrist, LandscapeWrist) ||
        monster_companion_native::IsCompanionAttack(source) || Get<std::int64_t>(snapshot, 456) <= 0)
        return;
    if (!Virtual<unsigned char(__fastcall*)(void*, void*)>(actor, 2680)(actor, target)) return;
    if (!hero_proof::State(actor, 15)) return;
    if (!Surfing(actor)) ChangeMood(2);
    state.surfHit = {state.now, 6000};
}

inline Cast SummonCast(void* source) {
    if (!source) return {};
    const auto uid = Native<unsigned(__fastcall*)(void*)>(0x5b8b0a0)(source);
    const auto at = summons.find(uid);
    if (at == summons.end() || at->second.scene != Virtual<void*(__fastcall*)(void*)>(source, 0x130)(source))
        return {};
    const auto index = Virtual<unsigned(__fastcall*)(void*)>(source, 0x100);
    if (index != Native<decltype(index)>(0x5ba4b20) || index(source) != at->second.objectId)
        return {};
    return at->second.cast;
}

inline Cast AttackCast(void* source, void* actor, const void* snapshot) {
    if (!actor || !Battle(actor)) return {};
    if (source != actor) return SummonCast(source);
    auto* description = Get<void*>(snapshot, 728);
    const auto id = description ? Get<int>(description, 936) : Get<int>(snapshot, 401);
    return state.cast.id == id ? state.cast : Cast{};
}

using SkillMp = int(__fastcall*)(void*, void*, int, unsigned char);
inline SkillMp nativeSkillMp{};

int __fastcall SkillMpCost(void* skill, void* actor, int level, unsigned char alternate);

using ConsumableCooldown = std::uintptr_t(__fastcall*)(void*, int, int);
inline ConsumableCooldown nativeConsumableCooldown{};

inline std::uintptr_t __fastcall StartConsumableCooldown(void* item, int duration, int remaining) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - final_hit::image;
    // The item's native use callback passes the already resolved duration
    // to v278/v3e0. Group replication and resets have a different caller.
    if (caller == 0x5014d37 && duration > 0) {
        auto* actor = core_buffs::LocalPlayer();
        if (actor && Wearing(actor, Support, CycleSupport)) {
            duration = static_cast<int>(duration * 13LL / 10);
            remaining = static_cast<int>(remaining * 13LL / 10);
        }
    }
    return nativeConsumableCooldown(item, duration, remaining);
}

using BeginSkill = std::intptr_t(__fastcall*)(void*, int, unsigned);
inline BeginSkill nativeBeginSkill{};

std::intptr_t __fastcall Begin(void* actor, int id, unsigned flags);
}
