#pragma once
#include <algorithm>
#include <atomic>
#include <cstdio>
#include <cstdint>
#include <cstring>
#include <limits>
#include <MinHook.h>
#include "gbf_rule_data.h"
#include "../equipment-rework/conditional_rule_data.h"
#include "../blood-sunset/conditional_mana_cost.h"
void Tooltip90Log(const char*,const char*);

namespace gbf_native {
inline std::uintptr_t image{};
using Apply = int(__fastcall*)(void*,void*,void*);
using MpCost = std::int64_t(__fastcall*)(void*,void*,int,unsigned char);
inline Apply applyOriginal{};
inline MpCost mpOriginal{};
using Lookup=void*(__fastcall*)(void*,void*,const std::uint64_t*);
using Owner=void*(__fastcall*)(void*);
using Predicate=unsigned char(__fastcall*)(void*,void*,void*,void*,void*);
inline Lookup lookup{};
inline Owner appendageOwner{};
inline Predicate predicate{};
using SpatialPredicate=bool(*)(void*,unsigned);
inline SpatialPredicate spatialPredicate{};

template<class T> inline T Get(const void* p,std::size_t n) {
    T value{};std::memcpy(&value,static_cast<const unsigned char*>(p)+n,sizeof(value));return value;
}
inline bool Readable(const void* p,std::size_t length) {
    if(!p)return false;
    auto cursor=reinterpret_cast<std::uintptr_t>(p);
    if(length>std::numeric_limits<std::uintptr_t>::max()-cursor)return false;
    const auto end=cursor+length;
    while(cursor<end){
        MEMORY_BASIC_INFORMATION info{};
        if(!VirtualQuery(reinterpret_cast<void*>(cursor),&info,sizeof(info)) || info.State!=MEM_COMMIT ||
            info.Protect&(PAGE_NOACCESS|PAGE_GUARD))return false;
        const auto next=reinterpret_cast<std::uintptr_t>(info.BaseAddress)+info.RegionSize;
        if(next<=cursor)return false;
        cursor=next;
    }
    return true;
}
template<class Fn> inline Fn Native(std::uintptr_t rva){return reinterpret_cast<Fn>(image+rva);}
template<class Fn> inline Fn Virtual(void* p,std::size_t offset){
    return reinterpret_cast<Fn>(Get<std::uintptr_t>(Get<void*>(p,0),offset));
}

// 145F440A0 uses the same non-owning tree iteration. No copied vector,
// reference count or allocator crosses the client/DLL boundary.
struct TreePages {
    struct Range { std::uintptr_t first{}, last{}; };
    std::array<Range, 8> pages{};
    std::size_t next{};

