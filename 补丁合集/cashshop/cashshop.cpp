#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include "cashshop.h"
#include "guards.h"
#include "runtime.h"
#include <MinHook.h>
#include <cstdio>
#include <cwchar>
#include <iterator>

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
thread_local bool forwardingComboHover{};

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
void Bind(std::uintptr_t image) {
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
    for (const auto& guard : cashshop::Guards) {
        const auto* target = reinterpret_cast<const void*>(image + guard.rva);
        if (guard.rva + guard.size > pe->OptionalHeader.SizeOfImage || !Readable(target, guard.size) ||
            std::memcmp(target, guard.bytes, guard.size)) {
            char detail[160]{};
            sprintf_s(detail, "failed: %s bytes at RVA %08x", guard.name, guard.rva);
            return Failed(detail);
        }
    }
    Bind(image);
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED)
        return HookFailed("MinHook initialization", initialized);
    void* targets[]{At<void*>(image, 0x855af0), At<void*>(image, 0x84fc20),
        At<void*>(image, 0x8a33d0), At<void*>(image, 0x8a1c60), At<void*>(image, 0x876430)};
    void* hooks[]{reinterpret_cast<void*>(&Populate), reinterpret_cast<void*>(&PageCount),
        reinterpret_cast<void*>(&Refresh), reinterpret_cast<void*>(&Event), reinterpret_cast<void*>(&Rebuild)};
    void** originals[]{reinterpret_cast<void**>(&runtime.populate), reinterpret_cast<void**>(&runtime.pageCount),
        reinterpret_cast<void**>(&runtime.refresh), reinterpret_cast<void**>(&api.event),
        reinterpret_cast<void**>(&api.rebuild)};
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
    for (auto* target : targets) {
        result = MH_QueueEnableHook(target);
        if (result != MH_OK) break;
    }
    if (result == MH_OK) result = MH_ApplyQueued();
    if (result != MH_OK) {
        for (auto* target : targets) { MH_DisableHook(target); MH_RemoveHook(target); }
        return HookFailed("hook enable; own hooks removed", result);
    }
    Tooltip90Log("cashshop_install",
        "ready revision3: resolve package combo anchor from its XUI root; COS job filtering before pagination/tiles/sort; null-catalog lifetime fix");
    return true;
}
