#pragma once
#include <cstdint>

namespace option_visual {
using Create = void*(__fastcall*)(void*,const wchar_t*,int);
using Append = std::uintptr_t(__fastcall*)(void*,void*);
using Destroy = void(__fastcall*)(void*);
inline Create create;
inline Append append;
inline Destroy destroy;
inline constexpr float IconColumn=18.0f;

inline void Attach(void* row,float pixelInset) {
    // Native IMAGE_INFO is 72 bytes, copied into row+136 by 145A405A0.
    // Mode2 is a leading decoration; 146838CF0 does not advance text for it.
    struct ImageInfo {
        alignas(8) unsigned char bytes[72]{};
        ~ImageInfo(){destroy(bytes);}
    } info;
    create(info.bytes,L"Interface2/ToolTipEquipment/ToolTip_Icon.img",14);
    tooltip90::Field<float>(info.bytes,36)=pixelInset;
    tooltip90::Field<int>(info.bytes,52)=2;
    tooltip90::Field<float>(info.bytes,56)=IconColumn;
    append(row,info.bytes);
}
}
