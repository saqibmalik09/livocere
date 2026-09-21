# Xani backend dev runner — native Windows binaries, no Docker.
#
#   .\dev.ps1 setup     download portable Postgres, init cluster, create db, write .env
#   .\dev.ps1 start     start Postgres (port 54329)
#   .\dev.ps1 stop      stop Postgres
#   .\dev.ps1 status    show what is running
#   .\dev.ps1 migrate   apply identity SQL migrations
#   .\dev.ps1 serve     run the identity service with .env loaded
#   .\dev.ps1 studio    start pgweb (browser DB viewer) on http://127.0.0.1:5050
#
param([Parameter(Position = 0)][string]$Command = "status")

$ErrorActionPreference = "Stop"
$Root    = Split-Path -Parent $PSCommandPath
$Backend = Split-Path -Parent $Root
$PgVer   = "16.4-1"
$PgZip   = "postgresql-$PgVer-windows-x64-binaries.zip"
$PgUrl   = "https://get.enterprisedb.com/postgresql/$PgZip"
$PgDir   = Join-Path $Root "pgsql"
$PgData  = Join-Path $Root "pgdata"
$PgLog   = Join-Path $Root "pg.log"
$PgPort  = 54329
$EnvFile = Join-Path $Root ".env"

function Write-Step($msg) { Write-Host ">> $msg" -ForegroundColor Cyan }

function New-DotEnv {
    if (Test-Path $EnvFile) { Write-Step ".env exists, keeping it"; return }
    $seedBytes = New-Object byte[] 32
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    $rng.GetBytes($seedBytes)
    $rng.Dispose()
    $seed = ($seedBytes | ForEach-Object { $_.ToString("x2") }) -join ""
    @(
        "IDENTITY_ADDR=:8081"
        "IDENTITY_DB_URL=postgres://xani@127.0.0.1:$PgPort/xani"
        "PASETO_SEED=$seed"
        "CELL_ID=0"
        "WORKER_ID=0"
        "# comma-separated Google OAuth client IDs (web + iOS audiences)"
        "GOOGLE_CLIENT_IDS=478634587205-js6vd3832ag5sdtkndi9b9cjt2ad6feg.apps.googleusercontent.com,478634587205-kj50e24sv6buu7m66jhprl6ca73hk1ao.apps.googleusercontent.com"
    ) | Set-Content -Path $EnvFile -Encoding ascii
    Write-Step "wrote $EnvFile (fresh PASETO seed generated)"
}

function Import-DotEnv {
    if (-not (Test-Path $EnvFile)) { throw "Run '.\dev.ps1 setup' first (missing .env)" }
    Get-Content $EnvFile | Where-Object { $_ -match "^\s*[^#].*=" } | ForEach-Object {
        $name, $value = $_ -split "=", 2
        [Environment]::SetEnvironmentVariable($name.Trim(), $value.Trim(), "Process")
    }
}

function Invoke-Setup {
    if (-not (Test-Path (Join-Path $PgDir "bin\pg_ctl.exe"))) {
        $zipPath = Join-Path $Root $PgZip
        if (-not (Test-Path $zipPath)) {
            Write-Step "downloading portable PostgreSQL $PgVer (~300 MB, once)"
            # curl.exe streams to disk (Invoke-WebRequest buffers the whole file in memory)
            & curl.exe -L --fail --retry 3 -o $zipPath $PgUrl
            if ($LASTEXITCODE -ne 0) { throw "download failed (curl exit $LASTEXITCODE)" }
        }
        Write-Step "extracting"
        Expand-Archive -Path $zipPath -DestinationPath $Root -Force
        # zip extracts to a 'pgsql' folder already
        Remove-Item $zipPath -Force
    } else {
        Write-Step "portable PostgreSQL already present"
    }

    if (-not (Test-Path (Join-Path $PgData "PG_VERSION"))) {
        Write-Step "initializing cluster (user xani, trust auth, UTF8)"
        & (Join-Path $PgDir "bin\initdb.exe") -D $PgData -U xani -A trust -E UTF8 --no-locale | Out-Null
    } else {
        Write-Step "cluster already initialized"
    }

    Start-Postgres
    $psql = Join-Path $PgDir "bin\psql.exe"
    $exists = & $psql -h 127.0.0.1 -p $PgPort -U xani -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='xani'"
    if ($exists -ne "1") {
        Write-Step "creating database xani"
        & $psql -h 127.0.0.1 -p $PgPort -U xani -d postgres -c "CREATE DATABASE xani" | Out-Null
    }
    New-DotEnv
    Write-Step "setup complete. Next: .\dev.ps1 migrate ; .\dev.ps1 serve"
}