    bool Contains(const void* pointer, std::size_t bytes) {
        if (!pointer) return false;
        const auto address = reinterpret_cast<std::uintptr_t>(pointer);
        const auto limit = address + bytes;
        if (limit < address) return false;
        for (const auto& page : pages)
            if (address >= page.first && limit <= page.last) return true;
        MEMORY_BASIC_INFORMATION info{};
        if (!VirtualQuery(pointer, &info, sizeof(info)) || info.State != MEM_COMMIT
            || info.Protect & (PAGE_NOACCESS | PAGE_GUARD)) return false;
        const auto first = reinterpret_cast<std::uintptr_t>(info.BaseAddress);
        const auto last = first + info.RegionSize;
        pages[next++ % pages.size()] = {first, last};
        return limit <= last || Readable(pointer, bytes);
    }
};
inline unsigned char* NextNode(unsigned char* node, TreePages& pages) {
    auto* cursor=node+128;
    if(!pages.Contains(cursor,24))return nullptr;
    auto* next=Get<unsigned char*>(cursor,16);
    if(next){
        for(unsigned n=0;n<128;++n){
            if(!pages.Contains(next,24))return nullptr;
            auto* left=Get<unsigned char*>(next,8);
            if(!left)return next-128;
            next=left;
        }
        return nullptr;
    }
    next=cursor;
    auto* parent=reinterpret_cast<unsigned char*>(Get<std::uintptr_t>(cursor,0)&~std::uintptr_t{1});
    for(unsigned n=0;n<128;++n){
        if(!pages.Contains(parent,24) || !pages.Contains(next,24))return nullptr;
        if(next!=Get<unsigned char*>(parent,16)){
            if(Get<unsigned char*>(next,16)!=parent)next=parent;
            return next-128;
        }
        next=parent;parent=reinterpret_cast<unsigned char*>(Get<std::uintptr_t>(parent,0)&~std::uintptr_t{1});
    }
    return nullptr;
}
inline const Rule* Find(void* owner,void* wanted) {
    if(!Readable(owner,8))return nullptr;
    const auto table=Get<void*>(owner,0);
    if(!Readable(table,3048))return nullptr;
    auto* manager=Virtual<void*(__fastcall*)(void*)>(owner,3040)(owner);
    if(!Readable(manager,112))return nullptr;
    // Keys use low32 = external ID + 0x9BC. The upper word can encode the
    // equipment source (145F34E20/145F34E90), so a raw-ID lookup cannot work.
    // Lower-bound zero gives the first node, even when the equal range is empty.
    void* range[2]{};std::uint64_t key=0;
    lookup(static_cast<unsigned char*>(manager)+104,range,&key);
    const auto sentinel=Get<void*>(manager,88);
    if(!range[0] || range[0]==sentinel)return nullptr;
    TreePages pages;
    auto* node=static_cast<unsigned char*>(range[0]);
    for(unsigned n=0;n<4096 && node && node!=sentinel;++n){
        if(!pages.Contains(node,48))return nullptr;
        auto* found=Get<void*>(node,40);
        const auto low=static_cast<std::uint32_t>(Get<std::uint64_t>(node,8));
        if(low>=0x9bc && found && (!wanted || found==wanted)){
            const auto id=low-0x9bc;
            if (id >= Rules.front().id && id <= Rules.back().id) {
                const auto it = std::lower_bound(Rules.begin(), Rules.end(), id,
                    [](const Rule& rule, std::uint32_t key) { return rule.id < key; });
                if (it != Rules.end() && it->id == id &&
                    (wanted ? it->kind != Kind::double_mp : it->kind == Kind::double_mp)) return &*it;
            }
            const auto extra=std::lower_bound(ConditionalRules.begin(),ConditionalRules.end(),id,
                [](const ConditionalRule& rule,unsigned key){return rule.rule.id<key;});
            if(extra!=ConditionalRules.end() && extra->rule.id==id && wanted &&
                extra->rule.kind!=Kind::double_mp)return &extra->rule;
        }
        node=NextNode(node,pages);
    }
    return nullptr;
}
inline bool AttackCondition(void* target,void* attack,void* owner,void* appendage,int operand) {
    if(!target || !attack)return false;
    struct Condition{int type,padding;int *begin,*end,*capacity;} condition{2,0,&operand,&operand+1,&operand+1};
    return predicate(&condition,target,attack,owner,appendage)!=0;
}
inline int __fastcall ApplyRule(void* appendage,void* output,void* context) {
    const auto result=applyOriginal(appendage,output,context);
    if(!Readable(appendage,1360) || !Readable(context,28) || !Readable(output,24))return result;
    const auto begin=Get<void*>(appendage,1344);
    const auto end=Get<std::uintptr_t>(appendage,1352);
    if(!begin || end-reinterpret_cast<std::uintptr_t>(begin)!=80 || !Readable(begin,80) || Get<float>(begin,0)!=1.0f)return result;
    auto* owner=appendageOwner(appendage);
    const auto* rule=Find(owner,appendage);
    if(!rule)return result;
    const auto qualified=std::lower_bound(ConditionalRules.begin(),ConditionalRules.end(),rule->id,
        [](const ConditionalRule& value,unsigned id){return value.rule.id<id;});
    if(qualified!=ConditionalRules.end() && qualified->rule.id==rule->id &&
       (!spatialPredicate || !spatialPredicate(owner,qualified->condition)))return result;
    // The native attack-condition parser maps critical to 0 and counter to 1.
    const int operand=rule->kind==Kind::counter_multiplier ? 1 : 0;
    if(AttackCondition(Get<void*>(context,8),Get<void*>(context,16),owner,appendage,operand)){
        auto value=Get<float>(output,20)*(1.0f+rule->amount*0.01f);
        std::memcpy(static_cast<unsigned char*>(output)+20,&value,sizeof(value));
    }
    return result;
}
inline std::int64_t __fastcall Cost(void* skill,void* actor,int level,unsigned char flags) {
    static thread_local unsigned depth{};
    if(depth)return mpOriginal(skill,actor,level,flags);
    struct Scope{unsigned& depth;Scope(unsigned& d):depth(d){++depth;}~Scope(){--depth;}} scope(depth);
    const auto cost=mpOriginal(skill,actor,level,flags);
    if(cost<=0)return cost;
    if(!actor){
        auto* control=Get<void*>(skill,224);auto* owner=Get<unsigned char*>(skill,232);
        if(control && Get<int>(control,8)!=0 && owner)actor=owner-48;
    }
    const auto* rule = Find(actor,nullptr);
    const auto amount=rule?cost*2:cost;
    return blood_sunset_skill::LowMpWithStone(actor)?amount*7/10:amount;
}
inline bool Install(HMODULE executable) {
    image=reinterpret_cast<std::uintptr_t>(executable);
    final_hit::image=image;
    for(const auto& guard:Guards){
        const auto* data=reinterpret_cast<const unsigned char*>(image+guard.rva);
        if(!Readable(data,guard.bytes.size()) || std::memcmp(data,guard.bytes.data(),guard.bytes.size())){
            Tooltip90Log("gbf_install","failed: native bytes");return false;
        }
    }
    lookup=Native<Lookup>(0x5f41490);
    appendageOwner=Native<Owner>(0x5f37660);
    predicate=Native<Predicate>(0x39a66c0);
    struct Hook{std::uintptr_t rva;void* replacement;void** original;};
    const Hook hooks[]{
        {0x39f20b0,reinterpret_cast<void*>(&ApplyRule),reinterpret_cast<void**>(&applyOriginal)},
        {0x5edc920,reinterpret_cast<void*>(&Cost),reinterpret_cast<void**>(&mpOriginal)},
    };
    std::size_t created{},enabled{};
    for(const auto& hook:hooks){
        if(MH_CreateHook(reinterpret_cast<void*>(image+hook.rva),hook.replacement,hook.original)!=MH_OK)break;
        ++created;
    }
    if(created==std::size(hooks))for(const auto& hook:hooks){
        if(MH_EnableHook(reinterpret_cast<void*>(image+hook.rva))!=MH_OK)break;
        ++enabled;
    }
    if(enabled!=std::size(hooks)){
        for(std::size_t i=0;i<enabled;++i)MH_DisableHook(reinterpret_cast<void*>(image+hooks[i].rva));
        for(std::size_t i=0;i<created;++i)MH_RemoveHook(reinterpret_cast<void*>(image+hooks[i].rva));
        Tooltip90Log("gbf_install","failed: own hooks rolled back");return false;
    }
    Tooltip90Log("gbf_install","ready: native attack conditions and final MP cost");return true;
}
}
