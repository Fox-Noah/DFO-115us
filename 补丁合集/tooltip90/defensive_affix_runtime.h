#pragma once
#include <algorithm>
#include <cmath>
#include <cstdint>
#include "defensive_affix_data.h"
#include "final_hit_rules.h"
#include "guards.h"
#include "gbf_rules.h"

namespace defensive_affixes {
struct Hit {
    double outgoing{1.0};
    double incoming{1.0};
    std::int64_t flat{};
    bool Active() const { return outgoing!=1.0 || incoming!=1.0 || flat!=0; }
};

inline double Centered(double value, double maximum) {
    if(maximum<=0)return 0;
    return std::clamp(1.0-2.0*std::abs(value/maximum-.5),0.0,1.0);
}

inline int EmptySlots(void* actor) {
    if(!actor)return 0;
    // Same source and exclusions as CNEmptySkillSlotCount::Refresh143D7D7F0.
    // Damage reduction does not depend on temporary zero-bonus APD markers.
    auto* slots=final_hit::Virtual<void*(__fastcall*)(void*)>(actor,0x2310)(actor);
    if(!slots)return 0;
    const auto profession=final_hit::Native<unsigned char(__fastcall*)(void*,int)>(0x5cef090);
    const bool shortBar=profession(actor,9)||profession(actor,10);
    const auto empty=final_hit::Native<unsigned char(__fastcall*)(void*,int)>(0x5ef5180);
    int result{};
    for(int n=0;n<14;++n)
        if(!((n==6||n==13)&&shortBar)&&empty(slots,n)==1)++result;
    return result;
}

inline const Rule* RuleFor(unsigned id) {
    const auto it=std::lower_bound(Rules.begin(),Rules.end(),id,
        [](const Rule& rule,unsigned key){return rule.id<key;});
    return it==Rules.end()||it->id!=id ? nullptr : &*it;
}

inline void* Stats(void* actor) {
    return actor ? final_hit::Virtual<void*(__fastcall*)(void*,int)>(actor,0x12c8)(actor,3) : nullptr;
}

inline void* LocalPlayer() {
    return final_hit::Native<void*(__fastcall*)()>(0x5efafb0)();
}

inline int SpiritBonus(void* stats, Kind kind) {
    auto* actor=LocalPlayer();
    if(!actor || Stats(actor)!=stats)return 0;
    double percent=0;
    final_hit::ForEachEquippedOption(actor,[&](unsigned id) {
        const auto* rule=RuleFor(id);
        if(rule && rule->kind==kind)percent+=rule->value;
    });
    if(!percent)return 0;
    return static_cast<int>(final_hit::Native<int(__fastcall*)(void*)>(0x7221ad0)(stats)*percent/100.0);
}

inline int ExtraCoinLimit() {
    float value=0;
    final_hit::ForEachEquippedOption(LocalPlayer(),[&](unsigned id) {
        const auto* rule=RuleFor(id);
        if(rule && rule->kind==Kind::coin_limit)value=std::max(value,rule->value);
    });
    return static_cast<int>(value);
}

inline std::array<double,4> ResistanceMultipliers(void* actor) {
    std::array<double,4> scale{1,1,1,1};
    final_hit::ForEachEquippedOption(actor,[&](unsigned id) {
        const auto* rule=RuleFor(id);
        if(!rule || rule->kind<Kind::pierce_fire || rule->kind>Kind::pierce_light)return;
        const auto element=static_cast<unsigned>(rule->kind)-static_cast<unsigned>(Kind::pierce_fire);
        scale[element]*=1-rule->value/100.0;
    });
    return scale;
}

inline bool Attacking(void* actor) {
    if(final_hit::BasicState(actor))return true;
    using StateId = int(__fastcall*)(const void*);
    using InState = unsigned char(__fastcall*)(void*,int);
    static const auto skill=[] {
        const std::wstring name=L"skill";
        return final_hit::Native<StateId>(0x7181340)(&name);
    }();
    return skill>=0 && final_hit::Native<InState>(0x4f93970)(actor,skill);
}

inline void DescribeOutgoing(Hit& hit, void* actor) {
    double mpWeight=-1;
    final_hit::ForEachEquippedOption(actor,[&](unsigned id) {
        const auto it=std::lower_bound(Rules.begin(),Rules.end(),id,
            [](const Rule& rule,unsigned key){return rule.id<key;});
        if(it==Rules.end()||it->id!=id)return;
        if(it->kind==Kind::universal)hit.outgoing*=1+it->value/100.0;
        if(it->kind==Kind::balanced_damage) {
            if(mpWeight<0) {
                using Read = int(__fastcall*)(void*);
                mpWeight=Centered(final_hit::Native<Read>(0x5c1aac0)(actor),
                                  final_hit::Native<Read>(0x5c1ab30)(actor));
            }
            hit.outgoing*=1+it->value*mpWeight/100.0;
        }
    });
}

inline void DescribeIncoming(Hit& hit, void* actor) {
    double hpWeight=-1;
    float emptyGuard=0, armorGuard=0;
    final_hit::ForEachEquippedOption(actor,[&](unsigned id) {
        const auto it=std::lower_bound(Rules.begin(),Rules.end(),id,
            [](const Rule& rule,unsigned key){return rule.id<key;});
        if(it==Rules.end()||it->id!=id)return;
        switch(it->kind) {
        case Kind::empty_guard:
            emptyGuard=std::max(emptyGuard,it->value);
            break;
        case Kind::armor_guard:
            armorGuard=std::max(armorGuard,it->value);
            break;
        case Kind::balanced_guard:
            if(hpWeight<0) {
                using Read = std::int64_t(__fastcall*)(void*);
                hpWeight=Centered(static_cast<double>(final_hit::Virtual<Read>(actor,0xbc0)(actor)),
                                  static_cast<double>(final_hit::Virtual<Read>(actor,0xbc8)(actor)));
            }
            hit.incoming*=1-it->value*hpWeight/100.0;
            break;
        case Kind::universal:
            hit.incoming*=1-it->value/100.0;
            break;
        case Kind::attack_guard:
            if(Attacking(actor))hit.incoming*=1-it->value/100.0;
            break;
        case Kind::flat_guard:
            hit.flat+=static_cast<std::int64_t>(it->value);
            break;
        default:
            break;
        }
    });
    if(emptyGuard)hit.incoming*=1-emptyGuard*EmptySlots(actor)/100.0;
    if(armorGuard)hit.incoming*=1-armorGuard/100.0;
}
}
