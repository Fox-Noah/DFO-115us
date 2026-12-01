#include "../magic_seal.cpp"
#include <cassert>
#include <cstdio>
#include <new>
#include <stdexcept>

void Tooltip90Log(const char*,const char*) {}
namespace {
unsigned assigns{},fallbacks{},builds{};
std::wstring assigned;
void* __fastcall Assign(void* out,const wchar_t* data,std::size_t size) {
    assert(size==wcslen(data));
    assert(static_cast<std::uintptr_t*>(out)[3]==7);
    assert(static_cast<std::uintptr_t*>(out)[2]==0);
    assigned.assign(data,size);++assigns;
    return ::new(out) std::wstring(data,size);
}
void* __fastcall OriginalFormat(void*,void* out,void*,unsigned char) {++fallbacks;return out;}
void __fastcall Read(void* data,int* value) {*value=*static_cast<int*>(data);}
int __fastcall Level(void*) {return 13;}
unsigned char effect[1300]{};
std::size_t slicedPosition{},slicedCount{};
const wchar_t* __fastcall NamePrefix(unsigned id) {
    assert(id==37105 || id==37107);
    return id==37105?L"Magic ":L"Powerful Magic ";
}
void* __fastcall OriginalSlice(void* source,void* out,std::size_t position,std::size_t count) {
    slicedPosition=position;slicedCount=count;
    return ::new(out) std::wstring(static_cast<std::wstring*>(source)->substr(position,count));
}
void* __fastcall OriginalBuild(void*,void*,void*) {
    ++builds;
    assert(magic_seal_native::current.valid);
    assert(magic_seal_native::current.id==15);
    alignas(8) unsigned char output[32]{};
    auto* str=static_cast<std::wstring*>(magic_seal_native::Format(nullptr,output,effect,0));
    assert(str->find(L"力量")!=std::wstring::npos);
    str->~basic_string();
    return effect;
}
}
int main() {
    using namespace magic_seal_native;
    unsigned cases{};
    for(const auto& spec:magic_seal::Specs) for(unsigned level=1;level<=200;++level) for(unsigned score:{0u,24u,25u,59u,60u,84u,85u,100u}) {
        assert(!Describe(spec,level,score).empty());
        assert(LevelIndex(level)<=40);
        const auto index=LevelIndex(level);const auto n=Interpolate(spec.bounds[index][0],spec.bounds[index][1],score);
        assert(n>=spec.bounds[index][0] && n<=spec.bounds[index][1]);++cases;
    }
    assert(Interpolate(1,7,0)==1 && Interpolate(1,7,100)==7);
    const magic_seal::Spec* finalDamage=nullptr;
    for(const auto& spec:magic_seal::Specs) if(std::wstring(spec.name)==L"最终伤害") finalDamage=&spec;
    assert(finalDamage && finalDamage->kind==2);
    assert(Describe(*finalDamage,1,0)==L"最终伤害 +1%");
    assert(Describe(*finalDamage,200,100)==L"最终伤害 +5%");
    assignString=Assign;formatOriginal=OriginalFormat;readInt=Read;buildOriginal=OriginalBuild;
    *reinterpret_cast<unsigned*>(effect+1288)=15;
    alignas(8) unsigned char output[32]{};
    current={15,100,13,true};
    auto* s=static_cast<std::wstring*>(Format(nullptr,output,effect,0));
    assert(*s==L"力量 +10");s->~basic_string();
    current.valid=false;Format(nullptr,output,effect,0);assert(fallbacks==1);
    current={16,60,13,true};Format(nullptr,output,effect,0);assert(fallbacks==2);
    // Same native three-argument wstring assignment, raw protected entry
    // offsets, vtable level getter, and nested TLS lifetime as production.
    alignas(8) unsigned char manager[64]{},item[16]{},vtable[448]{},entry[52]{};
    *reinterpret_cast<int*>(entry)=15;*reinterpret_cast<int*>(entry+8)=100;*reinterpret_cast<int*>(entry+16)=100;
    *reinterpret_cast<void**>(manager+24)=item;*reinterpret_cast<void**>(manager+32)=entry;
    *reinterpret_cast<void**>(item)=vtable;*reinterpret_cast<void**>(vtable+432)=reinterpret_cast<void*>(&Level);
    image=reinterpret_cast<std::uintptr_t>(&Level)-0x2000;
    const auto saved=current;Build(manager,nullptr,nullptr);
    assert(current.id==saved.id && current.score==saved.score && current.valid==saved.valid);
    assert(builds==1 && assigns==2);
    // Native conditional-record layout from 1471A7D40 / 145B02D00. The
    // formatted amount must come from the actual computed effect, even
    // when it differs from an independently predicted integer result.
    alignas(8) unsigned char nativeEffect[3088]{},conditional[80]{},operation[24]{};
    float values[]={37.0f,111.0f,1.0f,4.9f};
    auto bind=[](void* p,std::size_t offset,void* value) {std::memcpy(static_cast<unsigned char*>(p)+offset,&value,sizeof(value));};
    bind(nativeEffect,832,conditional);bind(nativeEffect,840,conditional+80);
    bind(conditional,24,operation);bind(conditional,32,operation+24);
    bind(operation,0,values);bind(operation,8,values+4);
    *reinterpret_cast<unsigned*>(nativeEffect+1288)=finalDamage->id;
    float actual{};assert(NativeAmount(nativeEffect,37,3,actual) && actual==4.9f);
    current={finalDamage->id,100,200,true};
    s=static_cast<std::wstring*>(Format(nullptr,output,nativeEffect,0));
    assert(*s==L"最终伤害 +4.9%");s->~basic_string();
    values[3]=2.3f;current.score=25;
    s=static_cast<std::wstring*>(Format(nullptr,output,nativeEffect,0));
    assert(*s==L"最终伤害 +2.3%");s->~basic_string();
    assert(values[3]==2.3f); // The bridge is display-only.
    assert(!NativeAmount(nativeEffect,72,3,actual));
    const magic_seal::Spec* cooldown=nullptr;
    for(const auto& spec:magic_seal::Specs) if(std::wstring(spec.name)==L"技能冷却缩短") cooldown=&spec;
    assert(cooldown && cooldown->nativeCode==37 && cooldown->kind==5);
    *reinterpret_cast<unsigned*>(nativeEffect+1288)=cooldown->id;
    values[3]=-3.4f;current={cooldown->id,100,200,true};
    s=static_cast<std::wstring*>(Format(nullptr,output,nativeEffect,0));
    assert(*s==L"技能冷却缩短 3.4%");s->~basic_string();
    bind(operation,8,values+2);assert(!NativeAmount(nativeEffect,37,3,actual));
    const auto* skill=magic_seal::Find(181);
    assert(skill && skill->nativeCode==64 && skill->nativeIndex==4 && skill->nativeMode==1);
    assert(DescribeAmount(*skill,1.9f)==L"技能攻击力 +1%");
    assert(DescribeAmount(*skill,4.9f)==L"技能攻击力 +4%");
    // Reproduce the original entry crash, then exercise both native name
    // callers with SSO/heap names, both prefixes and unchanged foreign calls.
    sliceOriginal=OriginalSlice;nativeText=NamePrefix;
    std::wstring shortName=L"精良臂铠";
    bool threw=false;
    try { OriginalSlice(&shortName,output,15,std::wstring::npos); }
    catch(const std::out_of_range&) {threw=true;}
    assert(threw);
    for(const auto caller:{image+0x5a749a2,image+0x5a74a62}) {
        const auto prefix=std::wstring(NamePrefix(caller==image+0x5a749a2?37107:37105));
        for(const auto& name:{std::wstring(L""),shortName,std::wstring(L"普通装备的完整长名称必须原样保留"),
                              prefix+shortName,std::wstring(L"Magic Powerful 长名称")}) {
            auto source=name;
            s=static_cast<std::wstring*>(SliceName(&source,output,prefix.size(),std::wstring::npos,caller));
            const bool prefixed=name.compare(0,prefix.size(),prefix)==0;
            assert(*s==(prefixed?name.substr(prefix.size()):name));
            assert(source==name && slicedPosition==(prefixed?prefix.size():0));
            assert(slicedCount==std::wstring::npos);
            s->~basic_string();
        }
    }
    auto prefixed=std::wstring(L"Magic 精良臂铠");
    s=static_cast<std::wstring*>(SliceName(&prefixed,output,6,2,image+0x1234));
    assert(*s==L"精良" && slicedPosition==6 && slicedCount==2);s->~basic_string();
    threw=false;
    try { SliceName(&shortName,output,15,std::wstring::npos,image+0x1234); }
    catch(const std::out_of_range&) {threw=true;}
    assert(threw); // No general exception suppression or substring clamping.
    auto* memory=static_cast<unsigned char*>(VirtualAlloc(nullptr,0x9200000,MEM_RESERVE,PAGE_NOACCESS));
    assert(memory);
    const auto base=reinterpret_cast<std::uintptr_t>(memory);
    for(const auto& guard:magic_seal::Guards) {
        assert(VirtualAlloc(memory+(guard.rva&~0xfffull),0x1000,MEM_COMMIT,PAGE_EXECUTE_READWRITE));
        std::memset(memory+guard.rva,0x90,64);
        std::memcpy(memory+guard.rva,guard.bytes.data(),guard.bytes.size());
    }
    assert(GuardsMatch(base));
    const auto init=MH_Initialize();assert(init==MH_OK || init==MH_ERROR_ALREADY_INITIALIZED);
    void* originals[3]{};
    const std::uintptr_t hooks[]={0x5b02170,0x51a68f0,0x2baf20};
    for(unsigned i=0;i<3;++i) {
        auto* target=memory+hooks[i];
        assert(MH_CreateHook(target,reinterpret_cast<void*>(&Format),&originals[i])==MH_OK);
        assert(originals[i]);assert(MH_QueueEnableHook(target)==MH_OK);
    }
    assert(MH_ApplyQueued()==MH_OK);
    assert(!GuardsMatch(base));
    for(auto rva:hooks) assert(MH_RemoveHook(memory+rva)==MH_OK);
    assert(GuardsMatch(base));
    VirtualFree(memory,0,MEM_RELEASE);
    printf("magic seal descriptions: %u level/quality cases; entry name crash reproduced; both prefix callers, native ABI, fallbacks and nested lifetime passed\n",cases);
}
