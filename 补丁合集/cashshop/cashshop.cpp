#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "cashshop.h"
#include "aura_products.h"
#include "guards.h"
#include "runtime.h"
#include <MinHook.h>
#include <algorithm>
#include <cstdio>
#include <cwchar>
#include <iterator>
#include <intrin.h>

void Tooltip90Log(const char*, const char*);

namespace {
cashshop::Runtime runtime;
struct SharedReference { void* object; volatile LONG* control; };
using NativeEvent = std::uintptr_t(__fastcall*)(void*, unsigned, unsigned);
using NativeRebuild = char(__fastcall*)(void*);
struct Bindings {
    SharedReference*(__fastcall* findControl)(void*, SharedReference*, const wchar_t*){};
    std::uintptr_t(__fastcall* fillGroups)(void*){};
    void*(__fastcall* manager)(){};
    void*(__fastcall* groups)(void*){};
    std::size_t(__fastcall* groupCount)(void*){};
    void*(__fastcall* groupAt)(void*, std::size_t){};
    bool(__fastcall* containsJob)(void*, unsigned){};
    void*(__fastcall* actor)(){};
    unsigned(__fastcall* choice)(void*){};
    std::uintptr_t(__fastcall* setChoice)(void*, unsigned){};
    std::uintptr_t(__fastcall* caption)(void*, unsigned, SharedReference*){};
    void(__fastcall* wrap)(void*, unsigned char){};
    void(__fastcall* anchor)(void*, SharedReference*){};
    std::uintptr_t(__fastcall* visible)(void*, unsigned char){};
    NativeEvent avatarEvents{};
    NativeEvent event{};
    NativeRebuild rebuild{};
} api;
struct SelectionState {
    void* tab{};
    void* combo{};
    std::uint64_t generation{};
    bool ready{};
    bool preparing{};
} selection;
std::uint64_t generation{};
unsigned refreshSequence{}, rebuildSequence{};
unsigned auraLookupLog{}, auraJobLog{};
std::uintptr_t imageBase{};
thread_local bool forwardingComboHover{};

constexpr unsigned AuraMenu = 32; // Reserved "avatar rare" COS name.
constexpr unsigned SharedAuraCatalogKey = 0;
constexpr unsigned AuraSlot = 9;
constexpr unsigned AuraPreviewIndex = 10;
// The avatar page keys its catalog by job. Aura rows are mirrored into every
// key below so each job owns a complete aura page and the native purchase path
// finds the item with the same key it uses for the character. The range covers
// both numbering schemes: job ids (Swordman 0 .. Archer 16) and the COS job
// group order (0..14).
constexpr unsigned AuraJobKeyCount = 24;
using AddCatalogProduct = char(__fastcall*)(void*, unsigned, const void*);
using CatalogKeyDispatch = int(__fastcall*)(unsigned, unsigned);
CatalogKeyDispatch nativeCatalogKey{};
int forcedAuraKey = -1;
using PreviewSlotMap = int(__fastcall*)(unsigned);
AddCatalogProduct addCatalogProduct{};
const void* (__fastcall* findCatalog)(void*, unsigned, unsigned){};
PreviewSlotMap previewIndexToSlot{}, previewSlotToIndex{};
unsigned(__fastcall* productSku)(const void*){};
const void* auraCatalogReturn{};
PreviewSlotMap nativeAvatarPart{}, nativeAvatarJob{};
const void* auraPartReturn{};
const void* auraJobReturns[2]{};

// Native menu->catalog-key dispatch (0x8803F0). Menu 32 always answers 0, so
// the insert loop below pins the key to one job slot per pass.
int __fastcall CatalogKey(unsigned menu, unsigned job) {
    if (forcedAuraKey >= 0 && menu == AuraMenu) return forcedAuraKey;
    return nativeCatalogKey(menu, job);
}

const void* __fastcall FindCatalog(void* manager, unsigned menu, unsigned jobKey) {
    const auto* catalog = findCatalog(manager, menu, jobKey);
    if (menu == AuraMenu && auraLookupLog < 16) {
        char detail[96]{};
        sprintf_s(detail, "aura_lookup seq=%u key=%u hit=%u", ++auraLookupLog, jobKey, catalog ? 1u : 0u);
        Tooltip90Log("cashshop_aura", detail);
    }
    // Aura rows live under every job key; keep the Swordman slot as a fallback
    // for a selection whose key falls outside the avatar job range.
    if (!catalog && menu == AuraMenu) return findCatalog(manager, menu, SharedAuraCatalogKey);
    return catalog;
}

const cashshop::AuraProduct* FindAura(unsigned id) {
    const auto* end = std::end(cashshop::AuraProducts);
    const auto* product = std::lower_bound(std::begin(cashshop::AuraProducts), end, id,
        [](const cashshop::AuraProduct& row, unsigned value) { return row.templateId < value; });
    return product != end && product->templateId == id ? product : nullptr;
}

int __fastcall AvatarPart(unsigned id) {
    if (_ReturnAddress() == auraPartReturn) {
        const auto* aura = FindAura(id);
        if (aura && aura->needsNativeRange) return AuraSlot;
    }
    return nativeAvatarPart(id);
}

// The character's own job id, or -1 when no actor is loaded yet.
int CurrentJobId() {
    auto* actor = api.actor();
    if (!actor) return -1;
    using CurrentJob = unsigned(__fastcall*)(void*);
    const auto* vtable = cashshop::Read<const unsigned char*>(actor, 0);
    if (!vtable) return -1;
    return static_cast<int>(cashshop::Read<CurrentJob>(vtable, 0x12e0)(actor));
}

int __fastcall AvatarJob(unsigned id) {
    const auto* aura = FindAura(id);
    if (aura) {
        const auto* caller = _ReturnAddress();
        if (!aura->needsNativeRange || (caller != auraJobReturns[0] && caller != auraJobReturns[1])) {
            // Aura scripts are all [usable job] [all] / [minimum level] 1, but
            // the client's own avatar table still files them under Swordman.
            // Answering with the playing character's job makes the purchase
            // "required job or level" check and the avatar index agree.
            const auto job = CurrentJobId();
            if (job >= 0 && job <= 16) {
                if (auraJobLog < 8) {
                    char detail[96]{};
                    sprintf_s(detail, "aura_job seq=%u caller=%llx job=%d", ++auraJobLog,
                        static_cast<unsigned long long>(reinterpret_cast<std::uintptr_t>(caller) - imageBase),
                        job);
                    Tooltip90Log("cashshop_aura", detail);
                }
                return job;
            }
        }
        if (aura->needsNativeRange) return 0; // Swordman group.
    }
    return nativeAvatarJob(id);
}

char __fastcall AddAuraCatalogProduct(void* manager, unsigned menu, const void* product) {
    if (_ReturnAddress() == auraCatalogReturn && menu == 0xbadbad && product) {
        const auto* aura = FindAura(cashshop::Read<unsigned>(product, 0x1c));
        if (aura && productSku(product) == aura->sku) {
            // One record per job key: each job's aura page is a full batch, and
            // the record's own job field matches the page it lives on.
            for (unsigned key = 0; key < AuraJobKeyCount; ++key) {
                forcedAuraKey = static_cast<int>(key);
                addCatalogProduct(manager, AuraMenu, product);
            }
            forcedAuraKey = -1;
            return 1;
        }
    }
    return addCatalogProduct(manager, menu, product);
}

int __fastcall PreviewIndexToSlot(unsigned index) {
    return index == AuraPreviewIndex ? AuraSlot : previewIndexToSlot(index);
}

int __fastcall PreviewSlotToIndex(unsigned slot) {
    return slot == AuraSlot ? AuraPreviewIndex : previewSlotToIndex(slot);
}

// The selection handler inlines its slot mapping. Replace its dispatch with a
// byte table, retaining the native invalid-index branch and slot 07's live r13d.
constexpr unsigned PreviewDispatchRva = 0x777ee5;
constexpr unsigned ProductPreviewModeRva = 0x77132c;
constexpr unsigned FullAvatarPreviewMode = 2;
constexpr unsigned char ProductPreviewModeOriginal[]{
    0x8b,0x98,0x60,0x07,0x00,0x00, 0x85,0xdb, 0x41,0x0f,0x44,0xdc
};
constexpr unsigned char PreviewDispatchOriginal[]{
    0x41,0x83,0xfc,0x09, 0x77,0x5b, 0x49,0x63,0xc4, 0x48,0x8d,0x15,0x0b,0x81,0x88,0xff,
    0x8b,0x8c,0x82,0x04,0x83,0x77,0x00, 0x48,0x03,0xca, 0xff,0xe1,
    0x41,0xbd,0x0a,0x00,0x00,0x00, 0xeb,0x43, 0x41
};
constexpr unsigned char PreviewDispatchWithAura[]{
    0x41,0x83,0xfc,0x0a, 0x77,0x5b,             // cmp r12d, 10 / ja invalid
    0x41,0x83,0xfc,0x07, 0x74,0x5b,             // cmp r12d, 7 / je continuation
    0x48,0x8d,0x05,0x07,0x00,0x00,0x00,         // lea rax, [slot table]
    0x46,0x0f,0xb6,0x2c,0x20, 0xeb,0x4d,        // movzx r13d, [rax+r12] / jmp continuation
    10,1,0,2,6,3,8,0,4,5,AuraSlot               // Index 7 bypasses this table.
};
static_assert(sizeof(PreviewDispatchOriginal) == sizeof(PreviewDispatchWithAura));
constexpr unsigned char AuraJobDispatchOriginal[]{3};
constexpr unsigned AuraJobDispatchRva = 0x880438 + AuraMenu; // Native shared catalog key 0.

std::uint64_t Stamp() {
    LARGE_INTEGER now{};
    QueryPerformanceCounter(&now);
    return static_cast<std::uint64_t>(now.QuadPart);
}
std::uint64_t Microseconds(std::uint64_t elapsed) {
    static const auto frequency = [] {
        LARGE_INTEGER value{};
        QueryPerformanceFrequency(&value);
        return static_cast<std::uint64_t>(value.QuadPart);
    }();
    return elapsed * 1000000 / frequency;
}

bool IsPackage(void* tab) {
    using Category = void(__fastcall*)(void*, unsigned*);
    const auto* vtable = cashshop::Read<const unsigned char*>(tab, 0);
    const auto category = cashshop::Read<Category>(vtable, 0xb8);
    unsigned pair[2]{12245933, 12245933};
    category(tab, pair);
    return pair[0] == 8;
}
void* Combo(void* tab) {
    auto* main = cashshop::Read<void*>(tab, 0x18);
    return main ? cashshop::Read<void*>(main, 0x738) : nullptr;
}
unsigned CurrentGroup() {
    auto* actor = api.actor();
    if (!actor) return 0; // Native no-actor initialization also leaves choice zero.
    using CurrentJob = unsigned(__fastcall*)(void*);
    const auto* vtable = cashshop::Read<const unsigned char*>(actor, 0);
    const auto job = cashshop::Read<CurrentJob>(vtable, 0x12e0)(actor);
    auto* groups = api.groups(api.manager());
    const auto count = api.groupCount(groups);
    for (std::size_t i = 0; i < count; ++i) {
        auto* group = api.groupAt(groups, i);
        if (group && api.containsJob(group, job)) return static_cast<unsigned>(i);
    }
    return 0;
}

int PreparePackage(void* tab) {
    auto* main = cashshop::Read<void*>(tab, 0x18);
    auto* combo = Combo(tab);
    auto* root = cashshop::Read<void*>(tab, 0x20);
    if (!main || !combo || !root) {
        Tooltip90Log("cashshop_prepare", "missing package main, shared combo or XUI root");
        return -1;
    }
    // +0x228 is populated only by the avatar subclass.  Package pages use
    // the common XUI root and must resolve their own declared anchor control.
    SharedReference anchor{};
    api.findControl(root, &anchor, L"panel_cb_anchor");
    if (!anchor.object) {
        Tooltip90Log("cashshop_prepare", "package XUI has no panel_cb_anchor control");
        return -1;
    }
    const bool initialize = !selection.ready || selection.tab != tab ||
        selection.combo != combo || selection.generation != generation;
    const bool previousPreparing = selection.preparing;
    selection.preparing = true;
    if (initialize) {
        // AEE0 only populates the shared combo. B1B0/A6F0 also touch avatar
        // previews, so use their proven choice/anchor suboperations instead.
        api.fillGroups(tab);
        const auto group = CurrentGroup();
        api.setChoice(combo, group);
        SharedReference empty{};
        api.caption(combo, group, &empty);
        selection.tab = tab;
        selection.combo = combo;
        selection.generation = generation;
        selection.ready = true;
    }
    api.wrap(combo, 1);
    api.anchor(main, &anchor); // Consumes the reference acquired by FindControl.
    api.visible(main, 1);
    selection.preparing = previousPreparing;
    const auto group = api.choice(combo);
    return group < cashshop::PackageJobGroupCount ? static_cast<int>(group) : -1;
}

std::uintptr_t __fastcall Populate(void* list, const void* catalog) {
    const auto started = Stamp();
    const auto result = runtime.Populate(list, catalog);
    const auto& context = cashshop::Runtime::refreshContext;
    if (context.owner == &runtime && context.list == list && context.stats)
        context.stats->populateUs += Microseconds(Stamp() - started);
    return result;
}
std::uintptr_t __fastcall PageCount(void* list) {
    const auto& context = cashshop::Runtime::populateContext;
    const bool pending = context.owner == &runtime && context.list == list && context.pending;
    auto* stats = pending ? context.stats : nullptr;
    const auto started = pending ? Stamp() : 0;
    const auto result = runtime.PageCount(list);
    if (stats) stats->filterUs += Microseconds(Stamp() - started);
    return result;
}
void __fastcall Refresh(void* tab, unsigned char preserve) {
    const auto started = Stamp();
    const bool package = IsPackage(tab);
    const auto sequence = package ? ++refreshSequence : 0;
    const bool log = package && sequence <= 64;
    if (log) {
        char detail[160]{};
        sprintf_s(detail, "begin seq=%u generation=%llu tab=%p preserve=%u", sequence,
            static_cast<unsigned long long>(generation), tab, preserve);
        Tooltip90Log("cashshop_refresh", detail);
    }
    const int group = package ? PreparePackage(tab) : -1;
    if (!package) selection.ready = false; // Avatar tabs may replace shared choices.
    cashshop::FilterStats stats{};
    runtime.Refresh(tab, preserve, cashshop::Read<void*>(tab, 0x108), group, stats);
    if (log) {
        char detail[352]{};
        sprintf_s(detail,
            "end seq=%u generation=%llu group=%d applied=%u input=%zu kept=%zu unknown=%zu total_us=%llu populate_us=%llu filter_us=%llu",
            sequence, static_cast<unsigned long long>(generation), group, stats.applied ? 1u : 0u,
            stats.input, stats.kept, stats.unknown,
            static_cast<unsigned long long>(Microseconds(Stamp() - started)),
            static_cast<unsigned long long>(stats.populateUs),
            static_cast<unsigned long long>(stats.filterUs));
        Tooltip90Log("cashshop_refresh", detail);
    }
}
std::uintptr_t __fastcall Event(void* tab, unsigned control, unsigned event) {
    if (!forwardingComboHover && !selection.preparing &&
        (event == 0x18 || event == 18 || event == 19) && IsPackage(tab)) {
        auto* combo = Combo(tab);
        if (combo && cashshop::Read<unsigned>(combo, 0x150) == control) {
            if (event == 18 || event == 19) {
                // Only hover cases: the original avatar handler calls this base
                // once, then manages native combo capture/delay. Its case 24
                // updates an avatar preview and is deliberately never called.
                forwardingComboHover = true;
                const auto result = api.avatarEvents(tab, control, event);
                forwardingComboHover = false;
                return result;
            }
            const auto result = api.event(tab, control, event);
            Refresh(tab, 0); // Native page zero/scroll synchronization is retained.
            return result;
        }
    }
    return api.event(tab, control, event);
}
char __fastcall Rebuild(void* manager) {
    ++generation;
    selection.ready = false;
    auraLookupLog = 0;
    auraJobLog = 0;
    const auto sequence = ++rebuildSequence;
    const bool log = sequence <= 8;
    const auto started = Stamp();
    if (log) Tooltip90Log("cashshop_catalog", "begin: native full catalog rebuild");
    const auto result = api.rebuild(manager);
    if (log) {
        char detail[192]{};
        sprintf_s(detail, "end seq=%u generation=%llu authored_packages=%u elapsed_us=%llu result=%d",
            sequence, static_cast<unsigned long long>(generation), cashshop::PackageTemplateCount,
            static_cast<unsigned long long>(Microseconds(Stamp() - started)), static_cast<int>(result));
        Tooltip90Log("cashshop_catalog", detail);
    }
    return result;
}

bool Failed(const char* detail) {
    Tooltip90Log("cashshop_install", detail);
    return false;
}
bool HookFailed(const char* step, MH_STATUS result) {
    char detail[160]{};
    sprintf_s(detail, "failed: %s (%s)", step, MH_StatusToString(result));
    return Failed(detail);
}
bool Readable(const void* address, std::size_t size) {
    auto cursor = reinterpret_cast<std::uintptr_t>(address);
    const auto end = cursor + size;
    while (cursor < end) {
        MEMORY_BASIC_INFORMATION page{};
        if (!VirtualQuery(reinterpret_cast<const void*>(cursor), &page, sizeof(page)) ||
            page.State != MEM_COMMIT || (page.Protect & (PAGE_NOACCESS | PAGE_GUARD))) return false;
        cursor = reinterpret_cast<std::uintptr_t>(page.BaseAddress) + page.RegionSize;
    }
    return true;
}
template<class T> T At(std::uintptr_t image, std::uintptr_t rva) {
    return reinterpret_cast<T>(image + rva);
}
bool WriteCode(void* address, const void* bytes, std::size_t size) {
    DWORD previous{};
    if (!VirtualProtect(address, size, PAGE_EXECUTE_READWRITE, &previous)) return false;
    std::memcpy(address, bytes, size);
    FlushInstructionCache(GetCurrentProcess(), address, size);
    DWORD ignored{};
    return VirtualProtect(address, size, previous, &ignored) != FALSE;
}

unsigned char* InstallAuraPreviewMode(std::uintptr_t image, DWORD imageSize) {
    constexpr auto count = static_cast<std::uint32_t>(std::size(cashshop::AuraProducts));
    const auto site = image + ProductPreviewModeRva;
    auto cursor = (image + imageSize + 0xffff) & ~std::uintptr_t(0xffff);
    unsigned char* bridge{};
    while (cursor < image + 0x70000000) {
        MEMORY_BASIC_INFORMATION region{};
        if (!VirtualQuery(reinterpret_cast<void*>(cursor), &region, sizeof(region))) break;
        if (region.State == MEM_FREE && region.RegionSize >= 4096) {
            bridge = reinterpret_cast<unsigned char*>(VirtualAlloc(reinterpret_cast<void*>(cursor),
                4096, MEM_RESERVE | MEM_COMMIT, PAGE_READWRITE));
            if (bridge) break;
        }
        cursor = (reinterpret_cast<std::uintptr_t>(region.BaseAddress) +
            region.RegionSize + 0xffff) & ~std::uintptr_t(0xffff);
    }
    if (!bridge) return nullptr;

    // r13 is the product. Scan the template IDs using volatile registers.
    unsigned char selectMode[]{
        0x41,0x8b,0x55,0x1c,                    // mov edx, [r13+1c]
        0x4c,0x8d,0x15,0x20,0,0,0,              // lea r10, [template table]
        0x41,0xbb,0,0,0,0,                      // mov r11d, template count
        0x41,0x3b,0x12, 0x74,0x0b,              // cmp edx, [r10] / je full preview
        0x49,0x83,0xc2,0x04, 0x41,0xff,0xcb,    // add r10, 4 / dec r11d
        0x75,0xf2, 0xeb,0x05,                   // jne compare / jmp continuation
        0xbb,FullAvatarPreviewMode,0,0,0,
        0xe9,0,0,0,0
    };
    constexpr auto dataOffset = sizeof(ProductPreviewModeOriginal) + sizeof(selectMode);
    static_assert(count > 0 && dataOffset + sizeof(unsigned) * count <= 4096);
    const auto bridgeAddress = reinterpret_cast<std::uintptr_t>(bridge);
    const auto resume = site + sizeof(ProductPreviewModeOriginal);
    const auto back = static_cast<std::int32_t>(resume - (bridgeAddress +
        sizeof(ProductPreviewModeOriginal) + sizeof(selectMode)));
    std::memcpy(selectMode + 13, &count, sizeof(count));
    std::memcpy(selectMode + sizeof(selectMode) - 4, &back, sizeof(back));
    std::memcpy(bridge, ProductPreviewModeOriginal, sizeof(ProductPreviewModeOriginal));
    std::memcpy(bridge + sizeof(ProductPreviewModeOriginal), selectMode, sizeof(selectMode));
    for (std::size_t i = 0; i < count; ++i)
        std::memcpy(bridge + dataOffset + sizeof(unsigned) * i,
            &cashshop::AuraProducts[i].templateId, sizeof(unsigned));
    DWORD previous{};
    if (!VirtualProtect(bridge, 4096, PAGE_EXECUTE_READ, &previous) ||
        !FlushInstructionCache(GetCurrentProcess(), bridge,
            sizeof(ProductPreviewModeOriginal) + sizeof(selectMode))) {
        VirtualFree(bridge, 0, MEM_RELEASE);
        return nullptr;
    }
    unsigned char jump[sizeof(ProductPreviewModeOriginal)];
    std::memset(jump, 0x90, sizeof(jump));
    jump[0] = 0xe9;
    const auto displacement = static_cast<std::int32_t>(bridgeAddress - (site + 5));
    std::memcpy(jump + 1, &displacement, sizeof(displacement));
    if (!WriteCode(reinterpret_cast<void*>(site), jump, sizeof(jump))) {
        if (WriteCode(reinterpret_cast<void*>(site), ProductPreviewModeOriginal,
                sizeof(ProductPreviewModeOriginal))) VirtualFree(bridge, 0, MEM_RELEASE);
        return nullptr;
    }
    return bridge;
}

bool SetAuraDispatch(std::uintptr_t image, bool enabled) {
    auto* preview = At<void*>(image, PreviewDispatchRva);
    if (WriteCode(preview, enabled ? PreviewDispatchWithAura : PreviewDispatchOriginal,
            sizeof(PreviewDispatchOriginal))) return true;
    WriteCode(preview, PreviewDispatchOriginal, sizeof(PreviewDispatchOriginal));
    return false;
}

void Bind(std::uintptr_t image) {
    productSku = At<decltype(productSku)>(image, 0x193d40);
    auraCatalogReturn = At<const void*>(image, 0x876d01);
    auraPartReturn = At<const void*>(image, 0x876b11);
    auraJobReturns[0] = At<const void*>(image, 0x876b1c);
    auraJobReturns[1] = At<const void*>(image, 0x875977);
    api.findControl = At<decltype(api.findControl)>(image, 0x6ec8e30);
    api.fillGroups = At<decltype(api.fillGroups)>(image, 0x89aee0);
    api.manager = At<decltype(api.manager)>(image, 0x755d70);
    api.groups = At<decltype(api.groups)>(image, 0x87cd80);
    api.groupCount = At<decltype(api.groupCount)>(image, 0x777b960);
    api.groupAt = At<decltype(api.groupAt)>(image, 0x777b910);
    api.containsJob = At<decltype(api.containsJob)>(image, 0x2c955c0);
    api.actor = At<decltype(api.actor)>(image, 0x5efafb0);
    api.choice = At<decltype(api.choice)>(image, 0x6f1e830);
    api.setChoice = At<decltype(api.setChoice)>(image, 0x6f1fab0);
    api.caption = At<decltype(api.caption)>(image, 0x6f1f2f0);
    api.wrap = At<decltype(api.wrap)>(image, 0x6f21cb0);
    api.anchor = At<decltype(api.anchor)>(image, 0x8ac9c0);
    api.visible = At<decltype(api.visible)>(image, 0x8aca50);
    api.avatarEvents = At<NativeEvent>(image, 0x89a590);
}
} // namespace

