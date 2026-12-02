param([string]$OutputDir)
$ErrorActionPreference='Stop'
$taskRoot=$PSScriptRoot
$taskBuild=if($OutputDir){[IO.Path]::GetFullPath($OutputDir)}else{Join-Path $taskRoot 'build'}
New-Item -ItemType Directory -Path $taskBuild -Force | Out-Null
$taskVcvars='D:\Program Files (x86)\Microsoft Visual Studio\2022\BuildTools\VC\Auxiliary\Build\vcvars64.bat'
if (-not (Test-Path -LiteralPath $taskVcvars)) {
    $vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
    $taskVcvars = & $vswhere -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -find 'VC\Auxiliary\Build\vcvars64.bat' | Select-Object -First 1
    if (-not $taskVcvars) { throw 'Visual Studio C++ build tools not found' }
}
$taskCommands=@(
    '@echo off',
    ('call "'+$taskVcvars+'" >nul'),
    'if errorlevel 1 exit /b 1',
    ('cl /nologo /utf-8 /O2 /MT /EHsc /W4 /LD "'+$taskRoot+'\CrashLogger115.cpp" /link /DEF:"'+$taskRoot+'\DNFLog.def" /OUT:DNFLog.dll'),
    'if errorlevel 1 exit /b 1',
    ('cl /nologo /utf-8 /O2 /MT /W4 /LD "'+$taskRoot+'\forward-stub.cpp" /link /OUT:DNFLua.dll'),
    'if errorlevel 1 exit /b 1',
    ('cl /nologo /utf-8 /O2 /MT /W4 "'+$taskRoot+'\diagnostic-test.cpp" /link /OUT:diagnostic-test.exe'),
    'if errorlevel 1 exit /b 1',
    ('diagnostic-test.exe "'+$taskBuild+'\DNFLog.dll" "'+$taskBuild+'\synthetic.jsonl"'),
    'if errorlevel 1 exit /b 1',
    ('diagnostic-test.exe "'+$taskBuild+'\DNFLog.dll" "'+$taskBuild+'\low-stack.jsonl" --low-stack'),
    'if errorlevel 1 exit /b 1'
)
$taskCommandFile=Join-Path $taskBuild 'build.cmd'
$taskCommands | Set-Content -LiteralPath $taskCommandFile -Encoding UTF8
Push-Location $taskBuild
try { & cmd.exe /d /c $taskCommandFile; if($LASTEXITCODE -ne 0){throw 'Diagnostic build/test failed'} } finally { Pop-Location }
