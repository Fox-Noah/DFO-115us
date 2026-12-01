#include "../runtime.h"
#include <array>
#include <cassert>
#include <cstdio>

namespace {
std::array<unsigned char, 0x900> window{};
std::array<unsigned char, 0x200> actor{};
std::array<unsigned char, 16> reference{};
unsigned calls{}, queries{};
int standard{468};
void Original(void* ui) {
    ++calls;
    // Model only the confirmed original write. Production owns its original
    // full refresh through MinHook; no DFO code executes in this fixture.
    if (monster_gauge::Read<int>(ui, 0x8d8))
        monster_gauge::Write(ui, 0x4d8, monster_gauge::Read<int>(ui, 0x8d8));
}
int Standard(void* target) {
    assert(target == actor.data());
    ++queries;
    return standard;
}
monster_gauge::Runtime runtime{Original, Standard};
void Reset() {
    window.fill(0); actor.fill(0); reference.fill(0);
    calls = queries = 0;
    standard = 468;
    monster_gauge::Write(window.data(), 0x88, static_cast<unsigned char>(1));
    monster_gauge::Write(window.data(), 0x98, reference.data());
    monster_gauge::Write(window.data(), 0xa0, actor.data() + 0x30);
    monster_gauge::Write(window.data(), 0xa8, 0u);
    monster_gauge::Write(reference.data(), 8, 1u);
    monster_gauge::Write(actor.data(), 0x15c, 0x211u);
}
void Preserved() {
    const auto before = window;
    runtime.Refresh(window.data());
    assert(window == before && calls == 1 && queries == 0);
}
}
int main() {
    Reset();
    const auto originalActor = actor;
    runtime.Refresh(window.data());
    assert(calls == 1 && queries == 1);
    assert(monster_gauge::Read<int>(window.data(), 0x8d8) == 468);
    assert(monster_gauge::Read<int>(window.data(), 0x4d8) == 468);
    assert(actor == originalActor);

    // A stale positive dungeon value is replaced by the same rule as a
    // missing value. Later table/level/target changes are queried each time.
    monster_gauge::Write(window.data(), 0x8d8, 100);
    monster_gauge::Write(window.data(), 0xa8, 3u);
    standard = 1872;
    runtime.Refresh(window.data());
    assert(calls == 2 && queries == 2);
    assert(monster_gauge::Read<int>(window.data(), 0x8d8) == 1872);
    assert(monster_gauge::Read<int>(window.data(), 0x4d8) == 1872);
    standard = 166158;
    runtime.Refresh(window.data());
    assert(monster_gauge::Read<int>(window.data(), 0x4d8) == 166158);
    assert(actor == originalActor);

    Reset(); monster_gauge::Write(window.data(), 0x88, static_cast<unsigned char>(0)); Preserved();
    Reset(); monster_gauge::Write(window.data(), 0x98, static_cast<void*>(nullptr)); Preserved();
    Reset(); monster_gauge::Write(reference.data(), 8, 0u); Preserved();
    Reset(); monster_gauge::Write(window.data(), 0xa0, static_cast<void*>(nullptr)); Preserved();
    Reset(); monster_gauge::Write(actor.data(), 0x15c, 0x111u); Preserved();
    Reset(); monster_gauge::Write(actor.data(), 0x15c, 0u); Preserved();
    Reset(); standard = 0; runtime.Refresh(window.data());
    assert(calls == 1 && queries == 1 && monster_gauge::Read<int>(window.data(), 0x8d8) == 0);
    std::puts("monster gauge: live runtime wrapper handles missing/stale units, changing standards and native target lifetime; actor unchanged");
}
