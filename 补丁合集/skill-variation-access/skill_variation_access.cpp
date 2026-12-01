#include "skill_variation_access.h"
#include <MinHook.h>
#include <intrin.h>
#include <cstdint>
#include <cstring>
#include <cwchar>
#include <iterator>

void Tooltip90Log(const char*,const char*);

namespace {
std::uintptr_t image{};
using Awake=bool(__fastcall*)(void*,int);
using Hover=bool(__fastcall*)(void*);
Awake originalAwake{};
Hover originalHover{};

bool Readable(const void* address,std::size_t size) {
    auto at=reinterpret_cast<std::uintptr_t>(address);
    const auto end=at+size;
    while(at<end) {
        MEMORY_BASIC_INFORMATION info{};
        if(!VirtualQuery(reinterpret_cast<const void*>(at),&info,sizeof(info))||
           info.State!=MEM_COMMIT||(info.Protect&(PAGE_NOACCESS|PAGE_GUARD)))return false;
        const auto next=reinterpret_cast<std::uintptr_t>(info.BaseAddress)+info.RegionSize;
        if(next<=at)return false;
        at=next;
    }
    return true;
}

bool Evolution(void* actor) {
    if(!actor)return false;
    // Native battle-stat group 3 carries the actual level at protected +0x38.
    using Stats=unsigned char*(__fastcall*)(void*,int);
    using Read=void(__fastcall*)(const void*,int*);
    auto* stats=reinterpret_cast<Stats>(image+0x5c14140)(actor,3);
    int level{};
    reinterpret_cast<Read>(image+0x6e920a0)(stats+0x38,&level);
    return level>=20;
}
bool Enhancement(void* actor) {
    return actor && originalAwake(actor,1);
}
void* Actor() {return reinterpret_cast<void*(__fastcall*)()>(image+0x5efafb0)();}

bool __fastcall AwakeForFeature(void* actor,int stage) {
    switch(reinterpret_cast<std::uintptr_t>(_ReturnAddress())-image) {
    case 0x5621f18: // Tab index 1 = Evolve, 2 = Enhance.
        return stage==1?Evolution(actor):stage==2?Enhancement(actor):originalAwake(actor,stage);
    case 0x5604b15: // Shared footer: VP balance and its lock icon.
        return Evolution(actor);
    case 0x5625502: // Evolve guide anchored to tab 1.
        return Evolution(actor);
    case 0x5624f4a: // Shared Evolve/Enhance warning/highlight refresh.
        return Evolution(actor)||Enhancement(actor);
    case 0x5624071: // Show locked-tab help while either feature is locked.
        return Evolution(actor)&&Enhancement(actor);
    default:
        return originalAwake(actor,stage);
    }
}
bool __fastcall HoverForFeature(void* control) {
    const auto caller=reinterpret_cast<std::uintptr_t>(_ReturnAddress())-image;
    const bool hovered=originalHover(control);
    if(!hovered)return false;
    // Both hints share a surrounding condition, but have independent locks.
    if(caller==0x56240a5)return !Evolution(Actor());
    if(caller==0x56241b2)return !Enhancement(Actor());
    return true;
}
struct Guard {std::uintptr_t rva;const char* bytes;std::size_t size;};
struct MemoryEdit {std::uintptr_t rva;const char* before;const char* after;std::size_t size;};
#define EDIT(rva,before,after) {rva,before,after,sizeof(before)-1}
const MemoryEdit edits[]{
    EDIT(0x5621f0b,"\xba\x03\x00\x00\x00","\x8b\xd7\x90\x90\x90"),
    // These are allocation reminders, not unread state. They must not nag
    // when the player intentionally keeps SP/VP or leaves Enhance slots empty.
    EDIT(0x5625167,"\x0f\x9d\xc2","\x31\xd2\x90"),
    EDIT(0x562520f,"\x0f\x9f\xc2","\x31\xd2\x90"),
    EDIT(0x562528a,"\x0f\xb6\xd0","\x31\xd2\x90"),
};
#undef EDIT
#define GUARD(rva,bytes) {rva,bytes,sizeof(bytes)-1}
const Guard guards[]{
    GUARD(0x5cee7f0,"\x8b\x81\xf8\x75\x00\x00\x85\xd2\x75\x06\x85\xc0\x0f\x9f\xc0\xc3\x3b\xc2\x0f\x9d\xc0\xc3"),
    GUARD(0x6ed00c0,"\x40\x53\x48\x83\xec\x20\x48\x8b\xd9\x48\x8b\x89\x90\x01\x00\x00"),
    GUARD(0x5c14140,"\x48\x63\xc2\x48\x69\xd0\x38\x0c\x00\x00\x48\x8d\x81\x68\x23\x00\x00\x48\x03\xc2\xc3"),
    GUARD(0x6e920a0,"\x8b\x01\x35\x5c\x02\x2a\x1f\x83\xe8\x04\x89\x02\xc3"),
    GUARD(0x5621f0b,"\xba\x03\x00\x00\x00\x48\x8b\xc8\xe8\xd8\xc8\x6c\x00\x0f\xb6\xd8"),
    GUARD(0x5604b10,"\xe8\xdb\x9c\x6e\x00\x84\xc0\x74\x15"),
    GUARD(0x5624f45,"\xe8\xa6\x98\x6c\x00\x84\xc0\x0f\x84\x0a\x04\x00\x00"),
    GUARD(0x56254fd,"\xe8\xee\x92\x6c\x00\x84\xc0\x0f\x84\x0d\x01\x00\x00"),
    GUARD(0x562406c,"\xe8\x7f\xa7\x6c\x00\x84\xc0\x74\x14"),
    GUARD(0x56240a0,"\xe8\x1b\xc0\x8a\x01\x0f\xb6\xd8"),
    GUARD(0x56241ad,"\xe8\x0e\xbf\x8a\x01\x0f\xb6\xd8"),
    GUARD(0x562515f,"\xe8\x2c\xf5\x8c\x00\x41\x3b\xc7\x0f\x9d\xc2"),
    GUARD(0x5625208,"\xe8\x13\xf5\x8c\x00\x85\xc0\x0f\x9f\xc2"),
    GUARD(0x5625285,"\xe8\xd6\xd3\x6c\x00\x0f\xb6\xd0"),
};
#undef GUARD

bool WriteEdit(const MemoryEdit& edit,bool restore=false) {
    auto* address=reinterpret_cast<void*>(image+edit.rva);
    DWORD protection{};
    if(!VirtualProtect(address,edit.size,PAGE_EXECUTE_READWRITE,&protection))return false;
    std::memcpy(address,restore?edit.before:edit.after,edit.size);
    FlushInstructionCache(GetCurrentProcess(),address,edit.size);
    DWORD ignored{};VirtualProtect(address,edit.size,protection,&ignored);
    return true;
}
}

