@echo off
REM Official x64 /MT build. Optional argument: isolated output directory.
setlocal
set "VCVARS=D:\Program Files (x86)\Microsoft Visual Studio\2022\BuildTools\VC\Auxiliary\Build\vcvars64.bat"
if not exist "%VCVARS%" exit /b 1
call "%VCVARS%" >nul
if errorlevel 1 exit /b 1
set "SRC=%~dp0src"
set "OUT=%~dp0dist"
if not "%~1"=="" set "OUT=%~f1"
if not exist "%OUT%" mkdir "%OUT%"
pushd "%OUT%"
cl /nologo /LD /O2 /MT /W4 /GS /utf-8 "%SRC%\chinese-input-probe.c" /Fe:ChineseInputProbe.dll /link /NOIMPLIB /DEF:"%SRC%\ChineseLocalization.def" user32.lib imm32.lib
set RC=%ERRORLEVEL%
popd
echo BUILD_EXIT=%RC%
exit /b %RC%
