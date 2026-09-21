# End-to-end smoke test against a running identity service.
#
# Every response is the same envelope, so there is one way to read a success and one
# way to read a failure:
#
#   { statusCode, error: false, message, data: { ... } }
#   { statusCode, error: true,  message, code: "duplicate_email", data: {} }
#
# Usage:  .\smoke.ps1                      (local, http://127.0.0.1:8081)
#         .\smoke.ps1 https://api.smilee.online
#
# Works on Windows PowerShell 5.1 and PowerShell 7.
param([string]$BaseUrl = "http://127.0.0.1:8081")

$ErrorActionPreference = "Stop"
$Base = $BaseUrl.TrimEnd('/')
$Pass = 0
$Fail = 0

function Step($name, [scriptblock]$body) {
    try {
        & $body
        $script:Pass++
        Write-Host "PASS  $name" -ForegroundColor Green
    } catch {
        $script:Fail++
        Write-Host "FAIL  $name -> $($_.Exception.Message)" -ForegroundColor Red
    }
}

# Invoke-RestMethod surfaces a 4xx body differently across PowerShell versions:
# 7 fills ErrorDetails, 5.1 leaves it on the raw response stream.
function Read-ErrorBody($err) {
    if ($err.ErrorDetails -and $err.ErrorDetails.Message) {
        return $err.ErrorDetails.Message
    }
    $resp = $err.Exception.Response
    if (-not $resp) { throw $err.Exception }
    $reader = New-Object System.IO.StreamReader($resp.GetResponseStream())
    $text = $reader.ReadToEnd()
    $reader.Close()
    return $text
}

function Get-Json($path, $token) {
    $headers = @{}
    if ($token) { $headers["Authorization"] = "Bearer $token" }
    Invoke-RestMethod -Method Get -Uri "$Base$path" -Headers $headers
}