bool InstallCashshop(HMODULE executable) {
    wchar_t host[32768]{}, self[32768]{};
    HMODULE own{};
    const auto hostLength = GetModuleFileNameW(executable, host, 32768);
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
        GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
        reinterpret_cast<LPCWSTR>(&InstallCashshop), &own)) return Failed("failed: own module path");
    const auto selfLength = GetModuleFileNameW(own, self, 32768);
    if (!hostLength || !selfLength || hostLength >= 32768 || selfLength >= 32768)
        return Failed("failed: host or own module path");
    auto* hostEnd = wcsrchr(host, L'\\');
    auto* selfEnd = wcsrchr(self, L'\\');
    if (!hostEnd || !selfEnd || _wcsicmp(hostEnd + 1, L"DFO.exe")) return Failed("skipped: host is not DFO.exe");
    *hostEnd = *selfEnd = 0;
    if (_wcsicmp(host, self)) return Failed("skipped: host and DLL directories differ");
    const auto* dos = reinterpret_cast<const IMAGE_DOS_HEADER*>(executable);
    if (dos->e_magic != IMAGE_DOS_SIGNATURE || dos->e_lfanew <= 0 || dos->e_lfanew > 0x100000)
        return Failed("failed: DOS header");
    const auto* pe = reinterpret_cast<const IMAGE_NT_HEADERS64*>(
        reinterpret_cast<const unsigned char*>(executable) + dos->e_lfanew);
    if (pe->Signature != IMAGE_NT_SIGNATURE || pe->FileHeader.Machine != IMAGE_FILE_MACHINE_AMD64 ||
        pe->OptionalHeader.Magic != IMAGE_NT_OPTIONAL_HDR64_MAGIC) return Failed("failed: PE64 image");
    const auto image = reinterpret_cast<std::uintptr_t>(executable);
    imageBase = image;
    for (const auto& guard : cashshop::Guards) {
        const auto* target = reinterpret_cast<const void*>(image + guard.rva);
        if (guard.rva + guard.size > pe->OptionalHeader.SizeOfImage || !Readable(target, guard.size) ||
            std::memcmp(target, guard.bytes, guard.size)) {
            char detail[160]{};
            sprintf_s(detail, "failed: %s bytes at RVA %08x", guard.name, guard.rva);
            return Failed(detail);
        }
    }
    if (!Readable(At<void*>(image, PreviewDispatchRva), sizeof(PreviewDispatchOriginal)) ||
        std::memcmp(At<void*>(image, PreviewDispatchRva), PreviewDispatchOriginal, sizeof(PreviewDispatchOriginal)) ||
        !Readable(At<void*>(image, ProductPreviewModeRva), sizeof(ProductPreviewModeOriginal)) ||
        std::memcmp(At<void*>(image, ProductPreviewModeRva), ProductPreviewModeOriginal, sizeof(ProductPreviewModeOriginal)) ||
        !Readable(At<void*>(image, AuraJobDispatchRva), 1) ||
        std::memcmp(At<void*>(image, AuraJobDispatchRva), AuraJobDispatchOriginal, 1))
        return Failed("failed: aura preview or catalog dispatch bytes");
    Bind(image);
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED)
        return HookFailed("MinHook initialization", initialized);
    void* targets[]{At<void*>(image, 0x855af0), At<void*>(image, 0x84fc20),
        At<void*>(image, 0x8a33d0), At<void*>(image, 0x8a1c60), At<void*>(image, 0x876430),
        At<void*>(image, 0x875910), At<void*>(image, 0x774e50), At<void*>(image, 0x774dc0),
        At<void*>(image, 0x46ffe20), At<void*>(image, 0x46ffd20), At<void*>(image, 0x880360),
        At<void*>(image, 0x8803f0)};
    void* hooks[]{reinterpret_cast<void*>(&Populate), reinterpret_cast<void*>(&PageCount),
        reinterpret_cast<void*>(&Refresh), reinterpret_cast<void*>(&Event), reinterpret_cast<void*>(&Rebuild),
        reinterpret_cast<void*>(&AddAuraCatalogProduct), reinterpret_cast<void*>(&PreviewIndexToSlot),
        reinterpret_cast<void*>(&PreviewSlotToIndex), reinterpret_cast<void*>(&AvatarPart),
        reinterpret_cast<void*>(&AvatarJob), reinterpret_cast<void*>(&FindCatalog),
        reinterpret_cast<void*>(&CatalogKey)};
    void** originals[]{reinterpret_cast<void**>(&runtime.populate), reinterpret_cast<void**>(&runtime.pageCount),
        reinterpret_cast<void**>(&runtime.refresh), reinterpret_cast<void**>(&api.event),
        reinterpret_cast<void**>(&api.rebuild), reinterpret_cast<void**>(&addCatalogProduct),
        reinterpret_cast<void**>(&previewIndexToSlot), reinterpret_cast<void**>(&previewSlotToIndex),
        reinterpret_cast<void**>(&nativeAvatarPart), reinterpret_cast<void**>(&nativeAvatarJob),
        reinterpret_cast<void**>(&findCatalog), reinterpret_cast<void**>(&nativeCatalogKey)};
    std::size_t created{};
    MH_STATUS result = MH_OK;
    for (; created < std::size(targets); ++created) {
        result = MH_CreateHook(targets[created], hooks[created], originals[created]);
        if (result != MH_OK) break;
    }
    if (created != std::size(targets)) {
        while (created) MH_RemoveHook(targets[--created]);
        return HookFailed("hook creation; own hooks removed", result);
    }
    if (!SetAuraDispatch(image, true)) {
        for (auto* target : targets) MH_RemoveHook(target);
        return Failed("failed: aura dispatch installation");
    }
    auto* previewModeBridge = InstallAuraPreviewMode(image, pe->OptionalHeader.SizeOfImage);
    if (!previewModeBridge) {
        SetAuraDispatch(image, false);
        for (auto* target : targets) MH_RemoveHook(target);
        return Failed("failed: aura full-preview mode installation");
    }
    for (auto* target : targets) {
        result = MH_QueueEnableHook(target);
        if (result != MH_OK) break;
    }
    if (result == MH_OK) result = MH_ApplyQueued();
    if (result != MH_OK) {
        for (auto* target : targets) { MH_DisableHook(target); MH_RemoveHook(target); }
        SetAuraDispatch(image, false);
        if (WriteCode(At<void*>(image, ProductPreviewModeRva), ProductPreviewModeOriginal,
                sizeof(ProductPreviewModeOriginal))) VirtualFree(previewModeBridge, 0, MEM_RELEASE);
        return HookFailed("hook enable; own hooks removed", result);
    }
    Tooltip90Log("cashshop_install",
        "ready revision9: per-job aura catalogs and job-agnostic aura requirement");
    return true;
}
