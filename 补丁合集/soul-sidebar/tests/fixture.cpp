#include "../soul_sidebar.cpp"
#include <cassert>
#include <iostream>

void Tooltip90Log(const char*, const char*) {}
namespace {
unsigned checks{};
#define CHECK(value) do { ++checks; assert(value); } while (0)
int observedSlot{}, observedKind{}, observedItem{};
unsigned observedEvent{}, observedId{};
void* observedInventory{};
void* observedReference{};
std::uintptr_t observedNativeItem{};
unsigned assignedId{}, assignCalls{};
char assignedFlag{};
void* __fastcall FakeItem(void* inventory, int slot) {
    observedInventory = inventory; observedSlot = slot;
    return reinterpret_cast<void*>(0x1234);
}
unsigned __fastcall FakeSlot(unsigned id) { observedId = id; return ~0u; }
std::uintptr_t __fastcall FakeDrag(void*, unsigned event, int kind, int itemId,
                                 int slot, void* reference, std::uintptr_t item) {
    observedEvent = event; observedKind = kind; observedItem = itemId;
    observedSlot = slot; observedReference = reference; observedNativeItem = item;
    return 123;
}
struct Control { void** table{}; bool visible{true}; float position[2]{}; };
std::uintptr_t __fastcall FakeAssign(void*, unsigned* item, char flag) {
    assignedId = item[0]; assignedFlag = flag; ++assignCalls;
    return 0xabcdef;
}
void __fastcall FakeVisible(void* control, bool visible) {
    static_cast<Control*>(control)->visible = visible;
}
const void* __fastcall FakePosition(void* control, void* result) {
    std::memcpy(result, static_cast<Control*>(control)->position, 8); return result;
}
void __fastcall FakeSetPosition(void* control, const void* source) {
    std::memcpy(static_cast<Control*>(control)->position, source, 8);
}
template<class T> void Set(void* object, std::size_t offset, T value) {
    std::memcpy(static_cast<unsigned char*>(object) + offset, &value, sizeof(value));
}
unsigned char __fastcall FakeSelect(void* owner, int selected, unsigned char) {
    using namespace soul_sidebar_native;
    Set(owner, 1608, selected);
    auto* cube = Get<Control*>(owner, 1560);
    auto* old = Get<Control*>(owner, 1576);
    auto* soul = Get<Control*>(owner, 1592);
    cube->visible = selected != 1000;
    old->visible = selected != 1001;
    soul->visible = selected != 1002;
    cube->position[0] = old->position[0] = soul->position[0] = 8;
    cube->position[1] = old->position[1] = soul->position[1] = 20;
    old->position[1] = selected == 1002 ? 223.0f : 310.0f;
    return 1;
}
void* __fastcall FakeConstruct(void* owner, void*, unsigned, void*, int) {
    FakeSelect(owner, 1002, 1); return owner;
}
std::uintptr_t __fastcall ForeignDraw(void*) { return 0; }
}

