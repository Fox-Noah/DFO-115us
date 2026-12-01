#pragma once
#include <cstddef>
#include <cstdint>

namespace quest_dialogue_escape {
using SkipFn = void(__fastcall*)(void*, bool);
using ActionFn = void(__fastcall*)(void*);
struct Native { SkipFn skip; ActionFn advance; ActionFn close; };
inline thread_local void* skipping{};

template<class T> T& Field(void* object, std::size_t offset) {
    return *reinterpret_cast<T*>(static_cast<unsigned char*>(object) + offset);
}

inline bool ShowChoices(void* dialogue, std::uintptr_t caller, const Native& native) {
    if (caller != 0x6947853 && caller != 0x6947772) return false;
    if (Field<int>(dialogue, 0xa9c) != 1 || !Field<void*>(dialogue, 0x640) ||
        Field<unsigned char>(dialogue, 0xea8)) return false;
    const auto begin = Field<std::uintptr_t>(dialogue, 0x8a8);
    const auto end = Field<std::uintptr_t>(dialogue, 0x8b0);
    const auto page = Field<int>(dialogue, 0xae8);
    constexpr std::size_t Stride = 0xf0;
    if (!begin || end <= begin || (end-begin)%Stride || page < 0 ||
        static_cast<std::size_t>(page) >= (end-begin)/Stride) return false;
    struct Scope {
        void* previous;
        explicit Scope(void* object): previous(skipping) { skipping=object; }
        ~Scope() { skipping=previous; }
    } scope(dialogue);
    native.skip(dialogue, true);
    return true;
}

inline void Skip(void* dialogue, bool finish, std::uintptr_t caller, const Native& native) {
    if (!ShowChoices(dialogue, caller, native)) native.skip(dialogue, finish);
}

inline void Advance(void* dialogue, std::uintptr_t caller, const Native& native) {
    // Skip's internal terminal transition also creates the quest controls.
    if (caller == 0x6975c08 && skipping == dialogue) {
        native.advance(dialogue);
        return;
    }
    if (!ShowChoices(dialogue, caller, native)) native.advance(dialogue);
}

inline void Close(void* dialogue, const Native& native) {
    if (skipping != dialogue) native.close(dialogue);
}
}
