@echo off
rem Build DNF_Start.exe (Windows GUI, single file, DFO.ico embedded).
rem
rem Toolchain: the package's own portable Go (<server>\tools\go) if present,
rem otherwise whichever Go is on PATH. The program is standard library only,
rem so GOPROXY is switched off and nothing is downloaded.
rem
rem Icon: the resource is compiled into rsrc.syso, which the Go linker picks up
rem because it sits next to the package sources. DFO.ico is refreshed from
rem <client root>\DFO.ico on every build so the icon can never drift.
rem
rem Layout: <client root>\upstream-reference\launcher-115us (two levels below root).
rem Optional arguments: output EXE, package root (for isolated candidate builds).
setlocal EnableExtensions

set "HERE=%~dp0"
for %%I in ("%~dp0..\..") do set "PACKAGE=%%~fI"
if not "%~2"=="" for %%I in ("%~2") do set "PACKAGE=%%~fI"
set "SERVER=%PACKAGE%\Server"
set "OUTPUT=%PACKAGE%\DNF_Start.exe"
if not "%~1"=="" for %%I in ("%~1") do set "OUTPUT=%%~fI"

rem --- Go: portable toolchain first, then PATH -------------------------------
set "GOEXE=%SERVER%\tools\go\bin\go.exe"
if not exist "%GOEXE%" (
  set "GOEXE="
  for /f "delims=" %%I in ('where go 2^>nul') do if not defined GOEXE set "GOEXE=%%I"
)
if not defined GOEXE (
  echo [ERROR] Go toolchain not found: %SERVER%\tools\go\bin\go.exe and none on PATH.
  exit /b 10
)

rem --- Windows SDK resource compiler ----------------------------------------
rem Toolchain locations come from the environment, never from a hard-coded
rem drive letter: WindowsSdkDir when the SDK set it up, otherwise the standard
rem program-files locations.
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
  echo         Install the Windows SDK, or embed the icon with another tool.
  exit /b 11
)

set "CVTRES="
if exist "%SystemRoot%\Microsoft.NET\Framework64\v4.0.30319\cvtres.exe" set "CVTRES=%SystemRoot%\Microsoft.NET\Framework64\v4.0.30319\cvtres.exe"
if not defined CVTRES (
  echo [ERROR] cvtres.exe not found under .NET Framework64.
  exit /b 12
)

rem --- Python: portable first, then PATH (used only by the resource fixup) ---
set "PYEXE=%SERVER%\tools\python\python.exe"
if not exist "%PYEXE%" (
  set "PYEXE="
  for /f "delims=" %%I in ('where python 2^>nul') do if not defined PYEXE set "PYEXE=%%I"
)
if not defined PYEXE (
  echo [ERROR] Python not found: %SERVER%\tools\python\python.exe and none on PATH.
  exit /b 17
)

if not exist "%PACKAGE%\DFO.ico" (
  echo [ERROR] client icon not found: %PACKAGE%\DFO.ico
  exit /b 13
)
copy /Y "%PACKAGE%\DFO.ico" "%HERE%DFO.ico" >nul || exit /b 14

if not exist "%HERE%build" mkdir "%HERE%build"

pushd "%HERE%"
"%RCEXE%" /nologo /fo "%HERE%build\icon.res" "%HERE%icon.rc"
if errorlevel 1 (
  echo [ERROR] rc.exe failed
  exit /b 15
)

"%CVTRES%" /nologo /machine:amd64 /out:"%HERE%rsrc.syso" "%HERE%build\icon.res"
if errorlevel 1 (
  echo [ERROR] cvtres failed
  exit /b 16
)

rem cvtres emits an absolute @comp.id symbol that the Go PE loader rejects
rem outright ("sectnum < 0!"); strip it and renumber the resource relocations.
"%PYEXE%" "%HERE%fix_rsrc_syso.py" "%HERE%rsrc.syso"
if errorlevel 1 (
  echo [ERROR] resource object fixup failed
  exit /b 18
)

set "GOPATH=%SERVER%\tools\gopath"
set "GOFLAGS=-mod=mod"
set "GOPROXY=off"
set "GOTOOLCHAIN=local"
set "CGO_ENABLED=0"

rem Build only; no tests or vet are invoked by this entry point.
"%GOEXE%" build -trimpath -buildvcs=false -ldflags "-H windowsgui -s -w" -o "%OUTPUT%" .
set "BUILD_EXIT=%ERRORLEVEL%"
popd
if not "%BUILD_EXIT%"=="0" (
  echo [ERROR] go build failed
  exit /b %BUILD_EXIT%
)

echo.
echo Built: %OUTPUT%
exit /b 0
