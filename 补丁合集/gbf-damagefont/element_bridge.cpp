#define NOMINMAX
#include "element_bridge.h"
#include "../core-buffs/runtime.h"
#include "../monster-companions/runtime.h"
#include "../tooltip90/final_hit_rules.h"
#include "../tooltip90/defensive_affix_runtime.h"
#include "../equipment-rework/runtime.h"
#include "../elemental-damage/runtime.h"
#include "../equipment-status-effects/runtime.h"
#include "../equipment-conditions/resource_predicates.h"
#include "../equipment-conditions/counter_damage_data.h"
#include "../equipment-conditions/attack_input.h"
#include "../equipment-conditions/hero_proof.h"
#include "../equipment-conditions/vow.h"
#include "../equipment-conditions/flow.h"
#include "../resource-events/runtime.h"
#include "../item-events/runtime.h"
#include "../status-actions/runtime.h"
#include "../blood-sunset/conditional_critical.h"
#include "../equipment-conditions/epic_jewelry.h"
#include "../equipment-conditions/epic_healer.h"
#include "../equipment-conditions/supplements.h"
#include "../equipment-conditions/legacy_sets.h"
#include <MinHook.h>
#include <intrin.h>
#include <algorithm>
#include <atomic>
#include <cmath>
#include <cstring>
#include <cstdio>
#include <cstdlib>
#include <deque>
#include <iterator>
#include <string>
#include <unordered_map>

void Tooltip90Log(const char*, const char*);
namespace epic_healer {
template<class F> void Nearby(void* actor, int range, F apply, void* center = nullptr) {
    auto* scene = Virtual<void*(__fastcall*)(void*)>(actor, 0x130)(actor);
    if (!scene) return;
    const auto count = Native<int(__fastcall*)(void*)>(0x5df0410)(scene);
    const auto getObject = Native<void*(__fastcall*)(void*, int)>(0x5df0390);
    const auto isActive = Native<void*(__fastcall*)(void*)>(0x50be260);
    const auto distance = Virtual<int(__fastcall*)(void*, void*, unsigned char)>(actor, 0x10);
    for (int index = 0; index < count; ++index) {
        auto* target = getObject(scene,index);
        if (target && isActive(target) && Enemy(actor,target) && HP(target)>0 &&
            distance(center ? center : actor,target,0)<=range)
            apply(target);
    }
}

void Confusion(void* actor) {
    static const auto type = dragon_native::StatusType(L"confuse");
    using equipment_status_effects::ApplyGearStatus;
    ApplyGearStatus(actor, actor, type, 4000, false);
    Nearby(actor, 350, [=](void* target) { ApplyGearStatus(actor, target, type, 4000, false); });
}

void Sound(void* actor, void* source, const void* snapshot) {
    if (!Wearing(actor, Stone, SoundStone) || play.soundCooldown.Active(state.now) || !Chance(12)) return;
    auto* descriptor = Get<void*>(snapshot, 728);
    if (!descriptor) descriptor = Virtual<void*(__fastcall*)(void*)>(source, 2536)(source);
    if (!descriptor) return;
    play.soundCooldown = {state.now, 6000};
    const bool shock = Chance(50);
    static const auto sleep = dragon_native::StatusType(L"sleep");
    static const auto lightning = dragon_native::StatusType(L"lightning");
    const bool magical = Get<int>(descriptor, 300) == 1;
    const auto skill = Virtual<int(__fastcall*)(void*)>(source, 1504)(source);
    const auto pow = Native<float(__fastcall*)(int, void*)>(magical ? 0x5d6caa0 : 0x5d6cba0);
    const auto budget = shock ? static_cast<int>(pow(skill, source) * 0.04f) : 0;
    Nearby(actor, 450, [=](void* target) {
        equipment_status_effects::ApplyGearStatus(source, target, shock ? lightning : sleep, 4000, shock, budget, magical);
    });
}

void Outgoing(void* source, void* target, const void* snapshot) {
    auto* actor = final_hit::Character(source);
    if (actor && Current(actor) && Enemy(actor, target) && Get<std::int64_t>(snapshot, 456) > 0 &&
        !monster_companion_native::IsCompanionAttack(source))
        Sound(actor, source, snapshot);
}
}

namespace supplements {
inline void UpdateField(void* actor) {
    if (field.owner != actor) return;
    const auto scene = Virtual<void*(__fastcall*)(void*)>(actor, 0x130)(actor);
    if (scene != field.scene) {
        field = {};
        return;
    }
    const auto now = epic_jewelry::state.now;
    if (now - field.lastScan < 100) return;
    field.lastScan = now;
    for (auto mark = field.marked.begin(); mark != field.marked.end();) {
        if (now - mark->second >= IVY_LINGER) mark = field.marked.erase(mark);
        else ++mark;
    }
    if (field.uid >= 0xffff) return;
    const auto lookup = Native<void*(__fastcall*)(void*, unsigned, bool)>(0x5df3350);
    if (auto* object = lookup(scene, field.uid, false)) {
        using Template = unsigned(__fastcall*)(void*);
        const auto index = Virtual<Template>(object, 0x100);
        if (index == Native<Template>(0x5ba4b20) && index(object) == IVY_FIELD)
            epic_healer::Nearby(actor, IVY_RADIUS, [now](void* target) {
                field.marked[epic_healer::Identity(target)] = now;
            }, object);
    }
}
}

namespace epic_jewelry {
void Tick(void* actor) {
    if (!Battle(actor)) return;
    Landscape(actor);
    if (Wearing(actor, Stone, CubeStone)) {
        if (!state.phase.Active(state.now)) Roll(actor);
    } else {
        state.phase = {};
        state.currentPhase = 0;
        state.repeat = {};
    }
    if (!Wearing(actor, Support, CubeSupport)) state.priming = 0;
    if (Wearing(actor, Wrist, SageWrist)) {
        if (!state.nextDrain.duration) state.nextDrain = {state.now, 1000};
        else if (!state.nextDrain.Active(state.now)) {
            state.nextDrain = {state.now, 1000};
            const auto current = MP(actor), maximum = MaxMP(actor);
            const auto floor = (maximum * 15 + 99) / 100;
            if (current > floor) SetMP(actor, std::max(floor, current - maximum * 2 / 100));
        }
    } else state.nextDrain = {};
    if (state.rewindLoss > 0) {
        if (!Wearing(actor, Earring, CycleEarring)) state.rewindLoss = 0;
        else while (state.rewindTicks < 3 && state.now - state.rewindAt >= (state.rewindTicks + 1) * 1000) {
            const auto previous = state.rewindTicks++;
            Heal(actor, state.rewindLoss * state.rewindTicks / 6 - state.rewindLoss * previous / 6);
            if (state.rewindTicks == 3) state.rewindLoss = 0;
        }
    }
    if (epic_healer::Current(actor)) {
        if (!Wearing(actor, Earring, epic_healer::MusicEarring)) epic_healer::play.cadence = 0;
        epic_healer::Enchant(actor);
    }
    supplements::UpdateField(actor);
    legacy_sets::Tick(actor);
}

Cast CastBenefits(void* actor, int id, bool commit) {
    Cast cast{actor, id};
    if (Wearing(actor, Support, CubeSupport)) {
        if (state.priming == 3) {
            auto* skill = core_buffs::GetSkill(actor, id);
            if (skill && !Native<unsigned char(__fastcall*)(void*)>(0x5ede9c0)(skill)) {
                cast.skill = 1.30f;
                if (commit) state.priming = 0;
            }
        } else if (commit) {
            ++state.priming;
        }
    }
    epic_healer::PrepareCast(actor, id, cast);
    return cast;
}

void OnCast(void* actor, int id) {
    if (id < 1 || id > 480 || !Battle(actor)) return;
    state.cast = CastBenefits(actor, id, true);
    epic_healer::CommitCast(actor, id, state.cast);
    legacy_sets::OnCast(actor);
    legacy_sets::Enchant(actor);
}

std::intptr_t __fastcall Begin(void* actor, int id, unsigned flags) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - final_hit::image;
    if (caller == 0x5d0e4cd && id >= 1 && id <= 480 && Battle(actor))
        state.cast = CastBenefits(actor, id, false);
    return nativeBeginSkill(actor, id, flags);
}

int __fastcall SkillMpCost(void* skill, void* actor, int level, unsigned char alternate) {
    const auto value = nativeSkillMp(skill, actor, level, alternate);
    if (!actor || actor != core_buffs::LocalPlayer()) return value;
    const auto percent = 100 + (Wearing(actor, Necklace, SageNecklace) ? 30 : 0) +
        (epic_healer::Climax(actor) ? 60 : 0);
    return static_cast<int>(value * static_cast<std::int64_t>(percent) / 100);
}

Cast Creating(void* params, const void* frame, std::uintptr_t caller) {
    if (!state.cast.Active() && summons.empty()) return {};
    auto* owner = state.owner;
    auto* creator = Creator(params, frame, caller);
    if (!creator) return {};
    if (creator == owner) {
        const auto id = Native<int(__fastcall*)(void*)>(0x5c16d70)(owner);
        return state.cast.id == id ? state.cast : Cast{};
    }
    return SummonCast(creator);
}

