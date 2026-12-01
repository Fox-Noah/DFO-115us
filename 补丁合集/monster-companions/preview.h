#pragma once
#include "companion_catalog.h"
#include "preview_catalog.h"
#include <algorithm>
#include <array>
#include <cmath>
#include <cstdint>
#include <intrin.h>
#include <iterator>

namespace monster_companion_preview {
using Draw = std::intptr_t(__fastcall*)(void*, float, float, float, float, float, float);
inline Draw draw{};
inline std::uintptr_t image{};
inline constexpr std::uintptr_t DrawRva = 0x5a3de10;
inline constexpr std::uintptr_t InventoryCaller = 0x18a7e83;
inline constexpr std::uintptr_t ClippedPreviewCallers[] = {
    InventoryCaller, 0x58aa516, 0x672b65e, 0x69372ba,
};
inline bool IsClippedPreviewCaller(std::uintptr_t caller) {
    return std::find(std::begin(ClippedPreviewCallers),std::end(ClippedPreviewCallers),caller)
        != std::end(ClippedPreviewCallers);
}

template<class T> inline T& Field(void* object, unsigned offset) {
    return *reinterpret_cast<T*>(static_cast<unsigned char*>(object) + offset);
}

struct NativeScale {
    void* preview{};
    void* item{};
    void* animation{};
    unsigned species{};
    float x{}, y{};
};
inline thread_local std::array<NativeScale,16> nativeScales{};
inline thread_local unsigned nextNativeScale{};

inline bool OriginalScale(void* preview,float requestedX,float requestedY,float& x,float& y) {
    if (std::isfinite(requestedX) && std::isfinite(requestedY) && requestedX > 0 && requestedY > 0) {
        x=requestedX;y=requestedY;
        return true;
    }
    // 146B63CB0 leaves native animation scale unchanged when a requested
    // axis is nonpositive. Zero therefore does not mean an invisible pet.
    void* animation{};
    for (const auto offset:{0x58u,0x48u,0x68u}) {
        animation=Field<void*>(preview,offset);
        if (animation) break;
    }
    if (!animation) return false;
    const auto species=Field<unsigned>(preview,0x98);
    const auto item=Field<void*>(preview,0xa0);
    for (const auto& saved:nativeScales) {
        if (saved.preview==preview && saved.item==item && saved.animation==animation && saved.species==species) {
            x=saved.x;y=saved.y;
            return true;
        }
    }
    x=Field<float>(animation,0x488);
    y=Field<float>(animation,0x490);
    if (!std::isfinite(x) || !std::isfinite(y) || x<=0 || y<=0) return false;
    // Keep the unmodified baseline across frames and panel-size changes.
    // Reading our previous fitted scale here would progressively shrink it.
    nativeScales[nextNativeScale++ % nativeScales.size()]={preview,item,animation,species,x,y};
    return true;
}

// Only native UI pet-preview caches are changed. Scene creatures,
// battle MOBs, source ANI, and their physical dimensions are never touched.
inline std::intptr_t __fastcall OnDraw(void* preview, float x, float y,
                                      float left, float top, float right, float bottom) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress()) - image;
    if (!IsClippedPreviewCaller(caller) || !preview)
        return draw(preview, x, y, left, top, right, bottom);
    using namespace monster_companion_native;
    static_assert(std::size(PreviewRects) == std::size(Profiles));
    const auto index = Field<unsigned>(preview, 0x98) - BaseSpecies;
    if (index >= std::size(PreviewRects))
        return draw(preview, x, y, left, top, right, bottom);
    const auto rect = PreviewRects[index];
    const float originalX = Field<float>(preview, 0x120);
    const float originalY = Field<float>(preview, 0x124);
    float effectiveX{},effectiveY{};
    if (!OriginalScale(preview,originalX,originalY,effectiveX,effectiveY))
        return draw(preview,x,y,left,top,right,bottom);
    const float width = (rect.right - rect.left) * effectiveX;
    const float height = (rect.bottom - rect.top) * effectiveY;
    const float availableWidth = right - left - 16.0f;
    const float availableHeight = bottom - top - 16.0f;
    if (!std::isfinite(width) || !std::isfinite(height) || width <= 0 || height <= 0
        || !std::isfinite(availableWidth) || !std::isfinite(availableHeight)
        || availableWidth <= 0 || availableHeight <= 0)
        return draw(preview, x, y, left, top, right, bottom);
    const float factor = (std::min)({1.0f, availableWidth / width, availableHeight / height});
    const float scaleX = effectiveX * factor;
    const float scaleY = effectiveY * factor;
    const float revisionX = static_cast<float>(Field<int>(preview, 0x78));
    const float revisionY = static_cast<float>(Field<int>(preview, 0x7c));
    // Preserve a correctly placed small pet. Otherwise clamp its anchor to
    // the range which keeps every measured idle frame inside the panel.
    const auto clampAnchor = [](float anchor, float low, float high) {
        return low <= high ? std::clamp(anchor, low, high) : (low + high) * 0.5f;
    };
    x = clampAnchor(x + revisionX, left + 8.0f - rect.left * scaleX,
                    right - 8.0f - rect.right * scaleX) - revisionX;
    y = clampAnchor(y + revisionY, top + 8.0f - rect.top * scaleY,
                    bottom - 8.0f - rect.bottom * scaleY) - revisionY;
    Field<float>(preview, 0x120) = scaleX;
    Field<float>(preview, 0x124) = scaleY;
    const auto result = draw(preview, x, y, left, top, right, bottom);
    Field<float>(preview, 0x120) = originalX;
    Field<float>(preview, 0x124) = originalY;
    return result;
}
} // namespace monster_companion_preview
