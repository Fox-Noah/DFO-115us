#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>
#include <array>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include "../gbf_rules.h"
void Tooltip90Log(const char*,const char*){}
namespace {
std::array<unsigned char,4096> owner{},table{};
std::array<unsigned char,256> manager{},sentinel{},node{},second{},manaNode{};
std::array<unsigned char,1400> appendage{},other{};
std::array<unsigned char,80> record{};
std::array<unsigned char,40> context{},output{};
bool crit{},mana{},duplicate{},empty{},branched{};int calls{};std::int64_t costValue=111;
unsigned critId{},manaId{};
template<class T,class A>void Put(A& a,std::size_t n,T v){std::memcpy(a.data()+n,&v,sizeof(v));}
void Check(bool ok,const char* message){if(!ok){std::fprintf(stderr,"FAIL %s\n",message);std::exit(1);}++calls;}
void* __fastcall Manager(void*){return manager.data();}
void* __fastcall Owner(void*){return owner.data();}
void* __fastcall Lookup(void* m,void* r,const std::uint64_t* key){
    Check(m==manager.data()+104,"native manager offset");
    Check(*key==0,"native lower-bound is not a raw external ID");
    node.fill(0);second.fill(0);manaNode.fill(0);sentinel.fill(0);
    if(empty){auto** range=static_cast<void**>(r);range[0]=range[1]=sentinel.data();return r;}
    auto** range=static_cast<void**>(r);range[0]=range[1]=node.data();
    std::array<unsigned char*,3> chain{node.data(),duplicate?second.data():nullptr,mana?manaNode.data():nullptr};
    unsigned char* previous=sentinel.data();
    for(auto* current:chain)if(current){
        Put(*reinterpret_cast<std::array<unsigned char,256>*>(previous),144,static_cast<void*>(current+128));
        Put(*reinterpret_cast<std::array<unsigned char,256>*>(current),128,static_cast<void*>(previous+128));
        previous=current;
    }
    Put(sentinel,128,static_cast<void*>(node.data()+128));Put(sentinel,136,static_cast<void*>(node.data()+128));
    Put(sentinel,144,static_cast<void*>(previous+128));
    Put(node,8,(std::uint64_t{1}<<32)+(critId+0x9bc));
    Put(node,40,static_cast<void*>(duplicate?other.data():appendage.data()));
    Put(second,8,(std::uint64_t{2}<<32)+(critId+0x9bc));Put(second,40,static_cast<void*>(appendage.data()));
    Put(manaNode,8,(std::uint64_t{3}<<32)+(manaId+0x9bc));Put(manaNode,40,static_cast<void*>(other.data()));
    if(branched){
        Put(sentinel,128,static_cast<void*>(second.data()+128));
        Put(node,128,static_cast<void*>(second.data()+128));Put(node,144,static_cast<void*>(nullptr));
        Put(second,128,static_cast<void*>(sentinel.data()+128));Put(second,136,static_cast<void*>(node.data()+128));
    }
    return r;
}
unsigned char __fastcall Predicate(void* c,void* target,void* attack,void* actor,void* apd){
    Check(gbf_native::Get<int>(c,0)==2,"critical condition kind");
    Check(*gbf_native::Get<int*>(c,8)==0,"native critical predicate argument");
    Check(target==reinterpret_cast<void*>(1) && attack==reinterpret_cast<void*>(2),"native hit context");
    Check(actor==owner.data() && apd==appendage.data(),"native appendage owner");return crit;
}
int __fastcall Original(void*,void*,void*){return 73;}
std::int64_t __fastcall Cost(void*,void*,int,unsigned char){return costValue;}
}
int main(){
    for(const auto& r:gbf_native::Rules){
        if(r.kind==gbf_native::Kind::critical_multiplier && !critId)critId=r.id;
        if(r.kind==gbf_native::Kind::double_mp && !manaId)manaId=r.id;
    }
    Check(critId && manaId,"generated rule families");
    Put(owner,0,static_cast<void*>(table.data()));Put(table,3040,reinterpret_cast<std::uintptr_t>(&Manager));
    Put(manager,88,static_cast<void*>(sentinel.data()));
    Put(appendage,1344,static_cast<void*>(record.data()));
    Put(appendage,1352,reinterpret_cast<std::uintptr_t>(record.data()+80));Put(record,0,1.0f);
    Put(context,8,reinterpret_cast<void*>(1));Put(context,16,reinterpret_cast<void*>(2));
    gbf_native::lookup=Lookup;gbf_native::appendageOwner=Owner;gbf_native::predicate=Predicate;
    gbf_native::applyOriginal=Original;gbf_native::mpOriginal=Cost;
    Put(output,20,1.25f);crit=false;
    Check(gbf_native::ApplyRule(appendage.data(),output.data(),context.data())==73,"native return preserved");
    Check(gbf_native::Get<float>(output.data(),20)==1.25f,"ordinary hit unchanged");
    crit=true;Put(output,20,1.25f);gbf_native::ApplyRule(appendage.data(),output.data(),context.data());
    Check(std::abs(gbf_native::Get<float>(output.data(),20)-1.35f)<0.00001f,"critical independent multiplication");
    const auto initialCritId=critId;
    critId=81819;Put(output,20,1.25f);gbf_native::ApplyRule(appendage.data(),output.data(),context.data());
    Check(std::abs(gbf_native::Get<float>(output.data(),20)-1.3875f)<0.00001f,"authored 10.5 percent critical bonus becomes 11 percent");
    critId=initialCritId;
    duplicate=true;Put(output,20,1.25f);gbf_native::ApplyRule(appendage.data(),output.data(),context.data());
    Check(std::abs(gbf_native::Get<float>(output.data(),20)-1.35f)<0.00001f,"second source with identical APD ID");
    mana=false;Check(gbf_native::Cost(nullptr,owner.data(),1,0)==111,"ordinary MP cost");
    mana=true;Check(gbf_native::Cost(nullptr,owner.data(),1,0)==222,"final MP cost doubles");
    branched=true;Check(gbf_native::Cost(nullptr,owner.data(),1,0)==222,"native left-branch successor reaches MP marker");
    empty=true;Check(gbf_native::Cost(nullptr,owner.data(),1,0)==111,"empty native appendage manager");empty=false;
    std::array<unsigned char,240> skill{};std::array<unsigned char,16> control{};
    Put(skill,224,static_cast<void*>(control.data()));Put(control,8,1);
    Put(skill,232,reinterpret_cast<void*>(reinterpret_cast<std::uintptr_t>(owner.data())+48));
    Check(gbf_native::Cost(skill.data(),nullptr,1,0)==222,"native skill weak owner supplies missing actor");
    Put(control,8,0);Check(gbf_native::Cost(skill.data(),nullptr,1,0)==111,"expired weak owner bypasses MP marker");
    branched=false;
    mana=false;Check(gbf_native::Cost(nullptr,owner.data(),1,0)==111,"removed MP marker has no cached effect");
    mana=true;costValue=0;Check(gbf_native::Cost(nullptr,owner.data(),1,0)==0,"free skills remain free");
    costValue=std::numeric_limits<int>::max();Check(gbf_native::Cost(nullptr,owner.data(),1,0)==costValue,"MP cost overflow saturates");
    Put(record,0,1.1f);Put(output,20,1.25f);gbf_native::ApplyRule(appendage.data(),output.data(),context.data());
    Check(gbf_native::Get<float>(output.data(),20)==1.25f,"ordinary SBR appendage bypasses adapter");
    std::printf("GBF native wrapper fixture: %d checks passed\n",calls);
}
