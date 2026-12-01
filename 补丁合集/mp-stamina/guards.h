#pragma once
#include <array>
#include <cstdint>
#include <string_view>

namespace mp_stamina {
struct Guard { const char* name; std::uint32_t rva; std::string_view hex; };
inline constexpr std::array<Guard, 12> Guards{{
    {"initial-cost-helper", 0x5d42240, "4885d20f849d010000488bc4574881ecd000000048c74090"},
    {"hp-mp-regeneration", 0x5c2fe90, "48895c241855565741564157488bec4883ec604c8db1d860"},
    {"effective-mp-rate", 0x7221f50, "4053574883ec48488d9910080000488bf9488bcb488d5424"},
    {"native-clock", 0x6e9f840, "40534883ec20488bd98b49048bc183e0033c037538f6c104"},
    {"local-player", 0x5efafb0, "488b0dd11a03094533c9488b15cf1a03094885c9740b4439"},
    {"current-mp", 0x5c1aac0, "40534883ec20488b01ff9018130000488d542430488bd848"},
    {"maximum-mp", 0x5c1ab30, "4883ec28488b01ba03000000ff90c8120000488bc833d24883c428e960726001"},
    {"protected-i32-read", 0x6e920a0, "8b01355c022a1f83e8048902c3cccccc488b0149b81c2bfa"},
    {"mp-rate-call-and-integration", 0x5c30138, "488b06ba03000000488bceff90c8120000488bc8e8ff1d5f01488d9ee0600000488d5530488bcb660f6ef00f5bf6f30f59351ef6d104f3410f59f1"},
    {"native-mp-coefficient", 0xa94f78c, "18b75138"},
    {"mp-panel-display-scale", 0x24da2ee, "e85d7cd404448d2c40"},
    {"initial-negative-mp-effect", 0x5d4227e, "e89da619008be8660f6ec80f5bc90f570d1d024703"},
}};
} // namespace mp_stamina
