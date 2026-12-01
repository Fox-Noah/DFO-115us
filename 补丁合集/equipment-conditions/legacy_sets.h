#pragma once
#include "legacy_sets_data.h"
#include "epic_healer.h"
#include <intrin.h>

namespace legacy_sets {
using namespace legacy_data;
using epic_jewelry::Window;
using epic_jewelry::HP;
using epic_jewelry::MaxHP;
using epic_jewelry::Restore;
using epic_jewelry::WornId;
using final_hit::Get;
using final_hit::Native;
using final_hit::Virtual;

enum Part : unsigned { Pants = 1u << 2, Shoes = 1u << 3, Belt = 1u << 4 };

template<std::size_t Size> bool Member(const unsigned (&items)[Size], unsigned id) {
    return id && std::binary_search(std::begin(items), std::end(items), id);
}

inline int Pieces(unsigned mask) {
    return static_cast<int>(__popcnt(mask));
}

struct Gear {
    unsigned olympia{}, gold{}, ghost{};
    unsigned necklace{}, wrist{}, ring{}, support{}, stone{}, earring{};
    bool anton{}, iron{}, warGod{}, treasure{};
    int scream{};
};

struct HitChain {
    unsigned target{0xffff};
    int hits{};
    int Hit(unsigned uid) {
        if (target != uid) {
            target = uid;
            hits = 0;
        }
        return ++hits;
    }
};

struct State {
    void* actor{};
    void* stage{};
    void* room{};
    unsigned now{}, readAt{};
    Gear gear{};
    Window tombstone, ghostShoe, olympiaShoe, olympiaFury, olympiaCooldown, olympiaMana, goldFury, goldCooldown;
    Window antonBarrier, antonWrist, silenceCoating, silenceAlternation, silenceCooldown, treasure;
    Window warGod, warGodCooldown;
    HitChain olympiaChain;
    int combo{}, consecutiveCast{}, silenceElement{-1}, lastElement{-1}, enchanted{-1};
    bool dash{}, screamReady{};
    std::unordered_map<unsigned, Window> marks;
    std::unordered_map<unsigned, unsigned> tombHits;
};
inline thread_local State state;

inline Gear ReadGear(void* actor) {
    constexpr int slots[]{14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 25};
    std::array<unsigned, std::size(slots)> worn{};
    Gear gear;
    for (std::size_t index = 0; index < worn.size(); ++index) {
        const auto id = worn[index] = WornId(actor, slots[index]);
        if (!id) continue;
        const unsigned part = 1u << index;
        if (Member(Olympia, id)) gear.olympia |= part;
        else if (Member(Gold, id)) gear.gold |= part;
        else if (Member(Ghost, id)) gear.ghost |= part;
    }
    gear.necklace = worn[5]; gear.wrist = worn[6]; gear.ring = worn[7];
    gear.support = worn[8]; gear.stone = worn[9]; gear.earring = worn[10];
    const auto full = [&worn](const auto& items, unsigned first, unsigned last) {
        return std::all_of(worn.begin() + first, worn.begin() + last,
                           [&items](unsigned item) { return Member(items, item); });
    };
    gear.anton = full(Anton, 5, 8);
    gear.iron = full(BlackSteel, 0, 1) && Member(BlackSteel, worn[2]) && Member(BlackSteel, worn[4]);
    gear.warGod = full(WarGod, 5, 8);
    gear.treasure = full(Treasure, 5, 8);
    gear.scream = full(ScreamUpgrade, 5, 8) ? 2 : full(Scream, 5, 8) ? 1 : 0;
    return gear;
}

inline bool Current(void* actor) {
    if (!actor || !epic_jewelry::Battle(actor)) return false;
    const auto now = epic_jewelry::state.now;
    const auto stage = epic_jewelry::state.stage;
    if (state.actor != actor || state.stage != stage) {
        state = {};
        state.actor = actor;
        state.stage = stage;
        state.readAt = now - 1;
    }
    state.now = now;
    if (state.readAt == now) return true;
    state.readAt = now;
    const auto gear = ReadGear(actor);
    if (gear.scream != state.gear.scream) {
        state.consecutiveCast = 0;
        state.screamReady = false;
        state.marks.clear();
    }
    state.gear = gear;
    return true;
}

inline bool HighHP(void* actor, int percent) { return HP(actor) * 100 >= MaxHP(actor) * percent; }

inline std::int64_t Shield(void* actor) {
    return Virtual<std::int64_t(__fastcall*)(void*)>(actor, 0x14d8)(actor);
}

inline int Combo() {
    auto* manager = *Native<void**>(0xe66c090);
    auto* status = manager ? Native<void*(__fastcall*)(void*)>(0x59a9180)(manager) : nullptr;
    return status ? std::max(0, Native<int(__fastcall*)(void*, int)>(0x5e92780)(status, 0)) : 0;
}

struct Material { unsigned identity; int count; };
struct Materials { const Material* begin; const Material* end; const Material* capacity; };
using SkillMaterials = std::uintptr_t(__fastcall*)(void*, void*, Materials*, int, int, unsigned char);
inline SkillMaterials nativeSkillMaterials{};
inline thread_local void* cubeActor{};
inline thread_local bool usedCube{};

inline std::uintptr_t __fastcall SkillCosts(void* skill, void* actor, Materials* output, int level, int maximum,
                                           unsigned char alternate) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - final_hit::image;
    const auto result = nativeSkillMaterials(skill, actor, output, level, maximum, alternate);
    if (caller == 0x5d0f11d && actor == core_buffs::LocalPlayer()) {
        cubeActor = actor;
        usedCube = std::any_of(output->begin, output->end, [](const Material& item) {
            return item.identity == 3037 && item.count > 0;
        });
    }
    return result;
}