int main() {
    using namespace soul_sidebar_native;
    image = 0x140000000;
    itemOriginal = FakeItem; slotOriginal = FakeSlot; dragOriginal = FakeDrag;
    constexpr unsigned ids[] = {10100115,10100116,10099773,10099774,10099775,10158124,10361516};
    constexpr int slots[] = {369,370,371,372,373,374,379};
    for (unsigned i = 0; i < 7; ++i) {
        CHECK(SoulIndex(i) == ids[i]);
        CHECK(SoulSlotFrom(ids[i], image + 0x498a310) == static_cast<unsigned>(slots[i]));
        CHECK(SoulSlotFrom(ids[i], image + 0x111111) == ~0u && observedId == ids[i]);
        for (const auto caller : {0x4989529u, 0x49895f5u}) {
            CHECK(ItemAtFrom(reinterpret_cast<void*>(5), 375 + i, image + caller) == reinterpret_cast<void*>(0x1234));
            CHECK(observedSlot == slots[i] && observedInventory == reinterpret_cast<void*>(5));
        }
        ItemAtFrom(nullptr, 375 + i, image + 0x498a323);
        CHECK(observedSlot == 375 + static_cast<int>(i));
        CHECK(DragFrom(nullptr, 163, 24, ids[i], 375 + i, reinterpret_cast<void*>(91), 92,
                       image + 0x4988dd4) == 123);
        CHECK(observedSlot == slots[i] && observedEvent == 163 && observedKind == 24 && observedItem == ids[i]);
        CHECK(observedReference == reinterpret_cast<void*>(91) && observedNativeItem == 92);
    }
    CHECK(SoulIndex(7) == ~0u && SoulIndex(~0u) == ~0u);
    CHECK(SoulSlotFrom(10415190, image + 0x498a310) == ~0u && observedId == 10415190);
    CHECK(SoulSlotFrom(10415191, image + 0x498a310) == ~0u && observedId == 10415191);
    CHECK(DisplaySlot(-1) == -1 && DisplaySlot(374) == 374 && DisplaySlot(382) == 382);
    DragFrom(nullptr, 163, 24, 44, 379, nullptr, 0, image + 0x222222);
    CHECK(observedSlot == 379);

    alignas(16) unsigned char owner[1640]{};
    void* table[3] = {nullptr, nullptr, reinterpret_cast<void*>(&FakeVisible)};
    Control cube{table}, old{table}, soul{table};
    Set(owner, 1560, &cube); Set(owner, 1576, &old); Set(owner, 1592, &soul);
    getPosition = FakePosition; setPosition = FakeSetPosition;
    assignItemOriginal = FakeAssign;
    // Native initialization is deliberately replayed as a single column;
    // this actual wrapper must fold each real 28px item into the intended
    // two-column positions, without changing its item identity or flag.
    constexpr float qualityPositions[][2] = {
        {10,14},{40,14},{10,44},{40,44},{10,74},{40,74},{10,104}
    };
    for (unsigned i = 0; i < 7; ++i) {
        Control itemControl{table};
        itemControl.position[0] = 10; itemControl.position[1] = 14.0f + 30.0f * i;
        unsigned item[3] = {ids[i],17,23};
        CHECK(AssignItemFrom(&itemControl,item,1,image+0x4986f42)==0xabcdef);
        CHECK(assignedId==ids[i] && assignedFlag==1 && item[1]==17 && item[2]==23);
        CHECK(itemControl.position[0]==qualityPositions[i][0] && itemControl.position[1]==qualityPositions[i][1]);
        CHECK(itemControl.position[0]+28<=80 && itemControl.position[1]+28<=180);
    }
    for (unsigned i = 0; i < 2; ++i) {
        Control itemControl{table};
        itemControl.position[0]=10; itemControl.position[1]=140.0f+30.0f*i;
        unsigned item[3]={10415190+i,0,0};
        CHECK(AssignItemFrom(&itemControl,item,0,image+0x49870cb)==0xabcdef);
        CHECK(assignedId==10415190+i && assignedFlag==0);
        CHECK(itemControl.position[0]==10.0f+30.0f*i && itemControl.position[1]==140);
    }
    CHECK(assignCalls==9);
    Control unaffected{table}; unaffected.position[0]=25; unaffected.position[1]=57;
    unsigned another[3]={10361516,0,0};
    CHECK(AssignItemFrom(&unaffected,another,1,image+0x49870cb)==0xabcdef);
    CHECK(unaffected.position[0]==25 && unaffected.position[1]==57);
    CHECK(AssignItemFrom(&unaffected,another,1,image+0x111111)==0xabcdef);
    CHECK(unaffected.position[0]==25 && unaffected.position[1]==57);
    another[0]=999999;
    CHECK(AssignItemFrom(&unaffected,another,1,image+0x4986f42)==0xabcdef);
    CHECK(unaffected.position[0]==25 && unaffected.position[1]==57);
    selectOriginal = FakeSelect; constructOriginal = FakeConstruct;
    CHECK(Construct(owner, nullptr, 0, nullptr, 0) == owner);
    CHECK(!old.visible && cube.visible && !soul.visible && cube.position[1] == 223);
    CHECK(Select(owner, 1000, 1) == 1);
    CHECK(!old.visible && !cube.visible && soul.visible && soul.position[1] == 20);
    CHECK(Select(owner, 1001, 1) == 1);
    CHECK(Get<int>(owner, 1608) == 1002 && !old.visible && cube.visible && cube.position[1] == 223);
    CHECK(Select(owner, 1002, 1) == 1 && !old.visible);
    NormalizeButtons(nullptr);
    CHECK(true);

    // Sparse synthetic PE pages exercise all current-byte guards and the
    // actual production patch transaction without loading the game.
    auto* memory = static_cast<unsigned char*>(VirtualAlloc(nullptr, 0x10000000, MEM_RESERVE, PAGE_READWRITE));
    CHECK(memory != nullptr);
    const auto commit = [&](std::uintptr_t rva) {
        CHECK(VirtualAlloc(memory + (rva & ~std::uintptr_t{4095}), 8192,
                           MEM_COMMIT, PAGE_EXECUTE_READWRITE) != nullptr);
    };
    for (const auto& guard : soul_sidebar::Guards) {
        commit(guard.rva); std::memcpy(memory + guard.rva, guard.bytes.data(), guard.bytes.size());
    }
    for (const auto& patch : soul_sidebar::Patches) {
        commit(patch.rva); std::memcpy(memory + patch.rva, patch.before.data(), patch.length);
    }
    image = reinterpret_cast<std::uintptr_t>(memory);
    CHECK(GuardsMatch(image));
    memory[soul_sidebar::Guards[0].rva] ^= 1;
    CHECK(!GuardsMatch(image));
    memory[soul_sidebar::Guards[0].rva] ^= 1;
    for (const auto& patch : soul_sidebar::Patches) {
        CHECK(Write(patch, true));
        CHECK(std::memcmp(memory + patch.rva, patch.after.data(), patch.length) == 0);
        CHECK(!Write(patch, true));
        CHECK(Write(patch, false));
    }
    CHECK(GuardsMatch(image));
    commit(0xe6669a9);
    memory[0xe6669a9] = 1; memory[0xe6669aa] = 0;
    MergeNotifications();
    CHECK(memory[0xe6669a9] == 0 && memory[0xe6669aa] == 1);

    // Exercise the real production installer with the real MinHook backend.
    // A matcher/write-only fixture would miss duplicate targets or rejected
    // trampolines that cause the installed component to roll back at startup.
    constexpr std::uintptr_t targets[] = {
        0x5ad9ba0, 0x5ad6b70, 0x5ad8d10, 0x6697040,
        0x49927c0, 0x4993f10, 0x4993090, 0x5508290
    };
    const auto restoreOwnInstallation = [&] {
        for (const auto rva : targets) {
            CHECK(MH_DisableHook(memory + rva) == MH_OK);
            CHECK(MH_RemoveHook(memory + rva) == MH_OK);
        }
        for (const auto& patch : soul_sidebar::Patches) CHECK(Write(patch, false));
        CHECK(GuardsMatch(image));
    };
    CHECK(InstallHooks(image));
    for (const auto rva : targets) CHECK(MH_EnableHook(memory + rva) == MH_ERROR_ENABLED);
    for (const auto& patch : soul_sidebar::Patches)
        CHECK(std::memcmp(memory + patch.rva, patch.after.data(), patch.length) == 0);
    // This replacement needs no game state and proves the installed machine
    // jump actually reaches the seven-item producer (including the new row).
    CHECK(reinterpret_cast<IndexFn>(memory + targets[0])(6) == 10361516);
    CHECK(reinterpret_cast<IndexFn>(memory + targets[0])(7) == ~0u);
    restoreOwnInstallation();

    // Leave the new final target owned by another component but not yet enabled.
    // The installer must roll back its earlier registrations and retain that
    // foreign owner, including after the grid hook enlarged this plan.
    void* foreignOriginal{};
    constexpr unsigned lastTarget=static_cast<unsigned>(std::size(targets)-1);
    CHECK(MH_CreateHook(memory + targets[lastTarget], reinterpret_cast<void*>(&ForeignDraw),
                        &foreignOriginal) == MH_OK);
    CHECK(GuardsMatch(image));
    CHECK(!InstallHooks(image));
    for (unsigned i = 0; i < lastTarget; ++i)
        CHECK(MH_EnableHook(memory + targets[i]) == MH_ERROR_NOT_CREATED);
    CHECK(GuardsMatch(image));
    CHECK(MH_EnableHook(memory + targets[lastTarget]) == MH_OK);
    CHECK(MH_DisableHook(memory + targets[lastTarget]) == MH_OK);
    CHECK(MH_RemoveHook(memory + targets[lastTarget]) == MH_OK);
    CHECK(GuardsMatch(image));
    // A clean retry must succeed after the unrelated owner releases its hook.
    CHECK(InstallHooks(image));
    restoreOwnInstallation();
    CHECK(MH_Uninitialize() == MH_OK);
    VirtualFree(memory, 0, MEM_RELEASE);
    std::cout << "Soul sidebar production-wrapper fixture: " << checks << " checks passed\n";
}
