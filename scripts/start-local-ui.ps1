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
    [ValidateRange(1, 3600)][int]$NarrateTimeout = 200,
    # Setup is automatic: missing Go and Ollama are installed with winget, a
    # missing model is pulled, and Docker Desktop and SearXNG are started.
    # -NoInstall only starts what is already installed; -SkipSearch leaves
    # Docker and SearXNG alone (web search then uses public engines).
    [switch]$NoInstall,
    [switch]$SkipSearch,
    [ValidateRange(10, 600)][int]$SearchTimeout = 180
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

function Update-SessionPath {
    # winget installers update the registry PATH, not this process's PATH.
    $env:Path = @([Environment]::GetEnvironmentVariable('Path', 'Machine'), [Environment]::GetEnvironmentVariable('Path', 'User')) -join ';'
}

function Install-WithWinget([string]$Id, [string]$Label) {
    if ($NoInstall) { return $false }
    if (-not (Get-Command winget -ErrorAction SilentlyContinue)) {
        Write-Warning "$Label is not installed and winget is unavailable to install it."
        return $false
    }
    Write-Host "Installing $Label with winget (first run only)..."
    & winget install --id $Id --exact --silent --accept-package-agreements --accept-source-agreements
    $ok = $LASTEXITCODE -eq 0
    Update-SessionPath
    if (-not $ok) { Write-Warning "winget could not install $Label (exit $LASTEXITCODE)." }
    return $ok
}

function Find-Executable([string]$Name, [string[]]$Candidates) {
    $found = (Get-Command $Name -ErrorAction SilentlyContinue).Source
    if ($found) { return $found }
    foreach ($c in $Candidates) {
        if ($c -and (Test-Path -LiteralPath $c)) { return $c }
    }
    return $null
}

function Find-Ollama { Find-Executable 'ollama' @((Join-Path $env:LOCALAPPDATA 'Programs\Ollama\ollama.exe')) }

function Wait-Until([scriptblock]$Ready, [int]$Seconds) {
    $deadline = [DateTime]::UtcNow.AddSeconds($Seconds)
    while ([DateTime]::UtcNow -lt $deadline) {
        if (& $Ready) { return $true }
        Start-Sleep -Seconds 1
    }
    return [bool](& $Ready)
}

# Curation, caption reading and narratives all call Ollama. A UI started
# without it fails every model step in 0s, so install, start and pull here.
if ($Model) {
    $localOllama = $OllamaUrl -match '^http://(127\.0\.0\.1|localhost):11434/?$'
    $models = Test-Ollama
    if ($null -eq $models -and $localOllama) {
        $ollama = Find-Ollama
        if (-not $ollama -and (Install-WithWinget 'Ollama.Ollama' 'Ollama')) {
            $ollama = Find-Ollama
            # The installer usually starts Ollama itself.
            if (Wait-Until { $null -ne (Test-Ollama) } 15) { $models = Test-Ollama }
        }
        if ($null -eq $models -and $ollama) {
            Write-Host 'Ollama is not running; starting it.'
            Start-Process -FilePath $ollama -ArgumentList 'serve' -WindowStyle Hidden | Out-Null
            if (Wait-Until { $null -ne (Test-Ollama) } 30) { $models = Test-Ollama }
        }
    }
    $hasModel = $models -and (($models -contains $Model) -or ($models -contains "$($Model):latest"))
    if ($null -eq $models) {
        Write-Warning "Ollama is not reachable at $OllamaUrl. Curation and scenario narratives will fail until it runs (ollama serve)."
    } elseif (-not $hasModel) {
        $ollama = Find-Ollama
        if ($NoInstall -or -not $ollama) {
            Write-Warning "Model '$Model' is not installed in Ollama. Run: ollama pull $Model"
        } else {
            Write-Host "Downloading model '$Model' (several GB, first run only)..."
            & $ollama pull $Model
            if ($LASTEXITCODE -ne 0) { Write-Warning "Could not pull '$Model'. Curation and narratives will fail until it is installed." }
        }
    }
}

