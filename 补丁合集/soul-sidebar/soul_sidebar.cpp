#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "soul_sidebar.h"
#include "guards.h"
#include <MinHook.h>
#include <intrin.h>
#include <cstring>
#include <cstdio>
#include <iterator>

void Tooltip90Log(const char*, const char*);

namespace soul_sidebar_native {
std::uintptr_t image{};
using IndexFn = unsigned(__fastcall*)(unsigned);
using ItemFn = void*(__fastcall*)(void*, int);
using DragFn = std::uintptr_t(__fastcall*)(void*, unsigned, int, int, int, void*, std::uintptr_t);
using ConstructFn = void*(__fastcall*)(void*, void*, unsigned, void*, int);
using SelectFn = unsigned char(__fastcall*)(void*, int, unsigned char);
using DrawFn = std::uintptr_t(__fastcall*)(void*);
using PositionFn = const void*(__fastcall*)(void*, void*);
using SetPositionFn = void(__fastcall*)(void*, const void*);
using AssignItemFn = std::uintptr_t(__fastcall*)(void*, unsigned*, char);
IndexFn indexOriginal{};
IndexFn slotOriginal{};
ItemFn itemOriginal{};
DragFn dragOriginal{};
ConstructFn constructOriginal{};
SelectFn selectOriginal{};
DrawFn drawOriginal{};
PositionFn getPosition{};
SetPositionFn setPosition{};
AssignItemFn assignItemOriginal{};

constexpr unsigned SoulIds[] = {10100115, 10100116, 10099773, 10099774,
                               10099775, 10158124, 10361516};
constexpr int SoulSlots[] = {369, 370, 371, 372, 373, 374, 379};

std::uintptr_t AssignItemFrom(void* control, unsigned* item, char flag,
                             std::uintptr_t caller) {
    const auto result = assignItemOriginal(control, item, flag);
    unsigned column{}, skippedRows{};
    if (caller == image + 0x4986f42) {
        unsigned index{};
        while (index < std::size(SoulIds) && SoulIds[index] != item[0]) ++index;
        if (index == std::size(SoulIds)) return result;
        column = index % 2;
        skippedRows = index - index / 2;
    } else if (caller == image + 0x49870cb) {
        if (item[0] != 10415190 && item[0] != 10415191) return result;
        column = item[0] == 10415191 ? 1u : 0u;
        skippedRows = column;
    } else {
        return result;
    }
    // The constructor has just placed this real item control at
    // (marker.x, marker.y + index * 30). Fold that native position into two
    // columns; quantity, tooltip and mouse handling retain this same control.
    float position[2]{};
    const auto* native = static_cast<const float*>(getPosition(control, position));
    const float grid[] = {native[0] + 30.0f * column,
                          native[1] - 30.0f * skippedRows};
    setPosition(control, grid);
    return result;
}
std::uintptr_t __fastcall AssignItem(void* control, unsigned* item, char flag) {
    return AssignItemFrom(control, item, flag,
                          reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}

bool Readable(const void* p, std::size_t bytes) {
    MEMORY_BASIC_INFORMATION info{};
    if (!p || !VirtualQuery(p, &info, sizeof(info)) || info.State != MEM_COMMIT ||
        info.Protect & (PAGE_GUARD | PAGE_NOACCESS)) return false;
    const auto offset = reinterpret_cast<std::uintptr_t>(p) -
                        reinterpret_cast<std::uintptr_t>(info.BaseAddress);
    return offset <= info.RegionSize && bytes <= info.RegionSize - offset;
}
template<class T> T Get(const void* p, std::size_t offset) {
    T value{};
    std::memcpy(&value, static_cast<const unsigned char*>(p) + offset, sizeof(value));
    return value;
}
unsigned __fastcall SoulIndex(unsigned index) {
    // 145AD9BA0 has exactly one code caller: the quality-control constructor.
    // Leave the shared five-element table and unrelated material readers alone.
    return index < 7 ? SoulIds[index] : ~0u;
}
int DisplaySlot(int slot) {
    return slot >= 375 && slot < 382 ? SoulSlots[slot - 375] : slot;
}
unsigned SoulSlotFrom(unsigned itemId, std::uintptr_t caller) {
    // The native new-soul mapper only knows its five new IDs. Resolve the
    // unified seven IDs for this popup's quantity/tooltip refresh alone.
    if (caller == image + 0x498a310) {
        for (unsigned i = 0; i < 7; ++i)
            if (SoulIds[i] == itemId) return static_cast<unsigned>(SoulSlots[i]);
    }
    return slotOriginal(itemId);
}
unsigned __fastcall SoulSlot(unsigned itemId) {
    return SoulSlotFrom(itemId, reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
void* ItemAtFrom(void* inventory, int slot, std::uintptr_t caller) {
    // Only two native quality-soul mouse actions manufacture 375+row. Refresh
    // and tooltip use the control's item ID through 145AD6B70 already.
    if (caller == image + 0x4989529 || caller == image + 0x49895f5)
        slot = DisplaySlot(slot);
    return itemOriginal(inventory, slot);
}
void* __fastcall ItemAt(void* inventory, int slot) {
    return ItemAtFrom(inventory, slot, reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
std::uintptr_t DragFrom(void* manager, unsigned event, int kind, int itemId,
                       int slot, void* reference, std::uintptr_t item,
                       std::uintptr_t caller) {
    // The slot is the fifth argument, as proved at 144988DB6; the second is
    // event 163. Preserve the native ownership of the sixth argument.
    if (caller == image + 0x4988dd4) slot = DisplaySlot(slot);
    return dragOriginal(manager, event, kind, itemId, slot, reference, item);
}
std::uintptr_t __fastcall Drag(void* manager, unsigned event, int kind, int itemId,
                             int slot, void* reference, std::uintptr_t item) {
    return DragFrom(manager, event, kind, itemId, slot, reference, item,
                    reinterpret_cast<std::uintptr_t>(_ReturnAddress()));
}
void Hide(void* control) {
    if (!Readable(control, sizeof(void*))) return;
    const auto table = Get<std::uintptr_t>(control, 0);
    if (!Readable(reinterpret_cast<void*>(table), 24)) return;
    const auto fn = Get<std::uintptr_t>(reinterpret_cast<void*>(table), 16);
    if (!Readable(reinterpret_cast<void*>(fn), 1)) return;
    reinterpret_cast<void(__fastcall*)(void*, bool)>(fn)(control, false);
}
void NormalizeButtons(void* owner) {
    if (!Readable(owner, 1612)) return;
    const auto cube = Get<void*>(owner, 1560);
    const auto old = Get<void*>(owner, 1576);
    if (Get<int>(owner, 1608) == 1002 && cube && old && getPosition && setPosition) {
        // The native selector placed the old-soul button below the expanded
        // soul popup. Reuse that actual position for the remaining cube button.
        alignas(8) unsigned char position[16]{};
        const auto* value = getPosition(old, position);
        if (value) setPosition(cube, value);
    }
    Hide(old);
}
void* __fastcall Construct(void* owner, void* parent, unsigned type, void* layout, int derived) {
    auto* result = constructOriginal(owner, parent, type, layout, derived);
    NormalizeButtons(result);
    return result;
}
unsigned char __fastcall Select(void* owner, int selected, unsigned char forced) {
    // Old saved selections and any programmatic 1001 request use the same
    // unified soul popup. The parent consumes owner+1608 after this returns.
    if (selected == 1001) selected = 1002;
    const auto result = selectOriginal(owner, selected, forced);
    NormalizeButtons(owner);
    return result;
}
void MergeNotifications() {
    auto* old = reinterpret_cast<unsigned char*>(image + 0xe6669a9);
    auto* current = reinterpret_cast<unsigned char*>(image + 0xe6669aa);
    if (Readable(old, 2)) {
        *current = static_cast<unsigned char>(*current || *old);
        *old = 0;
    }
}
std::uintptr_t __fastcall Draw(void* owner) {
    // Newly received old-ID material must notify the visible unified tab;
    // otherwise native draw would emit a marker for the removed old tab.
    MergeNotifications();
    return drawOriginal(owner);
}

bool GuardsMatch(std::uintptr_t base) {
    for (const auto& guard : soul_sidebar::Guards) {
        const auto* p = reinterpret_cast<const void*>(base + guard.rva);
        if (!Readable(p, guard.bytes.size()) || std::memcmp(p, guard.bytes.data(), guard.bytes.size()))
            return false;
    }
    for (const auto& patch : soul_sidebar::Patches) {
        const auto* p = reinterpret_cast<const void*>(base + patch.rva);
        if (!Readable(p, patch.length) || std::memcmp(p, patch.before.data(), patch.length))
            return false;
    }
    return true;
}
bool Write(const soul_sidebar::Patch& patch, bool install) {
    auto* destination = reinterpret_cast<void*>(image + patch.rva);
    const auto* expected = install ? patch.before.data() : patch.after.data();
    const auto* value = install ? patch.after.data() : patch.before.data();
    if (!Readable(destination, patch.length) || std::memcmp(destination, expected, patch.length)) return false;
    DWORD protection{};
    if (!VirtualProtect(destination, patch.length, PAGE_EXECUTE_READWRITE, &protection)) return false;
    std::memcpy(destination, value, patch.length);
    FlushInstructionCache(GetCurrentProcess(), destination, patch.length);
    DWORD ignored{};
    // The byte write has happened. Keep it in the transaction's rollback set
    // even if restoring page attributes fails unexpectedly.
    if (!VirtualProtect(destination, patch.length, protection, &ignored))
        Tooltip90Log("soul_sidebar_page_protection", "could not restore original page attributes");
    return true;
}
bool InstallHooks(std::uintptr_t base) {
    image = base;
    if (!GuardsMatch(base)) {
        Tooltip90Log("soul_sidebar_install", "native byte guard failed");
        return false;
    }
    getPosition = reinterpret_cast<PositionFn>(image + 0x6ec94a0);
    setPosition = reinterpret_cast<SetPositionFn>(image + 0x6ecc720);
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) return false;
    struct Hook { std::uintptr_t rva; void* replacement; void** original; };
    const Hook hooks[] = {
        {0x5ad9ba0, reinterpret_cast<void*>(&SoulIndex), reinterpret_cast<void**>(&indexOriginal)},
        {0x5ad6b70, reinterpret_cast<void*>(&SoulSlot), reinterpret_cast<void**>(&slotOriginal)},
        {0x5ad8d10, reinterpret_cast<void*>(&ItemAt), reinterpret_cast<void**>(&itemOriginal)},
        {0x6697040, reinterpret_cast<void*>(&Drag), reinterpret_cast<void**>(&dragOriginal)},
        {0x49927c0, reinterpret_cast<void*>(&Construct), reinterpret_cast<void**>(&constructOriginal)},
        {0x4993f10, reinterpret_cast<void*>(&Select), reinterpret_cast<void**>(&selectOriginal)},
        {0x4993090, reinterpret_cast<void*>(&Draw), reinterpret_cast<void**>(&drawOriginal)},
        {0x5508290, reinterpret_cast<void*>(&AssignItem), reinterpret_cast<void**>(&assignItemOriginal)}
    };
    unsigned created{}, patched{};
    for (const auto& hook : hooks) {
        if (MH_CreateHook(reinterpret_cast<void*>(image + hook.rva), hook.replacement, hook.original) != MH_OK) break;
        ++created;
    }
    bool ok = created == std::size(hooks);
    if (ok) {
        for (const auto& patch : soul_sidebar::Patches) {
            if (!Write(patch, true)) { ok = false; break; }
            ++patched;
        }
    }
    if (ok) for (const auto& hook : hooks)
        if (MH_QueueEnableHook(reinterpret_cast<void*>(image + hook.rva)) != MH_OK) { ok = false; break; }
    if (ok) ok = MH_ApplyQueued() == MH_OK;
    if (!ok) {
        for (unsigned i = 0; i < created; ++i) {
            MH_DisableHook(reinterpret_cast<void*>(image + hooks[i].rva));
            MH_RemoveHook(reinterpret_cast<void*>(image + hooks[i].rva));
        }
        while (patched) Write(soul_sidebar::Patches[--patched], false);
    }
    Tooltip90Log("soul_sidebar_install", ok ? "two tabs; compact two-column soul panel; seven quality souls and two special materials" : "own hooks and loop changes rolled back");
    return ok;
}
} // namespace soul_sidebar_native

bool InstallSoulSidebar(HMODULE executable) {
    if (!executable || executable != GetModuleHandleW(nullptr)) return false;
    return soul_sidebar_native::InstallHooks(reinterpret_cast<std::uintptr_t>(executable));
}
