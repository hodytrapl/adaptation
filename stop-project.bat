@echo off
setlocal

cd /d "%~dp0"

where docker >nul 2>nul
if errorlevel 1 (
    goto native_stop
)

docker info >nul 2>&1
if not errorlevel 1 (
    echo Остановка Docker-проектов...
    docker compose down
    if errorlevel 1 (
        echo Не удалось остановить Docker Compose.
        pause
        exit /b 1
    )
)

:native_stop
if exist "%~dp0.runtime" (
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\stop-native.ps1" -Root "%~dp0"
)

echo Проект остановлен.
pause
exit /b 0
