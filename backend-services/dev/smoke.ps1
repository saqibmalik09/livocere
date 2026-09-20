# End-to-end smoke test against a running identity service (:8081).
# Works on Windows PowerShell 5.1 and PowerShell 7.
$ErrorActionPreference = "Stop"
$Base = "http://127.0.0.1:8081"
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

function Read-ErrorBody($err) {
    if ($err.ErrorDetails -and $err.ErrorDetails.Message) {
        return $err.ErrorDetails.Message
    }
    $resp = $err.Exception.Response
    if (-not $resp) { throw $err.Exception }
    $stream = $resp.GetResponseStream()
    $reader = New-Object System.IO.StreamReader($stream)
    $text = $reader.ReadToEnd()
    $reader.Close()
    return $text
}

function Post($path, $obj) {
    Invoke-RestMethod -Method Post -Uri "$Base$path" -ContentType "application/json" -Body ($obj | ConvertTo-Json -Compress -Depth 6)
}

function PostExpectError($path, $obj, $expectedCode) {
    try {
        Post $path $obj | Out-Null
        throw "expected error '$expectedCode' but call succeeded"
    } catch {
        if ($_.Exception.Message -like "expected error*") { throw }
        $raw = Read-ErrorBody $_
        $body = $raw | ConvertFrom-Json
        if ($body.error.code -ne $expectedCode) {
            throw "expected '$expectedCode', got '$($body.error.code)' ($raw)"
        }
    }
}

$stamp  = Get-Random -Maximum 999999
$user   = "smoke$stamp"
$email  = "smoke$stamp@example.com"
$device = @{ key = "smoke-device-$stamp-0123456789"; platform = "android"; model = "Pixel 9" }
$session = $null

Step "GET /v1/config returns app name" {
    $cfg = Invoke-RestMethod "$Base/v1/config"
    if (-not $cfg.data.app_name) { throw "no app_name" }
}

Step "signup with email creates account" {
    $r = Post "/v1/auth/signup" @{
        full_name = "Smoke Tester"; username = $user; email = $email
        password = "sup3r-secret"; country = "PK"; location = "Lahore"; device = $device
    }
    if (-not $r.data.access_token -or -not $r.data.refresh_token) { throw "missing tokens" }
    $script:session = $r.data
}

Step "duplicate email is rejected" {
    PostExpectError "/v1/auth/signup" @{
        full_name = "Dup"; username = "dup$stamp"; email = $email
        password = "sup3r-secret"; device = $device
    } "duplicate_email"
}

Step "duplicate username is rejected" {
    PostExpectError "/v1/auth/signup" @{
        full_name = "Dup"; username = $user; email = "other$stamp@example.com"
        password = "sup3r-secret"; device = $device
    } "duplicate_username"
}

Step "weak password is rejected" {
    PostExpectError "/v1/auth/signup" @{
        full_name = "Weak"; username = "weak$stamp"; email = "weak$stamp@example.com"
        password = "short"; device = $device
    } "weak_password"
}

Step "login with EMAIL works" {
    $r = Post "/v1/auth/login" @{ identifier = $email; password = "sup3r-secret"; device = $device }
    if ($r.data.username -ne $user) { throw "wrong user" }
}

Step "login with USERNAME works" {
    $r = Post "/v1/auth/login" @{ identifier = $user; password = "sup3r-secret"; device = $device }
    if ($r.data.username -ne $user) { throw "wrong user" }
}

Step "wrong password is rejected (and logged)" {
    PostExpectError "/v1/auth/login" @{ identifier = $email; password = "wrong-password"; device = $device } "bad_credentials"
}

Step "refresh rotates the token" {
    $r = Post "/v1/auth/refresh" @{ refresh_token = $session.refresh_token }
    if ($r.data.refresh_token -eq $session.refresh_token) { throw "token not rotated" }
    $script:rotated = $r.data
}

Step "replaying the OLD refresh token kills the family" {
    PostExpectError "/v1/auth/refresh" @{ refresh_token = $session.refresh_token } "invalid_session"
}

Step "the rotated token is also dead after reuse detection" {
    PostExpectError "/v1/auth/refresh" @{ refresh_token = $rotated.refresh_token } "invalid_session"
}

Step "fresh login then logout revokes the session" {
    $r = Post "/v1/auth/login" @{ identifier = $email; password = "sup3r-secret"; device = $device }
    Post "/v1/auth/logout" @{ refresh_token = $r.data.refresh_token } | Out-Null
    PostExpectError "/v1/auth/refresh" @{ refresh_token = $r.data.refresh_token } "invalid_session"
}

Step "device account limit blocks 4th account on same device" {
    $blocked = $false
    foreach ($i in 2..4) {
        $tries = 0
        while ($true) {
            $tries++
            try {
                Post "/v1/auth/signup" @{
                    full_name = "Extra $i"; username = "extra$stamp$i"; email = "extra$stamp$i@example.com"
                    password = "sup3r-secret"; device = $device
                } | Out-Null
                break
            } catch {
                $raw = Read-ErrorBody $_
                $body = $raw | ConvertFrom-Json
                if ($body.error.code -eq "device_limit") { $blocked = $true; break }
                if ($body.error.code -eq "rate_limited" -and $tries -lt 6) {
                    Start-Sleep -Seconds 2
                    continue
                }
                throw "unexpected error '$($body.error.code)' ($raw)"
            }
        }
        if ($blocked) { break }
    }
    if (-not $blocked) { throw "device limit never enforced" }
}

Step "password activation on an already-password account returns already_active" {
    $r = Post "/v1/auth/login" @{ identifier = $email; password = "sup3r-secret"; device = $device }
    try {
        Invoke-RestMethod -Method Post -Uri "$Base/v1/auth/password/activate" `
            -ContentType "application/json" `
            -Headers @{ Authorization = "Bearer $($r.data.access_token)" } `
            -Body (@{ new_password = "another-pass1"; confirm_password = "another-pass1" } | ConvertTo-Json -Compress)
        throw "expected already_active"
    } catch {
        if ($_.Exception.Message -eq "expected already_active") { throw }
        $raw = Read-ErrorBody $_
        $body = $raw | ConvertFrom-Json
        if ($body.error.code -ne "already_active") { throw "expected already_active, got '$($body.error.code)'" }
    }
}

Write-Host ""
Write-Host "Results: $Pass passed, $Fail failed" -ForegroundColor $(if ($Fail -eq 0) { "Green" } else { "Red" })
exit $Fail
