param(
    [ValidateRange(1024, 65535)][int]$Port = 8787
)

$ErrorActionPreference = 'Stop'
$repositoryRoot = Split-Path -Parent $PSScriptRoot
$address = "127.0.0.1:$Port"
$url = "http://$address"
$binary = Join-Path $repositoryRoot 'bin/pmiyc-ui.exe'
$dataDirectory = Join-Path $repositoryRoot 'data'

try {
    $health = Invoke-RestMethod -Uri "$url/api/health" -TimeoutSec 2
    if ($health.service -eq 'pmiyc-ui') {
        Write-Host "PMIYC UI is ready at $url"
        exit 0
    }
} catch {}

if (Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue) {
    throw "Port $Port is already in use by another service. Choose another -Port."
}

if (-not (Test-Path -LiteralPath $binary)) {
    New-Item -ItemType Directory -Force -Path (Join-Path $repositoryRoot 'bin') | Out-Null
    Push-Location $repositoryRoot
    try {
        if (Get-Command go -ErrorAction SilentlyContinue) {
            & go build -o bin/pmiyc-ui.exe ./cmd/pmiyc
        } elseif (Get-Command wsl -ErrorAction SilentlyContinue) {
            & wsl --cd $repositoryRoot --exec env GOOS=windows GOARCH=amd64 GOTOOLCHAIN=local go build -o bin/pmiyc-ui.exe ./cmd/pmiyc
        } else {
            throw 'Go is required to build the UI executable.'
        }
        if ($LASTEXITCODE -ne 0) { throw 'UI build failed.' }
    } finally {
        Pop-Location
    }
}

New-Item -ItemType Directory -Force -Path $dataDirectory | Out-Null
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$stdout = Join-Path $dataDirectory "ui-$stamp.log"
$stderr = Join-Path $dataDirectory "ui-$stamp-error.log"
$arguments = @('serve', '-addr', $address, '-root', ('"' + $repositoryRoot + '"'))
$uiProcess = Start-Process -FilePath $binary -ArgumentList $arguments -WorkingDirectory $repositoryRoot -WindowStyle Hidden -RedirectStandardOutput $stdout -RedirectStandardError $stderr -PassThru
Set-Content -LiteralPath (Join-Path $dataDirectory 'ui-server.pid') -Value $uiProcess.Id
$deadline = [DateTime]::UtcNow.AddSeconds(15)
while ([DateTime]::UtcNow -lt $deadline) {
    $uiProcess.Refresh()
    if ($uiProcess.HasExited) { throw "UI server exited. Inspect $stderr" }
    try {
        $health = Invoke-RestMethod -Uri "$url/api/health" -TimeoutSec 2
        if ($health.service -eq 'pmiyc-ui') {
            Write-Host "PMIYC UI is ready at $url"
            exit 0
        }
    } catch {}
    Start-Sleep -Milliseconds 300
}
throw "UI readiness check timed out. Inspect $stderr"
