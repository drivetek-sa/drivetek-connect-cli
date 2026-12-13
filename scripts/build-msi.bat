@echo off
REM Build the MSI for the Drivetek Connect CLI (WiX v4). Requires the `wix` CLI on PATH.
REM 1) Build:  make go-build-release-windows-amd64 VERSION=X.Y
REM 2) Run from repo root:  scripts\build-msi.bat X.Y
REM    Or:  scripts\build-msi.bat X.Y C:\path\to\folder-with-exe
REM The MSI ProductVersion must be numeric with three parts, so X.Y becomes X.Y.0.

setlocal
cd /d "%~dp0.."

if "%~1"=="" (
  echo Usage: %~nx0 ^<version^> [builddir] 1>&2
  exit /b 1
)

set "MSIVERSION=%~1.0"

if "%~2"=="" (
  set "BUILDDIR=bin"
) else (
  set "BUILDDIR=%~2"
)

if not exist "%BUILDDIR%\drivetek-connect_windows_amd64.exe" (
  echo ERROR: %BUILDDIR%\drivetek-connect_windows_amd64.exe not found. Build the Windows binary first. 1>&2
  exit /b 1
)

if not exist "third_party\wintun\amd64\wintun.dll" (
  echo ERROR: third_party\wintun\amd64\wintun.dll not found. Download Wintun from https://www.wintun.net/ 1>&2
  exit /b 1
)

wix build -arch x64 -define "Version=%MSIVERSION%" -define "BuildDir=%BUILDDIR%" -o "%BUILDDIR%\drivetek-connect_windows_installer.msi" "drivetek-connect-cli.wxs"
if errorlevel 1 exit /b %errorlevel%
echo Created "%BUILDDIR%\drivetek-connect_windows_installer.msi" (version %MSIVERSION%)
