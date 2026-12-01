#pragma once

// Included after the shared sp_anchor_native identity and Matches helpers.
namespace sp_anchor_native::extra {
inline constexpr std::uintptr_t AdvantageRVA=0x1f20b00;
using Advantage=float(__fastcall*)(void*,void*);
inline Advantage advantageOriginal{};

inline float __fastcall AdvantageBySP(void* self,void* skill) {
    const int lo=Read<int>(self,0x508),hi=Read<int>(self,0x50c);
    if(!skill||(lo==-1&&hi==-1)||(lo<=1&&hi>=100)||hi<=0)
        return advantageOriginal(self,skill);
    auto* owner=Native<void*(__fastcall*)(void*)>(0x5f37660)(self);
    if(!owner)return advantageOriginal(self,skill);
    auto* actor=Native<void*(__fastcall*)(void*)>(0x50be2c0)(owner);
    if(!actor)return advantageOriginal(self,skill);
    auto* definition=Native<void*(__fastcall*)(void*)>(0x0e54e40)(skill);
    if(!definition)return advantageOriginal(self,skill);
    int id{};Native<void(__fastcall*)(void*,int*)>(0x6e920a0)(definition,&id);
    const auto job=static_cast<unsigned>(Virtual<int(__fastcall*)(void*)>(actor,0x12e0)(actor));
    const auto* identity=Find(job,static_cast<unsigned>(id));
    if(!identity)return advantageOriginal(self,skill);
    if(!Matches(*identity,lo,hi))return 0.0f;
    // The native class is 0x510 bytes (0x520 make_shared allocation including
    // the 16-byte control block). This raw private view borrows its original
    // owner references and has no object destructor/refcount lifetime of its
    // own. The original getter only reads the view, preserving all subsequent
    // item/linked-skill eligibility and its exact configured float value.
    alignas(16) std::array<unsigned char,0x510> eligible;
    std::memcpy(eligible.data(),self,eligible.size());
    const int all=-1;
    std::memcpy(eligible.data()+0x508,&all,sizeof(all));
    std::memcpy(eligible.data()+0x50c,&all,sizeof(all));
    return advantageOriginal(eligible.data(),skill);
}

inline bool Guard() {
    constexpr unsigned char entry[]{0x40,0x57,0x41,0x56,0x41,0x57,0x48,0x83,0xec,0x40,0x48,0xc7,0x44,0x24,0x20,0xfe,0xff,0xff,0xff,0x48,0x89,0x5c,0x24,0x68,0x48,0x89,0x6c,0x24,0x70,0x48,0x89,0x74,0x24,0x78};
    constexpr unsigned char firstRange[]{0x48,0x8b,0xcb,0xe8,0xd7,0xae,0xf9,0x03,0x3b,0x86,0x08,0x05,0,0,0x0f,0x8c};
    return !std::memcmp(reinterpret_cast<const void*>(image+AdvantageRVA),entry,sizeof(entry))&&
           !std::memcmp(reinterpret_cast<const void*>(image+0x1f20b51),firstRange,sizeof(firstRange));
}
}