void Created(void* params, const Cast& cast, std::uintptr_t uid) {
    if (uid >= 0xffff) return;
    if (Get<unsigned>(params, 0x10) == 20013 && supplements::field.owner &&
        Get<void*>(params, 0) == supplements::field.owner)
        supplements::ReplaceBremen(supplements::field.owner, static_cast<unsigned>(uid), false);
    if (!cast.Active() && summons.empty()) return;
    const auto identity = static_cast<unsigned>(uid);
    if (!cast.Active()) {
        summons.erase(identity);
        return;
    }
    const auto scene = Virtual<void*(__fastcall*)(void*)>(cast.owner, 0x130)(cast.owner);
    summons[identity] = {scene, Get<unsigned>(params, 0x10), cast};
}

int ScaleNaturalMp(void* actor, int recovery) {
    return actor && Wearing(actor, Ring, SageRing) ? recovery * 7 / 10 : recovery;
}
}

namespace gbf_damagefont {
namespace {
std::uintptr_t base{};
template<class T> T Field(const void* p, std::size_t offset) {
    T value;
    std::memcpy(&value, static_cast<const unsigned char*>(p) + offset, sizeof(value));
    return value;
}
struct Vector { const unsigned char* begin; const unsigned char* end; const unsigned char* capacity; };
std::size_t Count(const Vector* vector, std::size_t stride) {
    return vector ? (reinterpret_cast<std::uintptr_t>(vector->end) -
                     reinterpret_cast<std::uintptr_t>(vector->begin)) / stride : 0;
}
struct EventContext {
    void* snapshot;
    void* target{};
    std::uint64_t generation{};
    NumberBinding binding;
    float mainElementFactor{1.0f};
    std::array<double,2> echoRatios{};
    double echoRatio{};
    std::array<elemental_damage::Shares,2> elementLanes{};
    elemental_damage::Shares elementShares{};
    elemental_damage::Rates elementRates{};
    final_hit::Attack attack;
    int lightPursuit{};
    int bestPursuit{-1};
    int outgoingBonus{};
    int damageReduction{};
    double vulnerability{1.0};
    defensive_affixes::Hit affixes;
    std::array<double,4> resistanceScale{1,1,1,1};
    core_buffs::HitProc proc{};
    equipment_rework::Hit rework{};
    bool described{};
    bool directFinalized{};
    bool directRewritten{};
    legacy_sets::Damage legacy{};
    bool companionPoison{};
    const Vector* originalRecords{};
    Vector finalRecords{};
    std::vector<std::array<unsigned char,36>> directRows;
};
struct ContributionContext {
    const Vector* records;
    NumberBinding* binding;
};
thread_local EventContext* activeEvent{};
thread_local EventContext* activeMathEvent{};
thread_local ContributionContext* activeContribution{};
thread_local const NumberBinding* activeHit{};
thread_local void* activeHitTarget{};
thread_local std::uint64_t activeHitGeneration{};
std::atomic<std::uint64_t> generation{1};
template<class T> struct Scope {
    T*& slot;
    T* previous;
    Scope(T*& value, T* current) : slot(value), previous(value) { slot = current; }
    ~Scope() { slot = previous; }
};

using Event = std::intptr_t(__fastcall*)(void*);
using TargetEvent = std::intptr_t(__fastcall*)(void*, void*);
using Contribution = void(__fastcall*)(Vector*, void*, void*);
using Elements = void*(__fastcall*)(void*, void*);
using Kernel = void(__fastcall*)(float*, void*);
using Result = std::uint64_t(__fastcall*)(void*, Vector*, void*, std::int64_t,
    std::int64_t, int, int, int, int, const Vector*);
using Consume = void(__fastcall*)(void*, int, const Vector*, std::int64_t, char);
using DestroyActor = void(__fastcall*)(void*);
using DirectResult = void(__fastcall*)(const void*, unsigned char);
using PacketReader = std::intptr_t(__fastcall*)(void*, int, const unsigned char*, unsigned);
using Append = void(__fastcall*)(Vector*, const void*);
using Finalize = std::uintptr_t(__fastcall*)(void*, void*);
using Send = std::int64_t(__fastcall*)(void*, void*, int, int, int, int);
using Secondary = std::intptr_t(__fastcall*)(void*, std::int64_t*);
using MathDamage = std::int64_t(__fastcall*)(void*);
using Attribute = int(__fastcall*)(void*);
Event event{};
TargetEvent targetEvent{};
Contribution contribution{};
Elements elements{};
Kernel kernel{};
Result result{};
Consume consume{};
DestroyActor destroyActor{};
TargetEvent directTargetEvent{};
DirectResult directResult{};
PacketReader packetReader{};
Append append{};
Finalize finalize{};
Send send{};
Secondary secondary{};
MathDamage mathDamage{};
Attribute strength{}, intelligence{}, coinLimit{}, characterCoinLimit{};

struct AttackInput {
    void* snapshot;
    float rate;
    float defense;
};
thread_local const AttackInput* activeAttackInput{};

std::int64_t __fastcall BuildDamageWithEquipment(void* target, void* snapshot) {
    auto* source = final_hit::Source(snapshot);
    auto* actor = final_hit::Character(source);
    const auto defense = actor && target && !monster_companion_native::IsCompanionAttack(source)
        ? epic_healer::DefenseRate(actor, target) : 1.0f;
    const AttackInput input{snapshot, equipment_conditions::AttackInputScale(target, snapshot), defense};
    Scope<const AttackInput> scope(activeAttackInput, &input);
    return blood_sunset_skill::Build(target, snapshot);
}

// 倍功内辅已移除：STR/INT getter 只保留原有的精灵加持与装备词缀逻辑，
// 不再读取 internal-assist.ini，也不再放大本地玩家属性。
int __fastcall StrengthWithSpirit(void* stats) {
    return strength(stats)+defensive_affixes::SpiritBonus(stats,defensive_affixes::Kind::spirit_strength);
}
int __fastcall IntelligenceWithSpirit(void* stats) {
    return intelligence(stats)+defensive_affixes::SpiritBonus(stats,defensive_affixes::Kind::spirit_intelligence);
}
int __fastcall CoinLimitWithAffix(void* dungeon) {
    const auto value=coinLimit(dungeon);
    return value>0 ? value+defensive_affixes::ExtraCoinLimit() : value;
}
int __fastcall CharacterCoinLimitWithAffix(void* dungeon) {
    const auto value=characterCoinLimit(dungeon);
    return value>0 ? value+defensive_affixes::ExtraCoinLimit() : value;
}
struct DirectWriterContext {
    void* target;
    std::uint64_t generation;
    NumberBinding binding;
    void* writer{};
    void* packet{};
    std::size_t packetSize{};
    std::string key;
    bool queued{};
};
struct DirectReaderContext {
    void* manager;
    const unsigned char* payload;
    unsigned size;
    std::vector<GbfDamageElement> original;
    NumberBinding* binding{};
};
thread_local DirectWriterContext* activeDirectWriter{};
thread_local DirectReaderContext* activeDirectReader{};

GbfDamageElement SelectedElement(float input, const void* snapshot) {
    constexpr GbfDamageElement order[] = {GbfDamageElement::Fire, GbfDamageElement::Water,
                                         GbfDamageElement::Dark, GbfDamageElement::Light};
    bool active = false;
    for (unsigned i = 0; i != 4; ++i) active |= Field<unsigned char>(snapshot, 10 + i) != 0;
    // No four-element flags includes native division damage; its display is neutral.
    if (!active) return GbfDamageElement::Neutral;
    const auto type = Field<unsigned>(snapshot, 283);
    using ProtectedRead = void(__fastcall*)(const void*, void*);
    const auto read = reinterpret_cast<ProtectedRead>(base + 0x6e920a0);
    if ((type & 0x11u) != 0x11u && (type & 0x21u) != 0x21u) return GbfDamageElement::Unknown;
    int cap{};
    float baseline{}, factor{};
    read(reinterpret_cast<const void*>(base + 0xef40488), &cap);
    read(reinterpret_cast<const void*>(base + 0xef403e0), &baseline);
    read(reinterpret_cast<const void*>(base + 0xe684de8), &factor);
    GbfDamageElement selected = GbfDamageElement::Unknown;
    // These are independent native branches. The magical branch, when both
    // match, consumes the physical branch's output as its own input.
    for (unsigned mask : {0x11u, 0x21u}) {
        if ((type & mask) != mask) continue;
        float maximum = -1.0f;
        GbfDamageElement winner = GbfDamageElement::Unknown;
        for (unsigned i = 0; i != 4; ++i) {
            if (!Field<unsigned char>(snapshot, 10 + i)) continue;
            const int difference = std::min(Field<int>(snapshot, 172 + i * 4), cap);
            const float scaledDifference = static_cast<float>(difference) * Field<float>(snapshot, 188);
            const float elementalBase = baseline - scaledDifference;
            const float multiplier = elementalBase * factor;
            const float candidate = multiplier * input;
            // Equal maxima keep the first native enum in traversal order;
            // this is a display rule, not a stored native winner identity.
            if (candidate > maximum) { maximum = candidate; winner = order[i]; }
            maximum = std::fmax(candidate, maximum);
        }
        input = maximum;
        selected = winner;
    }
    return selected;
}

elemental_damage::Shares MeasureElementShares(float input,const void* snapshot,const void* effective) {
    elemental_damage::Shares shares{};
    // A forced replacement or raw bypass has no ordinary elemental amount to attribute.
    if(!snapshot||!effective||input<=0||!std::isfinite(input)||
       Field<int>(snapshot,389)>0||Field<unsigned char>(snapshot,436))return shares;
    bool flagged=false;
    for(unsigned i=0;i<4;++i)flagged|=Field<unsigned char>(snapshot,10+i)!=0;
    if(flagged) {
        const int selected=elemental_damage::Index(SelectedElement(input,effective));
        if(selected>=0)shares[selected]=1.0;
        return shares;
    }
    const auto type=Field<unsigned>(snapshot,283);
    if((type&0x11u)!=0x11u&&(type&0x21u)!=0x21u)return shares;
    // 146630410 uses the original math snapshot, not the kernel's temporary
    // resistance snapshot, for its no-flag four-element split.
    using ProtectedRead=void(__fastcall*)(const void*,void*);
    const auto read=reinterpret_cast<ProtectedRead>(base+0x6e920a0);
    int cap{};float baseline{},scale{};
    read(reinterpret_cast<const void*>(base+0xef40488),&cap);
    read(reinterpret_cast<const void*>(base+0xef403e0),&baseline);
    read(reinterpret_cast<const void*>(base+0xe684de8),&scale);
    std::array<float,4> pieces{};
    float remaining=input;
    for(unsigned i=0;i<4;++i) {
        const auto weight=Field<float>(snapshot,14+i*4);
        if(weight>0.0f) {
            pieces[i]=input*weight;
            remaining-=pieces[i];
        }
    }
    if(remaining==input)return shares;
    float total=std::fmax(remaining,0.0f);
    std::array<float,4> components{};
    for(unsigned i=0;i<4;++i) {
        if(Field<float>(snapshot,14+i*4)<0.0f)continue;
        const auto difference=std::min(Field<int>(snapshot,172+i*4),cap);
        const auto factor=(baseline-static_cast<float>(difference)*Field<float>(snapshot,188))*scale;
        components[i]=std::fmax(factor*pieces[i],0.0f);
        total+=components[i];
    }
    if(total>0.0f)for(unsigned i=0;i<4;++i)shares[i]=components[i]/total;
    return shares;
}

void DescribeAttack(EventContext& context) {
    if(!context.described) {
        context.attack=final_hit::Describe(context.snapshot);
        context.resistanceScale=defensive_affixes::ResistanceMultipliers(context.attack.owner);
        context.described=true;
    }
}

bool HasDimensionalRing(void* actor) {
    constexpr int equipmentSlots[]{12,14,15,16,17,18,19,20,21,22,23,24,25};
    for (const int slot : equipmentSlots) {
        if (monster_companion_native::WornId(actor, slot) == equipment_counter_damage::DimensionalRing)
            return true;
    }
    return false;
}

void DescribeBuffs(EventContext& context) {
    DescribeAttack(context);
    context.outgoingBonus=0;
    context.bestPursuit=-1;
    context.legacy={};
    context.vulnerability=equipment_status_effects::Vulnerability(context.target) *
        hero_proof::HitRate(context.attack.owner, context.target, final_hit::Source(context.snapshot), context.snapshot);
    if (context.target && context.attack.owner && context.attack.owner == core_buffs::LocalPlayer() &&
        !monster_companion_native::IsCompanionAttack(final_hit::Source(context.snapshot))) {
        const auto element = Field<unsigned char>(context.snapshot,436) ? -1 : elemental_damage::Index(context.binding.main);
        const auto cast = epic_jewelry::AttackCast(final_hit::Source(context.snapshot), context.attack.owner, context.snapshot);
        context.legacy = legacy_sets::Outgoing(context.attack.owner, context.target, context.snapshot,
                                               element);
        context.vulnerability *= dragon_native::SkillRate(context.attack.owner, context.target) *
                                 vow::SolarDamage(context.attack.owner) *
                                 flow_native::SkillRate(context.attack.owner, context.target, context.attack.kind) *
                                 epic_healer::AttackRate(context.attack.owner, context.target) *
                                 supplements::AttackRate(context.attack.owner, context.target) *
                                 supplements::FieldDamage(context.attack.owner, context.target) *
                                 cast.skill * context.legacy.rate;
        context.outgoingBonus = static_cast<int>(std::lround(cast.extra * 100.0f));
        context.bestPursuit = supplements::BestElement(context.attack.owner,
            Field<unsigned char>(context.snapshot, 436) ? -1 : elemental_damage::Index(context.binding.main));
    }
    if (context.target && context.target == core_buffs::LocalPlayer())
        context.vulnerability *= vow::Incoming(context.target) * flow_native::DamageTaken(context.target) *
                                 epic_jewelry::Incoming(context.target) * epic_healer::Incoming(context.target, context.snapshot) *
                                 supplements::Incoming(context.target, final_hit::Source(context.snapshot)) *
                                 legacy_sets::Incoming(context.target, context.snapshot);
    context.elementRates=elemental_damage::ForHit(context.attack.owner,final_hit::Source(context.snapshot),context.target);
    context.affixes={};
    context.lightPursuit=core_buffs::Value(context.attack.owner,core_buffs::Robotics,6);
    if(!context.lightPursuit)
        context.lightPursuit=core_buffs::Value(context.attack.owner,core_buffs::LightWeapon,5);
    context.outgoingBonus+=core_buffs::Value(context.attack.owner,core_buffs::StrongFist,3);
    defensive_affixes::DescribeOutgoing(context.affixes,context.attack.owner);
    if(context.target && (Field<unsigned>(context.snapshot,283)&0x111u)==0x111u) {
        const auto character=final_hit::Native<void*(__fastcall*)(void*)>(0x50be2c0);
        auto* actor=character(context.target);
        context.damageReduction=core_buffs::Value(actor,core_buffs::Faithful,2);
        defensive_affixes::DescribeIncoming(context.affixes,actor);
    }
    // The ordinary hit builder stores the resolved counter flag at +0x12e.
    if (Field<unsigned char>(context.snapshot, 0x12e)) {
        auto* player = final_hit::Native<void*(__fastcall*)()>(0x5efafb0)();
        if (player && (context.attack.owner == player || context.target == player) && HasDimensionalRing(player)) {
            context.vulnerability *= context.target == player
                ? equipment_counter_damage::DamageTakenRate : equipment_counter_damage::DamageRate;
        }
    }
}

bool IsMonsterHitOnPlayer(const void* snapshot) {
    if ((Field<unsigned>(snapshot, 283) & 0x111u) != 0x111u) return false;
    auto* source = final_hit::Source(snapshot);
    if (!source) return false;

    using CastActor = void*(__fastcall*)(void*);
    auto* owner = final_hit::Virtual<CastActor>(source, 1984)(source);
    const auto character = final_hit::Native<CastActor>(0x50be2c0);
    if (character(source) || character(owner)) return false;

    const auto monster = final_hit::Native<CastActor>(0x50be640);
    const auto attackKind = Field<unsigned>(snapshot, 279);
    if (!monster(source) && !monster(owner) && (attackKind & 0x21u) != 0x21u) return false;
    return !monster_companion_native::IsCompanionAttack(source)
        && (owner == source || !monster_companion_native::IsCompanionAttack(owner));
}

std::int64_t __fastcall CalculateMathDamage(void* snapshot) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    // D61D10 evaluates the parent's ordinary branch and may evaluate a
    // compact cloned math snapshot for power damage. Both belong to this
    // one hit; the clone deliberately has no extended owner fields.
    auto* context=activeEvent&&activeEvent->snapshot==snapshot?activeEvent:activeMathEvent;
    Scope<EventContext> scope(activeMathEvent,context);
    const bool measure=context&&context->snapshot==snapshot;
    if(measure) { context->echoRatios={}; context->elementLanes={}; context->elementShares={}; }
    const bool scaleInput = activeAttackInput && activeAttackInput->snapshot == snapshot && activeAttackInput->rate != 1;
    const bool scaleDefense = activeAttackInput && activeAttackInput->snapshot == snapshot && activeAttackInput->defense != 1.0f;
    float attackPower = 0.0f;
    std::size_t attackOffset = 0;
    if (scaleInput) {
        const auto kind = Field<unsigned>(snapshot, 0x113);
        const bool modern = (kind & 0x21u) == 0x21u
            ? Field<unsigned char>(snapshot, 0x10a) && Field<unsigned char>(snapshot, 0x10b)
            : (kind & 0x81u) == 0x81u;
        attackOffset = modern ? 0 : Field<unsigned char>(snapshot, 5) == 1 ? 0x47 : 0x43;
        attackPower = Field<float>(snapshot, attackOffset);
        final_hit::Put(snapshot, attackOffset, attackPower * activeAttackInput->rate);
    }
    constexpr std::array<std::size_t, 8> armorFields{192, 196, 200, 204, 208, 212, 361, 365};
    std::array<std::uint32_t, armorFields.size()> prior{};
    if (scaleDefense) {
        const auto factor = activeAttackInput->defense;
        for (std::size_t index = 0; index < armorFields.size(); ++index) {
            const auto field = armorFields[index];
            prior[index] = Field<std::uint32_t>(snapshot, field);
            if (factor == 0.0f) final_hit::Put<std::uint32_t>(snapshot, field, 0);
            else if (field == 192 || field == 204 || field == 196 || field == 208)
                final_hit::Put<int>(snapshot, field, static_cast<int>(Field<int>(snapshot, field) * factor));
            else final_hit::Put<float>(snapshot, field, Field<float>(snapshot, field) * factor);
        }
    }
    const auto nativeDamage=mathDamage(snapshot);
    if (scaleDefense)
        for (std::size_t index = 0; index < armorFields.size(); ++index)
            final_hit::Put(snapshot, armorFields[index], prior[index]);
    if (scaleInput) final_hit::Put(snapshot, attackOffset, attackPower);
    if(measure&&nativeDamage>0) {
        const auto ordinary=std::clamp<std::int64_t>(Field<std::int64_t>(snapshot,480),0,nativeDamage);
        for(unsigned i=0;i<4;++i)
            context->elementShares[i]=(ordinary*context->elementLanes[0][i]+
                (nativeDamage-ordinary)*context->elementLanes[1][i])/nativeDamage;
        const auto& ratios=context->echoRatios;
        context->echoRatio=ratios[0]&&ratios[1]
            ?(ordinary*ratios[0]+(nativeDamage-ordinary)*ratios[1])/nativeDamage
            :std::max(ratios[0],ratios[1]);
    }
    // Only the ordinary hit builder supplies the extended source snapshot.
    // Keep the native minimum of one point and leave target effects in charge.
    if (nativeDamage > 1 && caller == 0x5d6410f && IsMonsterHitOnPlayer(snapshot))
        return nativeDamage / 2;
    return nativeDamage;
}
float DestructionFactor(const EventContext& context,const void* snapshot) {
    alignas(16) unsigned char elemental[0x120];
    final_hit::DestructionSnapshot(elemental,snapshot,context.attack.strength);
    float value=1.0f;
    kernel(&value,elemental);
    return value;
}
std::int64_t ElementalPursuit(const EventContext& context, std::int64_t damage, int rate, int element) {
    if(rate<=0 || damage<=0 || element<0) return 0;
    alignas(16) unsigned char elemental[0x120];
    std::memcpy(elemental,context.snapshot,sizeof elemental);
    std::memset(elemental+10,0,4);
    elemental[10 + element]=1;
    final_hit::Put<unsigned>(elemental,283,0x11);
    float factor=1.0f;
    kernel(&factor,elemental);
    const auto mainFactor=context.mainElementFactor;
    if(mainFactor>0) factor/=mainFactor;
    return static_cast<std::int64_t>(damage*rate*0.01*factor);
}
constexpr GbfDamageElement PursuitElements[]{
    GbfDamageElement::Fire, GbfDamageElement::Water, GbfDamageElement::Dark, GbfDamageElement::Light};
std::int64_t ApplyBuffDamage(const EventContext& context,std::int64_t value,bool primary=false) {
    if(value<=0) return value;
    if(!context.affixes.Active()) {
        value+=value*context.outgoingBonus/100;
        value=static_cast<std::int64_t>(value*context.rework.outgoing);
        return std::max<std::int64_t>(1,static_cast<std::int64_t>((value-value*context.damageReduction/100)*context.vulnerability));
    }
    if(primary)value=std::max<std::int64_t>(0,value-context.affixes.flat);
    const auto scaled=value*(1+context.outgoingBonus/100.0)*context.affixes.outgoing*context.rework.outgoing;
    const auto reduced=scaled*(1-context.damageReduction/100.0)*context.affixes.incoming;
    return std::max<std::int64_t>(value>0?1:0,static_cast<std::int64_t>(reduced*context.vulnerability));
}
void RecordMainElement(EventContext& context,const void* snapshot,float before,float after,const void* effective) {
    if(before<=0)return;
    const auto lane=snapshot==context.snapshot?0:1;
    context.elementLanes[lane]=MeasureElementShares(before,snapshot,effective);
    context.mainElementFactor=after/before;
    if(context.attack.echo&&!context.attack.destruction&&after>0) {
        context.echoRatios[lane]=DestructionFactor(context,snapshot)/context.mainElementFactor;
    }
}
std::int64_t FinalMain(EventContext& context,std::int64_t value,float destructionFactor) {
    if(value<=0)return value;
    if(context.attack.destruction) {
        if(context.binding.main!=GbfDamageElement::Destruction)
            value=static_cast<std::int64_t>(value*static_cast<double>(destructionFactor));
        context.binding.main=GbfDamageElement::Destruction;
    }
    return value*context.attack.Multiplier();
}
std::int64_t FinalEcho(const EventContext& context,std::int64_t value,float destructionFactor) {
    const auto& attack=context.attack;
    if(value<=0||!attack.echo)return 0;
    const auto measured=context.echoRatio>0?context.echoRatio:std::max(context.echoRatios[0],context.echoRatios[1]);
    auto ratio=measured>0?measured:destructionFactor;
    if(context.binding.main==GbfDamageElement::Destruction)ratio=1.0;
    const auto scaled=static_cast<double>(value)*ratio*attack.echo*attack.Multiplier()/100.0;
    return static_cast<std::int64_t>(scaled);
}

// Direct opcode20 has a final scalar adjustment after all ordinary native
// damage modifiers. Its last secondary normalization precedes shield/HP use.
// Keep these rows in the target scope; native readers only borrow this vector.
std::intptr_t __fastcall FinalSecondary(void* snapshot,std::int64_t* amount) {
    const auto caller=reinterpret_cast<std::uintptr_t>(_ReturnAddress())-base;
    const auto returned=secondary(snapshot,amount);
    if(caller!=0x5c27e00||!activeEvent||activeEvent->snapshot!=snapshot
        ||activeEvent->directFinalized)return returned;
    auto& context=*activeEvent;
    DescribeBuffs(context);
    const auto original=Field<std::int64_t>(snapshot,456);
    if(original>0&&!context.rework.prepared)
        context.rework=equipment_rework::Prepare(context.attack.owner,final_hit::Source(snapshot),
            context.target,Field<unsigned char>(snapshot,764)!=0,context.attack.kind);
    if(original>0)
        context.proc=core_buffs::PrepareHit(context.attack.owner,final_hit::Source(snapshot),
                                           context.target,context.attack.kind>=2);
    if(!context.attack.Active()&&!context.lightPursuit&&context.bestPursuit<0&&!context.outgoingBonus&&!context.damageReduction&&!context.affixes.Active()&&!context.rework.Active()&&!context.elementRates.Active()&&context.vulnerability==1.0)
        if (!context.legacy.Active() && (context.target != core_buffs::LocalPlayer() || !legacy_sets::MayWard(context.target)))
            return returned;
    context.directFinalized=true;
    if(original<=0)return returned;
    if(Field<unsigned char>(snapshot,436)&&!context.attack.destruction)
        context.binding.main=GbfDamageElement::Neutral;
    const auto destructionFactor=context.attack.destruction||context.attack.echo
        ?DestructionFactor(context,snapshot):1.0f;
    const auto echo=FinalEcho(context,original,destructionFactor);
    const auto main=FinalMain(context,original,destructionFactor);
    const auto mainBeforeElement=ApplyBuffDamage(context,main,true);
    const auto damage=elemental_damage::Apply(mainBeforeElement,context.elementRates,context.elementShares);
    const auto light=elemental_damage::Apply(ElementalPursuit(context,mainBeforeElement,context.lightPursuit,3),context.elementRates,GbfDamageElement::Light);
    final_hit::Put(snapshot,456,damage);
    auto* records=Field<const Vector*>(snapshot,472);
    const auto count=Count(records,36);
    context.originalRecords=records;
    context.directRows.reserve(count+(echo>0)+(light>0));
    context.binding.contributions.resize(count,GbfDamageElement::Unknown);
    std::int64_t extraTotal{};
    for(std::size_t i=0;i<count;++i) {
        std::array<unsigned char,36> row;
        std::memcpy(row.data(),records->begin+i*36,36);
        const auto before=static_cast<std::int64_t>(Field<float>(row.data(),24));
        auto value=before;
        if(value>0) {
            auto& element=context.binding.contributions[i];
            if(context.attack.destruction)element=GbfDamageElement::Destruction;
            value*=context.attack.Multiplier();
        }
        value=ApplyBuffDamage(context,value);
        value=elemental_damage::Apply(value,context.elementRates,context.binding.contributions[i]);
        // Flatten the fully calculated contribution for the later HP and
        // packet consumers. Fixed pursuits now enter as native contributions.
        row[4]=0;
        final_hit::Put<float>(row.data(),8,static_cast<float>(value));
        final_hit::Put<float>(row.data(),24,static_cast<float>(value));
        extraTotal+=value-before;
        context.directRows.push_back(row);
    }
    const auto addPursuit=[&](std::int64_t value,GbfDamageElement element) {
        if(value<=0) return;
        std::array<unsigned char,36> row{};
        final_hit::Put<float>(row.data(),8,static_cast<float>(value));
        final_hit::Put<float>(row.data(),24,static_cast<float>(value));
        row[16]=Field<unsigned char>(snapshot,764);
        context.directRows.push_back(row);
        context.binding.contributions.push_back(element);
        extraTotal+=value;
    };
    addPursuit(ApplyBuffDamage(context,echo),GbfDamageElement::Destruction);
    addPursuit(light,GbfDamageElement::Light);
    if (context.bestPursuit >= 0) {
        const auto element = PursuitElements[context.bestPursuit];
        addPursuit(elemental_damage::Apply(ElementalPursuit(context, mainBeforeElement, 30, context.bestPursuit),
                                         context.elementRates, element), element);
    }
    addPursuit(damage * context.legacy.neutral / 100, GbfDamageElement::Neutral);
    addPursuit(elemental_damage::Apply(ElementalPursuit(context, mainBeforeElement, context.legacy.dark, 2),
                                      context.elementRates, GbfDamageElement::Dark), GbfDamageElement::Dark);
    addPursuit(elemental_damage::Apply(ElementalPursuit(context, mainBeforeElement, context.legacy.light, 3),
                                      context.elementRates, GbfDamageElement::Light), GbfDamageElement::Light);
    addPursuit(static_cast<std::int64_t>(damage*context.rework.pursuit),context.binding.main);
    auto total=Field<std::int64_t>(snapshot,464)+extraTotal+damage-main;
    const auto shieldedLoss = context.target == core_buffs::LocalPlayer()
        ? std::max<std::int64_t>(0, damage - legacy_sets::Shield(context.target)) + total : 0;
    const bool protectedHit = context.legacy.nullify ||
        (context.target == core_buffs::LocalPlayer() && legacy_sets::Ward(context.target, shieldedLoss));
    if (protectedHit) {
        final_hit::Put<std::int64_t>(snapshot,456,0);
        context.directRows.clear();
        context.binding.contributions.clear();
        total = 0;
    }
    if(protectedHit || !context.directRows.empty()) {
        context.directRewritten = true;
        auto* first=reinterpret_cast<const unsigned char*>(context.directRows.data());
        context.finalRecords={first,first+context.directRows.size()*36,first+context.directRows.size()*36};
        final_hit::Put(snapshot,472,&context.finalRecords);
        // C26FC0 caches S+472 at RBP-0x50. RBP is caller RSP+0x100
        // after the seven pushes and 0x390-byte frame allocation.
        // HP allocation and the opcode20 writer share that slot.
        const auto rowsSlot=reinterpret_cast<std::uintptr_t>(_AddressOfReturnAddress())+0xb8;
        // This native caller reads the slot after our return. An ordinary
        // memcpy store relative to the return address was optimized away.
        *reinterpret_cast<const Vector* volatile*>(rowsSlot)=&context.finalRecords;
    }
    final_hit::Put(snapshot,464,total);
    final_hit::Put(snapshot,832,total);
    return returned;
}

struct Key {
    void* target;
    std::vector<std::uint32_t> words;
    bool operator==(const Key& other) const { return target == other.target && words == other.words; }
};
struct KeyHash {
    std::size_t operator()(const Key& key) const {
        auto hash = reinterpret_cast<std::uintptr_t>(key.target);
        for (auto word : key.words) hash ^= static_cast<std::size_t>(word) + 0x9e3779b9u + (hash << 6) + (hash >> 2);
        return hash;
    }
};
SRWLOCK pendingLock = SRWLOCK_INIT;
std::unordered_map<Key, std::deque<NumberBinding>, KeyHash> pending;
struct DirectPending {
    void* target;
    std::uint64_t generation;
    NumberBinding binding;
};
std::unordered_map<std::string, std::deque<DirectPending>> directPending;
struct PendingLock {
    PendingLock() { AcquireSRWLockExclusive(&pendingLock); }
    ~PendingLock() { ReleaseSRWLockExclusive(&pendingLock); }
};
bool MakeKey(void* target, const Vector* vector, Key& key) {
    const auto size = Count(vector, 4);
    if (size < 13) return false;
    const auto count = Field<std::uint32_t>(vector->begin, 48);
    if (size != 13 + static_cast<std::size_t>(count) * 3) return false;
    key.target = target;
    const auto* words = reinterpret_cast<const std::uint32_t*>(vector->begin);
    key.words.assign(words, words + size);
    return true;
}
bool BusinessKey(const unsigned char* payload, std::size_t available, std::string& key) {
    if (available < 84) return false;
    const auto contributionEnd = 84 + static_cast<std::size_t>(payload[83]) * 17;
    if (available < contributionEnd + 3) return false;
    const auto length = contributionEnd + 14 + static_cast<std::size_t>(payload[contributionEnd + 2]) * 9;
    if (available < length) return false;
    // All native business fields, including state/map/flags/u64 tail. A
    // transport checksum (when present) is outside this canonical identity.
    key.assign(reinterpret_cast<const char*>(payload), length);
    return true;
}

std::intptr_t HandleEventNative(void* snapshot) {
    EventContext context{snapshot};
    context.generation = generation.load();
    Scope<EventContext> scope(activeEvent, &context);
    return event(snapshot);
}
std::intptr_t __fastcall HandleEvent(void* snapshot) {
    return HandleEventNative(snapshot);
}
bool CompanionPoison(void* target, void* snapshot) {
    if (Field<std::int64_t>(snapshot, 456) <= 0) return false;
    auto* source = final_hit::Source(snapshot);
    if (!monster_companion_native::IsCompanionAttack(source) || !monster_companion_native::HasPoisonCommand())
        return false;
    using namespace final_hit;
    if (Virtual<std::int64_t(__fastcall*)(void*)>(target, 0xbc0)(target) <= 0) return false;
    auto* attack = Virtual<void*(__fastcall*)(void*)>(source, 2536)(source);
    if (!attack) return false;
    const bool magical = Get<int>(attack, 300) == 1;
    const auto skill = Virtual<int(__fastcall*)(void*)>(source, 1504)(source);
    const auto power = Native<float(__fastcall*)(int, void*)>(magical ? 0x5d6caa0 : 0x5d6cba0)(skill, source);
    const auto attackRate = monster_companion_native::AttackModifiers(source, target, magical).attack;
    const auto budget = static_cast<int>(power * (100 + attackRate) * 0.0004f);
    equipment_status_effects::ApplyPoison(source, target, budget, magical);
    return true;
}
std::intptr_t __fastcall HandleTarget(void* target, void* snapshot) {
    auto* parent = activeEvent;
    EventContext context{snapshot, target};
    context.generation = activeEvent && activeEvent->snapshot == snapshot
        ? activeEvent->generation : generation.load();
    if (activeEvent && activeEvent->snapshot == snapshot) {
        context.binding = activeEvent->binding;
        context.elementShares=activeEvent->elementShares;
        context.mainElementFactor=activeEvent->mainElementFactor;
        context.echoRatio=activeEvent->echoRatio;
        context.attack=activeEvent->attack;context.described=activeEvent->described;
    }
    Scope<EventContext> scope(activeEvent, &context);
    const auto hadShield = flow_native::RelevantShield(target) && vow::Shielded(target);
    const bool outer = !parent || parent->target != target || parent->snapshot != snapshot;
    const bool local = outer && target == core_buffs::LocalPlayer();
    const auto shield = local ? legacy_sets::Shield(target) : 0;
    const auto before = local || (outer && legacy_sets::TrackKill(snapshot, target)) ? epic_jewelry::HP(target) : 0;
    const auto returned=targetEvent(target, snapshot);
    if (local) {
        const auto lost = before - epic_jewelry::HP(target);
        epic_jewelry::OnHealthLost(target, lost);
        epic_healer::AfterHit(target, final_hit::Source(snapshot), lost);
        legacy_sets::AfterIncoming(target, final_hit::Source(snapshot), lost, shield);
    } else if (outer) {
        epic_jewelry::OutgoingHit(final_hit::Source(snapshot), target, snapshot);
        epic_healer::Outgoing(final_hit::Source(snapshot), target, snapshot);
        legacy_sets::AfterOutgoing(target, snapshot, elemental_damage::Index(context.binding.main),
                                   before);
    }
    flow_native::AfterHit(target, hadShield);
    if (!context.companionPoison) context.companionPoison = CompanionPoison(target, snapshot);
    if (context.companionPoison && parent && parent->snapshot == snapshot && parent->target == target)
        parent->companionPoison = true;
    core_buffs::RunHit(context.proc);
    equipment_rework::Commit(context.rework);
    return returned;
}
std::intptr_t __fastcall HandleDirectTarget(void* target, void* snapshot) {
    auto* parent = activeEvent;
    EventContext context{snapshot, target};
    context.generation = activeEvent && activeEvent->snapshot == snapshot
        ? activeEvent->generation : generation.load();
    if (activeEvent && activeEvent->snapshot == snapshot) {
        context.binding = activeEvent->binding;
        context.elementShares=activeEvent->elementShares;
        context.mainElementFactor=activeEvent->mainElementFactor;
        context.attack=activeEvent->attack;context.described=activeEvent->described;
        context.echoRatio=activeEvent->echoRatio;
    }
    Scope<EventContext> scope(activeEvent, &context);
    struct RestoreRecords {
        EventContext& context;
        ~RestoreRecords(){
            if(context.directRewritten)final_hit::Put(context.snapshot,472,context.originalRecords);
        }
    } restore{context};
    const auto hadShield = flow_native::RelevantShield(target) && vow::Shielded(target);
    const bool outer = !parent || parent->target != target || parent->snapshot != snapshot;
    const bool local = outer && target == core_buffs::LocalPlayer();
    const auto shield = local ? legacy_sets::Shield(target) : 0;
    const auto before = local || (outer && legacy_sets::TrackKill(snapshot, target)) ? epic_jewelry::HP(target) : 0;
    const auto returned=directTargetEvent(target, snapshot);
    if (local) {
        const auto lost = before - epic_jewelry::HP(target);
        epic_jewelry::OnHealthLost(target, lost);
        epic_healer::AfterHit(target, final_hit::Source(snapshot), lost);
        legacy_sets::AfterIncoming(target, final_hit::Source(snapshot), lost, shield);
    } else if (outer) {
        epic_jewelry::OutgoingHit(final_hit::Source(snapshot), target, snapshot);
        epic_healer::Outgoing(final_hit::Source(snapshot), target, snapshot);
        legacy_sets::AfterOutgoing(target, snapshot, elemental_damage::Index(context.binding.main),
                                   before);
    }
    flow_native::AfterHit(target, hadShield);
    if (!context.companionPoison) context.companionPoison = CompanionPoison(target, snapshot);
    if (context.companionPoison && parent && parent->snapshot == snapshot && parent->target == target)
        parent->companionPoison = true;
    core_buffs::RunHit(context.proc);
    equipment_rework::Commit(context.rework);
    return returned;
}
void __fastcall BuildDirectResult(const void* description, unsigned char flag) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    if (caller != 0x5c280cc || !activeEvent || !activeEvent->target ||
        Field<void*>(description, 8) != activeEvent->target ||
        Field<void*>(description, 64) != Field<void*>(activeEvent->snapshot, 472) ||
        Field<void*>(description, 16) != Field<void*>(activeEvent->snapshot, 768)) {
        Scope<DirectWriterContext> scope(activeDirectWriter, nullptr);
        directResult(description, flag);
        return;
    }
    DirectWriterContext context{activeEvent->target, activeEvent->generation, activeEvent->binding};
    context.writer = Field<void*>(reinterpret_cast<const void*>(base + 0xe683c68), 0);
    if (Field<unsigned char>(activeEvent->snapshot, 436)&&!activeEvent->attack.destruction) context.binding.main = GbfDamageElement::Neutral;
    context.binding.contributions.resize(Count(Field<const Vector*>(description, 64), 36), GbfDamageElement::Unknown);
    Scope<DirectWriterContext> scope(activeDirectWriter, &context);
    directResult(description, flag);
}
std::uintptr_t __fastcall FinalizePacket(void* packet, void* writer) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    const auto returned = finalize(packet, writer);
    auto* context = activeDirectWriter;
    if (caller != 0x665f25b || !context || writer != context->writer ||
        packet != static_cast<unsigned char*>(writer) + 48 || Field<unsigned short>(packet, 1) != 20)
        return returned;
    const auto cursor = Field<std::uintptr_t>(writer, 0x100030);
    const auto start = reinterpret_cast<std::uintptr_t>(packet);
    const auto* payload = static_cast<const unsigned char*>(packet) + 3;
    if (cursor >= start + 87 && context->binding.contributions.size() <= 255 &&
        context->binding.contributions.size() == payload[83] &&
        BusinessKey(payload, cursor - start - 3, context->key)) {
        context->packet = packet;
        context->packetSize = cursor - start;
    }
    return returned;
}
std::int64_t __fastcall SendPacket(void* network, void* packet, int length,
                                  int peer, int sendFlag, int mode) {
    auto* context = activeDirectWriter;
    if (context && context->packet && !context->queued && packet == context->packet && length >= 0 &&
        static_cast<std::size_t>(length) == context->packetSize) {
        PendingLock lock;
        if (context->generation == generation.load()) {
            directPending[context->key].push_back({context->target, context->generation, context->binding});
            context->queued = true;
        }
    }
    // The native return is branch-specific (queue storage, transport or log
    // result). Do not reinterpret it as a universal success/failure boolean.
    return send(network, packet, length, peer, sendFlag, mode);
}
void __fastcall CalculateContributions(Vector* records, void* source, void* target) {
    if (!activeEvent || Field<const void*>(activeEvent->snapshot, 472) != records) {
        contribution(records, source, target);
        return;
    }
    ContributionContext context{records, &activeEvent->binding};
    Scope<ContributionContext> scope(activeContribution, &context);
    contribution(records, source, target);
    context.binding->contributions.resize(Count(records, 36), GbfDamageElement::Unknown);
    DescribeAttack(*activeEvent);
    if(activeEvent->attack.destruction) {
        const auto factor=DestructionFactor(*activeEvent,activeEvent->snapshot);
        for(std::size_t i=0;i<Count(records,36);++i) {
            auto& element=context.binding->contributions[i];
            if(element==GbfDamageElement::Destruction)continue;
            auto* row=const_cast<unsigned char*>(records->begin)+i*36;
            const auto value=Field<float>(row,8);
            if(value>0)final_hit::Put<float>(row,8,value*factor);
            element=GbfDamageElement::Destruction;
        }
    }
}
void* __fastcall CopyElements(void* attack, void* outputSet) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    auto* value = elements(attack, outputSet);
    if (activeContribution && caller == 0x5d59b74 && value && !Field<std::size_t>(value, 8)) {
        const auto index = Field<unsigned>(static_cast<const unsigned char*>(outputSet) - 8, 0);
        auto& entries = activeContribution->binding->contributions;
        if (index < Count(activeContribution->records, 36)) {
            if (entries.size() <= index) entries.resize(static_cast<std::size_t>(index) + 1, GbfDamageElement::Unknown);
            entries[index] = GbfDamageElement::Neutral;
        }
    }
    return value;
}
void __fastcall ElementKernel(float* damage, void* snapshot) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    alignas(16) unsigned char pierced[0x120];
    const auto applyPiercing=[&]() -> void* {
        auto& context=*activeEvent;
        auto* actor = context.attack.owner;
        const bool matchFireIce = epic_jewelry::MatchFireIce(actor) &&
            !monster_companion_native::IsCompanionAttack(final_hit::Source(context.snapshot));
        const bool soundBoost = actor && context.target && actor == core_buffs::LocalPlayer() &&
            epic_healer::SoundTarget(actor, context.target) &&
            !monster_companion_native::IsCompanionAttack(final_hit::Source(context.snapshot));
        const bool pierce = context.target && std::any_of(context.resistanceScale.begin(),
            context.resistanceScale.end(), [](double factor){return factor!=1.0;});
        const auto legacyStrength = context.target ? legacy_sets::ResistanceLoss(actor, context.target) : 0;
        if (!pierce && !matchFireIce && !soundBoost && !legacyStrength) return snapshot;
        std::memcpy(pierced,snapshot,sizeof pierced);
        if (pierce) {
            if (auto* stats = defensive_affixes::Stats(context.target)) {
                const auto resistance=final_hit::Native<int(__fastcall*)(void*, int)>(0x721fd10);
                for (int element=0;element<4;++element) {
                    const auto factor=context.resistanceScale[element];
                    if (factor==1.0) continue;
                    const auto ignored=std::max(0,resistance(stats,element))*(1-factor);
                    const auto offset=172+sizeof(int)*element;
                    final_hit::Put<int>(pierced,offset,Field<int>(pierced,offset)-static_cast<int>(std::lround(ignored)));
                }
            }
        }
        if (matchFireIce) {
            const int fire = epic_jewelry::Element(actor, 0), ice = epic_jewelry::Element(actor, 1);
            const auto offset = fire < ice ? 172 : 176;
            final_hit::Put(pierced, offset, Field<int>(pierced, offset) - std::abs(fire - ice));
        }
        if (soundBoost || legacyStrength) for (int element = 0; element < 4; ++element) {
            const auto offset = 172 + sizeof(int) * element;
            final_hit::Put(pierced, offset, Field<int>(pierced, offset) - (soundBoost ? 45 : 0) - legacyStrength);
        }
        return pierced;
    };
    auto* effective=snapshot;
    if (snapshot && activeContribution && caller == 0x5d59ce8) {
        DescribeAttack(*activeEvent);
        if(activeEvent->attack.destruction) {
            alignas(16) unsigned char elemental[0x120];
            final_hit::DestructionSnapshot(elemental,snapshot,activeEvent->attack.strength);
            const auto index=Field<unsigned>(damage,8);
            auto& entries=activeContribution->binding->contributions;
            if(entries.size()<=index)entries.resize(static_cast<std::size_t>(index)+1,GbfDamageElement::Unknown);
            entries[index]=GbfDamageElement::Destruction;
            kernel(damage,elemental);return;
        }
        const auto index = Field<unsigned>(damage, 8);
        auto& entries = activeContribution->binding->contributions;
        if (index < Count(activeContribution->records, 36)) {
            if (entries.size() <= index) entries.resize(static_cast<std::size_t>(index) + 1, GbfDamageElement::Unknown);
            effective=applyPiercing();
            entries[index] = SelectedElement(*damage, effective);
            kernel(damage,effective);
            return;
        }
    } else if (snapshot && activeEvent && (activeEvent->snapshot == snapshot
        ||(activeMathEvent==activeEvent&&caller==0x6630513))) {
        DescribeAttack(*activeEvent);
        if(activeEvent->attack.destruction) {
            alignas(16) unsigned char elemental[0x120];
            final_hit::DestructionSnapshot(elemental,snapshot,activeEvent->attack.strength);
            activeEvent->binding.main=GbfDamageElement::Destruction;
            kernel(damage,elemental);return;
        }
        effective=applyPiercing();
        activeEvent->binding.main = SelectedElement(*damage, effective);
        if (caller == 0x6630513 && monster_companion_native::active.unit) {
            const auto* control = Field<const void*>(snapshot, 584);
            const auto tagged = reinterpret_cast<std::uintptr_t>(Field<const void*>(snapshot, 592));
            const auto type = Field<unsigned char>(snapshot, 5);
            if (*damage > 0 && type <= 1 && control && Field<int>(control, 8) && tagged >= 48) {
                const auto mods = monster_companion_native::AttackModifiers(
                    reinterpret_cast<void*>(tagged - 48), activeEvent->target, type == 1);
                *damage *= (1.0f + mods.attack * 0.01f) * (1.0f + mods.actionDamage * 0.01f);
                if (mods.strength || std::any_of(std::begin(mods.extra), std::end(mods.extra),
                        [](int percent) { return percent != 0; })) {
                    // The element kernel reads through +0x11B. Leave the
                    // original snapshot intact for all following consumers.
                    alignas(16) unsigned char elemental[0x120];
                    std::memcpy(elemental, snapshot, sizeof elemental);
                    if (mods.element >= 0) {
                        const auto offset = 0xac + mods.element * sizeof(int);
                        const int difference = Field<int>(elemental, offset) - mods.strength;
                        std::memcpy(elemental + offset, &difference, sizeof difference);
                    }
                    const float preElement = *damage;
                    activeEvent->binding.main = SelectedElement(*damage, elemental);
                    kernel(damage, elemental);
                    RecordMainElement(*activeEvent,snapshot,preElement,*damage,elemental);
                    for (int element = 0; element < 5; ++element) {
                        if (!mods.extra[element]) continue;
                        float extra = preElement * (mods.extra[element] * 0.01f);
                        if (element < 4) {
                            // Native element order is fire, water, dark, light.
                            std::memset(elemental + 0x0a, 0, 4);
                            elemental[0x0a + element] = 1;
                            kernel(&extra, elemental);
                        }
                        *damage += extra;
                    }
                    return;
                }
            }
        }
    }
    const float before=*damage;
    kernel(damage, effective);
    if(snapshot&&activeEvent&&(activeEvent->snapshot==snapshot
        ||(activeMathEvent==activeEvent&&caller==0x6630513)))
        RecordMainElement(*activeEvent,snapshot,before,*damage,effective);
}
std::uint64_t __fastcall BuildResult(void* target, Vector* output, void* source,
    std::int64_t damage, std::int64_t hp, int x, int y, int z, int critical,
    const Vector* contributions) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    if (caller != 0x5ba8740 || !activeEvent || activeEvent->target != target)
        return result(target,output,source,damage,hp,x,y,z,critical,contributions);
    auto& context=*activeEvent;
    DescribeBuffs(context);
    // The raw bypass never enters the element kernel, and is explicitly neutral.
    if (Field<unsigned char>(context.snapshot, 436)&&!context.attack.destruction)
        context.binding.main=GbfDamageElement::Neutral;
    if(damage>0&&!context.rework.prepared)
        context.rework=equipment_rework::Prepare(context.attack.owner,final_hit::Source(context.snapshot),target,critical!=0,context.attack.kind);
    const auto active=context.attack.Active()||context.lightPursuit||context.bestPursuit>=0||context.outgoingBonus||context.damageReduction||context.affixes.Active()||context.rework.Active()||context.elementRates.Active()||context.vulnerability!=1.0||context.legacy.Active()||
        (target == core_buffs::LocalPlayer() && legacy_sets::MayWard(target));
    const auto original=damage;
    const auto destructionFactor=context.attack.destruction||context.attack.echo
        ?DestructionFactor(context,context.snapshot):1.0f;
    const auto echo=FinalEcho(context,original,destructionFactor);
    auto mainBeforeElement=damage;
    if(active)mainBeforeElement=ApplyBuffDamage(context,FinalMain(context,damage,destructionFactor),true);
    damage=elemental_damage::Apply(mainBeforeElement,context.elementRates,context.elementShares);
    const auto light=elemental_damage::Apply(ElementalPursuit(context,mainBeforeElement,context.lightPursuit,3),context.elementRates,GbfDamageElement::Light);
    hp-=damage-original;
    auto binding=context.binding;
    const auto count=Count(contributions,24);
    binding.contributions.resize(count,GbfDamageElement::Unknown);
    std::vector<std::array<unsigned char,24>> rows;
    if(active)rows.reserve(count+(echo>0)+(light>0));
    for(std::size_t i=0;active&&i<count;++i) {
        std::array<unsigned char,24> row;
        std::memcpy(row.data(),contributions->begin+i*24,24);
        auto value=Field<std::int64_t>(row.data(),0);
        auto& element=binding.contributions[i];
        if(context.attack.destruction)element=GbfDamageElement::Destruction;
        if(value>0)value*=context.attack.Multiplier();
        value=ApplyBuffDamage(context,value);
        value=elemental_damage::Apply(value,context.elementRates,element);
        final_hit::Put(row.data(),0,value);
        rows.push_back(row);
    }
    const auto addPursuit=[&](std::int64_t value,GbfDamageElement element) {
        if(value<=0) return;
        std::array<unsigned char,24> row{};
        final_hit::Put<std::int64_t>(row.data(),0,value);
        row[8]=static_cast<unsigned char>(critical!=0);
        rows.push_back(row);
        binding.contributions.push_back(element);
    };
    addPursuit(ApplyBuffDamage(context,echo),GbfDamageElement::Destruction);
    addPursuit(light,GbfDamageElement::Light);
    if (context.bestPursuit >= 0) {
        const auto element = PursuitElements[context.bestPursuit];
        addPursuit(elemental_damage::Apply(ElementalPursuit(context, mainBeforeElement, 30, context.bestPursuit),
                                         context.elementRates, element), element);
    }
    addPursuit(damage * context.legacy.neutral / 100, GbfDamageElement::Neutral);
    addPursuit(elemental_damage::Apply(ElementalPursuit(context, mainBeforeElement, context.legacy.dark, 2),
                                      context.elementRates, GbfDamageElement::Dark), GbfDamageElement::Dark);
    addPursuit(elemental_damage::Apply(ElementalPursuit(context, mainBeforeElement, context.legacy.light, 3),
                                      context.elementRates, GbfDamageElement::Light), GbfDamageElement::Light);
    addPursuit(static_cast<std::int64_t>(damage*context.rework.pursuit),context.binding.main);
    if (context.legacy.nullify || (target == core_buffs::LocalPlayer() &&
        legacy_sets::Ward(target, epic_jewelry::HP(target) - hp))) {
        hp = epic_jewelry::HP(target);
        damage = 0;
        rows.clear();
        binding.contributions.clear();
    }
    const auto* first=reinterpret_cast<const unsigned char*>(rows.data());
    Vector finalRows{first,first+rows.size()*24,first+rows.size()*24};
    const auto returned=result(target,output,source,damage,hp,x,y,z,critical,
        active?(rows.empty()?nullptr:&finalRows):contributions);
    if(damage>0)
        context.proc=core_buffs::PrepareHit(context.attack.owner,final_hit::Source(context.snapshot),
                                           target,context.attack.kind>=2);
    Key key;
    if (MakeKey(target, output, key)) {
        PendingLock lock;
        if (activeEvent->generation == generation.load())
            pending[std::move(key)].push_back(std::move(binding));
    }
    return returned;
}
void __fastcall ConsumeResult(void* target, int kind, const Vector* input,
                              std::int64_t a4, char a5) {
    NumberBinding binding;
    bool found = false;
    std::uint64_t matchedGeneration{};
    Key key;
    if (kind == 1 && MakeKey(target, input, key)) {
        PendingLock lock;
        const auto at = pending.find(key);
        if (at != pending.end()) {
            binding = std::move(at->second.front());
            at->second.pop_front();
            if (at->second.empty()) pending.erase(at);
            found = true;
            matchedGeneration = generation.load();
        }
    }
    const auto previousGeneration = activeHitGeneration;
    activeHitGeneration = matchedGeneration;
    struct RestoreGeneration {
        std::uint64_t previous;
        ~RestoreGeneration() { activeHitGeneration = previous; }
    } restore{previousGeneration};
    Scope<const NumberBinding> scope(activeHit, found ? &binding : nullptr);
    Scope<void> targetScope(activeHitTarget, target);
    consume(target, kind, input, a4, a5);
}
std::intptr_t ReadPacketNative(void* manager, int channel,
                                   const unsigned char* packet, unsigned size) {
    if (!packet || size < 87 || Field<unsigned short>(packet, 1) != 20)
        return packetReader(manager, channel, packet, size);
    DirectPending found{};
    bool matched = false;
    const auto* payload = packet + 3;
    const unsigned payloadSize = size - 3;
    {
        std::string key;
        if (BusinessKey(payload, payloadSize, key)) {
            PendingLock lock;
            const auto at = directPending.find(key);
            if (at != directPending.end()) {
                found = std::move(at->second.front());
                at->second.pop_front();
                if (at->second.empty()) directPending.erase(at);
                matched = found.generation == generation.load();
            }
        }
    }
    DirectReaderContext context{manager, payload, payloadSize, std::move(found.binding.contributions)};
    found.binding.contributions.clear();
    if (matched) context.binding = &found.binding;
    Scope<DirectReaderContext> packetScope(activeDirectReader, &context);
    Scope<const NumberBinding> hitScope(activeHit, matched ? &found.binding : nullptr);
    Scope<void> targetScope(activeHitTarget, matched ? found.target : nullptr);
    const auto previousGeneration = activeHitGeneration;
    activeHitGeneration = found.generation;
    struct Restore {
        std::uint64_t value;
        ~Restore() { activeHitGeneration = value; }
    } restore{previousGeneration};
    return packetReader(manager, channel, packet, size);
}
std::intptr_t __fastcall ReadPacket(void* manager,int channel,const unsigned char* packet,unsigned size) {
    return ReadPacketNative(manager,channel,packet,size);
}

