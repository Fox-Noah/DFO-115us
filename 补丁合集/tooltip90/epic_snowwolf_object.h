#pragma once
#include <cstddef>
#include <cstdint>
#include <cstring>
#include <windows.h>


// Native 48045 construction with a private resource identity. Installation is
// owned by the main hook table; no script, vtable or shared SnowFall data is patched.
namespace epic_snowwolf_object {
inline std::uintptr_t image{};
inline constexpr std::uint32_t PrivateId=109990101;
inline constexpr std::uintptr_t FactoryRVA=0x6124db0;
inline constexpr std::uintptr_t AllocateRVA=0x6e9f2a0;
inline constexpr std::uintptr_t ConstructorRVA=0x6296010;
inline constexpr std::size_t NativeSize=0x2ea0;
using Factory=void*(__fastcall*)(std::uint32_t,std::uint32_t,void*);
using Allocate=void*(__fastcall*)(std::size_t);
using Construct=void*(__fastcall*)(void*,std::uint32_t,std::uint32_t,int);
inline Factory factoryOriginal{};
inline void* __fastcall Create(std::uint32_t id,std::uint32_t parameter,void* context) {
    if(id!=PrivateId) return factoryOriginal(id,parameter,context);
    auto* storage=reinterpret_cast<Allocate>(image+AllocateRVA)(NativeSize);
    if(!storage) return nullptr;
    // Resolve the private OBJ/ATK while using the original native class.
    return reinterpret_cast<Construct>(image+ConstructorRVA)(storage,id,parameter,1);
}

inline bool Guard(std::uintptr_t base) {
    constexpr unsigned char factory[]{0x4c,0x89,0x44,0x24,0x18,0x89,0x54,0x24,0x10,0x89,0x4c,0x24,0x08,0x55,0x53,0x56,0x57,0x41,0x56,0x41,0x57};
    constexpr unsigned char construct[]{0x48,0x8b,0xc4,0x48,0x89,0x48,0x08,0x57,0x48,0x83,0xec,0x60,0x48,0xc7,0x40,0xd0,0xfe,0xff,0xff,0xff};
    constexpr unsigned char allocate[]{0x40,0x56,0x57,0x41,0x56,0x48,0x83,0xec,0x50,0x48,0xc7,0x44,0x24,0x40,0xfe,0xff,0xff,0xff};
    return !std::memcmp(reinterpret_cast<const void*>(base+FactoryRVA),factory,sizeof(factory))&&
           !std::memcmp(reinterpret_cast<const void*>(base+ConstructorRVA),construct,sizeof(construct))&&
           !std::memcmp(reinterpret_cast<const void*>(base+AllocateRVA),allocate,sizeof(allocate));
}
}
