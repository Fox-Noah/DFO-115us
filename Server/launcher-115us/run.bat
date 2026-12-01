@echo off
rem Development runner for the 115US Flutter launcher.
rem Starts Flutter in debug mode and auto hot-reloads when lib/assets change.
rem This script does NOT build or deploy the release launcher.
setlocal EnableExtensions
chcp 65001 >nul

set "HERE=%~dp0"
set "FLUTTER=%HERE%..\..\..\..\tests\tools\flutter\bin\flutter.bat"
for %%I in ("%FLUTTER%") do set "FLUTTER=%%~fI"
if not exist "%FLUTTER%" (
  echo [ERROR] Flutter SDK not found: %FLUTTER%
  exit /b 12
)

rem Flutter's Windows runner needs these local CMake / Windows SDK hints.
set "CMAKE_EXE="
for /f "delims=" %%I in ('where cmake 2^>nul') do if not defined CMAKE_EXE set "CMAKE_EXE=%%I"
if defined CMAKE_EXE set "FLUTTER_CMAKE_PATH=%CMAKE_EXE%"
set "WINSDKROOT=%ProgramFiles(x86)%\Windows Kits\10\"
if not exist "%WINSDKROOT%Include" set "WINSDKROOT=%ProgramFiles%\Windows Kits\10\"
set "SDK_VERSION="
for /f "delims=" %%I in ('dir /b /ad /o-n "%WINSDKROOT%Include" 2^>nul') do if not defined SDK_VERSION set "SDK_VERSION=%%I"
if not defined SDK_VERSION (
  echo [ERROR] Windows 10 SDK headers not found under "%WINSDKROOT%Include".
  exit /b 30
)
set "DisableRegistryUse=true"
set "WindowsSdkDir_10="
set "WindowsSdkDir=%WINSDKROOT%"
set "UniversalCRTSdkDir_10=%WINSDKROOT%"
set "WindowsTargetPlatformVersion=%SDK_VERSION%"
set "TargetPlatformSdkRootOverride=%WINSDKROOT%"
set "TargetPlatformDisplayName=Windows %SDK_VERSION%"
set "VSWHERE=%ProgramFiles(x86)%\Microsoft Visual Studio\Installer\vswhere.exe"
set "VS_INSTALL="
if exist "%VSWHERE%" for /f "usebackq delims=" %%I in (`"%VSWHERE%" -latest -products * -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath`) do if not defined VS_INSTALL set "VS_INSTALL=%%I"
if not defined VS_INSTALL set "VS_INSTALL=%ProgramFiles(x86)%\Microsoft Visual Studio\2022\BuildTools"
set "VCTOOLS_VERSION="
for /f "usebackq delims=" %%I in ("%VS_INSTALL%\VC\Auxiliary\Build\Microsoft.VCToolsVersion.v143.default.txt") do if not defined VCTOOLS_VERSION set "VCTOOLS_VERSION=%%I"
if not defined VCTOOLS_VERSION for /f "usebackq delims=" %%I in ("%VS_INSTALL%\VC\Auxiliary\Build\Microsoft.VCToolsVersion.default.txt") do if not defined VCTOOLS_VERSION set "VCTOOLS_VERSION=%%I"
if not defined VCTOOLS_VERSION (
  echo [ERROR] MSVC toolset version not found under "%VS_INSTALL%\VC\Auxiliary\Build".
  exit /b 31
)
set "VSInstallDir=%VS_INSTALL%\"
set "VCInstallDir_170=%VS_INSTALL%\VC\"
set "VCToolsVersion=%VCTOOLS_VERSION%"
set "VCToolsInstallDir_170=%VS_INSTALL%\VC\Tools\MSVC\%VCTOOLS_VERSION%\"

pushd "%HERE%flutter"
call "%FLUTTER%" pub get --offline
set "PUB_EXIT=%ERRORLEVEL%"
popd
if not "%PUB_EXIT%"=="0" (
  echo [ERROR] Flutter dependencies are not available in the local cache.
  exit /b 16
)

echo [hot-reload] Press r to hot reload, R to hot restart, q to quit.
pushd "%HERE%flutter"
call "%FLUTTER%" run -d windows --debug --no-pub --hot
set "RUN_EXIT=%ERRORLEVEL%"
popd
exit /b %RUN_EXIT%