function Test-PgRunning {
    $status = & (Join-Path $PgDir "bin\pg_ctl.exe") status -D $PgData 2>&1
    return ($LASTEXITCODE -eq 0) -and ($status -match "server is running")
}

function Start-Postgres {
    if (Test-PgRunning) { Write-Step "postgres already running on :$PgPort"; return }
    Write-Step "starting postgres on :$PgPort"
    # Run via cmd with NUL redirect: the postgres daemon inherits the console
    # handle, and a PowerShell pipeline would block on it forever.
    $pgCtl = Join-Path $PgDir "bin\pg_ctl.exe"
    & cmd /c "`"$pgCtl`" start -D `"$PgData`" -l `"$PgLog`" -o `"-p $PgPort`" -w > NUL 2>&1"
    if ($LASTEXITCODE -ne 0) { throw "pg_ctl start failed (exit $LASTEXITCODE); see $PgLog" }
}

function Stop-Postgres {
    if (-not (Test-PgRunning)) { Write-Step "postgres not running"; return }
    & (Join-Path $PgDir "bin\pg_ctl.exe") stop -D $PgData -m fast -w | Out-Null
    Write-Step "postgres stopped"
}

function Test-PortOpen([int]$Port) {
    try {
        $c = New-Object System.Net.Sockets.TcpClient
        $iar = $c.BeginConnect("127.0.0.1", $Port, $null, $null)
        $ok = $iar.AsyncWaitHandle.WaitOne(400)
        if ($ok -and $c.Connected) { $c.Close(); return $true }
        $c.Close()
    } catch {}
    return $false
}

function Invoke-Studio {
    $exe = Join-Path $Root "pgweb.exe"
    if (-not (Test-Path $exe)) {
        $zip = Join-Path $Root "pgweb_windows_amd64.zip"
        Write-Step "downloading pgweb (browser Postgres viewer, once)"
        & curl.exe -L --fail --retry 3 -o $zip "https://github.com/sosedoff/pgweb/releases/download/v0.16.2/pgweb_windows_amd64.zip"
        if ($LASTEXITCODE -ne 0) { throw "pgweb download failed (curl exit $LASTEXITCODE). Run .\dev.ps1 studio again." }
        Expand-Archive -Path $zip -DestinationPath $Root -Force
        Remove-Item $zip -Force -ErrorAction SilentlyContinue
        $found = Get-ChildItem $Root -File -Filter "pgweb*.exe" | Select-Object -First 1
        if (-not $found) { throw "pgweb.exe missing after extract" }
        if ($found.FullName -ne $exe) { Move-Item $found.FullName $exe -Force }
    }
    Start-Postgres
    if (-not (Test-PortOpen 5050)) {
        Write-Step "starting pgweb on :5050"
        Start-Process -FilePath $exe -ArgumentList @(
            "--bind=127.0.0.1",
            "--listen=5050",
            "--skip-open",
            "--url=postgres://xani@127.0.0.1:${PgPort}/xani?sslmode=disable"
        ) -WorkingDirectory $Root -WindowStyle Minimized
    }
    $deadline = (Get-Date).AddSeconds(20)
    while (-not (Test-PortOpen 5050)) {
        if ((Get-Date) -gt $deadline) {
            throw "pgweb did not start on :5050. Check the minimized pgweb window for errors."
        }
        Start-Sleep -Milliseconds 300
    }
    Write-Step "open http://127.0.0.1:5050  (already connected to db xani)"
    Start-Process "http://127.0.0.1:5050/"
}

# Dispatch last: PowerShell only defines a function once execution reaches it, so
# this has to sit below every function the branches call.
switch ($Command) {
    "setup"   { Invoke-Setup }
    "start"   { Start-Postgres }
    "stop"    { Stop-Postgres }
    "status"  {
        if (Test-Path (Join-Path $PgDir "bin\pg_ctl.exe")) {
            if (Test-PgRunning) { Write-Host "postgres: RUNNING on :$PgPort" -ForegroundColor Green }
            else                { Write-Host "postgres: stopped" -ForegroundColor Yellow }
        } else                  { Write-Host "postgres: not installed (run setup)" -ForegroundColor Yellow }
    }
    "migrate" {
        Import-DotEnv
        Start-Postgres
        Push-Location (Join-Path $Backend "identity")
        try     { go run ./cmd/identity migrate }
        finally { Pop-Location }
    }
    "serve"   {
        Import-DotEnv
        Start-Postgres
        Push-Location (Join-Path $Backend "identity")
        try     { go run ./cmd/identity serve }
        finally { Pop-Location }
    }
    "studio"  { Invoke-Studio }
    default   { Write-Host "usage: .\dev.ps1 setup|start|stop|status|migrate|serve|studio" }
}
