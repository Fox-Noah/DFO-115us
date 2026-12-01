#pragma once
#include <algorithm>
#include <array>
#include <cmath>
#include <cstdint>
#include "data.h"
#include "../gbf-damagefont/gbf_damagefont.h"
#include "../monster-companions/runtime.h"
#include "../tooltip90/final_hit_rules.h"

// Rates apply to the current hit's attributed elemental component. This
// module never creates another attack, damage contribution, or visual effect.
namespace elemental_damage {
using Shares = std::array<double,4>; // fire, water, dark, light

struct Rates {
    std::array<double,4> multiplier{1.0,1.0,1.0,1.0};
    bool Active() const {
        return std::any_of(multiplier.begin(),multiplier.end(),[](double value){return value!=1.0;});
    }
};

inline int Index(GbfDamageElement element) {
    switch (element) {
    case GbfDamageElement::Fire: return 0;
    case GbfDamageElement::Water: return 1;
    case GbfDamageElement::Dark: return 2;
    case GbfDamageElement::Light: return 3;
    default: return -1;
    }
}

inline Rates ForHit(void* owner,void* source,void* target) {
    Rates rates;
    if(!owner||!source||!target||target==owner||
       owner!=final_hit::Native<void*(__fastcall*)()>(0x5efafb0)()||
       monster_companion_native::IsCompanionAttack(source))return rates;
    std::array<unsigned,13> equipped{};
    bool loaded=false;
    constexpr int slots[]{12,14,15,16,17,18,19,20,21,22,23,24,25};
    for(const auto& rule:elemental_damage_data::Rules) {
        if (rule.targetStatus >= 0 && !final_hit::HasStatus(target, rule.targetStatus)) continue;
        if(!loaded) {
            for(std::size_t i=0;i<equipped.size();++i) {
                auto* item=final_hit::Virtual<void*(__fastcall*)(void*,int)>(owner,0x1f08)(owner,slots[i]);
                if(item)equipped[i]=final_hit::Native<unsigned(__fastcall*)(void*)>(0x21b2820)(item);
            }
            loaded=true;
        }
        unsigned count=0;
        for(auto identity:rule.members)
            if(identity&&std::find(equipped.begin(),equipped.end(),identity)!=equipped.end())++count;
        if(count>=rule.minimum)rates.multiplier[rule.element]*=1.0+rule.percent/100.0;
    }
    return rates;
}

inline std::int64_t Apply(std::int64_t value,const Rates& rates,const Shares& shares) {
    if(value<=0||!rates.Active())return value;
    double bonus=0.0;
    for(unsigned i=0;i<4;++i)bonus+=shares[i]*(rates.multiplier[i]-1.0);
    if(bonus==0.0)return value;
    return value+static_cast<std::int64_t>(std::llround(static_cast<double>(value)*bonus));
}
inline std::int64_t Apply(std::int64_t value,const Rates& rates,GbfDamageElement element) {
    Shares shares{};
    const int index=Index(element);
    if(index>=0)shares[index]=1.0;
    return Apply(value,rates,shares);
}
} // namespace elemental_damage
