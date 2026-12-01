#pragma once

// Included after the shared native skill accessors. Skill index -2 denotes
// any skill source; ordinary explicit job/index pairs stay native.
namespace sp_anchor_native::skill_source {
using Predicate=bool(__fastcall*)(void*,void*,void*);
inline Predicate original{};

inline bool __fastcall Evaluate(void* self,void* arguments,void* event) {
    auto* values=Read<void*>(arguments,0);
    const auto* begin=Read<const int*>(values,0);
    const auto* end=Read<const int*>(values,8);
    auto* control=Read<void*>(self,0x30);
    auto* reference=Read<unsigned char*>(self,0x38);
    if(!control||!Read<int>(control,8)||!reference)return false;
    auto* actor=reference-0x30;
    const auto job=Virtual<int(__fastcall*)(void*)>(actor,0x12e0)(actor);
    bool anySkill=false;
    for(auto* row=begin+1;row+1<end;row+=2)
        if(row[1]==-2&&(row[0]==-1||row[0]==17||row[0]==job))anySkill=true;
    if(!anySkill)return original(self,arguments,event);

    auto* attack=Read<void*>(event,0x38);
    if(!attack)attack=Read<void*>(event,0x18);
    int id;
    if(attack&&(Read<unsigned char>(attack,348)&0x21)==0x21) {
        const auto source=Virtual<unsigned(__fastcall*)(void*)>(attack,0x5e0)(attack);
        if(source==Native<unsigned(__fastcall*)()>(0x02b4780)()||
           source==Native<unsigned(__fastcall*)()>(0x018e630)())return false;
        id=Native<int(__fastcall*)(unsigned)>(0x5f736a0)(source);
    } else id=Native<int(__fastcall*)(void*)>(0x5c16d70)(actor);
    if(id<1||id>511||(id>=481&&id<=486))return false;
    auto* skill=Virtual<void*(__fastcall*)(void*,int,bool)>(actor,0x2048)(actor,id,true);
    return skill!=nullptr;
}
}
