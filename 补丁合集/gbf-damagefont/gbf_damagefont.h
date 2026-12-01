#pragma once
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>
#include <cstdint>

// Unknown is deliberately distinct from a resolved neutral/mixed hit.
enum class GbfDamageElement : unsigned char {
    Unknown,
    Neutral,
    Fire,
    Water,
    Light,
    Dark,
    Destruction,
};

// A known status-number producer is a display category, not an element guess.
enum class GbfDamageDisplayKind : unsigned char {
    Hit,
    FixedStatus,
};

// Called only with the native number object belonging to the resolved hit.
// It neither selects a skin nor changes the user's ordinary/cumulative choice.
bool BindGbfDamageElement(void* number, GbfDamageElement element);
bool InstallGbfDamagefont(HMODULE executable);
