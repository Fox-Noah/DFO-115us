#pragma once
#include <algorithm>
#include <cstdint>
#include "data.h"
#include "../tooltip90/final_hit_rules.h"
#include "../tooltip90/gbf_rules.h"

// Reuses the two existing final-parent-hit paths in element_bridge.cpp.
// Native contribution rows carry the pursuit; no new attack/PO is emitted.
namespace equipment_rework {
using namespace equipment_rework_data;
using final_hit::Get;
using final_hit::Virtual;
using final_hit::Native;

struct Equipment {
    unsigned hellMask{};
    unsigned hellCount{};
    bool shadowBoots{},madness{};
};
inline Equipment Equipped(void* owner) {
    Equipment result;
    constexpr int slots[]{12,14,15,16,17,18,19,20,21,22,23,24,25};
    for(int slot:slots) {
        auto* item=Virtual<void*(__fastcall*)(void*,int)>(owner,0x1f08)(owner,slot);
        if(!item)continue;
        const auto id=Native<unsigned(__fastcall*)(void*)>(0x21b2820)(item);
        const auto it=std::lower_bound(EquipmentRows.begin(),EquipmentRows.end(),id,
            [](const auto& row,unsigned key){return row.id<key;});
        if(it==EquipmentRows.end()||it->id!=id)continue;
        result.hellMask|=it->hellPart;
        result.hellCount+=it->hellMember;
        result.shadowBoots|=it->shadowBoots;
        result.madness|=it->madness;
    }
    return result;
}

struct Status {
    bool ownerField{};
    int gas{};
    void* guardPulse{};
    void* speedPulse{};
};
inline Status DescribeStatus(void* actor) {
    Status result;
    if(!actor)return result;
    auto* manager=Virtual<void*(__fastcall*)(void*)>(actor,3040)(actor);
    if(!manager)return result;
    void* range[2]{};const std::uint64_t key=0;
    Native<void*(__fastcall*)(void*,void*,const std::uint64_t*)>(0x5f41490)(
        static_cast<unsigned char*>(manager)+104,range,&key);
    auto* sentinel=Get<void*>(manager,88);
    gbf_native::TreePages pages;
    for(auto* node=static_cast<unsigned char*>(range[0]);node&&node!=sentinel;node=gbf_native::NextNode(node,pages)) {
        if(!pages.Contains(node,48))break;
        const auto low=static_cast<std::uint32_t>(Get<std::uint64_t>(node,8));
        if(low<0x9bc)continue;
        auto* apd=Get<void*>(node,40);if(!apd)continue;
        switch(low-0x9bc) {
        case 6579:case 6584:result.ownerField=true;break;
        case 6533:result.gas=Virtual<int(__fastcall*)(void*)>(apd,0x550)(apd);break;
        case GuardPulse:result.guardPulse=apd;break;
        case SpeedPulse:result.speedPulse=apd;break;
        }
    }
    return result;
}

struct Counter {
    void* owner{};
    void* scene{};
    unsigned mask{},pieces{},hits{};
};
inline thread_local Counter counter;
inline void Clear(){counter={};}
inline void Release(void* actor){if(counter.owner==actor)Clear();}

struct Hit {
    void* owner{};
    void* scene{};
    double pursuit{};
    double outgoing{1.0};
    float hpPercent{},mpPercent{};
    bool guard{},speed{},prepared{};
    bool Active()const{return pursuit!=0||outgoing!=1.0;}
};
inline Hit Prepare(void* owner,void* source,void* /*target*/,bool critical,int /*attackKind*/) {
    Hit hit;hit.prepared=true;
    // Companion attacks retain their independent equipment consumer.
    if(!owner||owner!=Native<void*(__fastcall*)()>(0x5efafb0)()||
        monster_companion_native::IsCompanionAttack(source))return hit;
    const auto gear=Equipped(owner);
    if(!gear.hellCount&&!gear.shadowBoots&&!gear.madness) {Clear();return hit;}
    const auto status=DescribeStatus(owner);
    hit.owner=owner;
    hit.scene=Virtual<void*(__fastcall*)(void*)>(owner,0x130)(owner);
    if(gear.shadowBoots&&status.ownerField)hit.outgoing=1.32;
    if(gear.madness&&critical&&status.gas>=10)hit.pursuit=.30;
    auto* scene=hit.scene;
    if(counter.owner!=owner||counter.scene!=scene||counter.mask!=gear.hellMask||counter.pieces!=gear.hellCount)
        counter={owner,scene,gear.hellMask,gear.hellCount,0};
    if(!gear.hellCount)return hit;
    const unsigned threshold=gear.hellCount>=2?5:6;
    if(++counter.hits<threshold)return hit;
    counter.hits=0;
    double hell=gear.hellMask&1?1.5:0;
    if(gear.hellCount>=5)hell=4.0;
    else if(gear.hellCount>=3)hell+=.5;
    hit.pursuit+=hell;
    hit.hpPercent=gear.hellMask&2?2.0f:gear.hellCount>=5?.6f:0;
    hit.mpPercent=gear.hellMask&8?3.0f:0;
    hit.guard=(gear.hellMask&4)!=0;
    hit.speed=(gear.hellMask&16)!=0;
    return hit;
}

inline void Commit(Hit& hit) {
    auto* actor=hit.owner;
    if(!actor)return;
    hit.owner=nullptr; // Native recovery may synchronously send state events.
    if(actor!=Native<void*(__fastcall*)()>(0x5efafb0)()||
        Virtual<void*(__fastcall*)(void*)>(actor,0x130)(actor)!=hit.scene)return;
    if(hit.hpPercent>0) {
        const auto hp=Virtual<std::int64_t(__fastcall*)(void*)>(actor,0xbc0)(actor);
        const auto maximum=Virtual<std::int64_t(__fastcall*)(void*)>(actor,0xbc8)(actor);
        if(hp>0&&maximum>hp) {
            const auto next=std::min(maximum,hp+static_cast<std::int64_t>(maximum*(hit.hpPercent/100.0)));
            // Natural HP recovery, 145C2FE90, vtable +5320.
            Virtual<void(__fastcall*)(void*,std::int64_t,std::uint64_t,std::uint64_t,char,std::uint64_t,std::uint64_t,char)>(actor,0x14c8)(
                actor,next,0,0,0,0,0,0);
        }
    }
    if(hit.mpPercent>0) {
        const auto mp=Native<int(__fastcall*)(void*)>(0x5c1aac0)(actor);
        const auto maximum=Native<int(__fastcall*)(void*)>(0x5c1ab30)(actor);
        if(maximum>mp) {
            const auto next=std::min(maximum,mp+static_cast<int>(maximum*(hit.mpPercent/100.0)));
            // Natural MP recovery uses the existing setter, notify flag zero.
            Virtual<void(__fastcall*)(void*,int,char)>(actor,0x14e0)(actor,next,0);
        }
    }
    if(hit.guard||hit.speed) {
        const auto status=DescribeStatus(actor);
        const auto pulse=[](void* apd){if(apd)Virtual<void(__fastcall*)(void*,int)>(apd,0x558)(apd,1);};
        if(hit.guard)pulse(status.guardPulse);
        if(hit.speed)pulse(status.speedPulse);
    }
}
}