bool InstallSkillVariationAccess(HMODULE executable) {
    image=reinterpret_cast<std::uintptr_t>(executable);
    wchar_t host[32768]{},self[32768]{};HMODULE own{};
    if(!GetModuleFileNameW(executable,host,32768)||
       !GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS|GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
           reinterpret_cast<LPCWSTR>(&InstallSkillVariationAccess),&own)||
       !GetModuleFileNameW(own,self,32768))return false;
    const auto* h=wcsrchr(host,L'\\');auto* s=wcsrchr(self,L'\\');
    if(!h||!s||_wcsicmp(h+1,L"DFO.exe"))return false;
    *s=0;
    if(static_cast<std::size_t>(h-host)!=wcslen(self)||_wcsnicmp(host,self,h-host))return false;
    for(const auto& g:guards)if(!Readable(reinterpret_cast<void*>(image+g.rva),g.size)||
        std::memcmp(reinterpret_cast<void*>(image+g.rva),g.bytes,g.size)) {
        Tooltip90Log("skill_variation_access","failed: native bytes");return false;
    }
    for(const auto& edit:edits)if(!Readable(reinterpret_cast<void*>(image+edit.rva),edit.size)||
        std::memcmp(reinterpret_cast<void*>(image+edit.rva),edit.before,edit.size)) {
        Tooltip90Log("skill_variation_access","failed: native edit bytes");return false;
    }
    void* targets[]{reinterpret_cast<void*>(image+0x5cee7f0),reinterpret_cast<void*>(image+0x6ed00c0)};
    void* hooks[]{reinterpret_cast<void*>(&AwakeForFeature),reinterpret_cast<void*>(&HoverForFeature)};
    void** originals[]{reinterpret_cast<void**>(&originalAwake),reinterpret_cast<void**>(&originalHover)};
    unsigned created{};
    for(;created<2;++created)if(MH_CreateHook(targets[created],hooks[created],originals[created])!=MH_OK)break;
    if(created!=2){for(unsigned i=0;i<created;++i)MH_RemoveHook(targets[i]);return false;}
    unsigned written{};
    for(const auto& edit:edits) {
        if(!WriteEdit(edit))break;
        ++written;
    }
    if(written!=std::size(edits)) {
        while(written)WriteEdit(edits[--written],true);
        for(auto* t:targets)MH_RemoveHook(t);
        Tooltip90Log("skill_variation_access","failed: native edit protection");return false;
    }
    bool queued=true;
    for(auto* t:targets)if(MH_QueueEnableHook(t)!=MH_OK)queued=false;
    if(!queued||MH_ApplyQueued()!=MH_OK) {
        for(auto* t:targets){MH_DisableHook(t);MH_RemoveHook(t);}
        while(written)WriteEdit(edits[--written],true);
        Tooltip90Log("skill_variation_access","failed: hooks rolled back");return false;
    }
    Tooltip90Log("skill_variation_access","ready: revision2; evolution and VP footer level20; enhancement awakening1; allocation badges hidden");
    return true;
}
