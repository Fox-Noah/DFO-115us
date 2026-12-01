#pragma once
#include <windows.h>

using ClientInstaller = bool(*)(HMODULE);

inline bool InstallClientComponents(HMODULE executable,ClientInstaller magicSeal,
                                    ClientInstaller tooltip,ClientInstaller stamina) {
    // Magic seal validates GetText's original bytes. Tooltip owns the GetText
    // detour, so its installation must follow that validation. Seal's three
    // detours do not overlap tooltip's guards or hook targets.
    magicSeal(executable);
    const bool installed=tooltip(executable);
    stamina(executable);
    return installed;
}
