#pragma once
#include <map>
#include <cstddef>
#include "custom_option_data.h"
#include "buff_swap_data.h"

namespace custom_growth {
inline const Option* FindBuffSwap(unsigned id) {
    const auto& options=buff_swap_growth::Options;
    auto found=std::lower_bound(options.begin(),options.end(),id,
        [](const Option& option,unsigned value){return option.id<value;});
    return found!=options.end()&&found->id==id?&*found:nullptr;
}
inline const Option* Find(unsigned id) {
    auto found=std::lower_bound(Options.begin(),Options.end(),id,
        [](const Option& option,unsigned value){return option.id<value;});
    return found!=Options.end()&&found->id==id?&*found:FindBuffSwap(id);
}

// Layout read directly by 14015CFC0, 14015D070 and 140157C10. The same
// release MSVC map/node layout is verified by the offline ABI fixture.
struct LevelTable {
    unsigned char reserved[552]{};
    std::map<unsigned,unsigned> levelToExperience;
    std::map<unsigned,unsigned> experienceToLevel;
    explicit LevelTable(unsigned maximum=static_cast<unsigned>(Thresholds.size())) {
        maximum=(std::min)(maximum,static_cast<unsigned>(Thresholds.size()));
        for(unsigned i=0;i<maximum;++i) {
            levelToExperience[i+1]=Thresholds[i];
            experienceToLevel[i+1==maximum?Thresholds[i]:Thresholds[i+1]-1]=i+1;
        }
    }
};
static_assert(offsetof(LevelTable,levelToExperience)==552);
static_assert(offsetof(LevelTable,experienceToLevel)==568);
struct FormatOwner {
    unsigned char reserved[72]{};
    LevelTable* table;
};
static_assert(offsetof(FormatOwner,table)==72);

using Header = std::uintptr_t(__fastcall*)(void*,void*,int);
using AggregateExperience = std::uint64_t(__fastcall*)(void*);
using Format = void*(__fastcall*)(void*,void*,int,int);
using Assign = void*(__fastcall*)(void*,const wchar_t*,std::size_t);
using Destroy = void(__fastcall*)(void*);
inline Header headerOriginal;
inline AggregateExperience experienceOriginal;
inline Format format;
inline Assign assign;
inline Destroy destroy;

inline bool OwnedRecord(void* record) {
    bool found=false;
    for(unsigned slot=0;slot<6;++slot) {
        const auto id=tooltip90::Field<std::uint16_t>(record,239+slot*2);
        if(id && !Find(id))return false;
        found|=id!=0;
    }
    return found;
}
inline std::uint64_t __fastcall Aggregate(void* record) {
    // The packed values are consumed only by our per-option heading. Keep
    // the modern unified attack/buff-growth consumer at its original zero.
    return OwnedRecord(record)?0:experienceOriginal(record);
}
inline std::uintptr_t Heading(void* output,void* record,int slot,bool enabled) {
    const auto result=headerOriginal(output,record,slot);
    if(!enabled || slot<0 || slot>=6)return result;
    const auto* option=Find(tooltip90::Field<std::uint16_t>(record,239+slot*2));
    if(!option)return result;
    const auto packed=tooltip90::Field<std::uint64_t>(record,252);
    unsigned progress=0;
    if((packed>>60)==0xa && tooltip90::Field<std::uint16_t>(record,247)
        && tooltip90::Field<std::uint16_t>(record,249)) {
        if(option->level<Thresholds.size()) {
            const auto width=Thresholds[option->level]-Thresholds[option->level-1];
            progress=static_cast<unsigned>((packed>>(slot*10))&1023)*width/1024;
        }
    } else if(slot<4) {
        progress=tooltip90::Field<std::uint16_t>(record,252+slot*2);
    }
    const auto experience=Thresholds[option->level-1]+progress;
    static LevelTable table;
    static LevelTable buffTable(15);
    FormatOwner owner{{},FindBuffSwap(option->id)?&buffTable:&table};
    struct NativeString {
        alignas(8) unsigned char data[32]{};
        ~NativeString(){destroy(data);}
    } text;
    format(&owner,text.data,static_cast<int>(experience),slot);
    const auto* value=tooltip90::Field<std::uint64_t>(text.data,24)<8
        ?reinterpret_cast<const wchar_t*>(text.data):tooltip90::Field<const wchar_t*>(text.data,0);
    std::wstring title(value,tooltip90::Field<std::size_t>(text.data,16));
    const auto dash=title.find_first_of(L"-－");
    if(dash==std::wstring::npos)return result;
    // Only the native numbered prefix is substituted. Level, EXP percentage
    // and their punctuation come from the original format function.
    std::size_t suffix=dash;
    while(suffix>0 && title[suffix-1]==L' ')--suffix;
    const auto id=tooltip90::Field<std::uint16_t>(record,239+slot*2);
    const auto name=FindBuffSwap(id)?buff_swap_growth::Names[option->family]:Names[option->family];
    title=std::wstring(name)+title.substr(suffix);
    // Keep the native level/EXP values and punctuation, but give the complete
    // parenthesized progress its own line before native color spans are made.
    const auto progressStart=title.find_first_of(L"(（",std::char_traits<wchar_t>::length(name));
    if(progressStart!=std::wstring::npos) {
        auto breakAt=progressStart;
        while(breakAt>0 && title[breakAt-1]==L' ')--breakAt;
        title.replace(breakAt,progressStart-breakAt,L"\n");
    }
    assign(output,title.c_str(),title.size());
    return result;
}
}
