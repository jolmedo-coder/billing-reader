@echo off
REM Build script for TransferMatcher with version information (Windows)

echo Gathering version information...

REM Get git information
for /f "delims=" %%i in ('git describe --tags --abbrev=0 2^>nul') do set GIT_TAG=%%i
if "%GIT_TAG%"=="" set GIT_TAG=v0.1.0

for /f "delims=" %%i in ('git rev-parse --short HEAD 2^>nul') do set GIT_COMMIT=%%i
if "%GIT_COMMIT%"=="" set GIT_COMMIT=unknown

for /f "delims=" %%i in ('git rev-parse --abbrev-ref HEAD 2^>nul') do set GIT_BRANCH=%%i
if "%GIT_BRANCH%"=="" set GIT_BRANCH=unknown

for /f "delims=" %%i in ('powershell -Command "Get-Date -Format 'yyyy-MM-dd HH:mm:ss'"') do set BUILD_DATE=%%i UTC

echo   Version: %GIT_TAG%
echo   Branch:  %GIT_BRANCH%
echo   Commit:  %GIT_COMMIT%
echo   Date:    %BUILD_DATE%
echo.

REM Build with version information
echo Building TransferMatcher...

go build ^
  -ldflags="-X 'github.com/jolmedo/billing-reader/internal/version.Version=%GIT_TAG%' -X 'github.com/jolmedo/billing-reader/internal/version.GitCommit=%GIT_COMMIT%' -X 'github.com/jolmedo/billing-reader/internal/version.GitBranch=%GIT_BRANCH%' -X 'github.com/jolmedo/billing-reader/internal/version.BuildDate=%BUILD_DATE%'" ^
  -o TransferMatcher.exe ^
  ./cmd/billing-reader

if %errorlevel% equ 0 (
    echo Build successful: TransferMatcher.exe
    echo.
    echo Creating desktop shortcut...
    powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\create-desktop-shortcut.ps1" -ExePath "%CD%\TransferMatcher.exe"
    if errorlevel 1 (
        echo Warning: desktop shortcut was not created. You can run scripts\create-desktop-shortcut.ps1 later.
    )
    echo.
    echo Run with: TransferMatcher.exe
) else (
    echo Build failed
    exit /b 1
)
