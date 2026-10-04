# Pulls the dashboard brand (Settings -> Branding) into the next APK build:
# the home-screen label and the launcher icon. Android reads both from the
# installed APK, so they can only follow the dashboard on a rebuild; every
# in-app surface follows it live through /v1/config.
#
# Writes app/brand/brand.properties (APP_NAME) and
# app/brand/res/drawable/ic_launcher_foreground.png. Never fails the build:
# on any error the previous sync (or the shipped icon and name) stays.
param([string]$ApiBase = $env:API_BASE_URL)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
$out = Join-Path $root 'app\brand'

function Read-GradleProp([string]$key) {
    $file = Join-Path $root 'gradle.properties'
    if (-not (Test-Path $file)) { return '' }
    foreach ($line in Get-Content $file) {
        if ($line -match "^\s*$key\s*=\s*(.+?)\s*$") { return $Matches[1] }
    }
    return ''
}

try {
    if (-not $ApiBase) { $ApiBase = Read-GradleProp 'API_BASE_URL' }
    if (-not $ApiBase) { Write-Host 'sync-brand: no API_BASE_URL, keeping current brand'; exit 0 }
    $ApiBase = $ApiBase.TrimEnd('/')

    $cfg = Invoke-RestMethod -Uri "$ApiBase/v1/config" -TimeoutSec 10
    New-Item -ItemType Directory -Force $out | Out-Null

    $name = "$($cfg.app_name)".Trim()
    if ($name) {
        # Properties escaping: backslash first, then the separators.
        $esc = $name.Replace('\', '\\').Replace('=', '\=').Replace(':', '\:')
        [IO.File]::WriteAllText((Join-Path $out 'brand.properties'), "APP_NAME=$esc`n", [Text.UTF8Encoding]::new($false))
        Write-Host "sync-brand: launcher name '$name'"
    }

    $resDir = Join-Path $out 'res\drawable'
    $icon = Join-Path $resDir 'ic_launcher_foreground.png'
    $key = "$($cfg.logo_key)".Trim()
    $media = "$($cfg.media_base_url)".TrimEnd('/')
    if (-not $key -or -not $media) {
        # Logo cleared on the dashboard: fall back to the shipped icon.
        if (Test-Path $icon) { Remove-Item $icon -Force }
        Write-Host 'sync-brand: no dashboard logo, shipped launcher icon'
        exit 0
    }

    $tmp = Join-Path $env:TEMP "brand-logo-$PID"
    Invoke-WebRequest -Uri "$media/$key" -OutFile $tmp -TimeoutSec 20 -UseBasicParsing

    # Adaptive icons mask a 108dp layer down to its centre 72dp circle/squircle,
    # so the logo is drawn at 66% on a transparent 432px canvas to stay whole.
    Add-Type -AssemblyName System.Drawing
    $src = [Drawing.Image]::FromFile($tmp)
    try {
        $edge = 432
        $box = [int]($edge * 0.66)
        $scale = [Math]::Min($box / $src.Width, $box / $src.Height)
        $w = [int]($src.Width * $scale); $h = [int]($src.Height * $scale)
        $bmp = New-Object Drawing.Bitmap $edge, $edge, ([Drawing.Imaging.PixelFormat]::Format32bppArgb)
        $g = [Drawing.Graphics]::FromImage($bmp)
        $g.InterpolationMode = [Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
        $g.SmoothingMode = [Drawing.Drawing2D.SmoothingMode]::HighQuality
        $g.Clear([Drawing.Color]::Transparent)
        $g.DrawImage($src, [int](($edge - $w) / 2), [int](($edge - $h) / 2), $w, $h)
        $g.Dispose()
        New-Item -ItemType Directory -Force $resDir | Out-Null
        $bmp.Save($icon, [Drawing.Imaging.ImageFormat]::Png)
        $bmp.Dispose()
    } finally {
        $src.Dispose()
        Remove-Item $tmp -Force -ErrorAction SilentlyContinue
    }
    Write-Host 'sync-brand: launcher icon from dashboard logo'
} catch {
    Write-Host "sync-brand: skipped ($($_.Exception.Message)); keeping current brand"
}
exit 0
