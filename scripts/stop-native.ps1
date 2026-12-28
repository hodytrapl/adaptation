param(
    [Parameter(Mandatory = $false)]
    [string]$Root
)

$ErrorActionPreference = "Stop"
$Root = [System.IO.Path]::GetFullPath((Split-Path -Parent $PSScriptRoot))
$runtime = Join-Path $Root ".runtime"

foreach ($name in @("backend.pid", "frontend.pid")) {
    $path = Join-Path $runtime $name
    if (Test-Path $path) {
        $id = [int](Get-Content $path -Raw)
        if (Get-Process -Id $id -ErrorAction SilentlyContinue) {
            Stop-Process -Id $id -Force
        }
        Remove-Item $path -Force
    }
}
