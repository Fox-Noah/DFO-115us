#pragma once

// Included after the shared native skill accessors. The fourth condition
// parameter -1 requests all active skills instead of the native shortcut bar.
namespace sp_anchor_native::cooldown_skill {
using Predicate=char(__fastcall*)(void*,void*);
inline Predicate original{};

inline int Count(void* actor) {
    const auto now=Native<unsigned(__fastcall*)(void*)>(0x6e9f840)(static_cast<unsigned char*>(actor)+0x138);
    struct Cache { void* actor{}; unsigned time{}; int count{}; };
    static thread_local Cache cache;
    if(cache.actor==actor&&cache.time==now)return cache.count;
    bool seen[512]{};
    int count=0;
    for(int lookup=1;lookup<512;++lookup) {
        if(lookup>=481&&lookup<=486)continue;
        auto* skill=Virtual<void*(__fastcall*)(void*,int,bool)>(actor,0x2048)(actor,lookup,true);
        if(!skill)continue;
        auto* definition=Native<void*(__fastcall*)(void*)>(0x0e54e40)(skill);
        int id{},type{};
        Native<void(__fastcall*)(const void*,int*)>(0x6e920a0)(definition,&id);
        Native<void(__fastcall*)(const void*,int*)>(0x6e920a0)(static_cast<unsigned char*>(definition)+0x168,&type);
        if(type!=0||id<1||id>=512||seen[id]||(id>=481&&id<=486))continue;
        seen[id]=true;
        auto* data=Native<unsigned char*(__fastcall*)(void*)>(0x5edc310)(skill);
        if(!data)continue;
        int primary{},secondary{};
        Native<void(__fastcall*)(const void*,int*)>(0x6e920a0)(data+992,&primary);
        Native<void(__fastcall*)(const void*,int*)>(0x6e920a0)(data+1000,&secondary);
        const bool alternate=Native<bool(__fastcall*)(void*)>(0x5edf380)(skill)&&(primary||secondary);
        if(Native<int(__fastcall*)(void*,unsigned char)>(0x5ecb6b0)(skill,alternate)>0)++count;
    }
    cache={actor,now,count};
    return count;
}

inline char __fastcall Evaluate(void* self,void* arguments) {
    auto* values=Read<void*>(arguments,0);
    const auto* begin=Read<const int*>(values,0);
    const auto* end=Read<const int*>(values,8);
    if(end-begin<4||begin[3]!=-1)return original(self,arguments);
    auto* control=Read<void*>(self,0x30);
    auto* reference=Read<unsigned char*>(self,0x38);
    if(!control||!Read<int>(control,8)||!reference)return 0;
    auto* actor=reference-0x30;
    return Native<bool(__fastcall*)(int,int,int)>(0x01c1110)(Count(actor),begin[1],begin[2]);
}
}
