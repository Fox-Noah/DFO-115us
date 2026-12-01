// The production installer, hook entry and native-data adapter run against
// anonymous pages and synthetic actors. No DFO process/image is executed.
#include "../monster_gauge.cpp"
#include <array>
#include <cassert>
#include <cstring>
#include <cstdio>

void Tooltip90Log(const char*, const char*) {}
namespace {
std::array<unsigned char, 0x9100> actor{};
std::array<unsigned char, 0x1300> vtable{};
std::array<unsigned char, 0x900> window{};
std::array<unsigned char, 16> reference{};
std::array<std::array<unsigned char, 400>, 3> rows{};
monster_gauge::TableVector vectors[5]{};
const monster_gauge::TableVector* tablePointer = vectors;
unsigned refreshes{};
void Put(void* p, int value) {
    const auto encoded = (static_cast<unsigned>(value) + 4u) ^ 0x1f2a025cu;
    monster_gauge::Write(p, 0, encoded);
    monster_gauge::Write(p, 4, encoded + static_cast<unsigned>(value) + 0xc4u);
}
void* __fastcall Stats(void* target, int index) {
    assert(target == actor.data() && index == 3);
    return static_cast<unsigned char*>(target) + 0x4810;
}
void Original(void* ui) {
    ++refreshes;
    monster_gauge::Write(ui, 0x4d8, monster_gauge::Read<int>(ui, 0x8d8));
}
}
int main() {
    constexpr std::size_t imageSize = 0xf89f000;
    auto* allocation = static_cast<unsigned char*>(VirtualAlloc(nullptr, imageSize, MEM_RESERVE, PAGE_NOACCESS));
    assert(allocation);
    for (const auto& guard : monster_gauge::Guards) {
        const auto page = guard.rva & ~0xfffu;
        assert(VirtualAlloc(allocation + page, 0x1000, MEM_COMMIT, PAGE_EXECUTE_READWRITE));
        for (std::size_t i = 0; i < guard.hex.size(); i += 2)
            allocation[guard.rva + i / 2] = static_cast<unsigned char>(
                (monster_gauge_native::Hex(guard.hex[i]) << 4) | monster_gauge_native::Hex(guard.hex[i + 1]));
    }
    // A bad current instruction rejects installation without touching the
    // refresh entry. Restoring it permits real MinHook relocation/enable.
    const auto originalEntry = allocation[0x5229d30];
    allocation[0x6e920a0] ^= 1;
    assert(!monster_gauge_native::InstallHooks(reinterpret_cast<HMODULE>(allocation)));
    assert(allocation[0x5229d30] == originalEntry);
    allocation[0x6e920a0] ^= 1;
    assert(monster_gauge_native::InstallHooks(reinterpret_cast<HMODULE>(allocation)));
    assert(allocation[0x5229d30] == 0xe9);

    // Keep the actual production protected decoder as native
    // machine code copied by the byte guards. Only the original UI refresh is
    // replaced by an oracle; real DFO rendering functions never run.
    monster_gauge_native::runtime.refresh = Original;
    monster_gauge_native::tableAddress = &tablePointer;
    monster_gauge::Write(actor.data(), 0, vtable.data());
    monster_gauge::Write(vtable.data(), 0x12c8, &Stats);
    monster_gauge::Write(actor.data(), 0x15c, 0x211u);
    monster_gauge::Write(window.data(), 0x88, static_cast<unsigned char>(1));
    monster_gauge::Write(window.data(), 0x98, reference.data());
    monster_gauge::Write(window.data(), 0xa0, actor.data() + 0x30);
    monster_gauge::Write(reference.data(), 8, 1u);
    const int hp19[] = {468, 1170, 1872};
    const int hp88[] = {41540, 103850, 166158};
    for (unsigned bank = 0; bank < 3; ++bank) {
        auto* row = rows[bank].data();
        vectors[bank] = {row, row + 400, row + 400};
        Put(row, 19); Put(row + 8, hp19[bank]);
        Put(row + 200, 88); Put(row + 208, hp88[bank]);
    }
    using Refresh = void(__fastcall*)(void*);
    auto refresh = reinterpret_cast<Refresh>(allocation + 0x5229d30);
    unsigned scenarios{};
    for (int level : {19, 88}) {
        Put(actor.data() + 0x4848, level);
        for (unsigned rank : {0u, 1u, 2u, 3u}) {
            for (unsigned char named : {static_cast<unsigned char>(0), static_cast<unsigned char>(1)}) {
                monster_gauge::Write(actor.data(), 0x66c0, rank);
                monster_gauge::Write(actor.data(), 0x90c4, named);
                // The temporary actor flag differs from the original MOB
                // named flag and must not change the selected base bank.
                monster_gauge::Write(actor.data(), 0x6e3c, static_cast<unsigned char>(!named));
                // An arbitrary old DGN unit, real rank, named flag and a
                // cosmetic boss override cannot change the common baseline.
                monster_gauge::Write(window.data(), 0xa8, 3u);
                monster_gauge::Write(window.data(), 0x8d8, 1234567);
                const auto before = actor;
                refresh(window.data());
                const auto expected = level == 19 ? hp19[0] : hp88[0];
                assert(monster_gauge::Read<int>(window.data(), 0x8d8) == expected);
                assert(monster_gauge::Read<int>(window.data(), 0x4d8) == expected);
                assert(actor == before);
                ++scenarios;
            }
        }
    }
    assert(refreshes == scenarios);
    assert(MH_DisableHook(allocation + 0x5229d30) == MH_OK);
    assert(MH_RemoveHook(allocation + 0x5229d30) == MH_OK);
    assert(MH_Uninitialize() == MH_OK);
    assert(VirtualFree(allocation, 0, MEM_RELEASE));
    std::printf("monster gauge: %u installed hook/native adapter scenarios passed; common HP baseline across all ranks and named flags; actor unchanged\n", scenarios);
}
