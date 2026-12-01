#pragma once
#include "runtime.h"
#include <array>

namespace monster_gauge {
// 14753A570 loads five native vectors. Each source row becomes 25 protected
// I32 values (200 bytes); the loader moves HP to +8, after the level key.
struct TableVector {
    const unsigned char* first{};
    const unsigned char* last{};
    const unsigned char* capacity{};
};
static_assert(sizeof(TableVector) == 24);

using ReadInteger = void (*)(const void*, int*);
inline const unsigned char* StandardRow(const TableVector* tables, unsigned bank, int level,
                                       ReadInteger readInteger) {
    if (!tables || bank >= 5) return nullptr;
    const auto& table = tables[bank];
    if (!table.first || table.first == table.last) return nullptr;
    struct Index {
        const unsigned char* first{};
        const unsigned char* last{};
        std::array<const unsigned char*, 256> levels{};
    };
    static thread_local Index indexes[5];
    auto& index = indexes[bank];
    if (index.first != table.first || index.last != table.last) {
        index.first = table.first;
        index.last = table.last;
        index.levels.fill(nullptr);
        for (auto row = table.first; row != table.last; row += 200) {
            int key{};
            readInteger(row, &key);
            if (key >= 0 && static_cast<unsigned>(key) < index.levels.size() && !index.levels[key])
                index.levels[key] = row;
        }
    }
    if (level >= 0 && static_cast<unsigned>(level) < index.levels.size()) {
        return index.levels[level];
    }
    // Preserve lookups for custom levels outside the indexed range.
    for (auto row = table.first; row != table.last; row += 200) {
        int key{};
        readInteger(row, &key);
        if (key == level) return row;
    }
    return nullptr;
}

inline int StandardHp(const TableVector* tables, unsigned bank, int level,
                      ReadInteger readInteger) {
    int hp{};
    if (const auto* row = StandardRow(tables, bank, level, readInteger)) readInteger(row + 8, &hp);
    return hp;
}
} // namespace monster_gauge