# SearXNG gives web search one stable local engine. It needs Docker Desktop;
# without it the UI still runs and searches public engines.
if (-not $SkipSearch) {
    # Docker Desktop installs machine-wide under Program Files or, for one
    # user, under AppData\Local\Programs\DockerDesktop.
    $dockerRoots = @((Join-Path $env:ProgramFiles 'Docker\Docker'), (Join-Path $env:LOCALAPPDATA 'Programs\DockerDesktop'))
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        foreach ($root in $dockerRoots) {
            $bin = Join-Path $root 'resources\bin'
            if (Test-Path -LiteralPath (Join-Path $bin 'docker.exe')) { $env:Path += ";$bin"; break }
        }
    }
    $dockerDesktop = $null
    $dockerCli = (Get-Command docker -ErrorAction SilentlyContinue).Source
    # docker.exe sits in <root>\resources\bin, next to Docker Desktop.exe.
    if ($dockerCli) { $dockerRoots = @((Split-Path (Split-Path (Split-Path $dockerCli)))) + $dockerRoots }
    foreach ($root in $dockerRoots) {
        $exe = Join-Path $root 'Docker Desktop.exe'
        if (Test-Path -LiteralPath $exe) { $dockerDesktop = $exe; break }
    }
    $searchReady = { try { (Invoke-WebRequest -UseBasicParsing -Uri 'http://127.0.0.1:8888/healthz' -TimeoutSec 2).StatusCode -eq 200 } catch { $false } }
    $dockerReady = { $ErrorActionPreference = 'Continue'; & docker info --format '{{.ServerVersion}}' *> $null; $LASTEXITCODE -eq 0 }
    if (& $searchReady) {
        # Already running.
    } elseif (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        # Docker Desktop needs admin rights, WSL 2 and often a reboot, so it is
        # not installed silently here.
        Write-Warning 'Docker Desktop is not installed, so local SearXNG was skipped; web search will use public engines. Install it once with: winget install Docker.DockerDesktop'
    } else {
        if (-not (& $dockerReady)) {
            Write-Host 'Starting Docker Desktop. Waiting for the container engine...'
            if ($dockerDesktop) {
                Start-Process -FilePath $dockerDesktop | Out-Null
            } else {
                # Recent Docker Desktop CLIs can start the app themselves.
                $ErrorActionPreference = 'Continue'
                & docker desktop start --detach *> $null
                $ErrorActionPreference = 'Stop'
            }
            Wait-Until $dockerReady $SearchTimeout | Out-Null
        }
        if (-not (& $dockerReady)) {
            Write-Warning 'Docker engine did not start, so local SearXNG was skipped; web search will use public engines. Open Docker Desktop and check its WSL status.'
        } else {
            Write-Host 'Starting local SearXNG...'
            try {
                # Its own hints (CLI search examples) are not useful here.
                & (Join-Path $PSScriptRoot 'start-local-search.ps1') -TimeoutSeconds $SearchTimeout 6> $null
                Write-Host 'SearXNG is ready at http://127.0.0.1:8888'
            } catch {
                Write-Warning "SearXNG did not start: $($_.Exception.Message) Web search will use public engines."
            }
        }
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
        $go = Find-Executable 'go' @((Join-Path $env:ProgramFiles 'Go\bin\go.exe'))
        if (-not $go -and (Install-WithWinget 'GoLang.Go' 'Go')) {
            $go = Find-Executable 'go' @((Join-Path $env:ProgramFiles 'Go\bin\go.exe'))
        }
        if ($go) {
            & $go build -o bin/pmiyc-ui.exe ./cmd/pmiyc
        } elseif (Get-Command wsl -ErrorAction SilentlyContinue) {
            & wsl --cd $repositoryRoot --exec env GOOS=windows GOARCH=amd64 GOTOOLCHAIN=local go build -o bin/pmiyc-ui.exe ./cmd/pmiyc
        } else {
            throw 'Go 1.26 or later is required to build the UI executable. Install it with: winget install GoLang.Go'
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
