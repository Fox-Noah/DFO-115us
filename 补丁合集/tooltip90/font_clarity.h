#pragma once
#include <array>
#include <atomic>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <intrin.h>

// The host owns PE/path guards and MinHook lifetime. Native startup policy
// is disabled by the separate exact two-byte font-clarity component.
namespace dnf_font_clarity {
using Byte = unsigned char;
using LogFn = void(*)(const char*,const char*);
using GlyphFn = void*(__fastcall*)(void*,std::uint16_t,Byte);
inline GlyphFn glyphOriginal{};
inline LogFn log{};
inline std::atomic_uint emitted{};
inline std::atomic_uint probeCount{};
inline constexpr std::uint32_t GlyphRva=0x87a75f0;
inline constexpr std::array<Byte,24> GlyphGuard={
    0x48,0x89,0x5c,0x24,0x08,0x48,0x89,0x74,0x24,0x10,0x55,0x57,
    0x41,0x54,0x41,0x56,0x41,0x57,0x48,0x8b,0xec,0x48,0x83,0xec};
template<class T> inline T Read(void* p,std::size_t offset) {
    return *reinterpret_cast<T*>(static_cast<Byte*>(p)+offset);
}
struct EquipmentSample {
    void* owner{};
    void* row{};
    void* descriptor{};
    void* font{};
    int line{};
};
inline thread_local EquipmentSample equipmentSample{};
// The host enters only while drawing a page with owned equipment descriptors.
// A nested foreign Draw suspends the scope, even on the same render thread.
struct DrawScope {
    EquipmentSample previous;
    explicit DrawScope(void* owner):previous(equipmentSample) {
        equipmentSample={};equipmentSample.owner=owner;
    }
    ~DrawScope(){equipmentSample=previous;}
};
// Cached row identity survives after equipment-generation TLS has unwound.
// The host supplies its existing owned-descriptor test; other UI stays outside.
struct RowScope {
    EquipmentSample previous;
    RowScope(void* row,bool owned):previous(equipmentSample) {
        equipmentSample={};
        if(previous.owner && owned) {
            equipmentSample.owner=previous.owner;equipmentSample.row=row;
            equipmentSample.descriptor=Read<void*>(row,8);
            equipmentSample.font=Read<void*>(equipmentSample.descriptor,16);
            equipmentSample.line=Read<int>(row,0);
        }
    }
    ~RowScope(){equipmentSample=previous;}
};
inline void* __fastcall Glyph(void* cache,std::uint16_t character,Byte alternate) {
    void* result=glyphOriginal(cache,character,alternate);
    // Only a real CJK lookup inside an owned equipment row consumes a sample.
    // Startup ASCII, generation-time measurement and other UI cannot exhaust it.
    if(!log || !equipmentSample.row || character<0x4e00 || character>0x9fff)return result;
    if(log && probeCount.fetch_add(1,std::memory_order_relaxed)<8) {
        void* info=cache?Read<void*>(cache,0):nullptr;
        char detail[400]{};
        std::snprintf(detail,sizeof detail,
            "revision=10;scope=equipment-row;owner=%p;row=%p;line=%d;desc=%p;desc-font=%p;caller=%p;char=%04x;alternate=%u;font=%d;requested=%d;cachePolicy=%d;result=%p",
            equipmentSample.owner,equipmentSample.row,equipmentSample.line,equipmentSample.descriptor,equipmentSample.font,
            _ReturnAddress(),unsigned(character),unsigned(alternate),info?Read<int>(info,0x10):-1,
            cache?Read<int>(cache,0x24):-1,cache?Read<int>(cache,0x34):-1,result);
        log("font_glyph_probe",detail);
    }
    // Sample only actual native results. No extra measure, raster or draw calls.
    if(!result)return result;
    void* info=Read<void*>(cache,0);
    const int font=Read<int>(info,0x10),size=Read<int>(cache,0x24);
    const Byte mode=Read<Byte>(result,0x34);
    const std::uint64_t key=(std::uint64_t(std::uint32_t(font))<<32)
        |(std::uint64_t(alternate!=0)<<31)|(std::uint64_t(std::uint16_t(size))<<8)|mode;
    static thread_local std::array<std::uint64_t,16> seen{};
    static thread_local unsigned count{};
    for(unsigned i=0;i<count;++i)if(seen[i]==key)return result;
    if(count==seen.size())return result;
    seen[count++]=key;
    if(emitted.fetch_add(1,std::memory_order_relaxed)>=48)return result;
    const int policy=Read<int>(cache,0x34);
    // Only font0/26 have a source-closed fixed-policy table contract here.
    // Other real row fonts still report their native glyph and requested size,
    // without inventing a policy index or pretending its raster is known.
    const bool knownPolicy=font==0 || font==26;
    int fixed=-1,multiplier=-1,threshold=-1,raster=-1;float scale{};
    if(knownPolicy) {
        void* manager=Read<void*>(cache,8);
        auto* table=Read<Byte*>(manager,0x1a0)+font*3;
        fixed=table[0];multiplier=table[1];threshold=table[2];
        const bool applies=policy==1 && size>=threshold && fixed!=0;
        raster=applies?fixed:size;scale=applies?float(size)/float(raster):1.0f;
    }
    char detail[768]{};
    std::snprintf(detail,sizeof detail,
        "revision=10;scope=equipment-row;owner=%p;row=%p;line=%d;desc=%p;desc-font=%p;font=%d;requested=%d;policy-known=%u;raster=%d;cachePolicy=%d;fixed=%d,%d,%d;scale=%.6f;pixelmode=%u;advance=%.6f;offset=%.6f,%.6f;quad=%.6f,%.6f;spacingPermille=%d;char=%04x;alternate=%u",
        equipmentSample.owner,equipmentSample.row,equipmentSample.line,equipmentSample.descriptor,equipmentSample.font,
        font,size,knownPolicy?1u:0u,raster,policy,fixed,multiplier,threshold,scale,
        unsigned(mode),Read<float>(result,0x18),Read<float>(result,0x20),Read<float>(result,0x24),
        Read<float>(result,0x28),Read<float>(result,0x2c),
        Read<int>(info,0x20)+Read<int>(cache,0x38),unsigned(character),unsigned(alternate));
    log("font_native_glyph",detail);
    return result;
}
}
