#pragma once
#include <array>
#include <cstdint>
#include <cstring>
#include <cwchar>
#include <string>

extern "C" {
#include "../client-script-bridge/vendor/minhook-1.3.4/src/buffer.h"
}

namespace option_percent {
using Format = void*(__cdecl*)(void*,const wchar_t*,...);
using Draw = void(__cdecl*)(void*,float,float,std::uint32_t,const wchar_t*,...);
inline Format nativeFormat{};
inline Draw nativeDraw{};
inline thread_local bool literalRow{};
struct RowScope {
    bool previous;
    explicit RowScope(bool enabled):previous(literalRow) { literalRow=enabled; }
    ~RowScope() { literalRow=previous; }
};

// These row sites take completed text, with no formatting arguments.
// Keep native formatting outside the owned modern-option row. Inside it,
// supply the text as an argument so a literal percent is never parsed again.
inline std::wstring DecodePercentPairs(const wchar_t* text) {
    std::wstring literal;
    for(std::size_t i=0;text[i];++i) {
        literal+=text[i];
        if(text[i]==L'%' && text[i+1]==L'%')++i;
    }
    return literal;
}
inline void* __fastcall FormatRow(void* output,const wchar_t* text) {
    if(!literalRow || !text)return nativeFormat(output,text);
    if(!std::wcsstr(text,L"%%"))return nativeFormat(output,L"%ls",text);
    const auto literal=DecodePercentPairs(text);
    return nativeFormat(output,L"%ls",literal.c_str());
}
inline void __fastcall DrawRow(void* owner,float x,float y,std::uint32_t color,const wchar_t* text) {
    if(!literalRow || !text){nativeDraw(owner,x,y,color,text);return;}
    if(!std::wcsstr(text,L"%%")){nativeDraw(owner,x,y,color,L"%ls",text);return;}
    const auto literal=DecodePercentPairs(text);
    nativeDraw(owner,x,y,color,L"%ls",literal.c_str());
}

struct Call { std::uint32_t rva;bool draw; };
inline constexpr std::array<Call,9> Calls={{{0x6838e9c,false},{0x68392b5,false},
    {0x6839542,false},{0x68397c3,false},{0x6839c82,false},
    {0x683952a,true},{0x68397ac,true},{0x6839ab0,true},{0x6839c4b,true}}};
inline bool Install(std::uintptr_t image) {
    nativeFormat=reinterpret_cast<Format>(image+0x6e8cf20);
    nativeDraw=reinterpret_cast<Draw>(image+0x6ebe110);
    // Reuse MinHook's initialized near allocator for a single absolute jump
    // relay, allowing the native CALL/return sequence to remain unchanged.
    auto* relay=static_cast<unsigned char*>(AllocateBuffer(reinterpret_cast<void*>(image+Calls[0].rva)));
    if(!relay)return false;
    const unsigned char jump[]={0xff,0x25,0,0,0,0};
    std::memcpy(relay,jump,sizeof jump);
    const auto target=reinterpret_cast<std::uintptr_t>(&FormatRow);
    std::memcpy(relay+sizeof jump,&target,sizeof target);
    const auto drawTarget=reinterpret_cast<std::uintptr_t>(&DrawRow);
    std::memcpy(relay+16,jump,sizeof jump);
    std::memcpy(relay+16+sizeof jump,&drawTarget,sizeof drawTarget);
    FlushInstructionCache(GetCurrentProcess(),relay,30);
    std::array<std::array<unsigned char,5>,Calls.size()> before{};
    std::size_t changed{};
    for(const auto& site:Calls) {
        auto* call=reinterpret_cast<unsigned char*>(image+site.rva);
        const auto offset=reinterpret_cast<std::intptr_t>(relay+(site.draw?16:0))-reinterpret_cast<std::intptr_t>(call+5);
        DWORD prior{};
        if(offset<INT32_MIN || offset>INT32_MAX || !VirtualProtect(call,5,PAGE_EXECUTE_READWRITE,&prior))break;
        std::memcpy(before[changed].data(),call,5);
        const auto relative=static_cast<std::int32_t>(offset);
        std::memcpy(call+1,&relative,sizeof relative);
        DWORD ignored{};VirtualProtect(call,5,prior,&ignored);
        FlushInstructionCache(GetCurrentProcess(),call,5);
        ++changed;
    }
    if(changed==Calls.size())return true;
    while(changed) {
        --changed;
        auto* call=reinterpret_cast<void*>(image+Calls[changed].rva);DWORD prior{};
        if(VirtualProtect(call,5,PAGE_EXECUTE_READWRITE,&prior)) {
            std::memcpy(call,before[changed].data(),5);
            DWORD ignored{};VirtualProtect(call,5,prior,&ignored);
            FlushInstructionCache(GetCurrentProcess(),call,5);
        }
    }
    FreeBuffer(relay);
    return false;
}
}