void __fastcall AppendContribution(Vector* destination, const void* value) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - base;
    const auto* nativeReturnSlot = static_cast<const unsigned char*>(_AddressOfReturnAddress());
    auto* context = activeDirectReader;
    if (caller == 0x66444a7 && context && context->binding &&
        destination == reinterpret_cast<const Vector*>(nativeReturnSlot + 0xb78) &&
        value == nativeReturnSlot + 0x578 &&
        Field<const void*>(context->manager, 0x10a040) == context->payload &&
        Field<unsigned>(context->manager, 0x10a048) == context->size) {
        const auto current = Field<std::uintptr_t>(context->manager, 0x10a038);
        const auto start = reinterpret_cast<std::uintptr_t>(context->payload) + 84;
        const auto distance = current - start;
        const auto count = Field<unsigned char>(context->payload, 83);
        auto element = GbfDamageElement::Unknown;
        if (current >= start + 17 && distance % 17 == 0 && distance / 17 <= count) {
            const auto index = distance / 17 - 1;
            if (index < context->original.size()) element = context->original[index];
        }
        context->binding->contributions.push_back(element);
    }
    append(destination, value);
}
void ReleaseActorNative(void* actor) {
    destroyActor(actor);
}
void __fastcall ReleaseActor(void* actor) {
    equipment_rework::Release(actor);
    flow_native::Release(actor);
    hero_proof::Release(actor);
    if (epic_jewelry::state.owner == actor) epic_jewelry::Clear();
    if (epic_healer::play.owner == actor) epic_healer::play = {};
    if (supplements::field.owner == actor) supplements::field = {};
    if (legacy_sets::state.actor == actor) legacy_sets::state = {};
    equipment_status_effects::ReleaseActor(actor);
    ReleaseActorNative(actor);
}

} // namespace

