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
rem Strip trailing backslash: "%~dp0" ends in \ which escapes the closing
rem quote for wt.exe (error 0x8007010b, starting directory not found).
set "ZETACHAT_DIR=%~dp0"
if "%ZETACHAT_DIR:~-1%"=="\" if not "%ZETACHAT_DIR:~3%"=="" set "ZETACHAT_DIR=%ZETACHAT_DIR:~0,-1%"
if not defined WT_SESSION if not defined ZETACHAT_IN_WT if not defined ZETACHAT_NO_WT (
    where wt.exe >nul 2>nul
    if not errorlevel 1 (
        set "ZETACHAT_IN_WT=1"
        wt.exe -d "%ZETACHAT_DIR%" -- cmd /c call "%~f0" %*
        if not errorlevel 1 goto :done
        echo Windows Terminal relaunch failed - running here instead.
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
