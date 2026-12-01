#pragma once
#include <initializer_list>

// Include after sp_anchor_conditions.h. Install with MinHook at CompareRVA.
namespace sp_anchor_native::remain {
inline constexpr std::uintptr_t CompareRVA=0x1c1110;
using Compare=bool(__fastcall*)(int,int,int);
inline Compare compareOriginal{};
inline void* entry{};

inline bool __fastcall CompareDefinition(void* definition,int operation,int threshold,void* actor) {
    int id{};
    Native<void(__fastcall*)(void*,int*)>(0x6e920a0)(definition,&id);
    const auto job=static_cast<unsigned>(Virtual<int(__fastcall*)(void*)>(actor,0x12e0)(actor));
    if(const auto* identity=Find(job,static_cast<unsigned>(id)))
        return conditions::CompareBySP(*identity,operation,threshold);
    int required{};
    Native<void(__fastcall*)(void*,int*)>(0x6e920a0)(static_cast<unsigned char*>(definition)+0xb8,&required);
    return compareOriginal(required,operation,threshold);
}

inline bool Guard(std::uintptr_t base) {
    const auto same=[base](std::uintptr_t offset,const std::initializer_list<unsigned char>& bytes) {
        return !std::memcmp(reinterpret_cast<const void*>(base+offset),bytes.begin(),bytes.size());
    };
    return same(CompareRVA,{0x81,0xc2,0x18,0xfc,0xff,0xff,0x83,0xfa,0x06,0x77,0x44})&&
        same(0x4fa93e3,{0xe8,0xd8,0x4e,0x11,0x00,0x4c,0x8b,0xf0,0x48,0x89,0x44,0x24,0x40})&&
        same(0x4fa96d0,{0x48,0x8b,0x44,0x24,0x40,0x48,0x8b,0x00})&&
        same(0x4fa972e,{0x48,0x8b,0xc8,0xe8,0x0a,0xb7,0xea,0xfb,0x48,0x8b,0xf0})&&
        same(0x4fa9789,{0x44,0x8b,0x44,0x24,0x68,0x8b,0x54,0x24,0x64,0x41,0x8b,0xc9,0xe8,0x76,0x79,0x21,0xfb,0x84,0xc0})&&
        same(0x4fa97cf,{0x49,0x8b,0xcf,0xe8,0x69,0xb6,0xea,0xfb,0x48,0x8b,0xd8})&&
        same(0x4fa982a,{0x44,0x8b,0x44,0x24,0x68,0x8b,0x54,0x24,0x64,0x41,0x8b,0xc9,0xe8,0xd5,0x78,0x21,0xfb,0x84,0xc0})&&
        same(0x4fa9843,{0x44,0x8b,0x44,0x24,0x70,0x8b,0x54,0x24,0x6c,0x41,0x8b,0xcc,0xe8,0xbc,0x78,0x21,0xfb});
}

// Call before MH_CreateHook; image is already the shared loaded PE base.
// The leaf bridge has no stack frame, calls or nonvolatile writes. Both exits
// tail-jump, so the original return address, shadow space and x64 alignment
// are exactly the native call's. RAX/R10/R9 are volatile integer registers.
inline bool Prepare() {
    if(entry)return true;
    if(!Guard(image))return false;
    std::vector<unsigned char> code;
    const auto emit=[&code](std::initializer_list<unsigned char> bytes){code.insert(code.end(),bytes);};
    const auto imm=[&code](std::uintptr_t value){
        const auto* p=reinterpret_cast<const unsigned char*>(&value);code.insert(code.end(),p,p+8);
    };
    emit({0x4c,0x8b,0x14,0x24}); // mov r10,[rsp] (native return address)
    emit({0x48,0xb8});imm(image+0x4fa979a);
    emit({0x49,0x39,0xc2,0x75,0});const auto second=code.size()-1;
    emit({0x48,0x8b,0xce,0xeb,0});const auto common=code.size()-1; // rcx=rsi
    code[second]=static_cast<unsigned char>(code.size()-second-1);
    emit({0x48,0xb8});imm(image+0x4fa983b);
    emit({0x49,0x39,0xc2,0x75,0});const auto fallback=code.size()-1;
    emit({0x48,0x8b,0xcb}); // rcx=rbx (ordinary skill definition)
    code[common]=static_cast<unsigned char>(code.size()-common-1);
    emit({0x4c,0x8b,0x4c,0x24,0x48}); // r9=caller [rsp+40] actor
    emit({0x48,0xb8});imm(reinterpret_cast<std::uintptr_t>(&CompareDefinition));
    emit({0xff,0xe0}); // jmp rax; edx/r8d retain operation/threshold
    code[fallback]=static_cast<unsigned char>(code.size()-fallback-1);
    emit({0x48,0xb8});imm(reinterpret_cast<std::uintptr_t>(&compareOriginal));
    emit({0xff,0x20}); // jmp [rax]; all native comparison arguments untouched
    auto* memory=VirtualAlloc(nullptr,code.size(),MEM_COMMIT|MEM_RESERVE,PAGE_READWRITE);
    if(!memory)return false;
    std::memcpy(memory,code.data(),code.size());
    DWORD old{};
    if(!VirtualProtect(memory,code.size(),PAGE_EXECUTE_READ,&old)){VirtualFree(memory,0,MEM_RELEASE);return false;}
    FlushInstructionCache(GetCurrentProcess(),memory,code.size());
    entry=memory;return true;
}

// Only after the hook has been disabled/removed and its executing calls have
// drained. Do not release a bridge while another thread can still enter it.
inline void Release() {
    if(entry){VirtualFree(entry,0,MEM_RELEASE);entry=nullptr;}
    compareOriginal=nullptr;
}
}
