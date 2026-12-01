#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "sealed_lock.h"
#include "guards.h"
#include <MinHook.h>
#include <intrin.h>
#include <cstdint>
#include <cstring>
#include <iterator>
#include <map>
#include <string>
#include <utility>

void Tooltip90Log(const char*, const char*);

namespace sealed_lock_native {
std::uintptr_t image{};
constexpr unsigned LockId = 896;
constexpr unsigned RareSoulId = 10099773;
constexpr unsigned LegacyRareSoulId = 10361512;
constexpr int RareSoulSlot = 371;

using CanOpenFn = bool(__fastcall*)();
using ProcFn = std::intptr_t(__fastcall*)(void*);
using SlotFn = int(__fastcall*)(void*, unsigned);
using CountFn = int(__fastcall*)(void*, unsigned);
using ItemAtFn = void*(__fastcall*)(void*, int);
using ItemIdFn = unsigned(__fastcall*)(void*);
using DefinitionFn = const unsigned char*(__fastcall*)(void*, unsigned, unsigned char);
using NameFn = const wchar_t*(__fastcall*)(unsigned);
using TextObjectFn = const void*(__fastcall*)(void*);
using SetTextFn = void(__fastcall*)(void*, const wchar_t*);
using SetColorFn = void(__fastcall*)(void*, unsigned);
struct SharedReference { void* object{}; void* control{}; };
using FindFn = SharedReference*(__fastcall*)(void*, SharedReference*, const wchar_t*);
using ReleaseFn = void(__fastcall*)(void*);
using DialogFn = std::intptr_t(__fastcall*)(void*, int, std::intptr_t, std::intptr_t);
using SetVisibleFn = void(__fastcall*)(void*, unsigned char);

CanOpenFn canOpenOriginal{};
ProcFn procOriginal{};
SlotFn slotOriginal{};
CountFn countItems{};
ItemAtFn itemAt{};
ItemIdFn itemId{};
DefinitionFn definition{};
NameFn itemName{};
TextObjectFn textObject{};
SetColorFn setColor{};
FindFn findControl{};
ReleaseFn releaseReference{};
DialogFn dialogOriginal{};

bool Readable(const void* address, std::size_t bytes) {
    if (!address) return false;
    auto cursor = reinterpret_cast<std::uintptr_t>(address);
    const auto end = cursor + bytes;
    if (end < cursor) return false;
    while (cursor < end) {
        MEMORY_BASIC_INFORMATION page{};
        if (!VirtualQuery(reinterpret_cast<const void*>(cursor), &page, sizeof(page)) ||
            page.State != MEM_COMMIT || (page.Protect & (PAGE_NOACCESS | PAGE_GUARD))) return false;
        const auto next = reinterpret_cast<std::uintptr_t>(page.BaseAddress) + page.RegionSize;
        if (next <= cursor) return false;
        cursor = next;
    }
    return true;
}
template<class T> T Read(const void* owner, std::size_t offset) {
    T value{};
    std::memcpy(&value, static_cast<const unsigned char*>(owner) + offset, sizeof(value));
    return value;
}
template<class T> T At(std::uintptr_t rva) { return reinterpret_cast<T>(image + rva); }
template<class T> T Virtual(void* owner, std::size_t offset) {
    return Read<T>(Read<const void*>(owner, 0), offset);
}
void* Controller() { return reinterpret_cast<void*>(image + 0xe662100); }
void* Inventory() { return Read<void*>(reinterpret_cast<void*>(image), 0xe683c80); }
void* SoulInventory() { return Read<void*>(reinterpret_cast<void*>(image), 0xe683cd0); }

bool SelectedLock() {
    auto* controller = Controller();
    auto* choice = Read<void*>(controller, 0x1f8);
    if (!choice) return false;
    const auto offset = itemId(choice) == 0 ? 0x1a8u : 0x1d8u;
    auto* selected = Read<void*>(controller, offset);
    // These are ItemControl objects; their +E0 is not an inventory quantity.
    return selected && itemId(selected) == LockId;
}
struct MaterialCost { unsigned item{}; int count{}; };
bool Cost(MaterialCost& cost) {
    auto* manager = Read<void*>(reinterpret_cast<void*>(image), 0xe683b38);
    if (!manager) return false;
    const auto* lock = definition(manager, LockId, 1);
    if (!lock) return false;
    // The native [random]/[sealing removal item] parser writes both plain ints.
    // Quantity has no second hard-coded authority in this component.
    cost.item = Read<unsigned>(lock, 0x9e0);
    cost.count = Read<int>(lock, 0x9e4);
    return cost.item == RareSoulId && cost.count > 0;
}
std::uint64_t OrdinaryCount(void* inventory, unsigned id) {
    if (!inventory) return 0;
    const int count = countItems(inventory, id);
    return count > 0 ? static_cast<std::uint64_t>(count) : 0;
}
std::uint64_t MaterialCount(const MaterialCost& cost) {
    auto* inventory = Inventory();
    auto total = OrdinaryCount(inventory, cost.item) + OrdinaryCount(inventory, LegacyRareSoulId);
    if (auto* souls = SoulInventory()) {
        if (auto* item = itemAt(souls, RareSoulSlot)) {
            using QuantityFn = int(__fastcall*)(void*);
            const int count = Virtual<QuantityFn>(item, 0xe0)(item);
            if (count > 0) total += static_cast<std::uint64_t>(count);
        }
    }
    return total;
}
bool __fastcall CanOpen() {
    if (!SelectedLock()) return canOpenOriginal();
    MaterialCost cost{};
    return Cost(cost) && OrdinaryCount(Inventory(), LockId) > 0 &&
        MaterialCount(cost) >= static_cast<std::uint64_t>(cost.count);
}
int __fastcall Slot(void* inventory, unsigned id) {
    // Only this call supplies CMD208's materialSlot. Source-slot lookups and
    // every other inventory consumer retain their native result.
    if (reinterpret_cast<std::uintptr_t>(_ReturnAddress()) == image + 0x1950308 && SelectedLock())
        return -1; // The native u16 writer emits FFFF; ACK208 explicitly accepts it.
    return slotOriginal(inventory, id);
}

std::intptr_t __fastcall Dialog(void* manager, int window, std::intptr_t arg3, std::intptr_t arg4) {
    const auto caller = reinterpret_cast<std::uintptr_t>(_ReturnAddress());
    if ((caller == image + 0x40f4d8f || caller == image + 0x1950289) &&
        window == 0x995 && arg3 == 0 && arg4 == 0x7594 && SelectedLock()) {
        // 995 asks to buy keys and its Yes handler opens the CERA shop. B3B
        // is the native informational dialog: its third argument is wchar*.
        // Keep interned text alive even when the manager queues construction.
        static std::map<std::pair<unsigned, int>, std::wstring> messages;
        const wchar_t* message = L"暂时无法开启。";
        MaterialCost cost{};
        if (OrdinaryCount(Inventory(), LockId) == 0) {
            message = L"封印之锁不足。";
        } else if (Cost(cost)) {
            const auto key = std::make_pair(cost.item, cost.count);
            auto found = messages.find(key);
            if (found == messages.end()) {
                const auto* name = itemName(cost.item);
                if (name) found = messages.emplace(key,
                    L"开启需要" + std::wstring(name) + L"×" + std::to_wstring(cost.count) + L"。").first;
            }
            if (found != messages.end()) message = found->second.c_str();
        }
        return dialogOriginal(manager, 0xb3b, reinterpret_cast<std::intptr_t>(message), 0);
    }
    return dialogOriginal(manager, window, arg3, arg4);
}

std::wstring ControlText(void* control) {
    const auto* native = textObject(control);
    const auto length = Read<std::size_t>(native, 0x10);
    const auto* data = Read<std::size_t>(native, 0x18) >= 8
        ? Read<const wchar_t*>(native, 0) : static_cast<const wchar_t*>(native);
    return std::wstring(data, length);
}
void Text(void* control, const std::wstring& value) {
    Virtual<SetTextFn>(control, 0x2b0)(control, value.c_str());
}

// Controls belong to the native window. Restore the preceding frame before
// allowing its controller to refresh, then snapshot that native result anew.
// This also restores labels when the other treasure tab is selected.
struct TextSnapshot {
    void* control{};
    std::wstring text;
    unsigned color{};
    void Capture(void* value) {
        control = value;
        text = ControlText(value);
        color = Read<unsigned>(value, 0x3f0) & 0xffffff;
    }
    void Restore() const {
        Text(control, text);
        setColor(control, color);
    }
};
struct ImageSnapshot {
    void* control{};
    unsigned char visible{};
    void Capture(void* value) {
        control = value;
        // Native Image::SetVisible ultimately writes this own-visibility byte
        // through 146ECD3D0; +08 in its vtable is an update, not a getter.
        if (value) visible = Read<unsigned char>(value, 0x8c);
    }
    void Set(unsigned char value) const {
        if (control) Virtual<SetVisibleFn>(control, 0x10)(control, value);
    }
    void Restore() const { Set(visible); }
};
struct Presentation {
    void* window{};
    TextSnapshot required, held, count;
    ImageSnapshot leftMark, rightMark;
    SharedReference rightOwner;
    bool active{};
} presentation;

void RestorePresentation(void* window) {
    if (!presentation.active) return;
    auto* owner = Controller();
    if (presentation.window == window &&
        presentation.required.control == Read<void*>(owner, 0x188) &&
        presentation.held.control == Read<void*>(owner, 0x298) &&
        presentation.count.control == Read<void*>(owner, 0x68)) {
        presentation.required.Restore();
        presentation.held.Restore();
        presentation.count.Restore();
        if (presentation.leftMark.control == Read<void*>(owner, 0x48))
            presentation.leftMark.Restore();
        presentation.rightMark.Restore();
    }
    if (presentation.rightOwner.control) releaseReference(presentation.rightOwner.control);
    presentation = {};
}
void Present(void* window) {
    if (!SelectedLock()) return;
    MaterialCost cost{};
    if (!Cost(cost)) return;
    auto* owner = Controller();
    auto* required = Read<void*>(owner, 0x188);
    auto* held = Read<void*>(owner, 0x298);
    auto* count = Read<void*>(owner, 0x68);
    if (!required || !held || !count) return;
    const auto* name = itemName(cost.item);
    if (!name) return;
    presentation.window = window;
    presentation.required.Capture(required);
    presentation.held.Capture(held);
    presentation.count.Capture(count);
    presentation.leftMark.Capture(Read<void*>(owner, 0x48));
    findControl(held, &presentation.rightOwner, L"KeyMark");
    presentation.rightMark.Capture(presentation.rightOwner.object);
    presentation.active = true;
    const auto have = MaterialCount(cost);
    Text(required, std::wstring(name) + L"×" + std::to_wstring(cost.count));
    Text(held, L"持有");
    // KeyHave already owns the native MultiMark ("X ") before KeyCount.
    Text(count, std::to_wstring(have));
    presentation.leftMark.Set(0);
    presentation.rightMark.Set(0);
    const unsigned color = Read<unsigned>(reinterpret_cast<void*>(image),
        have >= static_cast<std::uint64_t>(cost.count) ? 0xf1c077c : 0xf1c084c);
    setColor(held, color);
    setColor(count, color);
}
std::intptr_t __fastcall Proc(void* window) {
    RestorePresentation(window);
    const auto result = procOriginal(window);
    Present(window);
    return result;
}

bool Install(std::uintptr_t base) {
    image = base;
    for (const auto& guard : sealed_lock::Guards) {
        const auto* address = reinterpret_cast<const void*>(base + guard.rva);
        if (!Readable(address, guard.size) || std::memcmp(address, guard.bytes, guard.size)) {
            Tooltip90Log("sealed_lock_install", guard.name);
            return false;
        }
    }
    countItems = At<CountFn>(0x5ad9120);
    itemAt = At<ItemAtFn>(0x5ad8d10);
    itemId = At<ItemIdFn>(0x21b2820);
    definition = At<DefinitionFn>(0x283d60);
    itemName = At<NameFn>(0x500a970);
    textObject = At<TextObjectFn>(0x47d3df0);
    setColor = At<SetColorFn>(0x6ef7900);
    findControl = At<FindFn>(0x6ec8e30);
    releaseReference = At<ReleaseFn>(0x1dc510);
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) {
        Tooltip90Log("sealed_lock_install", "MinHook initialization failed");
        return false;
    }
    struct Hook { std::uintptr_t rva; void* replacement; void** original; };
    const Hook hooks[] = {
        {0x1949180, reinterpret_cast<void*>(&CanOpen), reinterpret_cast<void**>(&canOpenOriginal)},
        {0x40f4e40, reinterpret_cast<void*>(&Proc), reinterpret_cast<void**>(&procOriginal)},
        {0x5ad55b0, reinterpret_cast<void*>(&Slot), reinterpret_cast<void**>(&slotOriginal)},
        {0x668c520, reinterpret_cast<void*>(&Dialog), reinterpret_cast<void**>(&dialogOriginal)}
    };
    std::size_t created{};
    for (const auto& hook : hooks) {
        if (MH_CreateHook(reinterpret_cast<void*>(base + hook.rva), hook.replacement, hook.original) != MH_OK) break;
        ++created;
    }
    bool ok = created == std::size(hooks);
    if (ok) for (const auto& hook : hooks) {
        if (MH_QueueEnableHook(reinterpret_cast<void*>(base + hook.rva)) != MH_OK) { ok = false; break; }
    }
    if (ok) ok = MH_ApplyQueued() == MH_OK;
    if (!ok) for (std::size_t i = 0; i < created; ++i) {
        MH_DisableHook(reinterpret_cast<void*>(base + hooks[i].rva));
        MH_RemoveHook(reinterpret_cast<void*>(base + hooks[i].rva));
    }
    Tooltip90Log("sealed_lock_install", ok
        ? "896 native material definition; account souls plus bag aliases; CMD208 materialSlot FFFF"
        : "own hooks rolled back");
    return ok;
}
} // namespace sealed_lock_native

bool InstallSealedLock(HMODULE executable) {
    return executable && executable == GetModuleHandleW(nullptr) &&
        sealed_lock_native::Install(reinterpret_cast<std::uintptr_t>(executable));
}
