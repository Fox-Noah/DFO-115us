#pragma once
#include "epic_healer_data.h"
#include "epic_jewelry.h"

namespace epic_healer {
using namespace epic_healer_data;
using namespace epic_jewelry;

inline constexpr int VoidNecklace = 100300947, VoidWrist = 100312641, VoidRing = 100322534;
inline constexpr int MusicSupport = 100344898, MusicStone = 100353081, MusicEarring = 100390021;
inline constexpr int TruthNecklace = 100300955, TruthWrist = 100312649, TruthRing = 100322542;
inline constexpr int SoundSupport = 100344906, SoundStone = 100353089, SoundEarring = 100390029;
inline constexpr std::uint64_t VoidEnchant = 0x11592673;

struct Play {
    void* owner{};
    void* stage{};
    unsigned lastHit{};
    bool veilPending{};
    int lastCast{}, cadence{};
    Window veilCooldown, veil, veilHeal, voidSuppressed, previousCast, confusionCooldown, musicPursuit;
    Window broken, lowerDefense, purge, truthReward, soundCooldown;
    void* markedEnemy{};
    unsigned markedUid{};
    int weaponElement{};
};
inline thread_local Play play;

inline bool Current(void* actor) {
    if (!Battle(actor)) return false;
    if (play.owner != actor || play.stage != state.stage) {
        play = {};
        play.owner = actor;
        play.stage = state.stage;
        play.lastHit = state.now;
    }
    return true;
}

inline bool FullVoid(void* actor) {
    return Wearing(actor, Necklace, VoidNecklace) && Wearing(actor, Wrist, VoidWrist) && Wearing(actor, Ring, VoidRing);
}
inline bool FullMusic(void* actor) {
    return Wearing(actor, Support, MusicSupport) && Wearing(actor, Stone, MusicStone) && Wearing(actor, Earring, MusicEarring);
}
inline bool FullTruth(void* actor) {
    return Wearing(actor, Necklace, TruthNecklace) && Wearing(actor, Wrist, TruthWrist) && Wearing(actor, Ring, TruthRing);
}
inline bool FullSound(void* actor) {
    return Wearing(actor, Support, SoundSupport) && Wearing(actor, Stone, SoundStone) && Wearing(actor, Earring, SoundEarring);
}

inline int HarmfulStatus(void* actor) {
    if (!dragon_native::HasStatus(actor, 19)) return -1;
    for (int id = 0; id < 19; ++id)
        if (id != 12 && id != 13 && dragon_native::HasStatus(actor, id)) return id;
    return -1;
}

inline bool Camouflaged(void* actor) {
    constexpr int native[]{44, 59, 470, 757, 3706, 8963, 41241};
    return std::any_of(std::begin(native), std::end(native),
                       [actor](int id) { return dragon_native::HasAppendage(actor, id); });
}

inline void HealFromVeil(void* actor) {
    if (FullVoid(actor) && !play.veilHeal.Active(state.now)) {
        play.veilHeal = {state.now, 5000};
        Restore(actor, 5, 5);
    }
}

inline void BeginVeil(void* actor) {
    if (!Wearing(actor, Wrist, VoidWrist) || play.veilCooldown.Active(state.now)) return;
    play.veilCooldown = {state.now, 10000};
    play.veilPending = true;
}

inline unsigned Identity(void* object) {
    return Native<unsigned(__fastcall*)(void*)>(0x5b8b0a0)(object);
}

inline bool Enemy(void* actor, void* object) {
    return object && Virtual<unsigned char(__fastcall*)(void*, void*)>(actor, 2680)(actor, object);
}

inline void BreakTruth(void* actor, void* enemy) {
    if (!Wearing(actor, Necklace, TruthNecklace)) return;
    play.broken = {state.now, 6000};
    if (play.lowerDefense.Active(state.now)) return;
    if (!Enemy(actor, enemy)) enemy = dragon_native::NearestEnemy(actor, 400);
    if (!enemy) return;
    play.lowerDefense = {state.now, 10000};
    play.markedEnemy = enemy;
    play.markedUid = Identity(enemy);
}

inline void AfterStatus(void* actor, void* request, int id) {
    if (id < 0 || id >= 19 || id == 12 || id == 13 || !Current(actor)) return;
    auto* source = Get<void*>(request, 48);
    if (!source) source = Get<void*>(request, 64);
    if (!source) source = Get<void*>(request, 24);
    BreakTruth(actor, source);
}

inline void AfterHit(void* actor, void* source, std::int64_t lost) {
    if (lost > 0 && Current(actor) && lost * 100 > MaxHP(actor) * 15)
        BreakTruth(actor, source);
}

inline void RemoveEnchant(void* manager) {
    struct List { void** begin{}; void** end{}; void** capacity{}; } list;
    Native<void(__fastcall*)(void*, void*, std::uint64_t)>(0x5f440a0)(manager, &list, VoidEnchant);
    for (auto** it = list.begin; it != list.end; ++it)
        Native<void(__fastcall*)(void*, void*)>(0x5f491d0)(manager, *it);
    Native<void(__fastcall*)(void*)>(0x17ac10)(&list);
}

inline void Enchant(void* actor) {
    if (!play.weaponElement && !FullVoid(actor)) return;
    const int element = FullVoid(actor) ? (Element(actor, 0) >= Element(actor, 2) ? 0 : 2) : -1;
    auto* manager = Virtual<void*(__fastcall*)(void*)>(actor, 0xbe0)(actor);
    if (!manager) return;
    const bool applied = Native<int(__fastcall*)(void*, std::uint64_t)>(0x5f43c00)(manager, VoidEnchant) > 0;
    if (applied && play.weaponElement == element + 1) return;
    if (applied) RemoveEnchant(manager);
    play.weaponElement = element + 1;
    if (element < 0) return;
    auto* factory = Native<void*(__fastcall*)()>(0xc6ecc0)();
    auto* effect = Native<void*(__fastcall*)(void*, unsigned, int, bool)>(0x4b99c10)(factory, element, 0, false);
    std::array<void*, 2> reference{};
    Native<core_buffs::RegisterAppendage>(0x5c01600)(actor, effect, actor, false,
        reference.data(), VoidEnchant, -1, nullptr, 0);
}

inline bool Chance(int percent) {
    return std::uniform_int_distribution<int>(1, 100)(random) <= percent;
}

void Confusion(void* actor);
void Sound(void* actor, void* source, const void* snapshot);

inline void TryConfusion(void* actor) {
    if (Wearing(actor, Stone, MusicStone) && !play.confusionCooldown.Active(state.now) && Chance(15)) {
        play.confusionCooldown = {state.now, 10000};
        Confusion(actor);
    }
}

inline bool Climax(void* actor) {
    return actor && actor == play.owner && play.cadence == 3 && Wearing(actor, Earring, MusicEarring);
}

inline void PrepareCast(void* actor, int id, Cast& cast) {
    if (!Current(actor)) return;
    if (Wearing(actor, Support, MusicSupport) && play.previousCast.Active(state.now) && play.lastCast != id)
        cast.extra += .22f;
    if (Climax(actor)) cast.skill *= 1.32f;
}

inline void CommitCast(void* actor, int id, const Cast& cast) {
    if (!Current(actor)) return;
    if ((cast.extra > 0 || Climax(actor)) && FullMusic(actor)) play.musicPursuit = {state.now, 8000};
    play.lastCast = id;
    play.previousCast = {state.now, 5000};
    if (Wearing(actor, Earring, MusicEarring)) play.cadence = (play.cadence + 1) % 4;
    else play.cadence = 0;
    TryConfusion(actor);
}

inline bool Selector(int id) {
    return id >= VEIL_READY && id <= MUSIC_PULSE;
}

inline bool Check(void* actor, int id) {
    if (!Current(actor)) return false;
    switch (id) {
    case VEIL_READY:
        if (!play.veilPending) return false;
        play.veilPending = false;
        play.veil = {state.now, 4000};
        HealFromVeil(actor);
        return true;
    case VEIL_ACTIVE:
        return play.veil.Active(state.now) || state.now - play.lastHit >= 3000 || Camouflaged(actor);
    case VOID_RING_READY: return !play.voidSuppressed.Active(state.now);
    case CLEAN_TRUTH: return !play.broken.Active(state.now) && HarmfulStatus(actor) < 0;
    case TRUTH_PURGE_READY: return !play.purge.Active(state.now) && HarmfulStatus(actor) >= 0;
    case TRUTH_REWARD: return play.truthReward.Active(state.now);
    case MUSIC_PULSE: return play.musicPursuit.Active(state.now);
    default: return false;
    }
}

inline bool Dispatch(void* actor, int id) {
    if (id < VOID_HIT || id > TRUTH_ARMOR) return false;
    if (!actor || !Current(actor)) return true;
    switch (id) {
    case VOID_HIT:
        play.lastHit = state.now;
        play.voidSuppressed = {state.now, 4000};
        BeginVeil(actor);
        break;
    case VOID_DASH: BeginVeil(actor); break;
    case VOID_EVADE:
        play.voidSuppressed = {};
        HealFromVeil(actor);
        break;
    case CHORD_HIT: TryConfusion(actor); break;
    case TRUTH_PURGE:
        if (!play.purge.Active(state.now)) {
            play.purge = {state.now, 12000};
            Restore(actor, 5, 0);
            if (FullTruth(actor)) play.truthReward = {state.now, 10000};
        }
        break;
    case TRUTH_ARMOR:
        if (FullTruth(actor)) play.truthReward = {state.now, 10000};
        break;
    }
    return true;
}

inline bool SoundTarget(void* actor, void* target) {
    if (!Wearing(actor, Stone, SoundStone)) return false;
    static const auto sleep = dragon_native::StatusType(L"sleep");
    static const auto shock = dragon_native::StatusType(L"lightning");
    return dragon_native::HasStatus(target, sleep) || dragon_native::HasStatus(target, shock);
}

inline bool TargetGrade(void* target, int grade) {
    // [target grade] (condition 17) delegates to this exact predicate.
    return Native<unsigned char(__fastcall*)(void*, int)>(0x4f94100)(target, grade) != 0;
}

inline double AttackRate(void* actor, void* target) {
    if (!Current(actor)) return 1.0;
    static const auto blind = dragon_native::StatusType(L"blind");
    static const auto confuse = dragon_native::StatusType(L"confuse");
    static const auto sleep = dragon_native::StatusType(L"sleep");
    double rate = 1.0;
    if (Wearing(actor, Necklace, VoidNecklace) && dragon_native::HasStatus(target, blind)) rate *= 1.18;
    if (Wearing(actor, Stone, MusicStone) && dragon_native::HasStatus(target, confuse)) rate *= 1.24;
    if (SoundTarget(actor, target)) rate *= 1.18;
    if (FullSound(actor) && dragon_native::HasStatus(target, sleep)) rate *= 1.15;
    if (Wearing(actor, Ring, TruthRing) && (TargetGrade(target, 1) || TargetGrade(target, 2) || TargetGrade(target, 3)))
        rate *= 1.22;
    return rate;
}

inline float DefenseRate(void* actor, void* target) {
    if (!Current(actor)) return 1.0f;
    static const auto sleep = dragon_native::StatusType(L"sleep");
    if (FullSound(actor) && dragon_native::HasStatus(target, sleep)) return 0.0f;
    if (target == play.markedEnemy && play.lowerDefense.Active(state.now) &&
        state.now - play.lowerDefense.start < 6000 && Identity(target) == play.markedUid) return .85f;
    return 1.0f;
}

inline double Incoming(void* actor, const void* snapshot) {
    return Current(actor) && Wearing(actor, Ring, VoidRing) && Get<unsigned char>(snapshot, 0x12e) ? .70 : 1.0;
}

using BaseCooldown = int(__fastcall*)(void*, void*, unsigned, char, char);
inline BaseCooldown nativeBaseCooldown{};
inline int __fastcall SkillCooldown(void* skill, void* actor, unsigned level, char alternate, char projection) {
    const auto value = nativeBaseCooldown(skill, actor, level, alternate, projection);
    return Climax(actor) && value > 0 ? value * 3 / 4 : value;
}
}
