param([Parameter(Mandatory=$true)][string]$OutputDir)
$ErrorActionPreference='Stop'
$taskOut=[IO.Path]::GetFullPath($OutputDir)
$taskPatch=Split-Path $PSScriptRoot -Parent
$taskFixture=Join-Path $taskOut 'fixtures'
New-Item -ItemType Directory -Path $taskFixture -Force | Out-Null
$taskVcvars='D:\Program Files (x86)\Microsoft Visual Studio\2022\BuildTools\VC\Auxiliary\Build\vcvars64.bat'
$taskCommands=@('@echo off',('call "'+$taskVcvars+'" >nul'),'if errorlevel 1 exit /b 1',
    ('cl /nologo /utf-8 /O2 /MT /W4 "'+$PSScriptRoot+'\tests\chain-test.cpp" /Fe:chain-test.exe'),
    'if errorlevel 1 exit /b 1',
    ('cl /nologo /utf-8 /O2 /MT /W4 /LD "'+$PSScriptRoot+'\tests\plugin-fixture.c" /Fe:ChineseInputProbe.dll'),
    'if errorlevel 1 exit /b 1',
    ('cl /nologo /utf-8 /O2 /MT /W4 "'+$taskPatch+'\chinese-input\src\iat-test.c" /Fe:iat-test.exe /link user32.lib imm32.lib'),
    'if errorlevel 1 exit /b 1','iat-test.exe','exit /b %ERRORLEVEL%')
