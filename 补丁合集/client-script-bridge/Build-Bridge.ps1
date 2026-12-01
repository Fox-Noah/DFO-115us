param([string]$OutputDirectory)
$ErrorActionPreference='Stop'
$root=$PSScriptRoot
$vcvars='D:\Program Files (x86)\Microsoft Visual Studio\2022\BuildTools\VC\Auxiliary\Build\vcvars64.bat'
if (-not (Test-Path -LiteralPath $vcvars)) {
    $vcvars=Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\2022\BuildTools\VC\Auxiliary\Build\vcvars64.bat'
}
if (-not (Test-Path -LiteralPath $vcvars)) { throw 'MSVC vcvars64.bat not found' }
$out=if($OutputDirectory){[IO.Path]::GetFullPath($OutputDirectory)}else{Join-Path $root 'dist'}
New-Item -ItemType Directory -Path $out -Force | Out-Null
$lua=Get-ChildItem -LiteralPath (Join-Path $root 'vendor/lua-5.1.5/src') -Filter '*.c' | Where-Object {$_.Name -notin @('lua.c','luac.c','print.c')}
$hook=@('buffer.c','hook.c','trampoline.c','hde/hde64.c') | ForEach-Object {Join-Path $root "vendor/minhook-1.3.4/src/$_"}
$quoted=($lua.FullName+$hook | ForEach-Object {'"'+$_+'"'}) -join ' '
$objects=($lua.FullName+$hook | ForEach-Object {'"'+[IO.Path]::GetFileNameWithoutExtension($_)+'.obj"'}) -join ' '
$commands=@(
    '@echo off',
    'chcp 65001 >nul',
    ('call "'+$vcvars+'" >nul'),
    'if errorlevel 1 exit /b 1',
    ('cl /nologo /O2 /MT /TC /D_CRT_SECURE_NO_WARNINGS /I"'+$root+'\vendor\lua-5.1.5\src" /I"'+$root+'\vendor\minhook-1.3.4\include" /c '+$quoted),
    'if errorlevel 1 exit /b 1',
    ('cl /nologo /utf-8 /O2 /MT /EHsc /std:c++17 /I"'+$root+'\vendor\lua-5.1.5\src" /I"'+$root+'\vendor\minhook-1.3.4\include" /LD "'+$root+'\bridge.cpp" '+$objects+' /link /OUT:DNFLua.dll'),
    'if errorlevel 1 exit /b 1'
)
$build=Join-Path $out 'build.cmd'
[IO.File]::WriteAllText($build, (($commands -join "`r`n") + "`r`n"), (New-Object Text.UTF8Encoding($false)))
Push-Location $out
try { & cmd.exe /d /c $build; if($LASTEXITCODE -ne 0){throw 'Bridge build failed'} } finally {Pop-Location}
Write-Output "DNFLua build succeeded. No tests or client launch."
