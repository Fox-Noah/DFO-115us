#pragma once
#include <windows.h>
#include <MinHook.h>
#include <intrin.h>
#include <cstdint>
#include <cstring>
#include <limits>

namespace custom_option_access {
using LimitGetter = int(__fastcall*)(void*, int);
inline LimitGetter original{};
inline std::uintptr_t image{};
inline constexpr std::uintptr_t GetterRva=0x7886c60;
inline thread_local bool lastPairUnlimited{};

// Native display code already understands -1 as unlimited. Two entry/action
// checks still compare/subtract it as a finite count. Adapt only those callers;
// the count display and every other caller retain the original sentinel.
__declspec(noinline) inline int __fastcall Limit(void* self,int group) {
    const auto caller=reinterpret_cast<std::uintptr_t>(_ReturnAddress())-image;
    const int value=original(self,group);
    if(caller==0x202c9f9)lastPairUnlimited=(value==-1);
    if(value==-1&&(caller==0x202d419||caller==0x203ce10))
        return (std::numeric_limits<int>::max)();
    return value;
}

inline bool Guard(std::uintptr_t base) {
    constexpr unsigned char getter[]{0x4c,0x8b,0x41,0x10,0x49,0x8b,0xc8,0x49,0x8b,0x40,0x08,0x80,0x78,0x19,0x00,0x75,0x17};
    constexpr unsigned char eligibility[]{0xe8,0x47,0x98,0x85,0x05,0x85,0xc0,0x7e,0x12};
    constexpr unsigned char action[]{0xe8,0x50,0x9e,0x84,0x05,0x0f,0xb6,0x8e,0x88,0x08,0x00,0x00};
    constexpr unsigned char display[]{0xe8,0xad,0xa5,0x84,0x05,0x0f,0xb6,0x8f,0x88,0x08,0x00,0x00,0x83,0xf8,0xff};
    constexpr unsigned char pair[]{0xe8,0x67,0xa2,0x85,0x05,0x0f,0xb6,0x8e,0x88,0x08,0x00,0x00};
    constexpr unsigned char confirmation[]{0xe8,0x78,0x34,0xff,0xff,0x8b,0x5c,0x24,0x5c,0x2b,0x5c,0x24,0x58,0xb9,0x74,0x3a,0xf7,0x05,0xe8,0x66,0x2c,0x20,0x05};
    return !std::memcmp(reinterpret_cast<void*>(base+GetterRva),getter,sizeof(getter))&&
        !std::memcmp(reinterpret_cast<void*>(base+0x202d414),eligibility,sizeof(eligibility))&&
        !std::memcmp(reinterpret_cast<void*>(base+0x203ce0b),action,sizeof(action))&&
        !std::memcmp(reinterpret_cast<void*>(base+0x203c6ae),display,sizeof(display))&&
        !std::memcmp(reinterpret_cast<void*>(base+0x202c9f4),pair,sizeof(pair))&&
        !std::memcmp(reinterpret_cast<void*>(base+0x20394f3),confirmation,sizeof(confirmation));
}

inline bool Install(HMODULE host,void(*log)(const char*,const char*)) {
    image=reinterpret_cast<std::uintptr_t>(host);
    if(!Guard(image)){log("custom_option_access_guard_failed","native-limit");return false;}
    const auto initialized=MH_Initialize();
    if(initialized!=MH_OK&&initialized!=MH_ERROR_ALREADY_INITIALIZED){log("custom_option_access_install_failed","minhook-init");return false;}
    void* target=reinterpret_cast<void*>(image+GetterRva);
    if(MH_CreateHook(target,reinterpret_cast<void*>(&Limit),reinterpret_cast<void**>(&original))!=MH_OK){
        log("custom_option_access_install_failed","minhook-create");return false;
    }
    if(MH_EnableHook(target)!=MH_OK){MH_RemoveHook(target);log("custom_option_access_install_failed","minhook-enable");return false;}
    log("custom_option_access_installed","native-unlimited;two-callers");
    return true;
}
}
