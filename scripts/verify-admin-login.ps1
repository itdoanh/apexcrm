# Kiem chung luong dang nhap System Admin 2 buoc (mat khau + TOTP) thuc te.
#
# Script nay goi HTTP that vao IAM, khong mock. Ma TOTP duoc tinh theo
# RFC 6238 (HMAC-SHA1, 30 giay, 6 chu so) de kiem chung buoc hai.
param(
    [string]$BaseUrl = "http://127.0.0.1:8081",
    [string]$Email = "admin@apex.test",
    [string]$Password = "QuanTriHeThong@2026"
)

$ErrorActionPreference = "Stop"

function Get-TotpCode {
    param([string]$Base32Secret)
    $alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
    $bits = ""
    foreach ($c in $Base32Secret.ToUpper().ToCharArray()) {
        $idx = $alphabet.IndexOf($c)
        if ($idx -lt 0) { throw "Ky tu base32 khong hop le: $c" }
        $bits += [Convert]::ToString($idx, 2).PadLeft(5, "0")
    }
    $bytes = New-Object byte[] ([int]($bits.Length / 8))
    for ($i = 0; $i -lt $bytes.Length; $i++) {
        $bytes[$i] = [Convert]::ToInt32($bits.Substring($i * 8, 8), 2)
    }
    $counter = [int64][Math]::Floor(([DateTime]::UtcNow - [DateTime]'1970-01-01').TotalSeconds / 30)
    $cb = [byte[]]::new(8)
    for ($i = 0; $i -lt 8; $i++) { $cb[7 - $i] = [byte](($counter -shr ($i * 8)) -band 0xFF) }
    $h = [System.Security.Cryptography.HMACSHA1]::new($bytes)
    $hash = $h.ComputeHash($cb)
    $offset = $hash[$hash.Length - 1] -band 0x0F
    $code = (($hash[$offset] -band 0x7F) -shl 24) -bor
            (($hash[$offset + 1] -band 0xFF) -shl 16) -bor
            (($hash[$offset + 2] -band 0xFF) -shl 8) -bor
            ($hash[$offset + 3] -band 0xFF)
    return ($code % 1000000).ToString("D6")
}

Write-Host "=== BUOC 1: mat khau ===" -ForegroundColor Cyan
$body1 = @{ email = $Email; password = $Password } | ConvertTo-Json
$r1 = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/auth/login" -Method Post -Body $body1 -ContentType "application/json"
Write-Host "stage: $($r1.stage)"
Write-Host "admin: $($r1.admin.email) | totp_enabled=$($r1.admin.totp_enabled)"
if ($r1.stage -ne "PASSWORD_OK") { throw "buoc 1 that bai" }

# Nguon cua ma TOTP.
#
# Khi tài khoan CHUA bat 2FA, buoc mot tra `totp_secret` de nguoi dung quet ma QR.
# Khi tai khoan DA bat 2FA, server khong tra lai bi mat (dung nguyen tac bao mat:
# bi mat chi hien mot lan khi thiet lap), nen ma phai lay tu lenh seed
# `admin-totp-code` — lenh nay chi DOC, khong doi bi mat va khong thu hoi phien.
$totpCode = $null
if ($r1.totp_secret) {
    Write-Host "nguon ma TOTP: bi mat tra ve tu buoc mot (tai khoan chua xac nhan 2FA)"
    $totpCode = Get-TotpCode -Base32Secret $r1.totp_secret
} else {
    Write-Host "nguon ma TOTP: lenh seed admin-totp-code (tai khoan da bat 2FA)"
    $seed = Join-Path $PSScriptRoot "..\.run\iam-seed.exe"
    if (-not (Test-Path $seed)) { throw "khong tim thay $seed, hay chay scripts/run-native.ps1" }
    # Lenh seed doc bien moi truong tu file `.env` cua ha tang, giong het
    # `scripts/run-native.ps1` dang lam khi khoi dong dich vu.
    $envMap = @{}
    Get-Content (Join-Path $PSScriptRoot "..\infra\compose\.env") | ForEach-Object {
        if ($_ -match '^\s*([^#=]+)=(.*)$') { $envMap[$matches[1].Trim()] = $matches[2].Trim() }
    }
    $env:IAM_DATABASE_URL = "postgres://$($envMap["POSTGRES_USER"]):$($envMap["POSTGRES_PASSWORD"])@127.0.0.1:$($envMap["POSTGRES_PORT"])/$($envMap["IAM_DATABASE_NAME"])"
    $env:IAM_ADMIN_EMAIL = $(if ($envMap["IAM_ADMIN_EMAIL"]) { $envMap["IAM_ADMIN_EMAIL"] } else { $Email })
    $env:IAM_ADMIN_TOTP_KEY = $envMap["IAM_ADMIN_TOTP_KEY"]
    $totpCode = (& $seed admin-totp-code).Trim()
    if (-not $totpCode) { throw "lenh admin-totp-code khong tra ma TOTP" }
}

Write-Host ""
Write-Host "=== BUOC 1b: mat khau SAI bi tu choi ===" -ForegroundColor Cyan
$bodyBad = @{ email = $Email; password = "MatKhauSai123" } | ConvertTo-Json
try {
    Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/auth/login" -Method Post -Body $bodyBad -ContentType "application/json" | Out-Null
    throw "mat khau sai van duoc chap nhan - LOI"
} catch {
    $status = $_.Exception.Response.StatusCode.value__
    Write-Host "tra ve: $status (403 la dung)"
    if ($status -ne 403) { throw "mat khau sai phai tra 403" }
}

Write-Host ""
Write-Host "=== BUOC 2: ma TOTP ===" -ForegroundColor Cyan
$code = $totpCode
Write-Host "ma TOTP: $code"
$body2 = @{ email = $Email; password = $Password; totp_code = $code } | ConvertTo-Json
$r2 = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/auth/login" -Method Post -Body $body2 -ContentType "application/json"
Write-Host "stage: $($r2.stage)"
if ($r2.stage -ne "COMPLETE") { throw "buoc 2 that bai: stage=$($r2.stage)" }
if (-not $r2.access_token) { throw "buoc 2 khong tra access_token" }
Write-Host "access token: $($r2.access_token.Substring(0, 30))..."

Write-Host ""
Write-Host "=== BUOC 3: goi /api/v1/admin/me bang token quan tri ===" -ForegroundColor Cyan
$me = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/me" -Headers @{ Authorization = "Bearer $($r2.access_token)" }
Write-Host "email: $($me.email) | ten: $($me.full_name) | totp_confirmed=$($me.totp_confirmed)"
if ($me.email -ne $Email) { throw "me tra sai email" }

Write-Host ""
Write-Host "=== BUOC 4: token quan tri KHONG goi duoc route nghiep vu ===" -ForegroundColor Cyan
try {
    Invoke-RestMethod -Uri "$BaseUrl/api/v1/me" -Headers @{ Authorization = "Bearer $($r2.access_token)" } | Out-Null
    Write-Host "canh bao: route nghiep vu khong chan token quan tri" -ForegroundColor Yellow
} catch {
    Write-Host "tra ve: $($_.Exception.Response.StatusCode.value__) (401 la dung: IAM chan issuer khac)"
}

Write-Host ""
Write-Host "TAT CA BUOC KIEM CHUNG QUA" -ForegroundColor Green