function Post($path, $obj, $token) {
    $headers = @{}
    if ($token) { $headers["Authorization"] = "Bearer $token" }
    Invoke-RestMethod -Method Post -Uri "$Base$path" -Headers $headers `
        -ContentType "application/json" -Body ($obj | ConvertTo-Json -Compress -Depth 6)
}

# Asserts the call fails with a specific machine code. Retries through
# `rate_limited`, which is a property of the limiter rather than of the case
# under test.
function PostExpectError($path, $obj, $expectedCode, $token) {
    for ($try = 1; $try -le 6; $try++) {
        try {
            Post $path $obj $token | Out-Null
            throw "expected error '$expectedCode' but the call succeeded"
        } catch {
            if ($_.Exception.Message -like "expected error*") { throw }
            $raw = Read-ErrorBody $_
            $body = $raw | ConvertFrom-Json
            if ($body.code -eq $expectedCode) { return }
            if ($body.code -eq "rate_limited" -and $try -lt 6) {
                Start-Sleep -Seconds 2
                continue
            }
            throw "expected '$expectedCode', got '$($body.code)' ($raw)"
        }
    }
}

$stamp    = Get-Random -Maximum 999999
$user     = "smoke$stamp"
$email    = "smoke$stamp@example.com"
$pass     = "sup3r-secret"
$device   = @{ key = "smoke-device-$stamp-0123456789"; platform = "android"; model = "Pixel 9" }
$session  = $null
$rotated  = $null

Write-Host "Target: $Base" -ForegroundColor Cyan
Write-Host ""

# ─── bootstrap and reference data ────────────────────────────────────────────

Step "GET /v1/config answers in the envelope" {
    $r = Get-Json "/v1/config"
    if ($r.error) { throw "error flag set: $($r.message)" }
    if ($r.statusCode -ne 200) { throw "statusCode $($r.statusCode)" }
    if (-not $r.data.app_name) { throw "no app_name" }
    # 72-day sliding session = 1728h. session_hours is ceil(TTL / 1h).
    if ($r.data.session_hours -ne 1728) { throw "session_hours is $($r.data.session_hours), expected 1728" }
    if (-not $r.data.session_slide) { throw "session_slide is off; expected sliding refresh on" }
}

Step "an unknown path 404s in the envelope, not as plain text" {
    try {
        Get-Json "/v1/definitely-not-a-route" | Out-Null
        throw "expected 404"
    } catch {
        if ($_.Exception.Message -eq "expected 404") { throw }
        $body = Read-ErrorBody $_ | ConvertFrom-Json
        if ($body.code -ne "not_found") { throw "expected not_found, got '$($body.code)'" }
    }
}

Step "GET /v1/countries returns a keyset list at data.items" {
    $r = Get-Json "/v1/countries"
    if ($r.data.items.Count -lt 200) { throw "only $($r.data.items.Count) countries" }
    $pk = $r.data.items | Where-Object { $_.iso2 -eq "PK" }
    if (-not $pk) { throw "PK missing" }
    if ($pk.id -ne 586 -or $pk.phone_code -ne 92) {
        throw "PK is id=$($pk.id) phone_code=$($pk.phone_code), expected 586/92"
    }
}

Step "a country resolves from iso2, numeric id, name and phone code" {
    foreach ($q in @("PK", "PAK", "586", "Pakistan", "92")) {
        $r = Get-Json "/v1/countries/resolve?q=$q"
        if ($r.data.country.iso2 -ne "PK") { throw "q=$q resolved to $($r.data.country.iso2)" }
    }
    $byPhone = Get-Json "/v1/countries/resolve?phone=%2B923001234567"
    if ($byPhone.data.country.iso2 -ne "PK") { throw "phone resolved to $($byPhone.data.country.iso2)" }
}

# ─── signup ──────────────────────────────────────────────────────────────────

Step "signup with email creates an account with tokens, roles and country" {
    $r = Post "/v1/auth/signup" @{
        full_name = "Smoke Tester"; username = $user; email = $email
        password = $pass; country = "PK"; location = "Lahore"; device = $device
    }
    if ($r.statusCode -ne 201) { throw "statusCode $($r.statusCode)" }
    if (-not $r.data.tokens.access_token -or -not $r.data.tokens.refresh_token) { throw "missing tokens" }
    if ($r.data.tokens.refresh_expires_in -lt 250000) {
        throw "refresh window is $($r.data.tokens.refresh_expires_in)s, expected ~72h"
    }
    if ($r.data.user.country.iso2 -ne "PK" -or $r.data.user.country.phone_code -ne 92) {
        throw "country not saved as PK/92"
    }
    if ($r.data.roles -notcontains "user") { throw "default role missing: $($r.data.roles -join ',')" }
    if ($r.data.permissions -notcontains "feed.post_video") {
        throw "role permissions not resolved: $($r.data.permissions -join ',')"
    }
    $script:session = $r.data
}

Step "duplicate email is rejected" {
    PostExpectError "/v1/auth/signup" @{
        full_name = "Dup"; username = "dup$stamp"; email = $email
        password = $pass; country = "PK"; device = $device
    } "duplicate_email"
}

Step "duplicate username is rejected" {
    PostExpectError "/v1/auth/signup" @{
        full_name = "Dup"; username = $user; email = "other$stamp@example.com"
        password = $pass; country = "PK"; device = $device
    } "duplicate_username"
}

Step "weak password is rejected" {
    PostExpectError "/v1/auth/signup" @{
        full_name = "Weak"; username = "weak$stamp"; email = "weak$stamp@example.com"
        password = "short"; country = "PK"; device = $device
    } "weak_password"
}

Step "an unknown country is rejected" {
    PostExpectError "/v1/auth/signup" @{
        full_name = "Nowhere"; username = "nowhere$stamp"; email = "nowhere$stamp@example.com"
        password = $pass; country = "ZZ"; device = $device
    } "invalid_country"
}

# ─── login ───────────────────────────────────────────────────────────────────

Step "login works with email, and with username, through one endpoint" {
    foreach ($id in @($email, $user)) {
        $r = Post "/v1/auth/login" @{ identifier = $id; password = $pass; device = $device }
        if ($r.data.user.username -ne $user) { throw "identifier '$id' returned $($r.data.user.username)" }
    }
}

Step "wrong password is rejected (and logged)" {
    PostExpectError "/v1/auth/login" @{ identifier = $email; password = "wrong-password"; device = $device } "bad_credentials"
}

# ─── session identity ────────────────────────────────────────────────────────

Step "GET /v1/auth/me returns identity and authority for the bearer token" {
    $r = Get-Json "/v1/auth/me" $session.tokens.access_token
    if ($r.data.user.username -ne $user) { throw "wrong user" }
    if ($r.data.user.id -ne $session.user.id) { throw "id changed between signup and me" }
    if ($r.data.roles -notcontains "user") { throw "roles missing" }
}

Step "GET /v1/auth/me without a token is rejected" {
    try {
        Get-Json "/v1/auth/me" | Out-Null
        throw "expected unauthorized"
    } catch {
        if ($_.Exception.Message -eq "expected unauthorized") { throw }
        $body = Read-ErrorBody $_ | ConvertFrom-Json
        if ($body.code -ne "unauthorized") { throw "expected unauthorized, got '$($body.code)'" }
    }
}

Step "a permission-gated route is forbidden for a plain user" {
    try {
        Get-Json "/v1/rbac/catalog" $session.tokens.access_token | Out-Null
        throw "expected forbidden"
    } catch {
        if ($_.Exception.Message -eq "expected forbidden") { throw }
        $body = Read-ErrorBody $_ | ConvertFrom-Json
        if ($body.code -ne "forbidden") { throw "expected forbidden, got '$($body.code)'" }
    }
}

# ─── refresh rotation ────────────────────────────────────────────────────────

Step "refresh rotates the token" {
    $r = Post "/v1/auth/refresh" @{ refresh_token = $session.tokens.refresh_token }
    if ($r.data.tokens.refresh_token -eq $session.tokens.refresh_token) { throw "token not rotated" }
    $script:rotated = $r.data
}

Step "replaying the OLD refresh token kills the family" {
    PostExpectError "/v1/auth/refresh" @{ refresh_token = $session.tokens.refresh_token } "invalid_session"
}

Step "the rotated token is also dead after reuse detection" {
    PostExpectError "/v1/auth/refresh" @{ refresh_token = $rotated.tokens.refresh_token } "invalid_session"
}

Step "fresh login then logout revokes the session" {
    $r = Post "/v1/auth/login" @{ identifier = $email; password = $pass; device = $device }
    Post "/v1/auth/logout" @{ refresh_token = $r.data.tokens.refresh_token } | Out-Null
    PostExpectError "/v1/auth/refresh" @{ refresh_token = $r.data.tokens.refresh_token } "invalid_session"
}

# ─── recovery ────────────────────────────────────────────────────────────────

Step "find-account returns a masked destination, never the address" {
    $r = Post "/v1/auth/find-account" @{ identifier = $user }
    if (-not $r.data.found) { throw "account not found by username" }
    if ($r.data.masked_to -eq $email) { throw "returned the full address" }
    if ($r.data.masked_to -notlike "*@example.com") { throw "masked_to looks wrong: $($r.data.masked_to)" }
}

Step "find-account cannot be used to enumerate accounts" {
    $r = Post "/v1/auth/find-account" @{ identifier = "definitely-not-a-user-$stamp" }
    if ($r.error) { throw "an unknown identifier must not be an error" }
    if ($r.data.found) { throw "reported a nonexistent account as found" }
}

Step "forgot-password answers identically for known and unknown accounts" {
    $known = Post "/v1/auth/password/forgot" @{ identifier = $email }
    $unknown = Post "/v1/auth/password/forgot" @{ identifier = "nobody-$stamp@example.com" }
    if (-not $known.data.sent -or -not $unknown.data.sent) { throw "sent flag differs" }
    if ($known.statusCode -ne $unknown.statusCode) { throw "status differs" }
}

Step "a wrong reset code is rejected" {
    PostExpectError "/v1/auth/password/reset" @{
        identifier = $email; code = "000000"
        new_password = "brand-new-pass1"; confirm_password = "brand-new-pass1"
    } "invalid_code"
}

Step "mismatched passwords are rejected before the code is spent" {
    PostExpectError "/v1/auth/password/reset" @{
        identifier = $email; code = "123456"
        new_password = "brand-new-pass1"; confirm_password = "different-pass1"
    } "password_mismatch"
}

# ─── device limits ───────────────────────────────────────────────────────────

Step "device account limit blocks the 4th account on one device" {
    $blocked = $false
    foreach ($i in 2..4) {
        for ($try = 1; $try -le 6; $try++) {
            try {
                Post "/v1/auth/signup" @{
                    full_name = "Extra $i"; username = "extra$stamp$i"; email = "extra$stamp$i@example.com"
                    password = $pass; country = "PK"; device = $device
                } | Out-Null
                break
            } catch {
                $raw = Read-ErrorBody $_
                $body = $raw | ConvertFrom-Json
                if ($body.code -eq "device_limit") { $blocked = $true; break }
                if ($body.code -eq "rate_limited" -and $try -lt 6) {
                    Start-Sleep -Seconds 2
                    continue
                }
                throw "unexpected error '$($body.code)' ($raw)"
            }
        }
        if ($blocked) { break }
    }
    if (-not $blocked) { throw "device limit never enforced" }
}

Step "password activation on an account that already has one is a conflict" {
    $r = Post "/v1/auth/login" @{ identifier = $email; password = $pass; device = $device }
    PostExpectError "/v1/auth/password/activate" @{
        new_password = "another-pass1"; confirm_password = "another-pass1"
    } "already_active" $r.data.tokens.access_token
}

Write-Host ""
Write-Host "Results: $Pass passed, $Fail failed" -ForegroundColor $(if ($Fail -eq 0) { "Green" } else { "Red" })
exit $Fail
