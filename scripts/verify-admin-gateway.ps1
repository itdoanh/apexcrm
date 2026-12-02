# Kiem chung route System Admin qua Gateway/BFF.
#
# Kiem tra ba ranh gioi phan tach danh tinh (Strict Identity Separation,
# `yeucau.md` §2.1):
#
#   1. Route dang nhap quan tri cong khai.
#   2. Token quan tri goi duoc route quan tri.
#   3. Token quan tri KHONG goi duoc route nghiep vu.
#   4. Token nghiep vu KHONG goi duoc route quan tri.
param(
    [string]$GatewayUrl = "http://127.0.0.1:8080",
    [string]$IamUrl = "http://127.0.0.1:8081",
    [string]$Email = "admin@apex.test",
    [string]$Password = "QuanTriHeThong@2026",
    # Bí mật TOTP đã biết. Bắt buộc khi 2FA đã được xác nhận: server không
    # trả lại bí mật sau khi xác nhận (đúng nguyên tắc bảo mật).
    #
    # Nếu để trống, script lấy mã TOTP hiện tại từ lệnh seed
    # `admin-totp-code` (chỉ đọc, không đổi bí mật, không thu hồi phiên).
    [string]$TotpSecret = ""
)
$ErrorActionPreference = "Stop"

function Get-TotpCode {
    param([string]$Base32Secret)
    $alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
    $bits = ""
    foreach ($c in $Base32Secret.ToUpper().ToCharArray()) {
        $bits += [Convert]::ToString($alphabet.IndexOf($c), 2).PadLeft(5, "0")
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

Write-Host "=== 1. Dang nhap qua IAM (lay token quan tri) ===" -ForegroundColor Cyan
$b1 = @{ email = $Email; password = $Password } | ConvertTo-Json
$r1 = Invoke-RestMethod -Uri "$IamUrl/api/v1/admin/auth/login" -Method Post -Body $b1 -ContentType "application/json"
Write-Host "buoc 1 stage=$($r1.stage)"

# Nguon ma TOTP.
#
# Neu 2FA chua duoc xac nhan, buoc mot tra `totp_secret` de quet ma QR.
# Neu 2FA da duoc xac nhan, server khong tra lai secret (dung bao mat), nen ma
# phai lay tu lenh seed `admin-totp-code` — lenh nay chi DOC, khong doi bi mat
# va khong thu hoi phien dang mo.
$code = $null
if ($r1.totp_secret) {
    Write-Host "nguon ma TOTP: bi mat tra ve tu buoc mot"
    $code = Get-TotpCode -Base32Secret $r1.totp_secret
} elseif ($TotpSecret) {
    Write-Host "nguon ma TOTP: tham so -TotpSecret"
    $code = Get-TotpCode -Base32Secret $TotpSecret
} else {
    Write-Host "nguon ma TOTP: lenh seed admin-totp-code"
    $seed = Join-Path $PSScriptRoot "..\.run\iam-seed.exe"
    if (-not (Test-Path $seed)) { throw "khong tim thay $seed, hay chay scripts/run-native.ps1" }
    $envMap = @{}
    Get-Content (Join-Path $PSScriptRoot "..\infra\compose\.env") | ForEach-Object {
        if ($_ -match '^\s*([^#=]+)=(.*)$') { $envMap[$matches[1].Trim()] = $matches[2].Trim() }
    }
    $env:IAM_DATABASE_URL = "postgres://$($envMap["POSTGRES_USER"]):$($envMap["POSTGRES_PASSWORD"])@127.0.0.1:$($envMap["POSTGRES_PORT"])/$($envMap["IAM_DATABASE_NAME"])"
    $env:IAM_ADMIN_EMAIL = $(if ($envMap["IAM_ADMIN_EMAIL"]) { $envMap["IAM_ADMIN_EMAIL"] } else { $Email })
    $env:IAM_ADMIN_TOTP_KEY = $envMap["IAM_ADMIN_TOTP_KEY"]
    $code = (& $seed admin-totp-code).Trim()
    if (-not $code) { throw "lenh admin-totp-code khong tra ma TOTP" }
}
$b2 = @{ email = $Email; password = $Password; totp_code = $code } | ConvertTo-Json
$r2 = Invoke-RestMethod -Uri "$IamUrl/api/v1/admin/auth/login" -Method Post -Body $b2 -ContentType "application/json"
$token = $r2.access_token
Write-Host "token quan tri da lay (stage=$($r2.stage))"

Write-Host ""
Write-Host "=== 2. Route /api/v1/admin/me qua Gateway voi token quan tri ===" -ForegroundColor Cyan
$me = Invoke-RestMethod -Uri "$GatewayUrl/api/v1/admin/me" -Headers @{ Authorization = "Bearer $token" }
Write-Host "email: $($me.email) | totp_confirmed=$($me.totp_confirmed)"
if ($me.email -ne $Email) { throw "Gateway tra sai email" }

Write-Host ""
Write-Host "=== 3. Route dang nhap quan tri qua Gateway khong can token ===" -ForegroundColor Cyan
$bl = @{ email = $Email; password = $Password } | ConvertTo-Json
$rl = Invoke-RestMethod -Uri "$GatewayUrl/api/v1/admin/auth/login" -Method Post -Body $bl -ContentType "application/json"
Write-Host "stage: $($rl.stage)"
if ($rl.stage -ne "PASSWORD_OK") { throw "route dang nhap quan tri qua Gateway that bai" }

Write-Host ""
Write-Host "=== 4. Token quan tri KHONG goi duoc route nghiep vu qua Gateway ===" -ForegroundColor Cyan
try {
    Invoke-RestMethod -Uri "$GatewayUrl/api/v1/me" -Headers @{ Authorization = "Bearer $token" } | Out-Null
    throw "token quan tri van goi duoc route nghiep vu - LOI"
} catch {
    $status = $_.Exception.Response.StatusCode.value__
    Write-Host "tra ve: $status (403 la dung)"
    if ($status -ne 403) { throw "phai tra 403, nhan $status" }
}

Write-Host ""
Write-Host "=== 5. Route quan tri KHONG nhan token nghiep vu ===" -ForegroundColor Cyan
$userToken = $null
try {
    $dev = Invoke-RestMethod -Uri "$IamUrl/api/v1/auth/dev" -Method Post -Body (@{email="ceo@apex.test"} | ConvertTo-Json) -ContentType "application/json"
    $userToken = $dev.access_token
} catch {
    Write-Host "khong lay duoc token nghiep vu (dev login tat): $status" -ForegroundColor Yellow
}
if ($userToken) {
    try {
        Invoke-RestMethod -Uri "$GatewayUrl/api/v1/admin/me" -Headers @{ Authorization = "Bearer $userToken" } | Out-Null
        throw "token nghiep vu van goi duoc route quan tri - LOI"
    } catch {
        $status = $_.Exception.Response.StatusCode.value__
        Write-Host "tra ve: $status (403 la dung)"
        if ($status -ne 403) { throw "phai tra 403, nhan $status" }
    }
}

Write-Host ""
Write-Host "=== 6. DANG XUAT QUAN TRI: token bi thu hoi ngay ===" -ForegroundColor Cyan
$logout = Invoke-RestMethod -Uri "$GatewayUrl/api/v1/admin/auth/logout" -Method Post -Headers @{ Authorization = "Bearer $token" } -ContentType "application/json"
Write-Host "success: $($logout.success)"
try {
    Invoke-RestMethod -Uri "$GatewayUrl/api/v1/admin/me" -Headers @{ Authorization = "Bearer $token" } | Out-Null
    throw "token quan tri van dung duoc sau khi dang xuat - LOI"
} catch {
    $status = $_.Exception.Response.StatusCode.value__
    Write-Host "tra ve: $status (401 la dung)"
    if ($status -ne 401) { throw "phai tra 401, nhan $status" }
}

Write-Host ""
Write-Host "TAT CA KIEM CHUNG QUA" -ForegroundColor Green
