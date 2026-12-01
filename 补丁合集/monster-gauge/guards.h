#pragma once
#include <cstdint>
#include <string_view>

namespace monster_gauge {
struct Guard { const char* name; std::uint32_t rva; std::string_view hex; };
inline constexpr Guard Guards[] = {
    {"classic-refresh", 0x5229d30, "405741544155415641574883ec3048c7442420feffffff48895c246848896c24"},
    {"active-target-fields", 0x5229d59, "80b988000000000f846a040000488b81980000004533e44885c0740f443960087409488b81a0000000eb03498bc4488d48"},
    {"stats-by-index", 0x5c14140, "4863c24869d0380c0000488d81682300004803c2c3"},
    {"protected-i32", 0x6e920a0, "8b01355c022a1f83e8048902c3"},
    {"native-table-vector", 0x77ffeb2, "4c8b05477db607413bdf8bc3418bf40f457d58897d60488d0440498b4cc008492b0cc0"},
    {"native-row-and-level", 0x77fff10, "498b1cf8488d55704d69f1c80000004903de488bcbe8762169ff"},
    {"native-row-hp", 0x77fffe0, "488d5570488d4f080f297c2450e8ae2069ff8b4f088b5570"},
    {"explicit-refresh-frame-jump", 0x522a15c, "e904bcf50390909090909090909090909090909090909090"},
    {"explicit-refresh-frame-and-line", 0x9185d65, "48d1e848638fd8080000898fd80400004c638738010000490fafc031d248f7f14c39c0490f47c08987e0010000e9dd430afc"},
};
// Tournament mode owns a separate actor/extent cache and a 266-pixel line.
inline constexpr Guard TournamentGuards[] = {
    {"tournament-target", 0x522bc70, "40574883ec3048c7442420feffffff"},
    {"tournament-native-unit", 0x522bd1e, "c7442450000000004c8b8f700300004533c0488d542450488bcfe803c9ffff"},
    {"tournament-maximum-extent", 0x522bd79, "f30f5ec8f30f2cc1898768030000"},
    {"tournament-current-extent", 0x522bdcc, "48898f50020000"},
    {"tournament-line-width", 0x5220205, "69ca0a010000442bc944898c2410010000418d4901"},
};
} // namespace monster_gauge
