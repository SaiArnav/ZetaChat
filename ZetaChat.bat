@echo off
rem ZetaChat one-click launcher for Windows.
rem Double-click this file: it runs ZetaChat.exe if present, otherwise
rem builds it first when Go is installed.
rem
rem The pet pops as a real image (Sixel) inside Windows Terminal. The old
rem console window (conhost, plain PowerShell/cmd) has no Sixel, so when
rem Windows Terminal is installed and we are not already in it, relaunch
rem there once. ZETACHAT_NO_WT=1 disables this; ZETACHAT_IN_WT guards loops.
setlocal
cd /d "%~dp0"
title ZetaChat

if defined WT_SESSION set "ZETACHAT_IN_WT=1"
if defined WT_PROFILE_ID set "ZETACHAT_IN_WT=1"
if not defined WT_SESSION if not defined ZETACHAT_IN_WT if not defined ZETACHAT_NO_WT (
    where wt.exe >nul 2>nul
    if %errorlevel%==0 (
        set "ZETACHAT_IN_WT=1"
        wt.exe -d "%~dp0" cmd /c ""%~f0" %*"
        goto :done
    )
)

if exist "%~dp0ZetaChat.exe" (
    "%~dp0ZetaChat.exe" %*
    goto :done
)

where go >nul 2>nul
if %errorlevel%==0 (
    echo ZetaChat.exe not found - building it with Go, one moment...
    set "CGO_ENABLED=0"
    go build -trimpath -ldflags "-s -w" -o "%~dp0ZetaChat.exe" .\cmd\zetachat
    if exist "%~dp0ZetaChat.exe" (
        "%~dp0ZetaChat.exe" %*
        goto :done
    )
    echo.
    echo Build failed. Check the messages above, then try again.
    pause
    goto :done
)

echo ZetaChat.exe was not found next to this file, and Go is not installed.
echo.
echo Install Go from https://go.dev/dl/ and double-click this file again.
echo It will build ZetaChat.exe for you.
echo.
pause

:done
endlocal
