@echo off
rem Build and deploy the Flutter 115US login UI, local GM, and Go LAN core.
setlocal EnableExtensions

set "HERE=%~dp0"
for %%I in ("%~dp0..\..") do set "PACKAGE=%%~fI"
if not "%~2"=="" for %%I in ("%~2") do set "PACKAGE=%%~fI"
set "SERVER=%PACKAGE%\Server"
set "OUTPUT=%PACKAGE%\DNF_Start.exe"
if not "%~1"=="" for %%I in ("%~1") do set "OUTPUT=%%~fI"
set "UI_TARGET=%PACKAGE%\DNF_Start_UI"
set "BUILD_DIR=%DNF_BUILD_DIR%"
if not defined BUILD_DIR set "BUILD_DIR=%HERE%..\..\..\..\tests\115us-purplemagic-port"
for %%I in ("%BUILD_DIR%") do set "BUILD_DIR=%%~fI"
set "STAGED_CORE=%BUILD_DIR%\DNF_Start.exe"
set "FLUTTER_BUILD=%HERE%flutter\build"
set "GM_BACKEND=%BUILD_DIR%\gmtool-backend.exe"
set "GATEWAY=%SERVER%\server\work\dfo-lan\bin\wireprobe-pvf.exe"
set "FLUTTER=%HERE%..\..\..\..\tests\tools\flutter\bin\flutter.bat"
for %%I in ("%FLUTTER%") do set "FLUTTER=%%~fI"

if not exist "%BUILD_DIR%" mkdir "%BUILD_DIR%"
if not exist "%SERVER%\server\work\dfo-lan\go.mod" (
  echo [ERROR] service source not found: %SERVER%\server\work\dfo-lan
  exit /b 10
)
if not exist "%GATEWAY%" (
  echo [ERROR] local gateway binary not found: %GATEWAY%
  exit /b 11
)
if not exist "%FLUTTER%" (
  echo [ERROR] Flutter SDK not found: %FLUTTER%
  exit /b 12
)
if not exist "%PACKAGE%\DFO.exe" (
  echo [ERROR] client executable not found: %PACKAGE%\DFO.exe
  exit /b 13
)
if not exist "%PACKAGE%\Script.pvf" (
  echo [ERROR] client PVF not found: %PACKAGE%\Script.pvf
  exit /b 14
)

rem Flutter's Windows generator requires CMake; this Build Tools installation
rem keeps CMake on PATH and has a malformed 64-bit Windows SDK registry value.
rem Pass verified local SDK/toolset paths to this build process only.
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

set "GOEXE=%SERVER%\tools\go\bin\go.exe"
if not exist "%GOEXE%" (
  set "GOEXE="
  for /f "delims=" %%I in ('where go 2^>nul') do if not defined GOEXE set "GOEXE=%%I"
)
if not defined GOEXE (
  echo [ERROR] Go toolchain not found.
  exit /b 15
)

rem Flutter desktop bundle. The visible app launches the colocated DNF_Start.exe
rem core through inherited stdio; host elevation is handled before the UI opens.
pushd "%HERE%flutter"
call "%FLUTTER%" pub get --offline
if errorlevel 1 (
  popd
  echo [ERROR] Flutter dependencies are not available in the local cache.
  exit /b 16
)
call "%FLUTTER%" build windows --release --no-pub
set "BUILD_EXIT=%ERRORLEVEL%"
popd
if not "%BUILD_EXIT%"=="0" (
  echo [ERROR] Flutter Windows build failed.
  exit /b %BUILD_EXIT%
)
set "UI_BUNDLE=%FLUTTER_BUILD%\windows\x64\runner\Release"
if not exist "%UI_BUNDLE%\DNF_Start_UI.exe" (
  echo [ERROR] Flutter output missing: %UI_BUNDLE%\DNF_Start_UI.exe
  exit /b 17
)

rem Build the local-edition GM backend from the checked-out server source.
set "GOFLAGS=-mod=readonly"
set "GOPROXY=off"
set "GOTOOLCHAIN=local"
set "CGO_ENABLED=0"
pushd "%SERVER%\server\work\dfo-lan"
"%GOEXE%" build -trimpath -buildvcs=false -ldflags "-s -w -X main.defaultEdition=local" -o "%GM_BACKEND%" .\cmd\gmtool
set "BUILD_EXIT=%ERRORLEVEL%"
popd
if not "%BUILD_EXIT%"=="0" (
  echo [ERROR] GM backend build failed.
  exit /b %BUILD_EXIT%
)
rem GM is no longer a standalone program. The local Go backend is hosted by the launcher core.

