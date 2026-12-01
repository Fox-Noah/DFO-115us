#pragma once
#include <cstddef>

// Included after sp_anchor_native's shared SP identity and selector helpers.
namespace sp_anchor_native::conditions {
using CheckSkillLevel=bool(__fastcall*)(void*,void*,void*);
inline CheckSkillLevel checkOriginal{};

inline bool SelectRange(const sp_anchor_data::Skill& skill,long long lo,long long hi) {
    if(lo>hi||hi<1||lo>115)return false;
    return Matches(skill,static_cast<int>(std::max(1LL,lo)),static_cast<int>(std::min(115LL,hi)));
}
inline bool CompareBySP(const sp_anchor_data::Skill& skill,int operation,int threshold) {
    // 1401C1110's seven native integer comparison opcodes. Equality keeps
    // exact selector overrides, including awakening stages and the 48 case.
    switch(operation) {
    case 1000:return SelectRange(skill,threshold,threshold);
    case 1001:return SelectRange(skill,static_cast<long long>(threshold)+1,115);
    case 1002:return SelectRange(skill,1,static_cast<long long>(threshold)-1);
    case 1003:return SelectRange(skill,threshold,115);
    case 1004:return SelectRange(skill,1,threshold);
    case 1005:return !SelectRange(skill,threshold,threshold);
    case 1006:return true;
    default:return false;
    }
}

inline bool __fastcall CheckBySP(void* self,void* arguments,void* event) {
    // Opcode 0x5D's input is a pointer to its native int vector. Each record
    // after the opcode contains job, comparison, required level, extra flag.
    const auto* values=Read<const void*>(arguments,0);
    const auto* begin=Read<const int*>(values,0);
    const auto* end=Read<const int*>(values,8);
    const auto count=end-begin;
    if(count<1)return false;
    auto* control=Read<void*>(self,0x30);
    if(!control||Read<int>(control,8)==0)return false;
    auto* reference=Read<unsigned char*>(self,0x38);
    auto* owner=reference?reference-0x30:nullptr;
    if(!owner)return false;
    auto* actor=Native<void*(__fastcall*)(void*)>(0x50be2c0)(owner);
    if(!actor)return false;

    int usedID=-1;
    if(Read<int>(event,0)==7) {
        const auto* eventValues=Read<const void*>(event,0x28);
        if(eventValues) {
            const auto* eventBegin=Read<const int*>(eventValues,0);
            const auto* eventEnd=Read<const int*>(eventValues,8);
            if(eventEnd-eventBegin>=2)usedID=eventBegin[0];
        }
    } else usedID=Native<int(__fastcall*)(void*)>(0x5c16d70)(actor);

    const auto job=static_cast<unsigned>(Virtual<int(__fastcall*)(void*)>(owner,0x12e0)(owner));
    const auto records=(count-1)/4;
    for(std::ptrdiff_t i=0;i<records;++i) {
        const auto* row=begin+1+i*4;
        if(row[0]!=0x11&&static_cast<unsigned>(row[0])!=job)continue;
        auto* skill=Virtual<void*(__fastcall*)(void*,int,bool)>(actor,0x2048)(actor,usedID,true);
        if(!skill)continue;
        auto* definition=Native<void*(__fastcall*)(void*)>(0x0e54e40)(skill);
        int required{};
        Native<void(__fastcall*)(void*,int*)>(0x6e920a0)(static_cast<unsigned char*>(definition)+0xb8,&required);
        if(required==0)continue;
        int id{};
        Native<void(__fastcall*)(void*,int*)>(0x6e920a0)(definition,&id);
        const auto* identity=Find(job,static_cast<unsigned>(id));
        const bool match=identity?CompareBySP(*identity,row[1],row[2]):
            Native<bool(__fastcall*)(int,int,int)>(0x01c1110)(required,row[1],row[2]);
        if(!match)continue;
        // This is the original post-match exclusion, not a skill level test.
        if(row[3]==1&&Native<bool(__fastcall*)(void*)>(0x5ee07f0)(skill))return false;
        return true;
    }
    return false;
}

inline bool Guard() {
    constexpr unsigned char entry[]{
        0x48,0x89,0x5c,0x24,0x08,0x48,0x89,0x54,0x24,0x10,
        0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,
        0x48,0x83,0xec,0x30,0x48,0x8b,0x02,0x49,0x8b,0xd8,0x48,0x8b,0xf2};
    constexpr unsigned char requiredRead[]{
        0x48,0x8b,0xc8,0xe8,0xa0,0x27,0xed,0xfb,0x48,0x8d,0x54,0x24,0x20,
        0x48,0x8b,0xf0,0x48,0x8d,0x88,0xb8,0,0,0,0xe8,0xec,0xf9,0xf0,0x01};
    constexpr unsigned char compare[]{0x81,0xc2,0x18,0xfc,0xff,0xff,0x83,0xfa,0x06};
    // The required-level read anchors this specific predicate rather than any
    // similarly named learned-level, appendage-level or event callback.
    return !std::memcmp(reinterpret_cast<const void*>(image+0x4f82520),entry,sizeof(entry))&&
           !std::memcmp(reinterpret_cast<const void*>(image+0x4f82698),requiredRead,sizeof(requiredRead))&&
           !std::memcmp(reinterpret_cast<const void*>(image+0x01c1110),compare,sizeof(compare));
}
}
