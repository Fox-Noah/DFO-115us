#pragma once
#include <cstddef>
#include <cstdint>
#include <cstring>
#include "epic_skill_channels_data.h"

// The only producers are this round's generated CP skill appendages. Native
// SBR rows outside that namespace retain their original interpretation.
namespace epic_skill_channels {
inline std::uintptr_t image{};
inline constexpr std::uintptr_t FactoryRVA=0x4b73640,ReadRVA=0x39f1b80;
using Factory=void*(__fastcall*)(void*,void*,void*,void*,void*);
using ReadStream=std::uintptr_t(__fastcall*)(void*,void*);
using Match=bool(__fastcall*)(void*,void*,const void*);
inline Factory factoryOriginal{};
inline ReadStream readOriginal{};
template<class T> inline T Read(const void* p,std::size_t offset) {
    T value;std::memcpy(&value,static_cast<const unsigned char*>(p)+offset,sizeof(value));return value;
}
template<class Fn> inline Fn Native(std::uintptr_t rva) {return reinterpret_cast<Fn>(image+rva);}
template<class Fn> inline Fn Virtual(void* p,std::size_t offset) {
    return reinterpret_cast<Fn>(Read<std::uintptr_t>(Read<void*>(p,0),offset));
}
inline const epic_skill_channels_data::Attack* Metadata(const void* script) {
    if(!script)return nullptr;
    const auto* begin=Read<const float*>(script,0x168);
    const auto* end=Read<const float*>(script,0x170);
    if(!begin||end-begin!=3||begin[0]!=0.0f||begin[1]!=epic_skill_channels_data::Marker)return nullptr;
    for(const auto& row:epic_skill_channels_data::Attacks)
        if(begin[2]==static_cast<float>(row.apd))return &row;
    return nullptr;
}
inline bool OwnedRow(const void* row,const epic_skill_channels_data::Attack& channel) {
    const auto* ids=Read<const unsigned char*>(row,0x18);
    const auto* end=Read<const unsigned char*>(row,0x20);
    return Read<float>(row,0)==1.0f&&Read<unsigned>(row,4)==channel.job&&
           Read<int>(row,8)==-1&&Read<int>(row,12)==-1&&Read<int>(row,16)==2&&
           ids&&end-ids==8&&Read<unsigned>(ids,0)==channel.job&&Read<unsigned>(ids,4)==channel.skill&&
           Read<const void*>(row,0x38)==Read<const void*>(row,0x40);
}
inline void AddMetadataKey(void* instance,int key) {
    auto* tree=static_cast<unsigned char*>(instance)+0x558;
    auto* head=Read<unsigned char*>(tree,0);
    auto* node=Read<unsigned char*>(head,8);
    struct Hint {unsigned char* parent;int left;int padding;};
    Hint hint{head,0,0};
    while(!Read<unsigned char>(node,0x19)) {
        hint.parent=node;hint.left=Read<int>(node,0x1c)>=key;
        node=Read<unsigned char*>(node,hint.left?0:0x10);
    }
    auto* added=Native<unsigned char*(__fastcall*)(std::size_t)>(0x6e8ba20)(32);
    std::memcpy(added,&head,sizeof(head));std::memcpy(added+8,&head,sizeof(head));
    std::memcpy(added+16,&head,sizeof(head));
    const std::uint16_t flags=0;std::memcpy(added+24,&flags,sizeof(flags));
    std::memcpy(added+28,&key,sizeof(key));
    Native<void(__fastcall*)(void*,const void*,void*)>(0x014f0e0)(tree,&hint,added);
}
inline const epic_skill_channels_data::Attack* Identity(const void* instance) {
    // The native exclusion set is empty in our generated payload. Two reserved
    // negative keys are extension metadata; no real positive skill ID can be
    // suppressed by them. Unlike an external pointer map, this identity travels
    // through the class's existing 2F0/2F8 serialization and copy paths.
    if(Read<std::size_t>(instance,0x560)!=2)return nullptr;
    const auto* head=Read<const unsigned char*>(instance,0x558);
    const auto* first=Read<const unsigned char*>(head,0);
    const auto* last=Read<const unsigned char*>(head,0x10);
    if(Read<int>(first,0x1c)!=-static_cast<int>(epic_skill_channels_data::Marker))return nullptr;
    const int id=Read<int>(last,0x1c);
    for(const auto& row:epic_skill_channels_data::Attacks)
        if(id==-static_cast<int>(row.apd))return &row;
    return nullptr;
}
inline void* __fastcall Create(void* factory,void* script,void* actor,void* collision,void* equipment) {
    auto* instance=factoryOriginal(factory,script,actor,collision,equipment);
    if(!instance)return instance;
    const auto* channel=Metadata(script);
    if(!channel)return instance;
    auto* base=Read<unsigned char*>(instance,0x528);
    auto* active=Read<unsigned char*>(instance,0x540);
    if(!base||!active||Read<unsigned char*>(instance,0x530)-base!=80||Read<unsigned char*>(instance,0x548)-active!=80||
       !OwnedRow(base,*channel)||!OwnedRow(active,*channel)||Read<std::size_t>(instance,0x560)!=0)return instance;
    AddMetadataKey(instance,-static_cast<int>(epic_skill_channels_data::Marker));
    AddMetadataKey(instance,-static_cast<int>(channel->apd));
    // Construction has not published the appendage yet. Its two independent
    // native vectors own these rows; this is their authored multiplier, not a
    // temporary rewrite of a shared selector or damage result.
    const float factor=1.0f+channel->percent*0.01f;
    std::memcpy(base,&factor,sizeof(factor));std::memcpy(active,&factor,sizeof(factor));
    return instance;
}
inline std::uintptr_t __fastcall ReadSerialized(void* self,void* stream) {
    const auto result=readOriginal(self,stream);
    if(const auto* channel=Identity(self)) {
        // Native 2F8 keeps the exclusion-set metadata but omits appoint lists.
        // Restore their real IDs so the native no-skill/special-attack branch
        // continues to exclude this explicitly targeted effect before it can
        // bypass 1439F1080. Ordinary SBR deserialization is unchanged.
        const unsigned appointed[]{channel->job,channel->skill};
        constexpr unsigned vectors[]{0x528,0x540};
        for(const auto offset:vectors) {
            auto* end=Read<unsigned char*>(self,offset+8);
            for(auto* row=Read<unsigned char*>(self,offset);row!=end;row+=80) {
                auto* ids=static_cast<unsigned char*>(row)+0x18;
                if(Read<void*>(ids,0)==Read<void*>(ids,8)) {
                    auto* tail=Read<unsigned char*>(ids,8);
                    if(tail==Read<unsigned char*>(ids,16))
                        Native<void(__fastcall*)(void*,void*,const void*)>(0x017d600)(ids,tail,appointed);
                    else {
                        std::memcpy(tail,appointed,sizeof(appointed));tail+=sizeof(appointed);
                        std::memcpy(ids+8,&tail,sizeof(tail));
                    }
                }
            }
        }
    }
    return result;
}
// Called at the start of the existing 1439F1080 detour, before its universal
// range fast path. Returning false means the row belongs to native SBR.
inline bool HandleSBR(void* self,void* skill,const void* option,Match original,bool& result) {
    const auto* channel=Identity(self);
    if(!channel)return false;
    result=false;
    if(!skill)return true;
    auto* owner=Native<void*(__fastcall*)(void*)>(0x5f37660)(self);
    auto* actor=Native<void*(__fastcall*)(void*)>(0x50be2c0)(owner);
    if(!actor)return true;
    const auto job=static_cast<unsigned>(Virtual<int(__fastcall*)(void*)>(actor,0x12e0)(actor));
    if(job!=channel->job)return true;
    auto* definition=Native<void*(__fastcall*)(void*)>(0x0e54e40)(skill);
    if(!definition)return true;
    int id{};Native<void(__fastcall*)(void*,int*)>(0x6e920a0)(definition,&id);
    if(static_cast<unsigned>(id)!=channel->skill)return true;
    // The generated appoint record now matches. The original still owns the
    // actor/learned/definition conditions and its explicit-ID precedence.
    result=original(self,skill,option);return true;
}
inline bool Guard(std::uintptr_t executable) {
    image=executable;
    constexpr unsigned char factory[]{0x48,0x8b,0xc4,0x55,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8d,0x68,0xc8,0x48,0x81,0xec,0x10,0x01,0,0};
    constexpr unsigned char readEntry[]{0x48,0x89,0x54,0x24,0x10,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56,0x41,0x57,0x48,0x8d,0x6c,0x24,0xd9,0x48,0x81,0xec,0xf0,0,0,0};
    const auto* table=reinterpret_cast<const void*>(image+0x9fc4b30);
    return !std::memcmp(reinterpret_cast<const void*>(image+FactoryRVA),factory,sizeof(factory))&&
           !std::memcmp(reinterpret_cast<const void*>(image+ReadRVA),readEntry,sizeof(readEntry))&&
           Read<std::uintptr_t>(table,0x2f0)==image+0x39f1a00&&
           Read<std::uintptr_t>(table,0x2f8)==image+0x39f1b80&&
           Read<std::uintptr_t>(table,0x420)==image+0x39f12c0&&
           Read<std::uintptr_t>(table,0x428)==image+0x39f20b0;
}
}
