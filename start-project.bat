@echo off
setlocal

cd /d "%~dp0"

where docker >nul 2>nul
if errorlevel 1 (
    goto native
)

docker info >nul 2>&1
if errorlevel 1 (
    echo Docker Desktop недоступен. Используется запуск без Docker.
    goto native
)

echo Сборка и запуск проекта...
docker compose up --build -d
if errorlevel 1 (
    echo Не удалось запустить Docker Compose.
    pause
    exit /b 1
)

set "ready=0"
for /l %%i in (1,1,30) do (
    curl.exe --fail --silent --show-error http://localhost:8080/swagger/openapi.yaml >nul 2>&1
    if not errorlevel 1 (
        curl.exe --fail --silent --show-error http://localhost:5500/Home.html >nul 2>&1
        if not errorlevel 1 (
            set "ready=1"
            goto ready
        )
    )
    timeout /t 1 /nobreak >nul
)

:ready
if "%ready%"=="0" (
    echo API или frontend не стали доступны за 30 секунд.
    echo Проверьте логи:
    echo docker compose logs --tail=100
    pause
    exit /b 1
)

echo Проект запущен.
echo Frontend: http://localhost:5500/Home.html
echo API:      http://localhost:8080
echo Swagger:  http://localhost:8080/swagger/index.html

start "" "http://localhost:5500/Home.html"

pause
exit /b 0

:native
echo Docker не используется.

where go >nul 2>nul
if errorlevel 1 (
    echo Go не установлен. Установите Go или запустите проект через Docker Desktop.
    pause
    exit /b 1
)

where python >nul 2>nul
if errorlevel 1 (
    echo Python не установлен. Установите Python или запустите проект через Docker Desktop.
    pause
    exit /b 1
)

if not exist "%~dp0backend\.env" (
    echo Файл backend\.env не найден. Настройте DATABASE_URL в backend\.env.
    pause
    exit /b 1
)

if not exist "%~dp0.runtime" mkdir "%~dp0.runtime"

echo Запуск backend через Go...
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\start-native.ps1" -Root "%~dp0"
if errorlevel 1 (
    echo Не удалось запустить native-процессы.
    pause
    exit /b 1
)

set "ready=0"
for /l %%i in (1,1,30) do (
    curl.exe --fail --silent --show-error http://localhost:8080/swagger/openapi.yaml >nul 2>&1
    if not errorlevel 1 (
        curl.exe --fail --silent --show-error http://localhost:5500/Home.html >nul 2>&1
        if not errorlevel 1 (
            set "ready=1"
            goto ready_native
        )
    )
    timeout /t 1 /nobreak >nul
)

:ready_native
if "%ready%"=="0" (
    echo Backend или frontend не стали доступны за 30 секунд.
    echo Проверьте backend\.env и доступность DATABASE_URL.
    pause
    exit /b 1
)

echo Проект запущен без Docker.
echo Frontend: http://localhost:5500/Home.html
echo API:      http://localhost:8080
echo Swagger:  http://localhost:8080/swagger/index.html

start "" "http://localhost:5500/Home.html"
pause
exit /b 0
