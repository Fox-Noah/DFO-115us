#include "style_rules.h"
#include <array>
#include <cstdio>
#include <cstdlib>
#include <utility>
namespace {
using tooltip90::Field;
using Row = std::array<unsigned char, 248>;
using Span = std::array<unsigned char, 28>;
int checks;
void Check(bool condition, const char* label) {
    ++checks;
    if (!condition) { std::printf("FAIL style_rules: %s\n", label); std::exit(1); }
}
Row MakeRow(std::uint64_t length, int span, int special, unsigned char secondGroup) {
    Row row;
    row.fill(0xa5);
    Field<std::uint64_t>(row.data(), 40) = length;
    Field<int>(row.data(), 216) = span;
    Field<int>(row.data(), 220) = special;
    Field<unsigned char>(row.data(), 56) = secondGroup;
    Field<int>(row.data(), 132) = 71;
    Field<std::uint32_t>(row.data(), 16) = 0x76543210;
    Field<std::uint32_t>(row.data(), 232) = 0xfedcba98;
    Field<unsigned char*>(row.data(), 96) = nullptr;
    Field<unsigned char*>(row.data(), 104) = nullptr;
    return row;
}
void RowCase(std::uint64_t length, int span, int special, unsigned char group, int extra) {
    auto row = MakeRow(length, span, special, group);
    auto expected = row;
    Field<std::uint32_t>(expected.data(), 232) = Field<std::uint32_t>(expected.data(), 16);
    Field<int>(expected.data(), 132) = extra;
    tooltip90::NormalizeRow(row.data());
    Check(row == expected, "row bytes retain line/strings/attachments except explicit backups/blank advance");
    const auto once = row;
    tooltip90::NormalizeRow(row.data());
    Check(row == once, "normalization is idempotent");
}
}
int main() {
    // Only flag1 owns the native extra-y. Flag0 spacing is retained.
    RowCase(0, 1, 0, 0, 71);
    RowCase(0, 1, 0, 1, 9);
    RowCase(0, 1, -1, 1, 9);
    RowCase(4, 1, 0, 0, 71);
    RowCase(0, 2, 0, 0, 71); // multi-line widgets are not ordinary blank rows
    RowCase(0, 3, 0, 1, 71);
    RowCase(0, 1, 30, 0, 71); // icon/header height must not become separator height
    RowCase(0, 1, 48, 1, 71);

    auto row = MakeRow(8, 1, 0, 0);
    std::array<Span, 3> spans;
    const std::array<std::uint32_t, 3> native = {0xff123456, 0xffabcdef, 0xff010203};
    for (std::size_t i = 0; i != spans.size(); ++i) {
        spans[i].fill(static_cast<unsigned char>(0x31 + i));
        Field<std::uint32_t>(spans[i].data(), 8) = native[i];
        Field<std::uint32_t>(spans[i].data(), 20) = 0xdeadbeef;
    }
    auto expectedRow = row;
    Field<unsigned char*>(row.data(), 96) = reinterpret_cast<unsigned char*>(spans.data());
    Field<unsigned char*>(row.data(), 104) = reinterpret_cast<unsigned char*>(spans.data()) + sizeof(spans);
    expectedRow = row;
    Field<std::uint32_t>(expectedRow.data(), 232) = Field<std::uint32_t>(expectedRow.data(), 16);
    auto expectedSpans = spans;
    for (std::size_t i = 0; i != spans.size(); ++i)
        Field<std::uint32_t>(expectedSpans[i].data(), 20) = native[i];
    tooltip90::NormalizeRow(row.data());
    Check(row == expectedRow, "rich row original color and line/attachment data remain unchanged");
    Check(spans == expectedSpans, "each rich span retains native color and mirrors it to its backup");
    tooltip90::NormalizeRow(row.data());
    Check(row == expectedRow && spans == expectedSpans, "multispan normalization remains idempotent");

    const std::array<std::pair<int, std::uint32_t>, 8> mapped = {{{0, tooltip90::White},
        {5, tooltip90::Green}, {8, tooltip90::Green}, {9, tooltip90::Red}, {12, tooltip90::Red},
        {10, tooltip90::Gray}, {11, tooltip90::Yellow}, {42, 0x13572468}}};
    for (const auto& role : mapped)
        Check(tooltip90::Palette(role.first, 0x13572468) == role.second, "closed role palette mapping");
    for (const int role : {-2, 1, 2, 3, 4, 6, 7, 13, 14, 15, 16, 17, 140})
        Check(tooltip90::Palette(role, 0x13572468) == 0x13572468,
            "rarity/comparison/disabled and unrecognized roles retain their native producer");
    for (const auto* text : {L"冒险家名望：123", L"打造冒险家名望: 999", L"Adventurer Fame : 1,024 (+48)",
                            L" \t冒险家名望：123 → 456 (+333)\r\n", L"冒险家名望: -42 (−3.5%)"})
        Check(tooltip90::IsFameValueLine(text), "standalone localized numeric fame fields are recognized");
    for (const auto* text : {L"", L"冒险家名望", L"打造冒险家名望：", L"冒险家名望之戒", L"Adventurer Fame Ring",
                            L"装备说明提到冒险家名望123", L"冒险家名望增加12点", L"冒险家名望：12等级", L"冒险家名望：abc"})
        Check(!tooltip90::IsFameValueLine(text), "equipment names/prose/label-only/non-numeric suffix remain content");
    Check(!tooltip90::IsFameValueLine(nullptr), "null text remains content");
    std::printf("PASS style_rules: %d checks, blank groups/idempotence/multispan/special30+48/native backups/fame label-vs-prose\n", checks);
}
