@echo off
rem Builds AShot-Setup-<version>.exe from AShot.iss using Inno Setup 6.
setlocal
cd /d "%~dp0"

rem ---- find the Inno Setup compiler ----
set "ISCC="
if exist "%ProgramFiles(x86)%\Inno Setup 6\ISCC.exe" set "ISCC=%ProgramFiles(x86)%\Inno Setup 6\ISCC.exe"
if not defined ISCC if exist "%ProgramFiles%\Inno Setup 6\ISCC.exe" set "ISCC=%ProgramFiles%\Inno Setup 6\ISCC.exe"
if not defined ISCC if exist "%LOCALAPPDATA%\Programs\Inno Setup 6\ISCC.exe" set "ISCC=%LOCALAPPDATA%\Programs\Inno Setup 6\ISCC.exe"
if not defined ISCC (
  echo Inno Setup 6 was not found.
  echo Install it from https://jrsoftware.org/isinfo.php and run this again.
  pause
  exit /b 1
)

rem ---- make sure AShot.exe exists (built with Go if missing) ----
if exist "..\AShot.exe" goto compile
echo AShot.exe not found. Building it with Go...
pushd ..
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
go build -trimpath -ldflags="-s -w -H=windowsgui" -o AShot.exe .
set "BUILD_RC=%errorlevel%"
popd
if not "%BUILD_RC%"=="0" (
  echo Build failed. Make sure Go is installed, or copy AShot.exe into the project folder.
  pause
  exit /b 1
)

:compile
echo Compiling installer with "%ISCC%"...
"%ISCC%" "AShot.iss"
if errorlevel 1 (
  echo Installer build failed. See the messages above.
  pause
  exit /b 1
)

echo.
echo Done. Installer written to:
echo   %~dp0Output
pause