const NumberBinding* CurrentHitBinding() {
    return activeHitGeneration == generation.load() ? activeHit : nullptr;
}
void* CurrentHitTarget() { return CurrentHitBinding() ? activeHitTarget : nullptr; }
void SetElementImage(std::uintptr_t value) { base = value; final_hit::image=value; }
void ClearElementEvents() {
    PendingLock lock;
    generation.fetch_add(1);
    pending.clear();
    directPending.clear();
    equipment_rework::Clear();
    flow_native::Release(nullptr);
    hero_proof::Clear();
    epic_jewelry::Clear();
    epic_healer::play = {};
    supplements::field = {};
    legacy_sets::state = {};
    legacy_sets::cubeActor = nullptr;
    legacy_sets::usedCube = false;
    equipment_status_effects::Clear();

}
const NativeHook* ElementHooks(std::size_t& count) {
    static const NativeHook hooks[] = {
        {0x665b5d0, reinterpret_cast<void*>(&HandleEvent), reinterpret_cast<void**>(&event)},
        {0x5ba83a0, reinterpret_cast<void*>(&HandleTarget), reinterpret_cast<void**>(&targetEvent)},
        {0x5d59760, reinterpret_cast<void*>(&CalculateContributions), reinterpret_cast<void**>(&contribution)},
        {0x74b2bb0, reinterpret_cast<void*>(&CopyElements), reinterpret_cast<void**>(&elements)},
        {0x6631390, reinterpret_cast<void*>(&ElementKernel), reinterpret_cast<void**>(&kernel)},
        {0x5ba6a90, reinterpret_cast<void*>(&BuildResult), reinterpret_cast<void**>(&result)},
        {0x5bb08f0, reinterpret_cast<void*>(&ConsumeResult), reinterpret_cast<void**>(&consume)},
        {0x5d54910, reinterpret_cast<void*>(&ReleaseActor), reinterpret_cast<void**>(&destroyActor)},
        {0x5c26fc0, reinterpret_cast<void*>(&HandleDirectTarget), reinterpret_cast<void**>(&directTargetEvent)},
        {0x5c356b0, reinterpret_cast<void*>(&BuildDirectResult), reinterpret_cast<void**>(&directResult)},
        {0x663ef80, reinterpret_cast<void*>(&ReadPacket), reinterpret_cast<void**>(&packetReader)},
        {0x665d120, reinterpret_cast<void*>(&AppendContribution), reinterpret_cast<void**>(&append)},
        {0x56b9770, reinterpret_cast<void*>(&FinalizePacket), reinterpret_cast<void**>(&finalize)},
        {0x707e700, reinterpret_cast<void*>(&SendPacket), reinterpret_cast<void**>(&send)},
        {0x5d7eaf0, reinterpret_cast<void*>(&FinalSecondary), reinterpret_cast<void**>(&secondary)},
        {0x5d61d10, reinterpret_cast<void*>(&CalculateMathDamage), reinterpret_cast<void**>(&mathDamage)},
        {0x5a5daa0, reinterpret_cast<void*>(&blood_sunset_skill::Collect), reinterpret_cast<void**>(&blood_sunset_skill::skillItems)},
        {0x5c36c10, reinterpret_cast<void*>(&blood_sunset_skill::SetHp), reinterpret_cast<void**>(&blood_sunset_skill::hpChange)},
        {0x5c3add0, reinterpret_cast<void*>(&resource_events::Commit), reinterpret_cast<void**>(&resource_events::commitHp)},
        {0x5ae2b90, reinterpret_cast<void*>(&item_events::Submit), reinterpret_cast<void**>(&item_events::request)},
        {0x5272030, reinterpret_cast<void*>(&item_events::Acknowledge), reinterpret_cast<void**>(&item_events::reply)},
        {0x4f99c70, reinterpret_cast<void*>(&status_actions::Recover), reinterpret_cast<void**>(&status_actions::recovery)},
        {0x5ed6f00, reinterpret_cast<void*>(&blood_sunset_skill::Maintain), reinterpret_cast<void**>(&blood_sunset_skill::maintenanceCost)},
        {0x5d62040, reinterpret_cast<void*>(&BuildDamageWithEquipment), reinterpret_cast<void**>(&blood_sunset_skill::damageBuild)},
        {0x5edc920, reinterpret_cast<void*>(&epic_jewelry::SkillMpCost), reinterpret_cast<void**>(&epic_jewelry::nativeSkillMp)},
        {0x5ac2740, reinterpret_cast<void*>(&epic_jewelry::StartConsumableCooldown), reinterpret_cast<void**>(&epic_jewelry::nativeConsumableCooldown)},
        {0x5c2b9e0, reinterpret_cast<void*>(&epic_jewelry::Begin), reinterpret_cast<void**>(&epic_jewelry::nativeBeginSkill)},
        {0x6c82a50, reinterpret_cast<void*>(&epic_jewelry::BehaviorSubject), reinterpret_cast<void**>(&epic_jewelry::nativeSubjectReader)},
        {0x5ecac80, reinterpret_cast<void*>(&epic_healer::SkillCooldown), reinterpret_cast<void**>(&epic_healer::nativeBaseCooldown)},
        {0x5ed1630, reinterpret_cast<void*>(&legacy_sets::SkillCosts), reinterpret_cast<void**>(&legacy_sets::nativeSkillMaterials)},
        {0x5d5ea80, reinterpret_cast<void*>(&blood_sunset_skill::Secondary), reinterpret_cast<void**>(&blood_sunset_skill::secondaryCritical)},
        {0x662ffd0, reinterpret_cast<void*>(&blood_sunset_skill::Critical), reinterpret_cast<void**>(&blood_sunset_skill::criticalCheck)},
        {0x39a66c0, reinterpret_cast<void*>(&equipment_conditions::ResourceCondition), reinterpret_cast<void**>(&equipment_conditions::nativeResourcePredicate)},
        {0x7222170, reinterpret_cast<void*>(&StrengthWithSpirit), reinterpret_cast<void**>(&strength)},
        {0x72216d0, reinterpret_cast<void*>(&IntelligenceWithSpirit), reinterpret_cast<void**>(&intelligence)},
        {0x55959b0, reinterpret_cast<void*>(&CoinLimitWithAffix), reinterpret_cast<void**>(&coinLimit)},
        {0x55953b0, reinterpret_cast<void*>(&CharacterCoinLimitWithAffix), reinterpret_cast<void**>(&characterCoinLimit)},
        {0x4f8eb70, reinterpret_cast<void*>(&equipment_status_effects::CaptureCondition), reinterpret_cast<void**>(&equipment_status_effects::condition)},
        {0x665aa60, reinterpret_cast<void*>(&equipment_status_effects::CaptureSend), reinterpret_cast<void**>(&equipment_status_effects::send)},
        {0x5d03380, reinterpret_cast<void*>(&equipment_status_effects::DispatchStatus), reinterpret_cast<void**>(&equipment_status_effects::dispatch)},
        {0x4f98f00, reinterpret_cast<void*>(&equipment_status_effects::StatusAction), reinterpret_cast<void**>(&equipment_status_effects::action)},
        {0x5c2c900, reinterpret_cast<void*>(&equipment_status_effects::ApplyStatus), reinterpret_cast<void**>(&equipment_status_effects::apply)},
        {0x5d58420, reinterpret_cast<void*>(&equipment_status_effects::FixedStatusDamage), reinterpret_cast<void**>(&equipment_status_effects::fixedDamage)},
    };
    count = std::size(hooks);
    return hooks;
}

} // namespace gbf_damagefont