rem Refresh the Go launcher icon resource and compile the hidden LAN core.
if not exist "%PACKAGE%\DFO.ico" (
  echo [ERROR] client icon not found: %PACKAGE%\DFO.ico
  exit /b 19
)
copy /Y "%PACKAGE%\DFO.ico" "%HERE%DFO.ico" >nul || exit /b 20
set "KITS="
set "PF86=%ProgramFiles(x86)%"
set "PF64=%ProgramFiles%"
if defined WindowsSdkDir if exist "%WindowsSdkDir%bin" set "KITS=%WindowsSdkDir%bin"
if not defined KITS if exist "%PF86%\Windows Kits\10\bin" set "KITS=%PF86%\Windows Kits\10\bin"
if not defined KITS if exist "%PF64%\Windows Kits\10\bin" set "KITS=%PF64%\Windows Kits\10\bin"
set "RCEXE="
if defined KITS for /f "delims=" %%V in ('dir /b /ad /o-n "%KITS%" 2^>nul') do (
  if not defined RCEXE if exist "%KITS%\%%V\x64\rc.exe" set "RCEXE=%KITS%\%%V\x64\rc.exe"
)
if not defined RCEXE (
  echo [ERROR] Windows SDK rc.exe not found under "%KITS%".
  exit /b 21
)
set "CVTRES=%SystemRoot%\Microsoft.NET\Framework64\v4.0.30319\cvtres.exe"
if not exist "%CVTRES%" (
  echo [ERROR] cvtres.exe not found: %CVTRES%
  exit /b 22
)
set "PYEXE=%SERVER%\tools\python\python.exe"
if not exist "%PYEXE%" (
  set "PYEXE="
  for /f "delims=" %%I in ('where python 2^>nul') do if not defined PYEXE set "PYEXE=%%I"
)
if not defined PYEXE (
  echo [ERROR] Python is needed to embed the Windows icon resource.
  exit /b 23
)
pushd "%HERE%"
"%RCEXE%" /nologo /fo "%BUILD_DIR%\icon.res" "%HERE%icon.rc"
if errorlevel 1 (
  popd
  echo [ERROR] rc.exe failed.
  exit /b 24
)
"%CVTRES%" /nologo /machine:amd64 /out:"%HERE%rsrc.syso" "%BUILD_DIR%\icon.res"
if errorlevel 1 (
  popd
  echo [ERROR] cvtres failed.
  exit /b 25
)
"%PYEXE%" "%HERE%fix_rsrc_syso.py" "%HERE%rsrc.syso"
if errorlevel 1 (
  popd
  echo [ERROR] Go icon resource fixup failed.
  exit /b 26
)
"%GOEXE%" build -trimpath -buildvcs=false -ldflags "-H windowsgui -s -w" -o "%STAGED_CORE%" .
set "BUILD_EXIT=%ERRORLEVEL%"
popd
if not "%BUILD_EXIT%"=="0" (
  echo [ERROR] LAN core build failed.
  exit /b %BUILD_EXIT%
)

rem Deploy only after every source component has built successfully.
if not exist "%UI_TARGET%" mkdir "%UI_TARGET%"
robocopy "%UI_BUNDLE%" "%UI_TARGET%" /E /COPY:DAT /R:2 /W:1 /NFL /NDL /NJH /NJS /NP
if errorlevel 8 (
  echo [ERROR] Flutter bundle deployment failed.
  exit /b 27
)
if exist "%UI_TARGET%\GM_Tool.exe" move /Y "%UI_TARGET%\GM_Tool.exe" "%BUILD_DIR%\GM_Tool.retired.exe" >nul
copy /Y "%GM_BACKEND%" "%UI_TARGET%\gmtool-backend.exe" >nul 2>nul
if errorlevel 1 (
  rem 旧后台仍占用主文件名时写替身；核心优先启动 .next，退出时再收掉旧进程。
  copy /Y "%GM_BACKEND%" "%UI_TARGET%\gmtool-backend.next.exe" >nul || exit /b 28
) else (
  if exist "%UI_TARGET%\gmtool-backend.next.exe" del /F /Q "%UI_TARGET%\gmtool-backend.next.exe" >nul 2>nul
)
copy /Y "%STAGED_CORE%" "%OUTPUT%" >nul || exit /b 29

echo.
echo UI:     %UI_TARGET%\DNF_Start_UI.exe
echo GM:     in-app page, backend %UI_TARGET%\gmtool-backend.exe
echo Core:   %OUTPUT%
exit /b 0
