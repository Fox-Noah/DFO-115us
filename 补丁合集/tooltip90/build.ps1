$ErrorActionPreference = 'Stop'
$taskRoot = $PSScriptRoot
$taskBuild = Join-Path $taskRoot 'build'
$taskMinHook = Join-Path $taskRoot '../client-script-bridge/vendor/minhook-1.3.4'
$taskVcvars = 'D:\Program Files (x86)\Microsoft Visual Studio\2022\BuildTools\VC\Auxiliary\Build\vcvars64.bat'
if (-not (Test-Path -LiteralPath $taskVcvars)) {
    $taskVcvars = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\2022\BuildTools\VC\Auxiliary\Build\vcvars64.bat'
}
if (-not (Test-Path -LiteralPath $taskVcvars)) { throw 'MSVC vcvars64.bat not found' }
if (-not (Test-Path -LiteralPath (Join-Path $taskRoot 'native_hooks.cpp'))) {
    throw 'Production native_hooks.cpp is required.'
}
New-Item -ItemType Directory -Path $taskBuild -Force | Out-Null
$taskCommands = [System.Collections.Generic.List[string]]::new()
$taskCommands.Add('@echo off')
$taskCommands.Add('chcp 65001 >nul')
$taskCommands.Add('call "' + $taskVcvars + '" >nul')
$taskCommands.Add('if not "%errorlevel%"=="0" exit /b %errorlevel%')
$taskCommands.Add('cl /nologo /O2 /MT /W4 /c "' + $taskMinHook + '\src\buffer.c" "' + $taskMinHook + '\src\hook.c" "' + $taskMinHook + '\src\trampoline.c" "' + $taskMinHook + '\src\hde\hde64.c"')
$taskCommands.Add('if not "%errorlevel%"=="0" exit /b %errorlevel%')
$taskCpp = 'cl /nologo /utf-8 /std:c++17 /EHsc /O2 /MT /W4 /I"' + $taskRoot + '" /I"' + $taskMinHook + '\include" '
$taskCommands.Add($taskCpp + '/LD "' + $taskRoot + '\Tooltip90.cpp" "' + $taskRoot + '\native_hooks.cpp" "' + $taskRoot + '\..\mp-stamina\mp_stamina.cpp" "' + $taskRoot + '\..\magic-seal\magic_seal.cpp" "' + $taskRoot + '\..\sealed-lock\sealed_lock.cpp" "' + $taskRoot + '\..\soul-sidebar\soul_sidebar.cpp" "' + $taskRoot + '\..\custom-option-cost\custom_option_cost.cpp" "' + $taskRoot + '\..\monster-gauge\monster_gauge.cpp" "' + $taskRoot + '\..\monster-level\monster_level.cpp" "' + $taskRoot + '\..\apc-balance\apc_balance.cpp" "' + $taskRoot + '\..\skill-variation-access\skill_variation_access.cpp" "' + $taskRoot + '\..\awakening-access\awakening_access.cpp" "' + $taskRoot + '\..\equipment-access\equipment_access.cpp" "' + $taskRoot + '\..\quest-level\quest_level.cpp" "' + $taskRoot + '\..\cashshop\cashshop.cpp" "' + $taskRoot + '\..\gbf-damagefont\gbf_damagefont.cpp" "' + $taskRoot + '\..\gbf-damagefont\element_bridge.cpp" buffer.obj hook.obj trampoline.obj hde64.obj /link /OUT:DNFUI.dll')
$taskCommands.Add('if not "%errorlevel%"=="0" exit /b %errorlevel%')
$taskCommandFile = Join-Path $taskBuild 'build.cmd'
[IO.File]::WriteAllLines($taskCommandFile, $taskCommands, [Text.UTF8Encoding]::new($false))
Push-Location $taskBuild
try {
    & cmd.exe /d /c $taskCommandFile
    if ($LASTEXITCODE -ne 0) { throw 'Tooltip90 build failed.' }
    Write-Output 'Tooltip90 build succeeded. No client launch or deployment.'
} finally { Pop-Location }
