@echo off
rem Build ZetaChat.exe (Windows amd64) from source. Requires Go.
setlocal
cd /d "%~dp0"
where go >nul 2>nul
if not %errorlevel%==0 (
    echo Go is not installed. Get it from https://go.dev/dl/ then retry.
    pause
    exit /b 1
)
set "GOOS=windows"
set "GOARCH=amd64"
set "CGO_ENABLED=0"
go build -trimpath -ldflags "-s -w" -o "%~dp0ZetaChat.exe" .\cmd\zetachat
if exist "%~dp0ZetaChat.exe" (
    echo Built ZetaChat.exe - double-click ZetaChat.bat to run it.
) else (
    echo Build failed. Check the messages above.
)
pause
endlocal
