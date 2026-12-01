#pragma once
#include <algorithm>
#include <array>
#include <cstddef>
#include <cstdint>
#include <cstring>
#include <cwchar>
#include <regex>
#include <string>
#include <vector>
#include <MinHook.h>
#include "sp_anchor_data.h"

namespace sp_anchor_native {
inline std::uintptr_t image{};
using Skip=bool(__fastcall*)(void*,int,int,int);
inline Skip skipOriginal{};
using LegacyApply=void(__fastcall*)(void*,void*);
inline LegacyApply legacyOriginal{};
template<class T> inline T Read(const void* p,std::size_t offset) {
    T value;std::memcpy(&value,static_cast<const unsigned char*>(p)+offset,sizeof(value));return value;
}
template<class Fn> inline Fn Native(std::uintptr_t rva){return reinterpret_cast<Fn>(image+rva);}
template<class Fn> inline Fn Virtual(void* p,std::size_t offset){
    return reinterpret_cast<Fn>(Read<std::uintptr_t>(Read<void*>(p,0),offset));
}
inline const sp_anchor_data::Skill* Find(unsigned job,unsigned id) {
    const unsigned key=(job<<16)|id;
    const auto it=std::lower_bound(std::begin(sp_anchor_data::Skills),std::end(sp_anchor_data::Skills),key,
        [](const auto& r,unsigned k){return r.key<k;});
    return it!=std::end(sp_anchor_data::Skills)&&it->key==key?it:nullptr;
}
inline bool Matches(const sp_anchor_data::Skill& skill,int lo,int hi) {
    using namespace sp_anchor_data;
    lo=lo>0?lo:1;hi=hi>0?hi:115;
    for(const auto& s:Overrides)if(s.lo==lo&&s.hi==hi) {
        if(!(s.types&skill.type))return false;
        return skill.stage?(s.stages&(1U<<skill.stage))!=0:s.regular&&(s.costs&(1U<<skill.sp))!=0;
    }
    if(skill.stage){const int level=AwakeningLevels[skill.stage-1];return lo<=level&&level<=hi;}
    for(const auto& tier:Tiers)if(std::max(lo,tier.lo)<=std::min(hi,tier.hi)&&(tier.mask&(1U<<skill.sp)))return true;
    return false;
}
inline bool LegacyMatches(void* actor,int id,int lo,int hi) {
    lo=lo>0?lo:1;hi=hi>0?hi:115;
    auto* skill=Virtual<void*(__fastcall*)(void*,int,bool)>(actor,0x2048)(actor,id,true);
    if(!skill)return false;
    auto* definition=Native<void*(__fastcall*)(void*)>(0x0e54e40)(skill);
    int level{};Native<void(__fastcall*)(void*,int*)>(0x6e920a0)(static_cast<unsigned char*>(definition)+0xb8,&level);
    return level>=lo&&level<=hi;
}
inline bool MatchID(void* actor,unsigned job,int id,int lo,int hi) {
    if(lo==hi&&lo>=1101&&lo<=1103) {
        const auto* row=Find(job,static_cast<unsigned>(id));
        if(lo==1101)return row ? row->stage<=2 :
            LegacyMatches(actor,id,1,99)&&!(id>=481&&id<=486);
        if(lo==1102)return row&&row->stage==0&&MatchID(actor,job,id,1001,1004);
        return row&&(row->stage ? row->stage<=2 : MatchID(actor,job,id,1003,1003));
    }
    // 1000 + SP selects the actual next learning cost, including awakenings.
    if(lo>=1000&&hi>=lo&&hi<2000) {
        auto* skill=Virtual<void*(__fastcall*)(void*,int,bool)>(actor,0x2048)(actor,id,true);
        if(!skill)return false;
        auto* definition=Native<void*(__fastcall*)(void*)>(0x0e54e40)(skill);
        const auto* first=Read<const unsigned char*>(definition,0xc0);
        const auto* last=Read<const unsigned char*>(definition,0xc8);
        if(first==last)return false;
        const auto count=(last-first)/8;
        const auto learned=Native<int(__fastcall*)(void*,int)>(0x5ed23a0)(skill,0);
        const auto index=std::min<std::ptrdiff_t>(std::max(learned,0),count-1);
        int cost{};
        Native<void(__fastcall*)(const void*,int*)>(0x6e920a0)(first+8*index,&cost);
        return cost>=lo-1000&&cost<=hi-1000;
    }
    const auto* row=Find(job,static_cast<unsigned>(id));
    return row?Matches(*row,lo,hi):LegacyMatches(actor,id,lo,hi);
}
inline bool __fastcall SkipBySP(void* actor,int source,int lo,int hi) {
    const auto job=static_cast<unsigned>(Virtual<int(__fastcall*)(void*)>(actor,0x12e0)(actor));
    if(!MatchID(actor,job,source,lo,hi))return true;
    // Preserve the native source->linked learned-skill suppression rule.
    auto* head=Read<unsigned char*>(actor,0x10dd0);
    auto* node=Read<unsigned char*>(head,8);auto* hit=head;
    while(!Read<unsigned char>(node,0x19)) {
        if(Read<int>(node,0x1c)>=source){hit=node;node=Read<unsigned char*>(node,0);}
        else node=Read<unsigned char*>(node,0x10);
    }
    if(Read<unsigned char>(hit,0x19)||hit==head||source<Read<int>(hit,0x1c))return false;
    const auto linked=Read<int>(hit,0x20);
    auto* skill=Virtual<void*(__fastcall*)(void*,int,bool)>(actor,0x2048)(actor,linked,true);
    if(!skill||Native<int(__fastcall*)(void*,int)>(0x5ed23a0)(skill,0)<=0)return false;
    return MatchID(actor,job,linked,lo,hi);
}
inline void __fastcall ApplyLegacyBySP(void* self,void* actor) {
    const auto job=static_cast<unsigned>(Virtual<int(__fastcall*)(void*)>(actor,0x12e0)(actor));
    for(int lookupID=0;lookupID<512;++lookupID) {
        auto* skill=Virtual<void*(__fastcall*)(void*,int,bool)>(actor,0x2048)(actor,lookupID,true);
        if(!skill||Native<int(__fastcall*)(void*,int)>(0x5ed23a0)(skill,1)<=0)continue;
        auto* definition=Native<void*(__fastcall*)(void*)>(0x0e54e40)(skill);
        int staticID{};Native<void(__fastcall*)(void*,int*)>(0x6e920a0)(definition,&staticID);
        auto* info=static_cast<unsigned char*>(actor)+0x18748;
        int total{};bool special=false;
        if(Virtual<unsigned char(__fastcall*)(void*)>(actor,0x1c70)(actor)) {
            const auto grow=Virtual<int(__fastcall*)(void*)>(actor,0x12f0)(actor);
            auto* table=static_cast<unsigned char*>(self)+8;
            if(Native<bool(__fastcall*)(void*,int,int,int)>(0x77d9e80)(table,static_cast<int>(job),grow,staticID)) {
                const auto index=Native<int(__fastcall*)(void*,int,int,int)>(0x77d2f80)(table,static_cast<int>(job),grow,staticID);
                if(index>=9)continue;
                total=Read<int>(info+0x98+4LL*index,0);special=true;
            }
        }
        if(!special) {
            const auto* begin=Read<unsigned char*>(info,0xd8);const auto* end=Read<unsigned char*>(info,0xe0);
            for(auto* row=begin;row!=end;row+=20)
                if(MatchID(actor,job,staticID,Read<std::int16_t>(row,10),Read<std::int16_t>(row,12)))total+=Read<int>(row,16);
        }
        if(total>0)Native<void(__fastcall*)(void*,int)>(0x5c9f440)(skill,total);
    }
}
inline void Replace(std::wstring& value,const std::wstring& token,const std::wstring& with) {
    const auto at=value.find(token);if(at!=std::wstring::npos)value.replace(at,token.size(),with);
}
inline std::wstring Describe(int lo,int hi) {
    using namespace sp_anchor_data;
    lo=lo>0?lo:1;hi=hi>0?hi:115;
    for(std::size_t i=0;i<std::size(Overrides);++i)if(Overrides[i].lo==lo&&Overrides[i].hi==hi)return OverrideLabels[i];
    if(lo<=1&&hi>=100)return Label_all;
    unsigned mask{};int first{},last{},count{};
    for(const auto& t:Tiers)if(std::max(lo,t.lo)<=std::min(hi,t.hi))mask|=t.mask;
    for(int sp=1;sp<16;++sp)if(mask&(1U<<sp)){if(!count)first=sp;last=sp;++count;}
    if(!count)return {};
    std::wstring fees;
    for(int sp=1;sp<16;++sp)if(mask&(1U<<sp)){if(!fees.empty())fees+=L"／";fees+=std::to_wstring(sp);}
    std::wstring result=count==1?Label_single:count==last-first+1?Label_range:Label_set;
    Replace(result,L"{sp}",count==1?std::to_wstring(first):fees);Replace(result,L"{lo}",std::to_wstring(first));Replace(result,L"{hi}",std::to_wstring(last));
    std::wstring stages;
    for(std::size_t i=0;i<std::size(AwakeningLevels);++i)if(lo<=AwakeningLevels[i]&&AwakeningLevels[i]<=hi) {
        if(!stages.empty())stages+=L"、";stages+=AwakeningNames[i];
    }
    if(!stages.empty())result+=L"及"+stages+L"技能";
    return result;
}
inline std::wstring RewriteText(const wchar_t* text) {
    if(!text||!std::wcsstr(text,L"技能"))return {};
    static const std::wregex sequence(LR"(((?:(?:Lv\.?\s*)?[0-9]{1,3}\s*[、,，]\s*)+(?:Lv\.?\s*)?[0-9]{1,3})\s*级\s*((?:全部|所有|主动|被动|增益|的)*)\s*技能)");
    static const std::wregex number(L"[0-9]+");
    const std::wstring original(text);std::wstring input;std::size_t listPos{};
    for(std::wsregex_iterator i(original.begin(),original.end(),sequence),end;i!=end;++i) {
        const auto& m=*i;const auto values=m[1].str();std::vector<std::wstring> labels;bool stages=true;
        for(std::wsregex_iterator n(values.begin(),values.end(),number),last;n!=last;++n) {
            auto label=Describe(std::stoi((*n)[0]),std::stoi((*n)[0]));
            const auto kind=m[2].str();
            for(const auto* type:{L"主动",L"被动",L"增益"})if(kind.find(type)!=std::wstring::npos&&label.find(type)==std::wstring::npos) {
                Replace(label,L"非觉醒技能",std::wstring(L"非觉醒")+type+L"技能");break;
            }
            if(std::find(labels.begin(),labels.end(),label)==labels.end())labels.push_back(label);
            if(label.find(L"SP")!=std::wstring::npos||label.size()<2||label.substr(label.size()-2)!=L"技能")stages=false;
        }
        std::wstring label;
        for(const auto& part:labels){if(!label.empty())label+=L"、";label+=stages?part.substr(0,part.size()-2):part;}
        if(stages)label+=L"技能";
        input.append(original,listPos,static_cast<std::size_t>(m.position())-listPos);input+=label;
        listPos=static_cast<std::size_t>(m.position()+m.length());
    }
    input.append(original,listPos,std::wstring::npos);
    static const std::wregex pattern(LR"((?:Lv\.?\s*)?([0-9]{1,3})\s*(?:[~～—\-]\s*(?:Lv\.?\s*)?([0-9]{1,3})\s*)?级\s*((?:全部|所有|主动|被动|增益|的)*)\s*技能)");
    std::wstring result;std::size_t pos{};bool changed=input!=original;
    for(std::wsregex_iterator i(input.begin(),input.end(),pattern),end;i!=end;++i) {
        const auto& m=*i;const auto lo=std::stoi(m[1]);const auto hi=m[2].matched?std::stoi(m[2]):lo;
        auto label=Describe(lo,hi);if(label.empty())continue;
        const auto kind=m[3].str();
        for(const auto* type:{L"主动",L"被动",L"增益"})if(kind.find(type)!=std::wstring::npos&&label.find(type)==std::wstring::npos) {
            Replace(label,L"非觉醒技能",std::wstring(L"非觉醒")+type+L"技能");break;
        }
        result.append(input,pos,static_cast<std::size_t>(m.position())-pos);result+=label;
        pos=static_cast<std::size_t>(m.position()+m.length());changed=true;
    }
    if(!changed)return {};result.append(input,pos,std::wstring::npos);return result;
}
inline bool Patch(std::uintptr_t rva,const unsigned char* bytes,std::size_t size) {
    void* target=reinterpret_cast<void*>(image+rva);DWORD old{};
    if(!VirtualProtect(target,size,PAGE_EXECUTE_READWRITE,&old))return false;
    std::memcpy(target,bytes,size);FlushInstructionCache(GetCurrentProcess(),target,size);
    DWORD unused{};VirtualProtect(target,size,old,&unused);return true;
}
}
#include "epic_skill_channels.h"
#include "sp_anchor_apd.h"
#include "sp_anchor_conditions.h"
#include "sp_anchor_extra_selectors.h"
#include "sp_anchor_remain_selector.h"
#include "skill_source_condition.h"
#include "cooldown_skill_condition.h"
namespace sp_anchor_native {
inline bool Install(HMODULE executable) {
    image=reinterpret_cast<std::uintptr_t>(executable);
    constexpr unsigned char lower[]{0x41,0x8b,0x44,0x0f,0x0c};
    constexpr unsigned char upper[]{0x41,0x8b,0x44,0x0f,0x10};
    constexpr unsigned char entry[]{0x48,0x89,0x74,0x24,0x18,0x57,0x48,0x83,0xec,0x20,0x4c,0x8b,0x91,0xd0,0x0d,0x01,0x00};
    constexpr unsigned char legacyEntry[]{0x48,0x89,0x5c,0x24,0x08,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x83,0xec,0x30,0x4c,0x8b,0xf2,0x4c,0x8b,0xe9,0x45,0x33,0xe4,0x0f,0x1f,0x00};
    if(std::memcmp(reinterpret_cast<void*>(image+0x5a5db7b),lower,sizeof(lower))||
       std::memcmp(reinterpret_cast<void*>(image+0x5a5db85),upper,sizeof(upper))||
       std::memcmp(reinterpret_cast<void*>(image+0x5cf81c0),entry,sizeof(entry))||
       std::memcmp(reinterpret_cast<void*>(image+0x0b4c960),legacyEntry,sizeof(legacyEntry))||!apd::Guard()||!conditions::Guard()||
       !epic_skill_channels::Guard(image)||!extra::Guard()) {
        Tooltip90Log("sp_anchor_install","failed: native selector bytes");return false;
    }
    if(!remain::Prepare()) {
        Tooltip90Log("sp_anchor_install","failed: remaining cooldown selector bridge");return false;
    }
    struct Hook{std::uintptr_t rva;void* replace;void** original;};
    const Hook hooks[]{
        {0x5cf81c0,reinterpret_cast<void*>(&SkipBySP),reinterpret_cast<void**>(&skipOriginal)},
        {0x0b4c960,reinterpret_cast<void*>(&ApplyLegacyBySP),reinterpret_cast<void**>(&legacyOriginal)},
        {0x71f7ff0,reinterpret_cast<void*>(&apd::ExpandBySP),reinterpret_cast<void**>(&apd::expandOriginal)},
        {0x39f1080,reinterpret_cast<void*>(&apd::BonusBySP),reinterpret_cast<void**>(&apd::bonusOriginal)},
        {0x4f82520,reinterpret_cast<void*>(&conditions::CheckBySP),reinterpret_cast<void**>(&conditions::checkOriginal)},
        {0x4f88be0,reinterpret_cast<void*>(&skill_source::Evaluate),reinterpret_cast<void**>(&skill_source::original)},
        {0x4f83fc0,reinterpret_cast<void*>(&cooldown_skill::Evaluate),reinterpret_cast<void**>(&cooldown_skill::original)},
        {epic_skill_channels::FactoryRVA,reinterpret_cast<void*>(&epic_skill_channels::Create),reinterpret_cast<void**>(&epic_skill_channels::factoryOriginal)},
        {epic_skill_channels::ReadRVA,reinterpret_cast<void*>(&epic_skill_channels::ReadSerialized),reinterpret_cast<void**>(&epic_skill_channels::readOriginal)},
        {extra::AdvantageRVA,reinterpret_cast<void*>(&extra::AdvantageBySP),reinterpret_cast<void**>(&extra::advantageOriginal)},
        {remain::CompareRVA,remain::entry,reinterpret_cast<void**>(&remain::compareOriginal)},
    };
    unsigned made{},enabled{};
    for(const auto& h:hooks){if(MH_CreateHook(reinterpret_cast<void*>(image+h.rva),h.replace,h.original)!=MH_OK)break;++made;}
    if(made==std::size(hooks))for(const auto& h:hooks){if(MH_EnableHook(reinterpret_cast<void*>(image+h.rva))!=MH_OK)break;++enabled;}
    const auto remove=[&](){for(unsigned i=0;i<enabled;++i)MH_DisableHook(reinterpret_cast<void*>(image+hooks[i].rva));
        for(unsigned i=0;i<made;++i)MH_RemoveHook(reinterpret_cast<void*>(image+hooks[i].rva));
        if(!enabled)remain::Release();};
    if(enabled!=std::size(hooks)){remove();return false;}
    constexpr unsigned char broad[]{0x31,0xc0,0x90,0x90,0x90};
    if(!Patch(0x5a5db7b,broad,5)||!Patch(0x5a5db85,broad,5)) {
        Patch(0x5a5db7b,lower,5);Patch(0x5a5db85,upper,5);remove();return false;
    }
    Tooltip90Log("sp_anchor_install","ready: SP groups, native eligibility, APD ranges, equipment conditions, advantage, remaining cooldown and authored skill channels");return true;
}
}
