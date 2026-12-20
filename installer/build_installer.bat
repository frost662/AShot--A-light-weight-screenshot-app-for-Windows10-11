@echo off
rem Builds the release files from the version in ..\version.go:
rem   Output\AShot-Setup-<version>.exe  the installer (Inno Setup 6)
rem   Output\AShot-Update v<version>.exe  the release file the in-app updater downloads
setlocal
cd /d "%~dp0"

rem ---- read the version ----
set "VER="
for /f "tokens=4 delims= " %%v in ('findstr /b /c:"const appVersion" "..\version.go"') do set "VER=%%~v"
if not defined VER (
  echo Could not read appVersion from version.go.
  pause
  exit /b 1
)
echo Building AShot v%VER%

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

rem ---- build AShot.exe with Go (always, so it matches the version) ----
pushd ..
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
go build -trimpath -ldflags="-s -w -H=windowsgui" -o AShot.exe .
set "BUILD_RC=%errorlevel%"
popd
if not "%BUILD_RC%"=="0" (
  echo Build failed. Make sure Go is installed.
  pause
  exit /b 1
)

rem ---- the installer ----
if not exist Output mkdir Output
rem keep only this version's files, so the folder holds one setup and one update exe
del /q "Output\AShot-Setup-*.exe" "Output\v*.exe" 2>nul
echo Compiling installer with "%ISCC%"...
"%ISCC%" "/DMyAppVersion=%VER%" "AShot.iss"
if errorlevel 1 (
  echo Installer build failed. See the messages above.
  pause
  exit /b 1
)

rem ---- the release file for GitHub ----
copy /y "..\AShot.exe" "Output\AShot-Update v%VER%.exe" >nul
if errorlevel 1 (
  echo Could not write Output\AShot-Update v%VER%.exe
  pause
  exit /b 1
)

echo.
echo Done. Files written to:
echo   %~dp0Output\AShot-Setup-%VER%.exe   ^(installer^)
echo   %~dp0Output\AShot-Update v%VER%.exe  ^(upload this to the GitHub release^)
pause
