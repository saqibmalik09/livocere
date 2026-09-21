# Windows server / same-machine deploy. Does not start or stop MySQL, phpMyAdmin, or Laravel.
#
# Ports: Postgres 54329 (already used by portable PG here), API 8081, pgweb 5050.
# User: electronicwave / simplepassword123  — never root.
#
#   powershell -ExecutionPolicy Bypass -File .\deploy-server.ps1

$ErrorActionPreference = "Stop"
$Root    = Split-Path -Parent $PSCommandPath
$Backend = Split-Path -Parent $Root
$PgDir   = Join-Path $Root "pgsql"
$PgData  = Join-Path $Root "pgdata"
$PgLog   = Join-Path $Root "pg.log"
$PgPort  = 54329
$ApiPort = 8081
$Studio  = 5050
$DbName  = "xani"
$DbUser  = "electronicwave"
$DbPass  = "simplepassword123"
$Psql    = Join-Path $PgDir "bin\psql.exe"
$PgCtl   = Join-Path $PgDir "bin\pg_ctl.exe"
$EnvFile = Join-Path $Root ".env"

function Write-Step($m) { Write-Host ">> $m" -ForegroundColor Cyan }

if (-not (Test-Path $PgCtl)) {
    throw "Portable Postgres missing. Run .\dev.ps1 setup first (MySQL is not used)."
}

Write-Step "start Postgres on :$PgPort (MySQL 3306 left alone)"
$st = & $PgCtl status -D $PgData 2>&1
if ($LASTEXITCODE -ne 0) {
    & cmd /c "`"$PgCtl`" start -D `"$PgData`" -l `"$PgLog`" -o `"-p $PgPort`" -w > NUL 2>&1"
}

Write-Step "create role $DbUser (not root) with ALL on $DbName"
& $Psql -h 127.0.0.1 -p $PgPort -U xani -d postgres -v ON_ERROR_STOP=1 -c @"
DO `$`$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '$DbUser') THEN
    CREATE ROLE $DbUser LOGIN PASSWORD '$DbPass';
  ELSE
    ALTER ROLE $DbUser LOGIN PASSWORD '$DbPass';
  END IF;
END
`$`$;
"@
$exists = (& $Psql -h 127.0.0.1 -p $PgPort -U xani -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='$DbName'").Trim()
if ($exists -ne "1") {
    & $Psql -h 127.0.0.1 -p $PgPort -U xani -d postgres -c "CREATE DATABASE $DbName OWNER $DbUser"
}
& $Psql -h 127.0.0.1 -p $PgPort -U xani -d postgres -c "ALTER DATABASE $DbName OWNER TO $DbUser; GRANT ALL PRIVILEGES ON DATABASE $DbName TO $DbUser;"
& $Psql -h 127.0.0.1 -p $PgPort -U xani -d $DbName -v ON_ERROR_STOP=1 -c @"
GRANT ALL ON SCHEMA public TO $DbUser;
ALTER SCHEMA public OWNER TO $DbUser;
GRANT ALL ON ALL TABLES IN SCHEMA public TO $DbUser;
GRANT ALL ON ALL SEQUENCES IN SCHEMA public TO $DbUser;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON TABLES TO $DbUser;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON SEQUENCES TO $DbUser;
"@

$env:PATH = "C:\Program Files\Go\bin;" + $env:PATH
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "Go is not installed. winget install --id GoLang.Go -e"
}

$seed = ""
if (Test-Path $EnvFile) {
    $line = Get-Content $EnvFile | Where-Object { $_ -match "^PASETO_SEED=" } | Select-Object -First 1
    if ($line) { $seed = ($line -split "=", 2)[1] }
}
if (-not $seed) {
    $seed = go run (Join-Path $Backend "identity\cmd\identity") keygen | ForEach-Object {
        if ($_ -match "^PASETO_SEED=(.+)$") { $Matches[1] }
    }
}

$url = "postgres://${DbUser}:${DbPass}@127.0.0.1:${PgPort}/${DbName}?sslmode=disable"
@(
    "IDENTITY_ADDR=127.0.0.1:$ApiPort"
    "IDENTITY_DB_URL=$url"
    "PASETO_SEED=$seed"
    "CELL_ID=0"
    "WORKER_ID=0"
    "GOOGLE_CLIENT_IDS=478634587205-js6vd3832ag5sdtkndi9b9cjt2ad6feg.apps.googleusercontent.com,478634587205-kj50e24sv6buu7m66jhprl6ca73hk1ao.apps.googleusercontent.com"
) | Set-Content -Path $EnvFile -Encoding ascii
Write-Step "wrote $EnvFile (user $DbUser, api :$ApiPort)"

Get-Content $EnvFile | Where-Object { $_ -match "^\s*[^#].*=" } | ForEach-Object {
    $n, $v = $_ -split "=", 2
    [Environment]::SetEnvironmentVariable($n.Trim(), $v.Trim(), "Process")
}

Write-Step "migrate + build"
Push-Location (Join-Path $Backend "identity")
try {
    go run ./cmd/identity migrate
    go build -o (Join-Path $Backend "identity-server.exe") ./cmd/identity
} finally { Pop-Location }

Write-Step "API: http://127.0.0.1:$ApiPort/healthz"
Write-Step "Viewer: run  .\dev.ps1 studio   then open http://127.0.0.1:$Studio/"
Write-Step "Start API:  `$env:IDENTITY_DB_URL='$url'; ..\identity-server.exe serve"
Write-Host ""
Write-Host "Next:" -ForegroundColor Yellow
Write-Host "  1. Leave this window, start API:"
Write-Host "     cd $Backend"
Write-Host "     Get-Content dev\.env | % { if (`$_ -match '^([^#=]+)=(.*)$') { set-item env:`$(`$matches[1]) `$matches[2] } }"
Write-Host "     .\identity-server.exe serve"
Write-Host "  2. Other window:  cd $Root ; .\dev.ps1 studio"
Write-Host "  3. Browser: http://127.0.0.1:$ApiPort/v1/config  and  http://127.0.0.1:$Studio/"
