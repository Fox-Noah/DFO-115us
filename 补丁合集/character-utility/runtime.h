#pragma once
#include <windows.h>
#include <MinHook.h>
#include <cstdint>
#include <cstring>

namespace character_utility {
inline std::uintptr_t image{};
template<class T> inline T& Field(void* p,std::size_t n){return *reinterpret_cast<T*>(static_cast<unsigned char*>(p)+n);}
template<class T> inline T Native(std::uintptr_t rva){return reinterpret_cast<T>(image+rva);}
using Use=char(__fastcall*)(void*,unsigned,unsigned);
using Classify=std::uintptr_t(__fastcall*)(void*);
inline Use originalUse{};
inline Classify originalClassify{};
inline ULONGLONG lastCapsuleUse{};
inline unsigned ItemTemplate(void* item){
    // CNRDStackable uses the protected template at +104, as in 145ABB640.
    return item?Native<unsigned(__fastcall*)(void*)>(0x256dc0)(static_cast<unsigned char*>(item)+104):0;
}
inline std::uintptr_t __fastcall ClassifyItem(void* item){
    const auto result=originalClassify(item);
    if(result || ItemTemplate(item)!=9900803)return result;
    const auto manager=*Native<void**>(0xe66c090);
    // Mode1 is town. Mode3 already reaches native CMD44. This server-owned
    // effect has no local healing/action, so native waste classification
    // otherwise returns0 in town before UseItem is ever called.
    return manager && Native<unsigned(__fastcall*)(void*)>(0x59a90f0)(manager)==1?1:result;
}
inline char __fastcall UseItem(void* container,unsigned slot,unsigned argument){
    // This script has no local healing effect. Its only effect is the server's
    // atomic companion growth/evolution, so use CMD44 in town and dungeons alike.
    if(container!=*Native<void**>(0xe683c80) || slot>=Field<unsigned>(container,88)
        || Field<unsigned char>(container,184))return originalUse(container,slot,argument);
    auto cell=Field<void**>(container,168)[slot];
    auto item=cell?Field<void*>(static_cast<unsigned char*>(cell)-64,0):nullptr;
    const auto id=ItemTemplate(item);
    if(id!=9900803)return originalUse(container,slot,argument);
    const auto now=GetTickCount64();
    if(lastCapsuleUse && now-lastCapsuleUse<1000)return 0;
    using Builder=void*(__fastcall*)();
    using Begin=void(__fastcall*)(void*,unsigned);
    using U16=void(__fastcall*)(void*,unsigned short);
    using U8=void(__fastcall*)(void*,unsigned char);
    using U32=void(__fastcall*)(void*,unsigned);
    const auto builder=Native<Builder>(0x6d74000);
    Native<Begin>(0x6d746e0)(builder(),44);
    Native<U16>(0x6d76180)(builder(),static_cast<unsigned short>(slot));
    Native<U8>(0x6d75cc0)(builder(),0);
    const auto token=Native<unsigned(__fastcall*)(unsigned)>(0x56b9c80)(id);
    Native<U32>(0x6d75ce0)(builder(),token);
    Native<U32>(0x6d75ce0)(builder(),id);
    Native<U32>(0x6d75ce0)(builder(),0);
    Native<void(__fastcall*)()>(0x6d75af0)();
    lastCapsuleUse=now;
    return 1;
}
inline bool Install(HMODULE host,void(*log)(const char*,const char*)){
    image=reinterpret_cast<std::uintptr_t>(host);
    struct Guard {unsigned rva;const char* bytes;};
    const auto matches=[](unsigned rva,const char* bytes){return std::memcmp(Native<const void*>(rva),bytes,16)==0;};
    const char jobGuard[]="\x83\xf8\x45\x7e\x29\x48\x8b\x03\x48\x8b\xcb\xff\x90\xe8\x1d\x00";
    if(matches(0x560dab2,jobGuard)){
        auto* branch=Native<unsigned char*>(0x560dab5);DWORD old{};
        if(VirtualProtect(branch,1,PAGE_EXECUTE_READWRITE,&old)){
            *branch=0xeb;FlushInstructionCache(GetCurrentProcess(),branch,1);DWORD ignored{};
            VirtualProtect(branch,1,old,&ignored);
            log("job_change_access","removed native level70 and awakened-branch exclusion; town rules retained");
        }else log("job_change_access_failed","write protection");
    }else log("job_change_access_failed","native byte guard");
    const Guard guards[]{
        {0x5af2740,"\x48\x8b\xc4\x55\x56\x57\x41\x54\x41\x55\x41\x56\x41\x57\x48\x8d"},
        {0x256dc0,"\x40\x53\x48\x83\xec\x30\x48\x8d\x59\x08\x41\xb1\x01\x48\x83\xc1"},
        {0x5abb640,"\x48\x8b\xc4\x57\x48\x83\xec\x60\x48\xc7\x40\xe8\xfe\xff\xff\xff"},
        {0x59a90f0,"\x40\x53\x48\x83\xec\x20\x48\x8b\xd9\x48\x8b\x0d\xf0\xa8\xcd\x08"},
        {0x6d74000,"\x40\x53\x48\x83\xec\x30\x48\xc7\x44\x24\x20\xfe\xff\xff\xff\x8b"},
        {0x6d746e0,"\x40\x55\x56\x57\x41\x56\x41\x57\x48\x81\xec\x80\x00\x00\x00\x48"},
        {0x6d76180,"\x66\x89\x54\x24\x10\x48\x83\xec\x28\x41\xb8\x02\x00\x00\x00\x48"},
        {0x6d75cc0,"\x88\x54\x24\x10\x48\x83\xec\x28\x41\xb8\x01\x00\x00\x00\x48\x8d"},
        {0x6d75ce0,"\x89\x54\x24\x10\x48\x83\xec\x28\x41\xb8\x04\x00\x00\x00\x48\x8d"},
        {0x6d75af0,"\x48\x83\xec\x28\xe8\x07\xe5\xff\xff\x48\x8b\xc8\x48\x83\xc4\x28"},
        {0x56b9c80,"\x48\x8b\xc4\x56\x57\x41\x56\x48\x83\xec\x60\x48\xc7\x40\xa8\xfe"},
    };
    for(const auto& g:guards)if(!matches(g.rva,g.bytes)){log("companion_capsule_access_failed","native byte guard");return false;}
    const auto status=MH_Initialize();
    if(status!=MH_OK && status!=MH_ERROR_ALREADY_INITIALIZED)return false;
    struct Hook {unsigned rva;void* replacement;void** original;};
    const Hook hooks[]{
        {0x5af2740,reinterpret_cast<void*>(UseItem),reinterpret_cast<void**>(&originalUse)},
        {0x5abb640,reinterpret_cast<void*>(ClassifyItem),reinterpret_cast<void**>(&originalClassify)},
    };
    unsigned made{},enabled{};
    for(const auto& h:hooks){if(MH_CreateHook(Native<void*>(h.rva),h.replacement,h.original)!=MH_OK)break;++made;}
    if(made==2)for(const auto& h:hooks){if(MH_EnableHook(Native<void*>(h.rva))!=MH_OK)break;++enabled;}
    if(enabled!=2){
        for(unsigned i=0;i<enabled;++i)MH_DisableHook(Native<void*>(hooks[i].rva));
        for(unsigned i=0;i<made;++i)MH_RemoveHook(Native<void*>(hooks[i].rva));
        log("companion_capsule_access_failed","own hooks rolled back");return false;
    }
    log("companion_capsule_access","town eligibility and native CMD44; server-owned growth; 1-second use interval");
    return true;
}
}