inline void OnCast(void* actor) {
    const bool cube = cubeActor == actor && usedCube;
    cubeActor = nullptr;
    usedCube = false;
    if (!Current(actor)) return;
    if (state.gear.wrist == 100312093 && cube) state.antonWrist = {state.now, 8000};
    if (state.gear.stone == 100352817 && cube) {
        state.silenceElement = 2;
        state.silenceCoating = {state.now, 8000};
    } else if (state.gear.support == 100344513) {
        state.silenceElement = 3;
        state.silenceCoating = {state.now, 6000};
    }
    if (state.gear.scream && !state.screamReady && ++state.consecutiveCast >= 3) {
        state.consecutiveCast = 0;
        state.screamReady = true;
    }
}

inline int GoldBelt(void* actor) {
    auto* stats = Virtual<void*(__fastcall*)(void*, int)>(actor, 0x12c8)(actor, 3);
    using Stat = int(__fastcall*)(void*);
    return std::clamp(std::max(Native<Stat>(0x7222570)(stats),
                              Native<Stat>(0x7221ad0)(stats)) / 500, 0, 6);
}

inline void Enchant(void* actor) {
    constexpr std::uint64_t key = 964619 + 0x9bc;
    constexpr unsigned privateId = 964619;
    const bool equipped = state.silenceElement == 2 ? state.gear.stone == 100352817 : state.gear.support == 100344513;
    const int element = equipped && state.silenceCoating.Active(state.now) ? state.silenceElement : -1;
    if (element == state.enchanted) return;
    auto* manager = Virtual<void*(__fastcall*)(void*)>(actor, 0xbe0)(actor);
    if (!manager) return;
    if (state.enchanted >= 0) {
        void* range[3]{};
        Native<void(__fastcall*)(void*, void*, std::uint64_t)>(0x5f440a0)(manager, range, key);
        for (auto* it = static_cast<void**>(range[0]); it != range[1]; ++it)
            Native<void(__fastcall*)(void*, void*)>(0x5f491d0)(manager, *it);
        Native<void(__fastcall*)(void*)>(0x17ac10)(range);
    }
    state.enchanted = element;
    if (element < 0) return;
    auto* factory = Native<void*(__fastcall*)()>(0xc6ecc0)();
    auto* effect = Native<void*(__fastcall*)(void*, unsigned, int, bool)>(0x4b99c10)(factory, element, 0, false);
    std::array<void*, 2> reference{};
    Native<core_buffs::RegisterAppendage>(0x5c01600)(actor, effect, actor, false,
        reference.data(), key, privateId, nullptr, 0);
}

inline void Tick(void* actor) {
    if (!Current(actor)) return;
    auto* room = Virtual<void*(__fastcall*)(void*)>(actor, 0x130)(actor);
    if (room != state.room) {
        state.room = room;
        state.marks.clear();
        state.tombHits.clear();
        state.olympiaChain = {};
        state.combo = 0;
        state.dash = false;
    }
    if (state.gear.warGod) {
        const auto combo = Combo();
        if (state.combo < 50 && combo >= 50 && !state.warGodCooldown.Active(state.now))
            state.warGod = state.warGodCooldown = {state.now, 20000};
        state.combo = combo;
    } else state.combo = 0;
    if ((state.gear.ghost & Shoes) || (state.gear.olympia & Shoes)) {
        const bool dash = hero_proof::State(actor, hero_proof::Dashing);
        if (!dash && state.dash) {
            if (state.gear.ghost & Shoes) state.ghostShoe = {state.now, 5000};
            if (state.gear.olympia & Shoes) state.olympiaShoe = {state.now, 6000};
        }
        state.dash = dash;
    }
    Enchant(actor);
}

