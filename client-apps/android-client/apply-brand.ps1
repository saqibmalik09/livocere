# Copies identity keys from ../brand.env into gradle.properties so a branch
# switch (zevolive / royal / maxlive) cannot leave the wrong APP_ID / API live.
# Does not print or invent secrets. Missing brand.env = no-op.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
$brandEnv = Join-Path (Split-Path -Parent $root) 'brand.env'
$gradleProps = Join-Path $root 'gradle.properties'

if (-not (Test-Path $brandEnv)) {
    Write-Host 'apply-brand: no ../brand.env, keeping gradle.properties'
    exit 0
}
if (-not (Test-Path $gradleProps)) {
    Write-Host 'apply-brand: gradle.properties missing'
    exit 1
}

$keys = @(
    'APP_NAME', 'APP_WORDMARK', 'APP_TAGLINE', 'APP_ID',
    'SPLASH_MIN_MS', 'API_BASE_URL', 'DEEP_LINK_HOST',
    'GOOGLE_WEB_CLIENT_ID', 'GOOGLE_WEB_CLIENT_ID_RELEASE',
    'GOOGLE_ANDROID_CLIENT_ID', 'GOOGLE_ANDROID_CLIENT_ID_RELEASE'
)

$fromEnv = @{}
foreach ($line in Get-Content $brandEnv) {
    $t = $line.Trim()
    if (-not $t -or $t.StartsWith('#')) { continue }
    if ($t -match '^\s*([A-Za-z0-9_]+)\s*=\s*(.*)$') {
        $fromEnv[$Matches[1]] = $Matches[2]
    }
}

$updated = @()
$lines = Get-Content $gradleProps
$out = foreach ($line in $lines) {
    if ($line -match '^\s*([A-Za-z0-9_]+)\s*=') {
        $k = $Matches[1]
        if ($keys -contains $k -and $fromEnv.ContainsKey($k)) {
            $updated += $k
            "${k}=$($fromEnv[$k])"
            continue
        }
    }
    $line
}
[IO.File]::WriteAllLines($gradleProps, $out)

$name = $fromEnv['APP_NAME']
$id = $fromEnv['APP_ID']
$api = $fromEnv['API_BASE_URL']
Write-Host "apply-brand: gradle.properties <- brand.env ($name / $id / $api)"
if ($updated.Count -eq 0) {
    Write-Host 'apply-brand: warning - no matching keys updated'
}
exit 0
