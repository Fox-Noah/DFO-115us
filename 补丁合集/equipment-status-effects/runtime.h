#pragma once
#include "data.h"
#include "../equipment-conditions/dragon_series.h"
#include "../equipment-conditions/flow_data.h"
#include "../equipment-conditions/epic_healer.h"
#include "../equipment-conditions/supplements.h"
#include "../tooltip90/final_hit_rules.h"
#include <windows.h>
#include <intrin.h>
#include <algorithm>
#include <array>
#include <deque>
#include <map>
#include <optional>
#include <tuple>
#include <vector>

namespace equipment_status_effects {
using namespace final_hit;

using Condition = void(__fastcall*)(void*,void*,unsigned,void*,std::uintptr_t);
using Send = std::int64_t(__fastcall*)(unsigned char,void*);
using Dispatch = std::int64_t(__fastcall*)(void*,void*);
using Action = std::uint64_t(__fastcall*)(void*);
using Apply = unsigned char(__fastcall*)(void*,void*);
using FixedDamage = std::int64_t(__fastcall*)(void*,int*,void*);

inline Condition condition{};
inline Send send{};
inline Dispatch dispatch{};
inline Action action{};
inline Apply apply{};
inline FixedDamage fixedDamage{};

struct Pending {
    int budget;
    bool magical;
    void* target;
    void* owner;
    bool setEffect;
};
using Key = std::tuple<void*,void*,unsigned,int>;
inline std::map<Key,std::deque<Pending>> pending;
inline SRWLOCK pendingLock = SRWLOCK_INIT;

struct ConditionScope {
    void* item;
    void* event;
    unsigned block;
    float percent;
    int mode;
    bool setEffect;
};
inline thread_local ConditionScope* activeCondition{};
inline thread_local Pending* activePending{};
inline thread_local bool applyingStatus{};

inline const equipment_status_data::AttackPowerStatus* Rule(void* item,unsigned block) {
    const auto id=Native<unsigned(__fastcall*)(void*)>(0x21b2820)(item);
    constexpr static equipment_status_data::AttackPowerStatus classics[]{
        {100300210,0,3}, {500100022,0,3}, {500110022,0,3}, {500120022,0,3},
        {500130022,0,3}, {500140022,0,3},
    };
    for(const auto& rule:classics)
        if(rule.item==id&&rule.block==block)return &rule;
    for(const auto& rule:equipment_status_data::AttackPowerStatuses)
        if(rule.item==id&&rule.block==block)return &rule;
    return nullptr;
}

struct Vector { float* begin; float* end; float* capacity; };

inline float SetStatusPercent(const Vector& values) {
    if (values.end - values.begin < 4 || values.begin[0] != 7.0f || values.begin[2] != 150.0f)
        return 0.0f;
    if (values.begin[3] == flow_data::DotMarker) return 4.0f;
    if (values.end - values.begin != 4 || values.begin[1] != 11.0f) return 0.0f;
    if (values.begin[3] == equipment_status_data::ScarletBloodSetBleedMarker)
        return equipment_status_data::ScarletBloodSetBleedPercent;
    if (values.begin[3] == dragon_native::WhitePercentMarker) return 4.0f;
    if (values.begin[3] == dragon_native::EpicWhitePercentMarker) return 6.0f;
    return 0.0f;
}

inline bool IsSetMode(int mode) {
    return Native<unsigned char(__fastcall*)(int)>(0x5a28dd0)(mode) != 0;
}

inline float SetStatusPercent(const void* definition, unsigned block) {
    // The native action selector at 144F90FC0 returns the first action vector
    // when the condition row has no random alternatives.
    struct Clause {
        const Vector* begin;
        const Vector* end;
    };
    const auto* row = Get<const unsigned char*>(definition, 832) + 80 * block;
    if (Get<const void*>(row, 48) != Get<const void*>(row, 56)) return 0.0f;
    const auto actions = Get<Clause>(row, 24);
    for (auto* effect = actions.begin; effect != actions.end; ++effect) {
        const auto percent = SetStatusPercent(*effect);
        if (percent > 0) return percent;
    }
    return 0.0f;
}

inline void __fastcall CaptureCondition(void* context,void* definition,unsigned block,
                                        void* event,std::uintptr_t sourceType) {
    struct TargetScope {
        void* previous;
        ~TargetScope() { dragon_native::conditionTarget = previous; }
    } scope{dragon_native::conditionTarget};
    dragon_native::conditionTarget = Get<int>(event, 0) == 1 ? Get<void*>(event, 8) : nullptr;
    if (Get<int>(event,0) != 1) {
        condition(context,definition,block,event,sourceType);
        return;
    }
    const auto mode = Get<int>(context,96);
    auto* item=Get<void*>(context,32);
    const auto* rule = mode == 0 && item ? Rule(item,block) : nullptr;
    const float setPercent = IsSetMode(mode) ? SetStatusPercent(definition, block) : 0.0f;
    if (!rule && setPercent == 0) {
        condition(context,definition,block,event,sourceType);
        return;
    }
    ConditionScope current{item, event, block,
                           setPercent ? setPercent : rule->percent, mode, setPercent != 0};
    auto* previous=activeCondition;
    activeCondition=&current;
    condition(context,definition,block,event,sourceType);
    activeCondition=previous;
}

inline std::int64_t __fastcall CaptureSend(unsigned char mode,void* actor) {
    if(activeCondition&&reinterpret_cast<std::uintptr_t>(_ReturnAddress())-image==0x4f8f308) {
        auto* source=Get<void*>(activeCondition->event,24);
        auto* attack=Virtual<void*(__fastcall*)(void*)>(source,2536)(source);
        const bool magical=Get<int>(attack,300)==1;
        const auto skill=Virtual<int(__fastcall*)(void*)>(source,1504)(source);
        const auto getter=Native<float(__fastcall*)(int,void*)>(magical?0x5d6caa0:0x5d6cba0);
        auto* target=Get<void*>(activeCondition->event,8);
        const bool setEffect = activeCondition->setEffect;
        Pending value{static_cast<int>(getter(skill,source)*activeCondition->percent/100.0f),
                      magical,target,actor,setEffect};
        AcquireSRWLockExclusive(&pendingLock);
        pending[{setEffect ? actor : activeCondition->item, target, activeCondition->block,
                 activeCondition->mode}].push_back(value);
        ReleaseSRWLockExclusive(&pendingLock);
    }
    return send(mode,actor);
}

inline std::optional<Pending> TakePending(const Key& key) {
    AcquireSRWLockExclusive(&pendingLock);
    const auto found = pending.find(key);
    std::optional<Pending> value;
    if (found != pending.end()) {
        value = found->second.front();
        found->second.pop_front();
        if (found->second.empty()) pending.erase(found);
    }
    ReleaseSRWLockExclusive(&pendingLock);
    return value;
}

inline std::int64_t __fastcall DispatchStatus(void* owner,void* record) {
    if (Get<int>(record,20) != 1) return dispatch(owner,record);
    const auto mode = Get<int>(record,16);
    const auto block = Get<unsigned>(record,0);
    void* identity;
    if (mode == 0) {
        identity = Get<void*>(record,104);
        if (!identity || !Rule(identity,block)) return dispatch(owner,record);
    } else if (IsSetMode(mode)) {
        const auto* definition = Native<void*(__fastcall*)(void*)>(0x5a69bf0)(record);
        if (!definition || SetStatusPercent(definition,block) == 0) return dispatch(owner,record);
        identity = Get<void*>(record,72);
    } else {
        return dispatch(owner,record);
    }
    auto value = TakePending({identity,Get<void*>(record,8),block,mode});
    auto* previous=activePending;
    activePending=value ? &*value : nullptr;
    const auto returned=dispatch(owner,record);
    activePending=previous;
    return returned;
}

inline std::uint64_t GemCommand(void* instance, Vector* original, int marker) {
    static const auto stun = dragon_native::StatusType(L"stun");
    static const auto slow = dragon_native::StatusType(L"slow");
    auto** begin = Get<void**>(instance, 72);
    auto** end = Get<void**>(instance, 80);
    const auto originalElapsed = Get<int>(instance, 52);
    Put<int>(instance, 44, 3000);
    std::uint64_t result{};
    for (auto** current = begin; current != end; ++current) {
        if (!*current) continue;
        const float rate = marker == dragon_native::GemCommandDuration ? 30.0f : 42.0f;
        float values[]{7.0f, static_cast<float>(slow), 150.0f, rate, rate};
        Vector slowRequest{values, values + 5, values + 5};
        auto* payload = dragon_native::ControlImmune(*current, stun) ? &slowRequest : original;
        Put(instance, 72, current);
        Put(instance, 80, current + 1);
        Put(instance, 104, payload);
        Put<int>(instance, 52, 0);
        result = action(instance);
    }
    Put(instance, 72, begin);
    Put(instance, 80, end);
    Put(instance, 104, original);
    Put(instance, 44, marker);
    Put(instance, 52, originalElapsed);
    return result;
}

inline std::uint64_t __fastcall StatusAction(void* instance) {
    auto* original=Get<Vector*>(instance,104);
    const int duration = Get<int>(instance, 44);
    if ((duration == dragon_native::GemCommandDuration || duration == dragon_native::GemCommandDuration + 1) &&
        original->end - original->begin >= 3 && original->begin[2] == 150.0f &&
        original->begin[1] == static_cast<float>(dragon_native::StatusType(L"stun")))
        return GemCommand(instance, original, duration);
    if(!activePending)return action(instance);
    if (activePending->setEffect && SetStatusPercent(*original) == 0) return action(instance);
    std::vector<float> values(original->begin,original->end);
    if (activePending->setEffect &&
        (values[3] == dragon_native::WhitePercentMarker || values[3] == dragon_native::EpicWhitePercentMarker)) {
        const auto status = dragon_native::ChooseDamageStatus(activePending->target);
        values[1] = static_cast<float>(status);
        if (status == dragon_native::DamageStatuses()[3]) values.insert(values.end(), {0.0f, 1.0f, 0.0f});
    }
    values[3]=static_cast<float>(activePending->budget);
    Vector current{values.data(),values.data()+values.size(),values.data()+values.size()};
    Put(instance,104,&current);
    const auto previous=applyingStatus;
    applyingStatus=true;
    const auto returned=action(instance);
    applyingStatus=previous;
    Put(instance,104,original);
    return returned;
}

inline unsigned char __fastcall ApplyStatus(void* target,void* request) {
    if(applyingStatus&&activePending->target==target)
        Put<unsigned char>(request,81,activePending->magical?0:1);
    const auto id = Get<int>(request, 8);
    auto* player = core_buffs::LocalPlayer();
    const bool harmful = id >= 0 && id < 19 && id != 12 && id != 13;
    const bool truth = harmful && player == target && epic_jewelry::Wearing(target, epic_jewelry::Necklace, epic_healer::TruthNecklace);
    const bool ivy = harmful && player && player != target && dragon_native::HasAppendage(player, supplements::IVY);
    const bool already = (truth || ivy) && dragon_native::HasStatus(target, id);
    const auto result = apply(target,request);
    if (truth && !already && dragon_native::HasStatus(target, id)) epic_healer::AfterStatus(target, request, id);
    if (ivy && !already && dragon_native::HasStatus(target, id)) supplements::NewAilment(target, request);
    return result;
}

inline void ApplyGearStatus(void* source, void* target, int type, int milliseconds,
                            bool damaging, int budget = 0, bool magical = false) {
    float status[]{7.0f, static_cast<float>(type), 150.0f, static_cast<float>(budget)};
    Vector values{status, status + (damaging ? 4 : 3), status + 4};
    void* targets[]{target};
    // 144F98F00 reads the current source, duration, target range and payload
    // through these instance fields and builds the native status request.
    alignas(16) std::array<unsigned char, 112> executor{};
    Put(executor.data(), 32, source);
    Put<int>(executor.data(), 44, milliseconds);
    Put(executor.data(), 72, targets + 0);
    Put(executor.data(), 80, targets + 1);
    Put(executor.data(), 104, &values);
    if (damaging) {
        Pending current{budget, magical, target, source, false};
        auto* previous = activePending;
        activePending = &current;
        StatusAction(executor.data());
        activePending = previous;
    } else action(executor.data());
}

inline void ApplyPoison(void* source, void* target, int budget, bool magical) {
    static const auto poison = dragon_native::StatusType(L"poison");
    ApplyGearStatus(source, target, poison, 5000, true, budget, magical);
}

inline double Vulnerability(void* hitTarget) {
    auto* target = ActiveObject(hitTarget);
    auto* owner = Native<void*(__fastcall*)()>(0x5efafb0)();
    if (!target || !owner || !Virtual<unsigned char(__fastcall*)(void*, void*)>(owner, 2680)(owner, target))
        return 1.0;
    constexpr int slots[]{12, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25};
    std::array<unsigned, 13> equipped{};
    for (std::size_t i = 0; i < equipped.size(); ++i) {
        auto* item = Virtual<void*(__fastcall*)(void*, int)>(owner, 0x1f08)(owner, slots[i]);
        if (item) equipped[i] = Native<unsigned(__fastcall*)(void*)>(0x21b2820)(item);
    }
    const auto hasStatus = Native<ActiveStatusQuery>(0x5c243b0);
    double multiplier = 1.0;
    for (const auto& rule : equipment_status_data::Vulnerabilities) {
        unsigned pieces = 0;
        for (const auto id : rule.members)
            if (id && std::find(equipped.begin(), equipped.end(), id) != equipped.end()) ++pieces;
        if (pieces < rule.minimum) continue;
        unsigned statuses = 0;
        for (int status = 0; status < 19; ++status)
            if (status != 12 && status != 13 && hasStatus(target, status)) ++statuses;
        multiplier *= 1.0 + std::min(statuses, rule.maximum) * rule.percent / 100.0;
    }
    return multiplier;
}

inline std::int64_t __fastcall FixedStatusDamage(void* target,int* amount,void* source) {
    *amount=static_cast<int>(*amount*Vulnerability(target));
    return fixedDamage(target,amount,source);
}

inline void ReleaseActor(void* actor) {
    AcquireSRWLockExclusive(&pendingLock);
    for(auto it=pending.begin();it!=pending.end();)
        if(std::get<1>(it->first)==actor || it->second.front().owner==actor)it=pending.erase(it);else ++it;
    ReleaseSRWLockExclusive(&pendingLock);
}

inline void Clear() {
    AcquireSRWLockExclusive(&pendingLock);
    pending.clear();
    ReleaseSRWLockExclusive(&pendingLock);
}
}
