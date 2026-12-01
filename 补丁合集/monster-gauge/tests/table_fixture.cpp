#include "../table.h"
#include <array>
#include <cassert>
#include <cstdio>

namespace {
void Put(void* p, int value) {
    const auto encoded = (static_cast<unsigned>(value) + 4u) ^ 0x1f2a025cu;
    monster_gauge::Write(p, 0, encoded);
    monster_gauge::Write(p, 4, encoded + static_cast<unsigned>(value) + 0xc4u);
}
void Get(const void* p, int* value) {
    const auto encoded = monster_gauge::Read<unsigned>(p, 0);
    *value = static_cast<int>((encoded ^ 0x1f2a025cu) - 4u);
    assert(monster_gauge::Read<unsigned>(p, 4) == encoded + static_cast<unsigned>(*value) + 0xc4u);
}
}
int main() {
    std::array<std::array<unsigned char, 400>, 5> rows{};
    monster_gauge::TableVector vectors[5]{};
    for (unsigned bank = 0; bank < 5; ++bank) {
        auto* first = rows[bank].data();
        vectors[bank] = {first, first + 400, first + 400};
        // Deliberately unsorted and non-indexed: use the native row level key,
        // including the current monster level rather than dungeon basis.
        Put(first, 88); Put(first + 8, 41540 * static_cast<int>(bank + 1));
        Put(first + 200, 19); Put(first + 208, 468 * static_cast<int>(bank + 1));
    }
    const auto before = rows;
    assert(monster_gauge::StandardHp(vectors, 0, 19, Get) == 468);
    assert(monster_gauge::StandardHp(vectors, 1, 19, Get) == 936);
    assert(monster_gauge::StandardHp(vectors, 2, 88, Get) == 124620);
    assert(monster_gauge::StandardHp(vectors, 4, 19, Get) == 2340);
    assert(monster_gauge::StandardHp(vectors, 0, 16, Get) == 0);
    assert(monster_gauge::StandardHp(vectors, 5, 19, Get) == 0);
    assert(monster_gauge::StandardHp(nullptr, 0, 19, Get) == 0);
    assert(rows == before);
    Put(rows[0].data() + 208, 509);
    assert(monster_gauge::StandardHp(vectors, 0, 19, Get) == 509);
    vectors[0].last = vectors[0].first;
    assert(monster_gauge::StandardHp(vectors, 0, 19, Get) == 0);
    std::puts("monster gauge: actual vector layout, keyed level selection, all native banks, live data changes, empty/missing rows and readonly data passed");
}
