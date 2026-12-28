@echo off
setlocal

cd /d "%~dp0"

where docker >nul 2>nul
if errorlevel 1 (
    goto native
)

docker info >nul 2>&1
if errorlevel 1 (
    echo Docker Desktop is unavailable. Starting without Docker.
    goto native
)

echo Building and starting the project...
docker compose up --build -d
if errorlevel 1 (
    echo Failed to start Docker Compose.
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
    echo API or frontend did not become available within 30 seconds.
    echo Check logs:
    echo docker compose logs --tail=100
    pause
    exit /b 1
)

echo Project started.
echo Frontend: http://localhost:5500/Home.html
echo API:      http://localhost:8080
echo Swagger:  http://localhost:8080/swagger/index.html

start "" "http://localhost:5500/Home.html"

pause
exit /b 0

:native
echo Docker is not used.

where go >nul 2>nul
if errorlevel 1 (
    echo Go is not installed. Install Go or run the project through Docker Desktop.
    pause
    exit /b 1
)

where python >nul 2>nul
if errorlevel 1 (
    echo Python is not installed. Install Python or run the project through Docker Desktop.
    pause
    exit /b 1
)

if not exist "%~dp0backend\.env" (
    echo backend\.env was not found. Configure DATABASE_URL in backend\.env.
    pause
    exit /b 1
)

if not exist "%~dp0.runtime" mkdir "%~dp0.runtime"

echo Starting backend through Go...
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\start-native.ps1" -Root "%~dp0"
if errorlevel 1 (
    echo Failed to start native processes.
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
    echo Backend or frontend did not become available within 30 seconds.
    echo Check backend\.env and DATABASE_URL availability.
    pause
    exit /b 1
)

echo Project started without Docker.
echo Frontend: http://localhost:5500/Home.html
echo API:      http://localhost:8080
echo Swagger:  http://localhost:8080/swagger/index.html

start "" "http://localhost:5500/Home.html"
pause
exit /b 0