inline bool Selector(int id) {
    return (id <= BurnReady && id >= OlympiaShoe) || (id <= GoldBeltFirst && id >= LastSelector);
}

inline bool Check(void* actor, int id) {
    if (!Current(actor)) return false;
    switch (id) {
    case BurnReady: return dragon_native::conditionTarget && !dragon_native::HasAppendage(dragon_native::conditionTarget, BURN_RECENT);
    case ShockReady: return dragon_native::conditionTarget && !dragon_native::HasAppendage(dragon_native::conditionTarget, SHOCK_RECENT);
    case AntonWrist: return state.antonWrist.Active(state.now);
    case SilenceAlternate: return state.silenceAlternation.Active(state.now);
    case WarGodWindow: return state.warGod.Active(state.now);
    case GhostShoe: return state.ghostShoe.Active(state.now);
    case OlympiaShoe: return state.olympiaShoe.Active(state.now);
    default: return GoldBelt(actor) == GoldBeltFirst - id + 1;
    }
}

inline unsigned ObjectKind(void* object) {
    using Index = unsigned(__fastcall*)(void*);
    const auto index = Virtual<Index>(object, 0x100);
    return index == Native<Index>(0x5ba4b20) ? index(object) : 0;
}

inline void Tombstones(void* actor, void* target, int chance) {
    if (Pieces(state.gear.ghost) < 4 || state.tombstone.Active(state.now) ||
        !epic_healer::Enemy(actor, target) || !epic_healer::Chance(chance)) return;
    auto* executor = Get<void*>(actor, 0x14630);
    if (!executor) return;
    using Create = std::uintptr_t(__fastcall*)(void*, void*, int, int, int, int, unsigned, int, void*);
    // Mode 99 places an equipment object's native origin at the selected target.
    state.tombstone = {state.now, 20000};
    state.tombHits.clear();
    Native<Create>(0x4fb4c80)(executor, target, 99, TOMB_RAIN, 0, 0, 0, 0, nullptr);
}

inline bool Elite(void* target) {
    return epic_healer::TargetGrade(target, 1) || epic_healer::TargetGrade(target, 2);
}

inline bool Shocked(void* target) {
    static const auto shock = dragon_native::StatusType(L"lightning");
    return dragon_native::HasStatus(target, shock);
}

inline int ResistanceLoss(void* actor, void* target) {
    if (actor != state.actor || !state.gear.scream || state.marks.empty()) return 0;
    const auto found = state.marks.find(epic_healer::Identity(target));
    return found != state.marks.end() && found->second.Active(state.now) ? (state.gear.scream == 2 ? 15 : 12) : 0;
}

struct Damage {
    double rate{1.0};
    int neutral{}, dark{}, light{};
    bool nullify{};
    bool Active() const { return rate != 1.0 || neutral || dark || light || nullify; }
};

inline Damage Outgoing(void* actor, void* target, const void* snapshot, int element) {
    Damage hit;
    if (!Current(actor) || !epic_healer::Enemy(actor, target)) return hit;
    auto* source = final_hit::Source(snapshot);
    if (!source || monster_companion_native::IsCompanionAttack(source)) return hit;
    const auto& gear = state.gear;
    if (ObjectKind(source) == TOMB_STONE && state.tombstone.Active(state.now) &&
        state.tombHits[epic_healer::Identity(target)] >= 4) {
        hit.nullify = true;
        return hit;
    }
    if (gear.necklace == 100300210) {
        static const auto burn = dragon_native::StatusType(L"burn");
        if (dragon_native::HasStatus(target, burn)) hit.rate *= 1.14;
    }
    if (gear.ring == 100321948 && (Elite(target) || epic_healer::TargetGrade(target, 3))) hit.neutral += 15;
    if (gear.support == 100344513 && element == 3) hit.rate *= 1.14;
    if (gear.iron && element == 2) {
        static const auto poison = dragon_native::StatusType(L"poison");
        if (dragon_native::HasStatus(target, poison)) hit.dark += 8;
    }
    if ((gear.olympia & Pants) || Pieces(gear.olympia) >= 3) {
        if (Shocked(target)) {
            if (gear.olympia & Pants) hit.rate *= 1.14;
            if (Pieces(gear.olympia) >= 3) hit.light += 16;
        }
        if (Pieces(gear.olympia) >= 3 && state.olympiaFury.Active(state.now)) hit.rate *= 1.16;
    }
    if (Pieces(gear.gold) >= 3 && state.goldFury.Active(state.now)) {
        hit.rate *= 1.18;
        hit.light += 10;
    }
    return hit;
}

