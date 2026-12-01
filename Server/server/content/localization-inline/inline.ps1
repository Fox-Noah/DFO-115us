param(
    [switch]$Apply,
    [string]$ReportDirectory,
    [string]$NormalizePaths
)
$ErrorActionPreference='Stop'
if ($Apply) {
    throw 'Historical direct-PVF application is retired. Edit script/ and package an explicit changed-paths list with pvf-sync.'
}
$projectRoot=(Resolve-Path (Join-Path $PSScriptRoot '../../../..')).Path
$dnfRoot=Split-Path $projectRoot -Parent
$cli=Join-Path $dnfRoot 'pvfUtility/cli/Pvf110.Cli/bin/Release/net10.0/Pvf110.Cli.dll'
if (-not $ReportDirectory) {
    $relative=if ($NormalizePaths) {'任务区/普通装备追加定制词条探查/文字排版与游戏文案整治/newlines'} else {'任务区/普通装备追加定制词条探查/本地化文字内联'}
    $ReportDirectory=Join-Path $projectRoot $relative
}
New-Item -ItemType Directory -Path $ReportDirectory -Force | Out-Null
$env:PVF_PATH=Join-Path $projectRoot 'Script.pvf'
$env:PVF_SKDAT=Join-Path $projectRoot 'sk.dat'
$env:PVF_CLIENT_EXE=Join-Path $projectRoot 'DFO.exe'
$arguments=@($cli,'inline-all-localized',(Join-Path $projectRoot 'script'),$ReportDirectory)
if ($NormalizePaths) { $arguments+=@('--normalize-inlined','--paths',(Resolve-Path -LiteralPath $NormalizePaths).Path) }
& dotnet @arguments
if ($LASTEXITCODE -ne 0) { throw "PVF localization operation failed ($LASTEXITCODE). Inspect the report directory." }
