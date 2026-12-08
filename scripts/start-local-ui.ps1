param(
    [ValidateRange(1024, 65535)][int]$Port = 8787,
    [switch]$Restart,
    # The narrator is off unless a model is named, so passing this through is
    # what keeps a restarted server able to write scenario narratives.
    # qwen3:8b is the measured default: 2/2 narratives, 0 ungrounded, 15-20s.
    # qwen2.5:7b stays installed for A/B, but it is not a sound default: it
    # writes delivered-message prose and false participation claims, so the
    # gates reject its output and the report ships with fewer narratives.
    [string]$Model = 'qwen3:8b',
    [string]$OllamaUrl = 'http://127.0.0.1:11434',
    [ValidateRange(1, 3600)][int]$NarrateTimeout = 200
)

$ErrorActionPreference = 'Stop'
$repositoryRoot = Split-Path -Parent $PSScriptRoot
$address = "127.0.0.1:$Port"
$url = "http://$address"
$binary = Join-Path $repositoryRoot 'bin/pmiyc-ui.exe'
$dataDirectory = Join-Path $repositoryRoot 'data'

$pidFile = Join-Path $dataDirectory 'ui-server.pid'

# The UI serves web/ from disk but runs the Go engine from the executable,
# so the executable must be rebuilt whenever Go sources change.
function Test-BinaryStale {
    if (-not (Test-Path -LiteralPath $binary)) { return $true }
    $built = (Get-Item -LiteralPath $binary).LastWriteTimeUtc
    $sources = @(Get-ChildItem -LiteralPath (Join-Path $repositoryRoot 'cmd'), (Join-Path $repositoryRoot 'internal') -Recurse -Filter '*.go' -File)
    $sources += @(Get-Item -LiteralPath (Join-Path $repositoryRoot 'go.mod'), (Join-Path $repositoryRoot 'go.sum') -ErrorAction SilentlyContinue)
    return [bool]($sources | Where-Object { $_.LastWriteTimeUtc -gt $built } | Select-Object -First 1)
}

function Get-RunningUi {
    $listener = Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue | Select-Object -First 1
    if (-not $listener) { return $null }
    $process = Get-Process -Id $listener.OwningProcess -ErrorAction SilentlyContinue
    if ($process -and $process.Path -and ((Resolve-Path -LiteralPath $process.Path).Path -eq (Resolve-Path -LiteralPath $binary -ErrorAction SilentlyContinue).Path)) {
        return $process
    }
    return $null
}

function Test-Ollama {
    try {
        $tags = Invoke-RestMethod -Uri "$OllamaUrl/api/tags" -TimeoutSec 2
        return , @($tags.models | ForEach-Object { $_.name })
    } catch { return $null }
}

# Curation, caption reading and narratives all call Ollama. A UI started
# without it fails every model step in 0s, so start it here when it is down.
if ($Model) {
    $models = Test-Ollama
    if ($null -eq $models) {
        $ollama = (Get-Command ollama -ErrorAction SilentlyContinue).Source
        if (-not $ollama) {
            $candidate = Join-Path $env:LOCALAPPDATA 'Programs\Ollama\ollama.exe'
            if (Test-Path -LiteralPath $candidate) { $ollama = $candidate }
        }
        if ($ollama -and $OllamaUrl -match '^http://(127\.0\.0\.1|localhost):11434/?$') {
            Write-Host 'Ollama is not running; starting it.'
            Start-Process -FilePath $ollama -ArgumentList 'serve' -WindowStyle Hidden | Out-Null
            $ollamaDeadline = [DateTime]::UtcNow.AddSeconds(20)
            while ($null -eq $models -and [DateTime]::UtcNow -lt $ollamaDeadline) {
                Start-Sleep -Milliseconds 500
                $models = Test-Ollama
            }
        }
    }
    if ($null -eq $models) {
        Write-Warning "Ollama is not reachable at $OllamaUrl. Curation and scenario narratives will fail until it runs (ollama serve)."
    } elseif ($models -notcontains $Model) {
        Write-Warning "Ollama is running but model '$Model' is not installed. Run: ollama pull $Model"
    }
}

$stale = Test-BinaryStale
$running = Get-RunningUi
if ($running -and ($Restart -or $stale -or $running.StartTime.ToUniversalTime() -lt (Get-Item -LiteralPath $binary).LastWriteTimeUtc)) {
    Write-Host "Stopping the running UI (PID $($running.Id)) to load the current build."
    Stop-Process -Id $running.Id -Force
    $running.WaitForExit(10000) | Out-Null
    Remove-Item -LiteralPath $pidFile -ErrorAction SilentlyContinue
} else {
    try {
        $health = Invoke-RestMethod -Uri "$url/api/health" -TimeoutSec 2
        if ($health.service -eq 'pmiyc-ui') {
            Write-Host "PMIYC UI is ready at $url"
            exit 0
        }
    } catch {}
}

if (Get-NetTCPConnection -LocalPort $Port -State Listen -ErrorAction SilentlyContinue) {
    throw "Port $Port is already in use by another service. Choose another -Port."
}

if ($stale) {
    Write-Host 'Building the UI executable from the current sources.'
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
if ($Model) {
    $arguments += @('-model', $Model, '-ollama-url', $OllamaUrl, '-narrate-timeout', "$NarrateTimeout")
}
$uiProcess = Start-Process -FilePath $binary -ArgumentList $arguments -WorkingDirectory $repositoryRoot -WindowStyle Hidden -RedirectStandardOutput $stdout -RedirectStandardError $stderr -PassThru
Set-Content -LiteralPath $pidFile -Value $uiProcess.Id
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