inline double Incoming(void* actor, const void* snapshot) {
    if (!Current(actor)) return 1.0;
    double rate = 1.0;
    const auto& gear = state.gear;
    if (gear.necklace == 100300211 && HP(actor) * 100 > MaxHP(actor) * 85) rate *= .92;
    if (gear.ring == 100321949 && Get<unsigned char>(snapshot, 5) <= 1) rate *= .90;
    return rate;
}

inline bool MayWard(void* actor) {
    return Current(actor) && state.gear.anton && !state.antonBarrier.Active(state.now);
}

inline bool Ward(void* actor, std::int64_t hpLoss) {
    if (!MayWard(actor) || hpLoss <= MaxHP(actor) * 30 / 100) return false;
    state.antonBarrier = {state.now, 45000};
    return true;
}

inline void AfterIncoming(void* actor, void* source, std::int64_t lost, std::int64_t previousShield) {
    if (!Current(actor) || !source || Pieces(state.gear.ghost) < 4) return;
    if (lost > 0 || previousShield > Shield(actor)) {
        if (auto* owner = Virtual<void*(__fastcall*)(void*)>(source, 0x7c0)(source);
            owner && epic_healer::Enemy(actor, owner)) source = owner;
        Tombstones(actor, source, 2);
    }
}

inline bool TrackKill(const void* snapshot, void* target) {
    if (!Current(final_hit::Character(final_hit::Source(snapshot))) || !epic_healer::Enemy(state.actor, target)) return false;
    const auto& gear = state.gear;
    return gear.ghost || gear.olympia || gear.gold ||
        gear.scream || gear.treasure || gear.earring == 100390005;
}

inline void AfterOutgoing(void* target, const void* snapshot, int element, std::int64_t hpBefore) {
    auto* source = final_hit::Source(snapshot);
    auto* actor = final_hit::Character(source);
    if (hpBefore <= 0 || !Current(actor) || monster_companion_native::IsCompanionAttack(source) ||
        (Get<std::int64_t>(snapshot, 456) <= 0 && HP(target) >= hpBefore)) return;
    const auto uid = epic_healer::Identity(target);
    const auto& gear = state.gear;
    const auto killed = HP(target) <= 0;
    if (ObjectKind(source) == TOMB_STONE) ++state.tombHits[uid];
    if (element == 2 && !killed) Tombstones(actor, target, 10);
    if (gear.earring == 100390005 && (element == 2 || element == 3)) {
        if (state.lastElement >= 0 && state.lastElement != element && !state.silenceCooldown.Active(state.now)) {
            state.silenceCooldown = {state.now, 5000};
            state.silenceAlternation = {state.now, 8000};
        }
        state.lastElement = element;
    }
    if (gear.scream && state.screamReady) {
        state.screamReady = false;
        state.marks[uid] = {state.now, gear.scream == 2 ? 10000u : 8000u};
    }
    if (killed) {
        const auto marked = state.marks.find(uid);
        if (marked != state.marks.end()) {
            if (marked->second.Active(state.now)) Restore(actor, 3 + gear.scream, 2 + gear.scream);
            state.marks.erase(marked);
        }
        if (gear.treasure && !state.treasure.Active(state.now)) {
            const bool special = Elite(target) || epic_healer::TargetGrade(target, 3);
            if (special || epic_healer::TargetGrade(target, -1)) {
                state.treasure = {state.now, 3000};
                Restore(actor, special ? 6 : 3, special ? 8 : 4);
            }
        }
    }
    if ((gear.olympia & Belt) || Pieces(gear.olympia) >= 3) {
        if (Shocked(target)) {
            if ((gear.olympia & Belt) && !state.olympiaMana.Active(state.now)) {
                state.olympiaMana = {state.now, 5000};
                Restore(actor, 0, 3);
            }
            if (Pieces(gear.olympia) >= 3 && state.olympiaChain.Hit(uid) >= 8 &&
                !state.olympiaCooldown.Active(state.now)) {
                state.olympiaCooldown = {state.now, 10000};
                state.olympiaFury = {state.now, 6000};
                state.olympiaChain.hits = 0;
            }
        } else state.olympiaChain = {};
    }
    if (Pieces(gear.gold) >= 3 && element == 3 && HighHP(actor, 70) && !state.goldCooldown.Active(state.now)) {
        state.goldCooldown = {state.now, 12000};
        state.goldFury = {state.now, 8000};
    }

}
}
