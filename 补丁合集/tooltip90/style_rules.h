#pragma once
#include <cstdint>
#include <cstring>
#include <cwchar>

namespace tooltip90 {
constexpr float Pitch = 13.0f;
// One geometry contract for measured text, frames and horizontal page offsets.
// Keep whole 12px background tiles and the native 10px body/frame allowance.
constexpr float BodyWidth = 194.0f;
constexpr float FrameWidth = BodyWidth + 10.0f;
constexpr float FrameExpansion = FrameWidth - 192.0f;
constexpr float ColumnExpansion = FrameWidth - 194.0f;
constexpr float TitleWidth = BodyWidth - 46.0f;
// Immutable scalar snapshot from DNFLua; never enters Lua or its VM lock.
inline double (*PolicyNumber)(const char*,double)=nullptr;
inline double Policy(const char* key,double fallback){return PolicyNumber?PolicyNumber(key,fallback):fallback;}
inline float LinePitch(){return static_cast<float>(Policy("tooltip_line_pitch",Pitch));}
inline bool HideFame(){return Policy("hide_fame",1)!=0;}
inline std::uint32_t Color(const char* key,std::uint32_t fallback){return static_cast<std::uint32_t>(Policy(key,fallback));}
constexpr std::uint32_t White = 0xffffffff;
constexpr std::uint32_t BaseWhite = 0xffe6e6e6;
constexpr std::uint32_t BaseDisabled = 0xff646464;
constexpr std::uint32_t CompareRed = 0xff001adc;
constexpr std::uint32_t Cyan = 0xffedd568;
constexpr std::uint32_t Red = 0xff3232ff;
constexpr std::uint32_t Gray = 0xffaaaaaa;
constexpr std::uint32_t Yellow = 0xff00ffff;
constexpr std::uint32_t Green = 0xff1eff96;
constexpr std::uint32_t DetailGreen = 0xff1eff96;
constexpr std::uint32_t EnchantGreen = 0xffa1ed68;

// Match a standalone localized numeric field, not equipment names or prose
// mentioning fame. This also covers the old comparison and buff producers.
inline bool IsFameValueLine(const wchar_t* text) {
    if (!HideFame() || !text) return false;
    while (*text == L' ' || *text == L'\t' || *text == L'\r' || *text == L'\n') ++text;
    const wchar_t* labels[] = {L"冒险家名望", L"打造冒险家名望", L"Adventurer Fame"};
    for (auto label : labels) {
        const auto count = std::wcslen(label);
        if (std::wcsncmp(text, label, count) != 0) continue;
        const auto* value = text + count;
        bool number = false;
        for (; *value; ++value) {
            if (*value >= L'0' && *value <= L'9') { number = true; continue; }
            if (*value == L' ' || *value == L'\t' || *value == L'\r' || *value == L'\n'
                || *value == L':' || *value == L'：' || *value == L'+' || *value == L'-'
                || *value == L'−' || *value == L'→' || *value == L'>' || *value == L'('
                || *value == L')' || *value == L'%' || *value == L'.' || *value == L',') continue;
            return false;
        }
        return number;
    }
    return false;
}

// Only roles with a closed native semantic meaning are replaced. Rarity,
// comparisons, disabled states and newer category colors retain their producer.
inline std::uint32_t Palette(int role, std::uint32_t native) {
    switch (role) {
    case 0: return Color("tooltip_color_white",White);
    case 5: case 8: return Color("tooltip_color_green",Green);
    case 9: case 12: return Color("tooltip_color_red",Red);
    case 10: return Color("tooltip_color_gray",Gray);
    case 11: return Color("tooltip_color_yellow",Yellow);
    case 100: case 102: case 121: case 128: return Color("tooltip_color_cyan",Cyan);
    case 101: return Color("tooltip_color_white",White);
    case 119: return Color("tooltip_color_gray",Gray);
    case 122: return Color("tooltip_color_green",DetailGreen);
    default: return native;
    }
}

template<class T> inline T& Field(void* p, std::size_t offset) {
    return *reinterpret_cast<T*>(static_cast<unsigned char*>(p) + offset);
}

// Native 248-byte row. No strings, rich spans, attachments or line numbers are
// synthesized or removed. Empty section separators gain the native extra-y
// advance, while special icon/header heights and multi-line widgets are kept.
inline void NormalizeRow(void* row) {
    const auto length = Field<std::uint64_t>(row, 40);
    const auto span = Field<int>(row, 216);
    const auto specialHeight = Field<int>(row, 220);
    if (length == 0 && span == 1 && specialHeight <= 0 && Field<unsigned char>(row, 56)) {
        Field<int>(row, 132) = 9;
    }
    Field<std::uint32_t>(row, 232) = Field<std::uint32_t>(row, 16);
    auto* first = Field<unsigned char*>(row, 96);
    auto* last = Field<unsigned char*>(row, 104);
    if (first && last >= first && (last - first) % 28 == 0 && last - first <= 28 * 4096) {
        for (auto* at = first; at != last; at += 28)
            Field<std::uint32_t>(at, 20) = Field<std::uint32_t>(at, 8);
    }
}
}