$taskCmd=Join-Path $taskFixture 'build-tests.cmd'
$taskCommands | Set-Content -LiteralPath $taskCmd -Encoding ASCII
Push-Location $taskFixture
try { & cmd.exe /d /c $taskCmd; if($LASTEXITCODE -ne 0){throw 'Fixture build or named-IAT test failed'} }finally{Pop-Location}
$taskBase=@{schema=1;hostEnabled=$false;recurse=$false;autoDiscover=$false;plugins=@(@{name='中文输入支持';path='ChineseInputProbe.dll';enabled=$false;entrypoint=$true})}
$taskCases=@(
    @{name='all-off';host=0;plugin=0;json=($taskBase|ConvertTo-Json -Depth 6 -Compress)},
    @{name='missing';host=0;plugin=0;json=$null},
    @{name='invalid';host=0;plugin=0;json='{broken'},
    @{name='truncated';host=0;plugin=0;json='{"schema":1,"hostEnabled":true'},
    @{name='wrong-type';host=0;plugin=0;json='{"schema":1,"hostEnabled":"true","recurse":false,"autoDiscover":false,"plugins":[]}'},
    @{name='duplicate';host=0;plugin=0;json='{"schema":1,"hostEnabled":false,"hostEnabled":true,"recurse":false,"autoDiscover":false,"plugins":[]}'},
    @{name='autodiscovery';host=0;plugin=0;json='{"schema":1,"hostEnabled":true,"recurse":false,"autoDiscover":true,"plugins":[]}'},
    @{name='recursion';host=0;plugin=0;json='{"schema":1,"hostEnabled":true,"recurse":true,"autoDiscover":false,"plugins":[]}'},
    @{name='unlisted';host=0;plugin=0;json='{"schema":1,"hostEnabled":true,"recurse":false,"autoDiscover":false,"plugins":[{"name":"other","path":"Unlisted.dll","enabled":true,"entrypoint":true}]}'},
    @{name='empty';host=0;plugin=0;json='{"schema":1,"hostEnabled":true,"recurse":false,"autoDiscover":false,"plugins":[]}'},
    @{name='missing-plugin';host=0;plugin=0;json='{"schema":1,"hostEnabled":true,"recurse":false,"autoDiscover":false}'},
    @{name='wrong-name';host=0;plugin=0;json='{"schema":1,"hostEnabled":true,"recurse":false,"autoDiscover":false,"plugins":[{"name":"other","path":"ChineseInputProbe.dll","enabled":true,"entrypoint":true}]}'},
    @{name='missing-name';host=0;plugin=0;json='{"schema":1,"hostEnabled":true,"recurse":false,"autoDiscover":false,"plugins":[{"path":"ChineseInputProbe.dll","enabled":true,"entrypoint":true}]}'},
    @{name='missing-enabled';host=0;plugin=0;json='{"schema":1,"hostEnabled":true,"recurse":false,"autoDiscover":false,"plugins":[{"name":"中文输入支持","path":"ChineseInputProbe.dll","entrypoint":true}]}'},
    @{name='multiple-plugins';host=0;plugin=0;json='{"schema":1,"hostEnabled":true,"recurse":false,"autoDiscover":false,"plugins":[{"name":"中文输入支持","path":"ChineseInputProbe.dll","enabled":true,"entrypoint":true},{"name":"中文输入支持","path":"ChineseInputProbe.dll","enabled":false,"entrypoint":true}]}'}
)
$taskBase.hostEnabled=$true
$taskCases+=@{name='host-only';host=1;plugin=0;json=($taskBase|ConvertTo-Json -Depth 6 -Compress)}
$taskBase.plugins[0].enabled=$true
$taskCases+=@{name='enabled';host=1;plugin=1;json=($taskBase|ConvertTo-Json -Depth 6 -Compress)}
$taskCases+=@{name='escaped-name';host=1;plugin=1;json='{"schema":1,"hostEnabled":true,"recurse":false,"autoDiscover":false,"plugins":[{"name":"\u4e2d\u6587\u8f93\u5165\u652f\u6301","path":"ChineseInputProbe.dll","enabled":true,"entrypoint":true}]}'}
$taskBase.hostEnabled=$false
$taskCases+=@{name='host-off-plugin-on';host=0;plugin=0;json=($taskBase|ConvertTo-Json -Depth 6 -Compress)}
$taskResults=@()
foreach($taskCase in $taskCases){
    $taskCaseDir=Join-Path $taskOut ('cases/'+$taskCase.name)
    $taskPlugins=Join-Path $taskCaseDir '.115us-mods'
    New-Item -ItemType Directory -Path (Join-Path $taskPlugins 'nested') -Force | Out-Null
    Copy-Item -LiteralPath (Join-Path $taskOut 'logger/DNFLog.dll') -Destination $taskCaseDir
    Copy-Item -LiteralPath (Join-Path $taskOut 'logger/DNFLua.dll') -Destination $taskCaseDir
    Copy-Item -LiteralPath (Join-Path $taskOut 'host/ChineseLocalization.dll') -Destination $taskCaseDir
    Copy-Item -LiteralPath (Join-Path $taskFixture 'ChineseInputProbe.dll') -Destination $taskPlugins
    Copy-Item -LiteralPath (Join-Path $taskFixture 'ChineseInputProbe.dll') -Destination (Join-Path $taskPlugins 'Unlisted.dll')
    Copy-Item -LiteralPath (Join-Path $taskFixture 'ChineseInputProbe.dll') -Destination (Join-Path $taskPlugins 'nested/Recursive.dll')
    if($null -ne $taskCase.json){[IO.File]::WriteAllText((Join-Path $taskPlugins 'plugins.json'),$taskCase.json,[Text.UTF8Encoding]::new($false))}
    $taskOutput=& (Join-Path $taskFixture 'chain-test.exe') (Join-Path $taskCaseDir 'DNFLog.dll') $taskCase.host $taskCase.plugin 2>&1
    $taskCode=$LASTEXITCODE
    $taskResults+=@{case=$taskCase.name;exit=$taskCode;output=($taskOutput -join "`n")}
    Write-Output ($taskCase.name+': '+($taskOutput -join ' '))
    if($taskCode -ne 0){throw ('Chain fixture failed '+$taskCase.name+' exit='+$taskCode)}
}
$taskResults|ConvertTo-Json -Depth 4|Set-Content -LiteralPath (Join-Path $taskOut 'chain-tests.json') -Encoding UTF8
