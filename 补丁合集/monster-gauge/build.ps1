param()
$ErrorActionPreference = 'Stop'
$taskBuild = Join-Path $PSScriptRoot 'dist'
$taskVcvars = 'D:\Program Files (x86)\Microsoft Visual Studio\2022\BuildTools\VC\Auxiliary\Build\vcvars64.bat'
New-Item -ItemType Directory -Path $taskBuild -Force | Out-Null
$taskCommands = [System.Collections.Generic.List[string]]::new()
$taskCommands.Add('@echo off')
$taskCommands.Add('call "' + $taskVcvars + '" >nul')
$taskCommands.Add('if not "%errorlevel%"=="0" exit /b %errorlevel%')
foreach ($taskFixture in @('runtime_fixture', 'table_fixture')) {
    $taskCommands.Add('cl /nologo /utf-8 /std:c++17 /EHsc /O2 /MT /W4 /WX "' + $PSScriptRoot + '\tests\' + $taskFixture + '.cpp" /link /OUT:' + $taskFixture + '.exe')
    $taskCommands.Add('if not "%errorlevel%"=="0" exit /b %errorlevel%')
    $taskCommands.Add($taskFixture + '.exe')
    $taskCommands.Add('if not "%errorlevel%"=="0" exit /b %errorlevel%')
}
$taskMinHook = Join-Path $PSScriptRoot '../client-script-bridge/vendor/minhook-1.3.4'
$taskCommands.Add('cl /nologo /O2 /MT /W4 /c "' + $taskMinHook + '\src\buffer.c" "' + $taskMinHook + '\src\hook.c" "' + $taskMinHook + '\src\trampoline.c" "' + $taskMinHook + '\src\hde\hde64.c"')
$taskCommands.Add('if not "%errorlevel%"=="0" exit /b %errorlevel%')
$taskCommands.Add('cl /nologo /utf-8 /std:c++17 /EHsc /O2 /MT /W4 /WX /I"' + $taskMinHook + '\include" "' + $PSScriptRoot + '\tests\native_fixture.cpp" buffer.obj hook.obj trampoline.obj hde64.obj /link /OUT:native_fixture.exe')
$taskCommands.Add('if not "%errorlevel%"=="0" exit /b %errorlevel%')
$taskCommands.Add('native_fixture.exe')
$taskCommands.Add('exit /b %errorlevel%')
$taskCommand = Join-Path $taskBuild 'fixtures.cmd'
[IO.File]::WriteAllLines($taskCommand, $taskCommands, [Text.ASCIIEncoding]::new())
Push-Location $taskBuild
try {
    & cmd.exe /d /c $taskCommand
    if ($LASTEXITCODE -ne 0) { throw 'Monster gauge fixture failed.' }
} finally { Pop-Location }
