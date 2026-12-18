@echo off
rem ZetaChat one-click launcher for Windows.
rem Double-click this file: it runs ZetaChat.exe if present, otherwise
rem builds it first when Go is installed.
setlocal
cd /d "%~dp0"
title ZetaChat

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
echo Easiest fix: download ZetaChat-windows.zip, extract it, and
echo double-click ZetaChat.bat inside the extracted folder.
echo.
echo Or install Go from https://go.dev/dl/ and double-click this
echo file again - it will build ZetaChat.exe for you automatically.
echo.
pause

:done
endlocal
