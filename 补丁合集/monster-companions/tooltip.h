#pragma once

#include "runtime.h"
#include "../monster-gauge/table.h"
#include <cwchar>
#include <string_view>

namespace monster_companion_native {
namespace tooltip {

using Produce = void(__fastcall*)(void*, void*, int*);
using EmitLine = void(__fastcall*)(void*, int, const wchar_t*, void*, std::uint32_t, char);
using EmitWrapped = void(__fastcall*)(void*, int*, const wchar_t*, void*, std::uint32_t);
inline Produce nativeNormal{}, nativeOver{};

inline void Emit(void* window, int& line, const wchar_t* text, std::uint32_t color = 0xffdddddd) {
    Method<EmitLine>(window, 0x150)(window, line++, text, Native<void*>(0xef55690), color, 0);
}

inline int ItemSpecies(void* item) {
    return item ? Native<Number>(0x603d0b0)(item) : 0;
}

inline int ItemLevel(void* window) {
    auto* growthRow = Field<void*>(window, 0x608);
    return growthRow ? (std::clamp)(Native<Number>(0x5e34550)(growthRow), 1, 100) : 1;
}

inline const unsigned char* BaseRow(int level) {
    const auto* tables = *Native<const monster_gauge::TableVector**>(0xf367c00);
    return monster_gauge::StandardRow(tables, 0, level, Native<monster_gauge::ReadInteger>(0x6e920a0));
}

inline std::int64_t Stat(const unsigned char* row, std::size_t offset, int percent) {
    int baseValue{};
    Native<monster_gauge::ReadInteger>(0x6e920a0)(row + offset, &baseValue);
    return static_cast<std::int64_t>(baseValue) * percent / 100;
}

inline void Render(void* window, int& line, const Profile& pet, const unsigned char* row, int level) {
    constexpr std::uint32_t header = 0xffedc17b;
    wchar_t text[96]{};
    const auto value = [&](const wchar_t* label, std::int64_t stat) {
        swprintf_s(text, L"%ls %lld", label, static_cast<long long>(stat));
        Emit(window, line, text);
    };
    Emit(window, line, L"基础属性", header);
    const auto hpLevel = (std::clamp)(level, 1, HpLevelCap);
    value(L"HP", static_cast<std::int64_t>(HpConstant + HpPerLevelSquared * hpLevel * hpLevel) * pet.hp / 100);
    value(L"物理攻击力", Stat(row, 0x38, pet.attack));
    value(L"魔法攻击力", Stat(row, 0x48, pet.attack));
    value(L"物理防御力", Stat(row, 0x40, pet.physicalDefense));
    value(L"魔法防御力", Stat(row, 0x50, pet.magicalDefense));

    int strength[4]{};
    if (pet.element >= 0) strength[pet.element] = ElementStrength(pet, level);
    const auto elements = [&](const wchar_t* label, const int* values) {
        Emit(window, line, label);
        // Native order is fire, water, dark, light.
        swprintf_s(text, L"火 %d / 冰 %d / 光 %d / 暗 %d", values[0], values[1], values[3], values[2]);
        Emit(window, line, text);
    };
    elements(L"属性强化", strength);
    elements(L"属性抗性", pet.resistance);

    if (*pet.automatic) {
        ++line;
        Emit(window, line, L"自主技能", header);
        std::wstring_view moves(pet.automatic);
        std::wstring_view rowText;
        while (!moves.empty()) {
            const auto delimiter = moves.find(L'、');
            const auto move = moves.substr(0, delimiter);
            if (!rowText.empty() && rowText.size() + 1 + move.size() > 15) {
                swprintf_s(text, L"%.*ls", static_cast<int>(rowText.size()), rowText.data());
                Emit(window, line, text);
                rowText = {};
            }
            rowText = rowText.empty() ? move : std::wstring_view(rowText.data(), rowText.size() + 1 + move.size());
            if (delimiter == std::wstring_view::npos) break;
            moves.remove_prefix(delimiter + 1);
        }
        if (!rowText.empty()) {
            swprintf_s(text, L"%.*ls", static_cast<int>(rowText.size()), rowText.data());
            Emit(window, line, text);
        }
    }
    if (*pet.normal) {
        Emit(window, line, L"宠物技能键", header);
        const auto skill = [&](const wchar_t* label, const wchar_t* name, const wchar_t* detail) {
            swprintf_s(text, L"%ls  [%ls]", label, name);
            Emit(window, line, text);
            Method<EmitWrapped>(window, 0x158)(window, &line, detail, Native<void*>(0xef55690), 0xffdddddd);
        };
        skill(L"普通蓄力", pet.normal, pet.normalDetail);
        if (*pet.over) {
            skill(L"终结蓄力", pet.over, pet.overDetail);
            Emit(window, line, L"终结技能可施放时优先施放");
        }
    }
}

inline void __fastcall Normal(void* window, void* item, int* line) {
    const int species = ItemSpecies(item);
    if (species == BaseSpecies - 1) {
        Emit(window, *line, L"宠物尚未孵化，无法参加战斗。");
        return;
    }
    const int index = species - BaseSpecies;
    if (index >= 0 && index < FormCount) {
        const int level = ItemLevel(window);
        if (const auto* row = BaseRow(level)) {
            Render(window, *line, Profiles[index], row, level);
            return;
        }
    }
    nativeNormal(window, item, line);
}

inline void __fastcall Over(void* window, void* item, int* line) {
    const int index = ItemSpecies(item) - BaseSpecies;
    if (index >= 0 && index < FormCount && BaseRow(ItemLevel(window))) return;
    nativeOver(window, item, line);
}

inline void Install(Log log) {
    const Guard guards[] = {
        {0x685c5c0, {0x48,0x8b,0xc4,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56}},
        {0x685a290, {0x48,0x8b,0xc4,0x55,0x56,0x57,0x41,0x54,0x41,0x55,0x41,0x56}},
        {0x603d0b0, {0x40,0x53,0x48,0x83,0xec,0x30,0x48,0x8d,0x41,0x74,0x41,0xb1}},
        {0x5e34550, {0x40,0x53,0x48,0x83,0xec,0x20,0x48,0x8d,0x59,0x0c,0x48,0x8b}},
        {0x6e920a0, {0x8b,0x01,0x35,0x5c,0x02,0x2a,0x1f,0x83,0xe8,0x04,0x89,0x02}},
        {0x77ffeb2, {0x4c,0x8b,0x05,0x47,0x7d,0xb6,0x07,0x41,0x3b,0xdf,0x8b,0xc3}},
        {0x685a9eb, {0x4c,0x8d,0x0d,0x9e,0xac,0x6f,0x08,0x41,0x8b,0x17,0x49,0x8b}},
    };
    const Hook hooks[] = {
        {0x685c5c0, reinterpret_cast<void*>(Normal), reinterpret_cast<void**>(&nativeNormal)},
        {0x685a290, reinterpret_cast<void*>(Over), reinterpret_cast<void**>(&nativeOver)},
    };
    if (InstallGroup(log, "pet tooltip", guards, hooks))
        log("monster_companion_tooltip_installed", "native normal and overcharge sections");
}

} // namespace tooltip
} // namespace monster_companion_native
