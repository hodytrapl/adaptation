param(
    [Parameter(Mandatory = $false)]
    [string]$Root
)

$ErrorActionPreference = "Stop"
$Root = [System.IO.Path]::GetFullPath((Split-Path -Parent $PSScriptRoot))
$runtime = Join-Path $Root ".runtime"
New-Item -ItemType Directory -Force -Path $runtime | Out-Null

$backendDir = Join-Path $Root "backend"
$frontendDir = Join-Path $Root "frontend"

$backend = Start-Process -FilePath "go.exe" `
    -ArgumentList @("run", "./cmd/task-server") `
    -WorkingDirectory $backendDir `
    -PassThru `
    -WindowStyle Hidden

$frontend = Start-Process -FilePath "python.exe" `
    -ArgumentList @("-m", "http.server", "5500", "--directory", $frontendDir) `
    -PassThru `
    -WindowStyle Hidden

Set-Content -Path (Join-Path $runtime "backend.pid") -Value $backend.Id
Set-Content -Path (Join-Path $runtime "frontend.pid") -Value $frontend.Id
