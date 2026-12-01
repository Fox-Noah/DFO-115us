#pragma once
#include <algorithm>
#include <array>
#include <cstdint>
#include <cstring>
#include <string>
#include "final_hit_data.h"

namespace final_hit {
inline std::uintptr_t image{};
template<class T>T Get(const void* p,std::size_t n) {
    T value{};std::memcpy(&value,static_cast<const unsigned char*>(p)+n,sizeof value);return value;
}
template<class T>void Put(void* p,std::size_t n,T value) {
    std::memcpy(static_cast<unsigned char*>(p)+n,&value,sizeof value);
}
template<class F>F Native(std::uintptr_t rva){return reinterpret_cast<F>(image+rva);}
template<class F>F Virtual(void* p,std::size_t offset){return Get<F>(Get<void*>(p,0),offset);}
using ActiveStatusQuery = unsigned char(__fastcall*)(void*, int);

inline void* ActiveObject(void* object) {
    return Native<void*(__fastcall*)(void*)>(0x50be260)(object);
}

inline bool HasStatus(void* object, int status) {
    auto* actor = ActiveObject(object);
    return actor && Native<ActiveStatusQuery>(0x5c243b0)(actor, status) != 0;
}
inline void* Source(const void* snapshot) {
    auto* control=Get<void*>(snapshot,584);
    const auto pointer=Get<std::uintptr_t>(snapshot,592);
    if(!control||!Get<int>(control,8)||!pointer)return nullptr;
    return reinterpret_cast<void*>(pointer-48);
}
inline void* Character(void* source) {
    if(!source)return nullptr;
    // D62040 gets the attack's character through the source's +1984 owner slot.
    const auto cast=Native<void*(__fastcall*)(void*)>(0x50be2c0);
    if(auto* actor=cast(Virtual<void*(__fastcall*)(void*)>(source,1984)(source)))return actor;
    return cast(source);
}
inline bool BasicState(void* actor) {
    static const auto states=[] {
        std::array<int,3> result{};
        const wchar_t* names[]{L"attack",L"jump attack",L"dash attack"};
        for(unsigned i=0;i<3;++i) {
            std::wstring name=names[i];
            result[i]=Native<int(__fastcall*)(const void*)>(0x7181340)(&name);
        }
        return result;
    }();
    for(int state:states)
        if(Native<unsigned char(__fastcall*)(void*,int)>(0x4f93970)(actor,state))return true;
    return false;
}
inline bool BasicProjectile(void* source) {
    // The passive-object template getter occupies vtable +0x100. Match the
    // implementation before reading its template from an active object.
    using IndexFn = unsigned(__fastcall*)(void*);
    const auto index = Virtual<IndexFn>(source,0x100);
    if(index!=Native<IndexFn>(0x5ba4b20))return false;
    const auto id=index(source);
    return (id>=22001&&id<=22015) || (id>=22018&&id<=22020)
        || (id>=22296&&id<=22297)
        || (id>=109136876&&id<=109136890)
        || (id>=300013&&id<=300027);
}
struct Effects {
    int unique[4]{};
};
template<class Fn> void ForEachEquippedOption(void* actor, Fn visit) {
    if(!actor)return;
    constexpr int slots[]{12,14,15,16,17,18,19,20,21,22,23,24,25};
    for(int slot:slots) {
        auto* item=Virtual<void*(__fastcall*)(void*,int)>(actor,0x1f08)(actor,slot);
        if(!item)continue;
        auto* record=Virtual<void*(__fastcall*)(void*)>(item,1080)(item);
        if(!record)continue;
        for(int index=0;index<6;++index) {
            const auto id=Native<unsigned(__fastcall*)(void*,int)>(0x576fc30)(record,index);
            if(id)visit(id);
        }
    }
}
inline Effects Equipped(void* actor) {
    Effects value;
    ForEachEquippedOption(actor,[&](unsigned id) {
        const auto at=std::lower_bound(Rules.begin(),Rules.end(),id,
            [](const Rule& row,unsigned key){return row.id<key;});
        if(at==Rules.end()||at->id!=id)return;
        value.unique[at->kind-3]=std::max(value.unique[at->kind-3],at->amount);
    });
    return value;
}
struct Attack {
    Effects effects;
    void* owner{};
    int kind{}; // 0 other, 1 normal attack, 2 non-awakening skill, 3 awakening
    int strength{};
    bool destruction{};
    int echo{};
    bool Active()const {
        for(auto value:effects.unique)if(value)return true;
        return false;
    }
    int Multiplier()const{return effects.unique[3]?2:1;}
};
inline Attack Describe(void* snapshot) {
    Attack result;
    auto* source=Source(snapshot);
    result.owner=Character(source);
    if(!result.owner)return result;
    result.effects=Equipped(result.owner);
    // The compact math field +401 is assigned late in D62040. Contribution
    // construction can precede it; use the same ATK+936 source that writes it.
    auto* descriptor=Get<void*>(snapshot,728);
    if(!descriptor)descriptor=Virtual<void*(__fastcall*)(void*)>(source,2536)(source);
    const auto id=descriptor?Get<int>(descriptor,936):Get<int>(snapshot,401);
    if(id>=481&&id<=486)result.kind=1;
    else if(id>=1&&id<=480) {
        const auto job=Virtual<unsigned(__fastcall*)(void*)>(result.owner,0x12e0)(result.owner);
        const auto key=(job<<16)|static_cast<unsigned>(id);
        result.kind=std::binary_search(Awakenings.begin(),Awakenings.end(),key)?3:2;
    } else if((id<0&&source==result.owner&&BasicState(result.owner))
              || (id<=0&&source!=result.owner&&BasicProjectile(source)))result.kind=1;
    if(result.kind)result.echo=result.effects.unique[result.kind-1];
    result.destruction=result.effects.unique[3]!=0;
    if(result.destruction||result.echo) {
        auto* stats=Virtual<void*(__fastcall*)(void*,int)>(result.owner,4808)(result.owner,3);
        result.strength=Native<int(__fastcall*)(void*,int)>(0x721fc00)(stats,0);
        for(int element=1;element<4;++element)
            result.strength=std::max(result.strength,Native<int(__fastcall*)(void*,int)>(0x721fc00)(stats,element));
    }
    return result;
}
inline void DestructionSnapshot(void* output,const void* snapshot,int strength) {
    std::memcpy(output,snapshot,0x120);
    auto* bytes=static_cast<unsigned char*>(output);
    std::memset(bytes+10,0,4);bytes[10]=1;
    Put<int>(output,172,-strength);
    // This temporary snapshot feeds only the element kernel. Select one
    // elemental pass for destruction even if the native attack has no element.
    Put<unsigned>(output,283,0x11);
}
} // namespace final_hit
