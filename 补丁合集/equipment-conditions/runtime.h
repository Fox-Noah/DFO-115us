#pragma once
#include <Windows.h>
#include <MinHook.h>
#include <algorithm>
#include <cstdint>
#include <cstring>
#include "data.h"

namespace equipment_conditions {
inline std::uintptr_t image{};
using ComboCondition = char(__fastcall*)(void*, void*);
inline ComboCondition nativeCombo{};
template<class T> inline T Read(const void* p, std::size_t n) {
    T result{}; std::memcpy(&result, static_cast<const unsigned char*>(p) + n, sizeof result); return result;
}
template<class F> inline F Native(std::uintptr_t rva) { return reinterpret_cast<F>(image + rva); }

inline char __fastcall CompareCombo(void* owner, void* values) {
    auto* vector = Read<void*>(values, 0);
    auto* begin = vector ? Read<unsigned char*>(vector, 0) : nullptr;
    auto* end = vector ? Read<unsigned char*>(vector, 8) : nullptr;
    if (begin && end && reinterpret_cast<std::uintptr_t>(end) - reinterpret_cast<std::uintptr_t>(begin) == 8) {
        const auto operand = Read<int>(begin, 4);
        const auto selector = std::find_if(ComboSelectors.begin(), ComboSelectors.end(),
            [operand](const ComboSelector& row) { return row.operand == operand; });
        if (selector != ComboSelectors.end()) {
            auto* manager = *Native<void**>(0xe66c090);
            auto* state = manager ? Native<void*(__fastcall*)(void*)>(0x59a9180)(manager) : nullptr;
            if (!state || selector->value <= 0) return 0;
            const int combo = Native<int(__fastcall*)(void*, int)>(0x5e92780)(state, 0);
            return selector->comparison == ComboComparison::Equal
                ? combo == selector->value : combo > 0 && combo % selector->value == 0;
        }
    }
    return nativeCombo(owner, values);
}

using Log = void(*)(const char*, const char*);
inline bool Install(HMODULE exe, Log log) {
    image = reinterpret_cast<std::uintptr_t>(exe);
    const unsigned char bytes[]{0x48,0x83,0xec,0x28,0x48,0x8b,0x02,0x48,0x8b,0x10,0x48,0x8b,0x48,0x08};
    auto* target = reinterpret_cast<void*>(image + 0x4f82e30);
    if (std::memcmp(target, bytes, sizeof bytes)) {
        if (log) log("equipment_conditions", "native combo condition differs");
        return false;
    }
    const auto initialized = MH_Initialize();
    if (initialized != MH_OK && initialized != MH_ERROR_ALREADY_INITIALIZED) return false;
    if (MH_CreateHook(target, reinterpret_cast<void*>(&CompareCombo), reinterpret_cast<void**>(&nativeCombo)) != MH_OK)
        return false;
    if (MH_EnableHook(target) != MH_OK) { MH_RemoveHook(target); return false; }
    return true;
}
}
