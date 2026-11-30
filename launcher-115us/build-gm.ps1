param(
  [Parameter(Mandatory=$true)][string]$Backend,
  [Parameter(Mandatory=$true)][string]$Server,
  [string]$OutDir=''
)

$ErrorActionPreference='Stop'
if(-not $OutDir){$OutDir=Join-Path $PSScriptRoot 'build'}
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

function Get-Sha256Lower([string]$path){
  $stream=[IO.File]::OpenRead($path)
  $sha=[Security.Cryptography.SHA256]::Create()
  try{return ([BitConverter]::ToString($sha.ComputeHash($stream))).Replace('-','').ToLowerInvariant()}
  finally{$sha.Dispose();$stream.Dispose()}
}

$src=Join-Path $PSScriptRoot 'gmtool-src'
$launcher=Join-Path $src 'launcher'
$gm=Join-Path $src 'gm'
$compiler=Join-Path $env:SystemRoot 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
if(-not (Test-Path -LiteralPath $compiler -PathType Leaf)){throw "C# compiler not found: $compiler"}
foreach($path in @($Backend,$Server,(Join-Path $launcher 'DFO.ico'),(Join-Path $launcher 'app.manifest'))){
  if(-not (Test-Path -LiteralPath $path -PathType Leaf)){throw "Required build input missing: $path"}
}

$backendHash=Get-Sha256Lower $Backend
$serverHash=Get-Sha256Lower $Server
$generated=Join-Path $OutDir 'GMGeneratedRelease.cs'
$code=@"
using System.Reflection;
[assembly: AssemblyTitle("115US GM 工具")]
[assembly: AssemblyVersion("1.0.0.0")]
[assembly: AssemblyFileVersion("1.0.0.0")]
namespace Local115US { public static class ReleaseBuild {
 public const string ID="115US-GM-local-1";
 public const string ServerHash="$serverHash";
 public const string GMHash="$backendHash";
} }
"@
[IO.File]::WriteAllText($generated,$code,[Text.UTF8Encoding]::new($false))

$output=Join-Path $OutDir 'GM_Tool.exe'
# Entry = standalone GM workbench only, with DPI-aware WinForms layout.
$cscArguments=@('/nologo','/target:winexe','/main:Local115US.GMToolEntry','/platform:x64','/optimize+','/utf8output',('/out:'+$output),('/win32icon:'+(Join-Path $launcher 'DFO.ico')),('/win32manifest:'+(Join-Path $launcher 'app.manifest')),('/resource:'+(Join-Path $launcher 'Shell.xaml')+',Shell.xaml'),('/resource:'+(Join-Path $launcher 'hero.jpg')+',hero.jpg'),('/resource:'+(Join-Path $launcher 'DFO.ico')+',app.ico'),('/resource:'+$Backend+',backend.exe'))
$framework=Join-Path $env:SystemRoot 'Microsoft.NET\Framework64\v4.0.30319'
foreach($reference in @('System.dll','System.Core.dll','System.Drawing.dll','System.Security.dll','System.Web.Extensions.dll','System.Windows.Forms.dll','System.Xaml.dll','WPF\WindowsBase.dll','WPF\PresentationCore.dll','WPF\PresentationFramework.dll','WPF\WindowsFormsIntegration.dll')){
  $cscArguments+='/reference:'+(Join-Path $framework $reference)
}
$cscArguments+=$generated
foreach($sourceDir in @($launcher,$gm)){
  foreach($source in Get-ChildItem -LiteralPath $sourceDir -Filter '*.cs' -File){
    $cscArguments+=$source.FullName
  }
}
$cscArguments+=(Join-Path $src 'GMToolEntry.cs')

# Use a response file to avoid PowerShell 5.1 native argument concatenation issues.
$responsePath=Join-Path $OutDir 'gm-compile.rsp'
$responseLines=New-Object System.Collections.Generic.List[string]
foreach($arg in $cscArguments){
  if($arg -match '\s'){$responseLines.Add('"' + ($arg -replace '"','\"') + '"')} else {$responseLines.Add($arg)}
}
[IO.File]::WriteAllLines($responsePath,$responseLines.ToArray(),[Text.UTF8Encoding]::new($false))
& $compiler ('@' + $responsePath)
if($LASTEXITCODE -ne 0){throw 'GM tool compilation failed'}
$resultHash=Get-Sha256Lower $output
$jsonPath=$output.Replace('\','\\').Replace('"','\"')
$resultJson='{"Algorithm":"SHA256","Hash":"'+$resultHash+'","Path":"'+$jsonPath+'"}'
[IO.File]::WriteAllText((Join-Path $OutDir 'gm-build-result.json'),$resultJson,[Text.UTF8Encoding]::new($false))
Write-Output $output
