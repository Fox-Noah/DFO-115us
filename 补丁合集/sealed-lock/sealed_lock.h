#pragma once
#include <windows.h>

// The existing Lost Treasure window keeps its native controller and CMD208.
// Install before SoulSidebar, whose ItemAt detour shares one read dependency.
bool InstallSealedLock(HMODULE executable);
