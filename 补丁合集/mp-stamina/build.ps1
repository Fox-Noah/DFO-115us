param()
$ErrorActionPreference = 'Stop'
$taskBuild = Join-Path $PSScriptRoot 'dist'
$taskVcvars = 'D:\Program Files (x86)\Microsoft Visual Studio\2022\BuildTools\VC\Auxiliary\Build\vcvars64.bat'
New-Item -ItemType Directory -Path $taskBuild -Force | Out-Null
$taskCommands = @(
    '@echo off',
    ('call "' + $taskVcvars + '" >nul'),
    'if not "%errorlevel%"=="0" exit /b %errorlevel%',
    ('cl /nologo /utf-8 /std:c++17 /EHsc /O2 /MT /W4 /WX "' + (Join-Path $PSScriptRoot 'fixture.cpp') + '" /link /OUT:mp-stamina-fixture.exe'),
    'if not "%errorlevel%"=="0" exit /b %errorlevel%',
    'mp-stamina-fixture.exe',
    'exit /b %errorlevel%'
)
$taskCommand = Join-Path $taskBuild 'build-fixture.cmd'
[IO.File]::WriteAllLines($taskCommand, $taskCommands, [Text.ASCIIEncoding]::new())
Push-Location $taskBuild
try {
    & cmd.exe /d /c $taskCommand
    if ($LASTEXITCODE -ne 0) { throw 'MP stamina synthetic wrapper fixture failed.' }
} finally { Pop-Location }
