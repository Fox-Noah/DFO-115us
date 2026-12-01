#pragma once

// Included after sp_anchor_native's shared identity/configuration helpers.
namespace sp_anchor_native::apd {
using Expand=void(__fastcall*)(void*,const void*,void*);
using BonusMatch=bool(__fastcall*)(void*,void*,const void*);
inline Expand expandOriginal{};
inline BonusMatch bonusOriginal{};

inline bool Universal(int lo,int hi) { return lo<=1&&hi>=100; }
inline bool ExpandType(int type) {
    return type==2||type==5||type==9||type==10||type==11||type==12;
}
inline unsigned char* Next(unsigned char* node) {
    auto* right=Read<unsigned char*>(node,0x10);
    if(!Read<unsigned char>(right,0x19)) {
        node=right;
        while(!Read<unsigned char>(Read<unsigned char*>(node,0),0x19))node=Read<unsigned char*>(node,0);
        return node;
    }
    auto* parent=Read<unsigned char*>(node,8);
    while(!Read<unsigned char>(parent,0x19)&&node==Read<unsigned char*>(parent,0x10)) {
        node=parent;parent=Read<unsigned char*>(parent,8);
    }
    return parent;
}

// 1470A4210 produces the same native 64-byte-element vector used by the
// original expansion. Its storage belongs to the executable's allocator.
struct ParameterVector {
    unsigned char* begin{};
    unsigned char* end{};
    unsigned char* capacity{};
    ~ParameterVector() {
        if(!begin)return;
        auto size=static_cast<std::size_t>(capacity-begin)&~std::size_t{0x3f};
        void* storage=begin;
        if(size>=0x1000) {
            size+=0x27;storage=Read<void*>(begin-8,0);
            if(reinterpret_cast<std::uintptr_t>(begin)-reinterpret_cast<std::uintptr_t>(storage)-8>0x1f)
                Native<void(__fastcall*)()>(0x8aaf304)();
        }
        Native<void(__fastcall*)(void*,std::size_t)>(0x6e9f3a0)(storage,size);
    }
};
inline void __fastcall ExpandBySP(void* output,const void* payload,void* context) {
    const int lo=Read<int>(context,0x19),hi=Read<int>(context,0x1d);
    if(!ExpandType(Read<int>(payload,0x38))||lo<=0||hi<=0||Universal(lo,hi)) {
        expandOriginal(output,payload,context);return;
    }
    int id{};
    Native<void(__fastcall*)(const void*,int*)>(0x6e920a0)(static_cast<const unsigned char*>(payload)+4,&id);
    if(id!=-1) { expandOriginal(output,payload,context);return; }

    const auto job=Read<unsigned>(context,0x4b);
    auto* head=Read<unsigned char*>(context,0x3b);
    for(auto* node=Read<unsigned char*>(head,0);!Read<unsigned char>(node,0x19);node=Next(node)) {
        const int skillID=Read<int>(node,0x1c);
        const auto* identity=Find(job,static_cast<unsigned>(skillID));
        const int level=Read<std::int16_t>(node,0x23);
        if(identity?!Matches(*identity,lo,hi):(level<lo||level>hi))continue;

        std::array<unsigned char,64> selected;
        std::memcpy(selected.data(),payload,selected.size());
        int encodedID=skillID;
        Native<void(__fastcall*)(int*,void*)>(0x6e922e0)(&encodedID,selected.data()+4);
        const auto check=static_cast<unsigned>(encodedID)+Read<unsigned>(selected.data(),4)+0xc4U;
        std::memcpy(selected.data()+8,&check,sizeof(check));
        ParameterVector parameters;
        Native<void(__fastcall*)(void*,const void*)>(0x70a4210)(&parameters,selected.data());
        for(auto* row=parameters.begin;row!=parameters.end;row+=64)
            Native<void(__fastcall*)(void*,const void*)>(0x54cc5a0)(output,row);
    }
}

inline bool Appointed(const void* option,unsigned job,int id) {
    const auto* end=Read<const unsigned char*>(option,0x20);
    for(auto* row=Read<const unsigned char*>(option,0x18);row!=end;row+=8)
        if(Read<unsigned>(row,0)==job&&Read<int>(row,4)==id)return true;
    return false;
}
inline bool __fastcall BonusBySP(void* self,void* skill,const void* option) {
    bool selected{};
    if(epic_skill_channels::HandleSBR(self,skill,option,bonusOriginal,selected))return selected;
    const int lo=Read<int>(option,8),hi=Read<int>(option,12);
    // Nonpositive high bounds retain their exact native semantics. 0/0 and
    // -1/-1 are the native universal rows, not SP selectors.
    if(!skill||hi<=0||Universal(lo,hi))return bonusOriginal(self,skill,option);
    auto* owner=Native<void*(__fastcall*)(void*)>(0x5f37660)(self);
    auto* actor=Native<void*(__fastcall*)(void*)>(0x50be2c0)(owner);
    if(!actor)return bonusOriginal(self,skill,option);
    auto* definition=Native<void*(__fastcall*)(void*)>(0x0e54e40)(skill);
    if(!definition)return bonusOriginal(self,skill,option);
    int id{};Native<void(__fastcall*)(void*,int*)>(0x6e920a0)(definition,&id);
    const auto job=static_cast<unsigned>(Virtual<int(__fastcall*)(void*)>(actor,0x12e0)(actor));
    const auto* identity=Find(job,static_cast<unsigned>(id));
    if(!identity)return bonusOriginal(self,skill,option);

    // Use the original's documented no-range branch on a private 80-byte row.
    // Its actor, learned-skill, definition, appoint-skill and type checks all
    // still run. Explicit appointments precede both range and type checks.
    std::array<unsigned char,80> eligibility;
    std::memcpy(eligibility.data(),option,eligibility.size());
    const int noRange=0;
    std::memcpy(eligibility.data()+8,&noRange,sizeof(noRange));
    std::memcpy(eligibility.data()+12,&noRange,sizeof(noRange));
    if(!bonusOriginal(self,skill,eligibility.data()))return false;
    return Appointed(option,job,id)||Matches(*identity,lo,hi);
}

inline bool Guard() {
    constexpr unsigned char expand[]{0x48,0x8b,0xc4,0x55,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8b,0xec,0x48,0x81,0xec,0x80,0,0,0,0x48,0xc7,0x45,0xa0,0xfe,0xff,0xff,0xff};
    constexpr unsigned char bonus[]{0x48,0x89,0x5c,0x24,0x08,0x48,0x89,0x6c,0x24,0x10,0x48,0x89,0x74,0x24,0x18,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x83,0xec,0x20};
    constexpr unsigned targets[]{0x71f8049,0x71f8254,0x71f8254,0x71f8049,0x71f8254,0x71f8254,0x71f8254,0x71f8049,0x71f8049,0x71f8049,0x71f8049};
    return !std::memcmp(reinterpret_cast<const void*>(image+0x71f7ff0),expand,sizeof(expand))&&
           !std::memcmp(reinterpret_cast<const void*>(image+0x39f1080),bonus,sizeof(bonus))&&
           !std::memcmp(reinterpret_cast<const void*>(image+0x71f8288),targets,sizeof(targets));
}
}
