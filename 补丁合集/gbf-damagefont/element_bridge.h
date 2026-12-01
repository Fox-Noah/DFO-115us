#pragma once
#include "gbf_damagefont.h"
#include <cstddef>
#include <vector>

namespace gbf_damagefont {
struct NumberBinding {
    GbfDamageElement main{GbfDamageElement::Unknown};
    std::vector<GbfDamageElement> contributions;
    GbfDamageDisplayKind displayKind{GbfDamageDisplayKind::Hit};
};
struct NativeHook { std::uint32_t rva; void* detour; void** original; };
const NumberBinding* CurrentHitBinding();
void* CurrentHitTarget();
const NativeHook* ElementHooks(std::size_t& count);
void SetElementImage(std::uintptr_t base);
void ClearElementEvents();
} // namespace gbf_damagefont
