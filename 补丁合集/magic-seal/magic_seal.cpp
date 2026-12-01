#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "magic_seal.h"
#include "descriptions.h"
#include "guards.h"
#include <MinHook.h>
#include <algorithm>
#include <cmath>
#include <cstring>
#include <cstdio>
#include <cwchar>
#include <string>
#include <intrin.h>

void Tooltip90Log(const char*, const char*);

namespace magic_seal_native {
std::uintptr_t image{};
using BuildFn = void*(__fastcall*)(void*,void*,void*);
using FormatFn = void*(__fastcall*)(void*,void*,void*,unsigned char);
using AssignFn = void*(__fastcall*)(void*,const wchar_t*,std::size_t);
using ReadIntFn = void(__fastcall*)(void*,int*);
using SliceFn = void*(__fastcall*)(void*,void*,std::size_t,std::size_t);
using TextFn = const wchar_t*(__fastcall*)(unsigned);
BuildFn buildOriginal{};
FormatFn formatOriginal{};
AssignFn assignString{};
ReadIntFn readInt{};
SliceFn sliceOriginal{};
TextFn nativeText{};
struct Context { unsigned id{}, score{}, level{1}; bool valid{}; };
thread_local Context current;

bool Readable(const void* p, std::size_t bytes) {
    MEMORY_BASIC_INFORMATION info{};
    if (!p || !VirtualQuery(p,&info,sizeof(info)) || info.State!=MEM_COMMIT
        || info.Protect&(PAGE_GUARD|PAGE_NOACCESS)) return false;
    const auto offset=reinterpret_cast<std::uintptr_t>(p)-reinterpret_cast<std::uintptr_t>(info.BaseAddress);
    return offset<=info.RegionSize && bytes<=info.RegionSize-offset;
}
template<class T> T Get(const void* p, std::size_t offset) {
    T value{};std::memcpy(&value,static_cast<const unsigned char*>(p)+offset,sizeof(value));return value;
}

void* SliceName(void* source,void* output,std::size_t position,std::size_t count,
                std::uintptr_t caller) {
    // 145A73E40 replaces the original Magic/Powerful Magic name prefix.
    // Newly eligible ordinary items have no such prefix. Keep their full
    // name; clamping position alone would also truncate long ordinary names.
    const unsigned textId=caller==image+0x5a749a2?37107:
                          caller==image+0x5a74a62?37105:0;
    if(textId && position && Readable(source,32)) {
        const auto length=Get<std::size_t>(source,16);
        const auto capacity=Get<std::size_t>(source,24);
        const auto* data=capacity>=8?Get<const wchar_t*>(source,0):static_cast<const wchar_t*>(source);
        const auto* prefix=nativeText(textId);
        const bool matches=position<=length && position<=128 &&
            Readable(data,position*sizeof(wchar_t)) &&
            Readable(prefix,(position+1)*sizeof(wchar_t)) && prefix[position]==0 &&
            std::memcmp(data,prefix,position*sizeof(wchar_t))==0;
        if(!matches) position=0;
    }
    return sliceOriginal(source,output,position,count);
}

void* __fastcall Slice(void* source,void* output,std::size_t position,std::size_t count) {
    return SliceName(source,output,position,count,reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
int Interpolate(int low,int high,unsigned score) {
    // 145B02510: lower endpoint + trunc(abs(delta)*score*0.01f).
    // Generated seal ranges are positive and ascending.
    const float amount=static_cast<float>(high-low)*(static_cast<float>(score)*0.01f);
    return low+static_cast<int>(amount);
}
unsigned LevelIndex(unsigned level) {
    level=std::clamp(level,1u,200u);
    return level<5?0:level/5;
}
std::wstring Describe(const magic_seal::Spec& spec,unsigned level,unsigned score) {
    wchar_t buffer[384]{};
    const auto index=LevelIndex(level);
    const auto value=Interpolate(spec.bounds[index][0],spec.bounds[index][1],std::min(score,100u));
    switch(spec.kind) {
    case 0:
        return spec.name;
    case 1: swprintf_s(buffer,L"%ls +%d",spec.name,value);break;
    case 2:
        if(spec.divisor==10) swprintf_s(buffer,L"%ls +%.1f%%",spec.name,static_cast<double>(value)/10.0);
        else swprintf_s(buffer,L"%ls +%d%%",spec.name,value);
        break;
    case 3:
        swprintf_s(buffer,L"%ls：命中时%d%%，持续%.1f秒",spec.name,value,
            static_cast<double>(Interpolate(1000,2500,score))/1000.0);
        break;
    case 4:swprintf_s(buffer,L"命中时%d%%获得3秒霸体，冷却15秒",value);break;
    default:return spec.name;
    }
    return buffer;
}

bool NativeAmount(const void* effect,unsigned code,unsigned index,float& amount) {
    // 1471A7D40 stores 80-byte conditional records at effect+832; each
    // record+24 owns the vectors of float opcodes/parameters. 145B02D00
    // interpolates these parameters with 145B01B80, at native 0.1 precision.
    // Read the result instead of predicting it with integer interpolation.
    if(!Readable(effect,848)) return false;
    const auto first=Get<std::uintptr_t>(effect,832),last=Get<std::uintptr_t>(effect,840);
    if(!first || last<first || (last-first)%80 || (last-first)/80>32 || !Readable(reinterpret_cast<void*>(first),last-first)) return false;
    for(auto record=first;record<last;record+=80) {
        const auto begin=Get<std::uintptr_t>(reinterpret_cast<void*>(record),24),end=Get<std::uintptr_t>(reinterpret_cast<void*>(record),32);
        if(!begin || end<begin || (end-begin)%24 || (end-begin)/24>128 || !Readable(reinterpret_cast<void*>(begin),end-begin)) continue;
        for(auto operation=begin;operation<end;operation+=24) {
            const auto data=Get<std::uintptr_t>(reinterpret_cast<void*>(operation),0),finish=Get<std::uintptr_t>(reinterpret_cast<void*>(operation),8);
            if(!data || finish<data || (finish-data)%4 || (finish-data)/4<=index || (finish-data)/4>64 || !Readable(reinterpret_cast<void*>(data),finish-data)) continue;
            if(Get<float>(reinterpret_cast<void*>(data),0)!=static_cast<float>(code)) continue;
            const auto value=Get<float>(reinterpret_cast<void*>(data),4*index);
            if(!std::isfinite(value) || std::fabs(value)>1000000.0f) return false;
            amount=value;return true;
        }
    }
    return false;
}

std::wstring DescribeAmount(const magic_seal::Spec& spec,float amount,float duration=0.0f) {
    wchar_t buffer[384]{};
    if(spec.nativeMode==1) amount=static_cast<float>(static_cast<int>(amount));
    if(spec.kind==3) {
        swprintf_s(buffer,L"%ls：命中时%.1f%%，持续%.1f秒",spec.name,static_cast<double>(amount),static_cast<double>(duration)/1000.0);
        return buffer;
    }
    if(spec.kind==4) {
        swprintf_s(buffer,L"命中时%.1f%%获得3秒霸体，冷却15秒",static_cast<double>(amount));
        return buffer;
    }
    if(spec.kind==5) {
        swprintf_s(buffer,L"%ls %.1f%%",spec.name,static_cast<double>(std::fabs(amount)));
        return buffer;
    }
    if(std::fabs(amount-std::round(amount))<0.00001f) {
        if(spec.kind==2) swprintf_s(buffer,L"%ls +%d%%",spec.name,static_cast<int>(std::round(amount)));
        else swprintf_s(buffer,L"%ls +%d",spec.name,static_cast<int>(std::round(amount)));
    } else {
        if(spec.kind==2) swprintf_s(buffer,L"%ls +%.1f%%",spec.name,static_cast<double>(amount));
        else swprintf_s(buffer,L"%ls +%.1f",spec.name,static_cast<double>(amount));
    }
    return buffer;
}

void* __fastcall Build(void* manager,void* low,void* high) {
    struct Restore { Context saved; ~Restore(){current=saved;} } restore{current};
    current={};
    if(Readable(manager,40)) {
        auto* entry=Get<void*>(manager,32);
        auto* item=Get<void*>(manager,24);
        if(Readable(entry,24) && Readable(item,8)) {
            int id{},a{},b{};readInt(entry,&id);
            readInt(static_cast<unsigned char*>(entry)+8,&a);
            readInt(static_cast<unsigned char*>(entry)+16,&b);
            auto* vtable=Get<void*>(item,0);
            const auto* spec=magic_seal::Find(static_cast<unsigned>(id));
            // Native parameter reads also describe old instances whose two
            // quality channels differ; only predicted integer fields need
            // a single shared score.
            if(a>=0 && a<=100 && b>=0 && b<=100 && spec && (a==b || spec->nativeCode) && Readable(vtable,440)) {
                auto getter=Get<int(__fastcall*)(void*)>(vtable,432);
                const auto method=reinterpret_cast<std::uintptr_t>(getter);
                if(method>=image+0x1000 && method<image+0x9190000) {
                    const auto level=getter(item);
                    if(level>=0 && level<=200) current={static_cast<unsigned>(id),static_cast<unsigned>(a),static_cast<unsigned>(std::max(level,1)),true};
                }
            }
        }
    }
    return buildOriginal(manager,low,high);
}

void* __fastcall Format(void* catalog,void* output,void* effect,unsigned char context) {
    if(current.valid && Readable(effect,1292) && Get<unsigned>(effect,1288)==current.id) {
        if(const auto* spec=magic_seal::Find(current.id)) {
            float amount{},duration{};
            if(spec->nativeCode && !NativeAmount(effect,spec->nativeCode,spec->nativeIndex,amount))
                return formatOriginal(catalog,output,effect,context);
            if(spec->nativeCode && spec->kind==3 && !NativeAmount(effect,2,1,duration))
                return formatOriginal(catalog,output,effect,context);
            const auto text=spec->nativeCode?DescribeAmount(*spec,amount,duration):Describe(*spec,current.level,current.score);
            // Native MSVC wstring, initialized as empty SSO. Assignment and
            // later destruction both use the game's allocator and ABI.
            std::memset(output,0,32);
            static_cast<std::uintptr_t*>(output)[3]=7;
            assignString(output,text.c_str(),text.size());
            return output;
        }
    }
    return formatOriginal(catalog,output,effect,context);
}

bool GuardsMatch(std::uintptr_t base) {
    for(const auto& g:magic_seal::Guards) {
        const auto* p=reinterpret_cast<const unsigned char*>(base+g.rva);
        if(!Readable(p,g.bytes.size()) || std::memcmp(p,g.bytes.data(),g.bytes.size())) {
            char detail[64]{};
            sprintf_s(detail,"rva=%08llx",static_cast<unsigned long long>(g.rva));
            Tooltip90Log("magic_seal_guard_failed",detail);
            return false;
        }
    }
    return true;
}
bool InstallHooks(std::uintptr_t base) {
    image=base;
    if(!GuardsMatch(image)) {Tooltip90Log("magic_seal_install","native byte guard failed");return false;}
    readInt=reinterpret_cast<ReadIntFn>(image+0x6e920a0);
    assignString=reinterpret_cast<AssignFn>(image+0x14c8d0);
    nativeText=reinterpret_cast<TextFn>(image+0x723c170);
    const auto init=MH_Initialize();
    if(init!=MH_OK && init!=MH_ERROR_ALREADY_INITIALIZED) return false;
    struct Hook {std::uintptr_t rva;void* replacement;void** original;};
    const Hook hooks[]={{0x5b02170,reinterpret_cast<void*>(&Build),reinterpret_cast<void**>(&buildOriginal)},
                       {0x51a68f0,reinterpret_cast<void*>(&Format),reinterpret_cast<void**>(&formatOriginal)},
                       {0x2baf20,reinterpret_cast<void*>(&Slice),reinterpret_cast<void**>(&sliceOriginal)}};
    unsigned created=0;
    for(const auto& h:hooks) {
        if(MH_CreateHook(reinterpret_cast<void*>(image+h.rva),h.replacement,h.original)!=MH_OK) break;
        ++created;
    }
    bool ok=created==3;
    if(ok) for(const auto& h:hooks) if(MH_QueueEnableHook(reinterpret_cast<void*>(image+h.rva))!=MH_OK) ok=false;
    if(ok) ok=MH_ApplyQueued()==MH_OK;
    if(!ok) for(unsigned i=0;i<created;++i) MH_RemoveHook(reinterpret_cast<void*>(image+hooks[i].rva));
    Tooltip90Log("magic_seal_install",ok?"native quality-aware descriptions and prefix-checked names installed":"own hooks rolled back");
    return ok;
}
} // namespace magic_seal_native

bool InstallMagicSeal(HMODULE executable) {
    if(!executable || executable!=GetModuleHandleW(nullptr)) return false;
    return magic_seal_native::InstallHooks(reinterpret_cast<std::uintptr_t>(executable));
}
