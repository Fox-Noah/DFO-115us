#pragma once
#include <windows.h>
// Called once on this module's worker, outside DllMain. Native owner validates
// production host and hook bytes and owns MinHook initialization/installation.
// exe is the current process's main module. true means installed, false means
// install did not succeed; neither return value changes DirectInput forwarding.
bool InstallTooltip90(HMODULE exe);
// Low-volume JSONL diagnostics; native owner calls only for install/guard results
// and selected first native scenes, never for every paint or item line.
void Tooltip90Log(const char* event, const char* detail);
