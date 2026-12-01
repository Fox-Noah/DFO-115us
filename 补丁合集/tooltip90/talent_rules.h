#pragma once
#include <algorithm>
#include <cstdint>
#include <cstring>
#include <MinHook.h>
#include <string_view>
#include "talent_curve_data.h"
#include "../core-buffs/runtime.h"

namespace talent_native {
using Damage=float(__fastcall*)(void*,void*);
using Growth=float(__fastcall*)(float,int,int);
inline Damage damageOriginal{};
inline Growth growthOriginal{};
inline std::uintptr_t image{};
inline thread_local const Curve* current{};
inline thread_local int sharedGrowthRank{};
inline const Curve* Find(unsigned job,unsigned id) {
    const auto key=(job<<16)|id;
    auto it=std::lower_bound(std::begin(Curves),std::end(Curves),key,[](const Curve& row,unsigned k){return row.key<k;});
    return it!=std::end(Curves)&&it->key==key?it:nullptr;
}
inline float Value(const Curve* curve,int rank) {
    if(rank<=0)return 0;
    return curve->values[std::min(static_cast<unsigned>(rank),curve->count)-1];
}
inline float PolicyGrowth(float base,int rank,int category) {
    return current?base*Value(current,rank):growthOriginal(base,rank,category);
}
inline float __fastcall Grow(float base,int rank,int category) {
    if(reinterpret_cast<std::uintptr_t>(_ReturnAddress())!=image+0x5ec8852)
        return growthOriginal(base,rank,category);
    return PolicyGrowth(base,sharedGrowthRank>0?sharedGrowthRank:rank,category);
}
inline bool AstraAttack(unsigned id, const void* query) {
    using core_buffs::Read;
    switch (id) {
    case 136: // Dragon Fang
    case 142: // Storm Breath
    case 146: // Sky Rush
    case 144: // First awakening
    case 156: // Second awakening
    case 304: // Third awakening
        return true;
    case 154: // Dragon Burst
    case 155: // Participation
        break;
    default:
        return false;
    }

    const auto length = Read<std::size_t>(query, 0x10);
    if (!length) {
        const int index = Read<int>(query, 0x20);
        return id == 154 ? index >= 2 && index <= 6 : index == 1 || index == 3;
    }
    const auto capacity = Read<std::size_t>(query, 0x18);
    const auto* data = capacity < 8 ? static_cast<const wchar_t*>(query)
                                    : Read<const wchar_t*>(query, 0);
    const std::wstring_view name(data, length);
    if (id == 154)
        return name == L"attack_unite" || name == L"attack_unite1" || name == L"attack_unite2" ||
               name == L"attack_vp1" || name == L"attack_vp2";
    return name == L"attack_jump" || name == L"finish_wing";
}

inline float __fastcall Calculate(void* skill,void* attack) {
    using namespace gbf_native;
    const auto previous=current;const auto previousRank=sharedGrowthRank;
    current=nullptr;sharedGrowthRank=0;
    float astraMultiplier = 1.0f;
    // Same Skill weak-owner contract as the existing final MP-cost hook.
    auto* control=Get<void*>(skill,224);auto* owner=Get<unsigned char*>(skill,232);
    if(control&&Get<int>(control,8)!=0&&owner){
        auto* actor=owner-48;
        const auto job=Virtual<int(__fastcall*)(void*)>(actor,0x12e0)(actor);
        const auto id=(Get<unsigned>(skill,240)^0x1f2a025c)-4;
        current=Find(static_cast<unsigned>(job),id);
        if (job == 12 && AstraAttack(id, attack))
            astraMultiplier = core_buffs::AstraDamageMultiplier(actor);
        // Female G-2/G-3 buy one form rank. Their investment growth belongs
        // to G-1; only their own equipment bonus is added on top. Native
        // slot 0 is the learned rank and slot 1 the effective rank.
        if(job==5&&(id==80||id==81)){
            auto* source=Virtual<void*(__fastcall*)(void*,int,bool)>(actor,0x2048)(actor,79,true);
            if(source){
                const auto level=reinterpret_cast<int(__fastcall*)(void*,int)>(image+0x5ed23a0);
                const auto sourceRank=level(source,1);
                const auto extra=std::max(0,level(skill,1)-level(skill,0));
                if(sourceRank>0){current=Find(5,79);sharedGrowthRank=sourceRank+extra;}
            }
        }
    }
    struct Restore{const Curve* previous;int rank;~Restore(){current=previous;sharedGrowthRank=rank;}} scope{previous,previousRank};
    return damageOriginal(skill,attack) * astraMultiplier;
}
struct Guard { std::uintptr_t rva; unsigned char bytes[16]; };
inline constexpr Guard Guards[]{
    {0x5ec8670,{0x48,0x8b,0xc4,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8d}},
    {0x76c8310,{0x0f,0x28,0xd0,0x85,0xd2,0x75,0x04,0x0f,0x57,0xc0,0xc3,0xf3,0x0f,0x10,0x05,0xd5}},
    {0x5ec8844,{0xf3,0x41,0x0f,0x10,0x87,0x68,0x15,0,0,0xe8,0xbe,0xfa,0x7f,0x01,0x44,0x0f}},
};
inline bool Install(HMODULE executable) {
    image=reinterpret_cast<std::uintptr_t>(executable);
    for(const auto& guard:Guards)if(std::memcmp(reinterpret_cast<void*>(image+guard.rva),guard.bytes,sizeof(guard.bytes))){
        Tooltip90Log("talent_install","failed: native consumer bytes");return false;
    }
    struct Hook{std::uintptr_t rva;void* replacement;void** original;};
    const Hook hooks[]{
        {0x5ec8670,reinterpret_cast<void*>(&Calculate),reinterpret_cast<void**>(&damageOriginal)},
        {0x76c8310,reinterpret_cast<void*>(&Grow),reinterpret_cast<void**>(&growthOriginal)},
    };
    unsigned created{},enabled{};
    for(const auto& h:hooks){if(MH_CreateHook(reinterpret_cast<void*>(image+h.rva),h.replacement,h.original)!=MH_OK)break;++created;}
    if(created==std::size(hooks))for(const auto& h:hooks){if(MH_EnableHook(reinterpret_cast<void*>(image+h.rva))!=MH_OK)break;++enabled;}
    if(enabled!=std::size(hooks)){
        for(unsigned i=0;i<enabled;++i)MH_DisableHook(reinterpret_cast<void*>(image+hooks[i].rva));
        for(unsigned i=0;i<created;++i)MH_RemoveHook(reinterpret_cast<void*>(image+hooks[i].rva));
        Tooltip90Log("talent_install","failed: own hooks rolled back");return false;
    }
    Tooltip90Log("talent_install","ready: compact per-skill damage curves");return true;
}
}
