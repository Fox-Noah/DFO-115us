#pragma once
#include <windows.h>
#include <MinHook.h>
#include <intrin.h>
#include <algorithm>
#include <cstdint>
#include <cstring>
#include <iterator>
#include "title_catalog.h"

namespace title_recycling {
inline std::uintptr_t image{};
using EquipmentType=unsigned(__fastcall*)(void*);
inline EquipmentType originalType{};

inline unsigned __fastcall DisjointEquipmentType(void* item) {
    const auto caller=reinterpret_cast<std::uintptr_t>(_ReturnAddress())-image;
    const auto kind=originalType(item);
    // These two native call sites reject type13 before CMD26 can be sent.
    // Other equipment-type consumers continue receiving the original type.
    if(kind!=13 || (caller!=0x669acfc && caller!=0x66f8882))return kind;
    auto* vtable=*reinterpret_cast<void***>(item);
    const auto definition=reinterpret_cast<void*(__fastcall*)(void*)>(vtable[19])(item);
    if(!definition)return kind;
    const auto id=reinterpret_cast<unsigned(__fastcall*)(void*)>(image+0x256dc0)(
        static_cast<unsigned char*>(definition)+16);
    // Only registered [title name] templates use the native ordinary equipment
    // continuation. Locks, owning inventory and all later checks still run.
    return std::binary_search(std::begin(TitleIds),std::end(TitleIds),id)?12:kind;
}

inline bool Install(HMODULE host,void(*log)(const char*,const char*)) {
    image=reinterpret_cast<std::uintptr_t>(host);
    struct Guard {unsigned rva;const char* bytes;};
    const Guard guards[]{
        {0x5a71020,"\x40\x53\x48\x83\xec\x20\x48\x8b\x01\x48\x8b\xd9\xff\x90\x10\x04"},
        {0x256dc0,"\x40\x53\x48\x83\xec\x30\x48\x8d\x59\x08\x41\xb1\x01\x48\x83\xc1"},
        {0x669acf4,"\x48\x8b\xc8\xe8\x24\x63\x3d\xff\x89\x44\x24\x30\x83\xf8\x0d\x0f"},
        {0x66f887a,"\x48\x8b\xcf\xe8\x9e\x87\x37\xff\x83\xf8\x0d\x0f\x84\x15\x03\x00"},
    };
    for(const auto& g:guards)if(std::memcmp(reinterpret_cast<void*>(image+g.rva),g.bytes,16)!=0){
        log("title_recycling_access_failed","native byte guard");return false;
    }
    const auto initialized=MH_Initialize();
    if(initialized!=MH_OK && initialized!=MH_ERROR_ALREADY_INITIALIZED)return false;
    auto* address=reinterpret_cast<void*>(image+0x5a71020);
    if(MH_CreateHook(address,reinterpret_cast<void*>(DisjointEquipmentType),
        reinterpret_cast<void**>(&originalType))!=MH_OK)return false;
    if(MH_EnableHook(address)!=MH_OK){MH_RemoveHook(address);return false;}
    log("title_recycling_access","registered titles admitted through native CMD26; inventory checks retained");
    return true;
}
}
