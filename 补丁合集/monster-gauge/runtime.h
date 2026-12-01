#pragma once
#include <cstddef>
#include <cstdint>
#include <cstring>

namespace monster_gauge {
template<class T> T Read(const void* object, std::size_t offset) {
    T value{};
    std::memcpy(&value, static_cast<const unsigned char*>(object) + offset, sizeof(value));
    return value;
}
template<class T> void Write(void* object, std::size_t offset, T value) {
    std::memcpy(static_cast<unsigned char*>(object) + offset, &value, sizeof(value));
}

struct Runtime {
    void (*refresh)(void*){};
    int (*standardHp)(void*){};
    bool (*enemyAic)(void*){};

    void Refresh(void* window) const {
        // These are the original refresh consumer's active target/reference
        // fields. Its actor reference points at the actor's +0x30 interface.
        if (Read<unsigned char>(window, 0x88)) {
            const auto* reference = Read<const void*>(window, 0x98);
            auto* target = Read<unsigned char*>(window, 0xa0);
            if (reference && Read<unsigned>(reference, 8) && target) {
                void* actor = target - 0x30;
                const auto flags = Read<unsigned>(actor, 0x15c);
                const bool monster = (flags & 0x211) == 0x211;
                const bool enemyCharacter = (flags & 0x111) == 0x111 &&
                    enemyAic && enemyAic(actor);
                if (monster || enemyCharacter) {
                    const auto hp = standardHp(actor);
                    if (hp > 0) Write(window, 0x8d8, hp);
                }
            }
        }
        // Native explicit-gauge refresh owns MaxHP, frame length and UI4D8;
        // the existing partial/final-line drawing algorithms consume them.
        refresh(window);
    }
};
} // namespace monster_gauge
