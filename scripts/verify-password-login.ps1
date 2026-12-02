# Kiem chung thuc te 4 yeu cau cua nguoi dung ve dang nhap va quan ly nhan su.
#
# Script goi HTTP that vao IAM (khong mock):
#   1. Cai hạn luu tru dang nhap (toi da 360 ngay) cho ca nhan su va quan tri.
#   2. Admin xem moi thong tin moi nhan su va doi thong tin, mat khau.
#   3. Dang nhap bang email + mat khau (kenh moi, bo sung cho Google).
#   4. Doi mat khau -> thu hoi phien dang mo.
#
# Chay sau khi da co `scripts/run-native.ps1` len:
#   powershell -ExecutionPolicy Bypass -File scripts/verify-password-login.ps1
param(
    [string]$BaseUrl = "http://127.0.0.1:8081",
    [string]$AdminEmail = "admin@apex.test",
    [string]$AdminPassword = "QuanTriHeThong@2026",
    [string]$SeedExe = "c:\code\apexcrm\.run\iam-seed.exe"
)

$ErrorActionPreference = "Stop"
$enc = New-Object System.Text.UTF8Encoding($false)

function Write-Utf8NoBom($Path, $Text) {
    [System.IO.File]::WriteAllText($Path, $Text, $enc)
}

function Invoke-Api {
    param(
        [string]$Method = "GET",
        [string]$Path,
        [string]$Token = "",
        $Body = $null
    )
    $tmp = Join-Path $env:TEMP "apex_verify_body.json"
    $args = @("-s", "-o", $tmp, "-w", "%{http_code}", "-X", $Method, "$BaseUrl$Path")
    if ($Token -ne "") { $args += @("-H", "Authorization: Bearer $Token") }
    if ($null -ne $Body) {
        Write-Utf8NoBom $tmp ($Body | ConvertTo-Json -Depth 8 -Compress)
        $args += @("-H", "Content-Type: application/json", "--data-binary", "@$tmp")
    }
    $code = & curl.exe @args
    $raw = ""
    if (Test-Path $tmp) { $raw = Get-Content $tmp -Raw -Encoding utf8 }
    return @{ Code = "$code"; Raw = $raw }
}

function Dev-Login([string]$Email) {
    $r = Invoke-Api -Method POST -Path "/api/v1/auth/dev" -Body @{ email = $Email }
    if ($r.Code -ne "200") { throw "dev login '$Email' that bai ($($r.Code)): $($r.Raw)" }
    return ($r.Raw | ConvertFrom-Json)
}

# Get-TotpCode tinh ma TOTP theo RFC 6238 (HMAC-SHA1, 30 giay, 6 chu so).
function Get-TotpCode([string]$Base32Secret) {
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

# Admin-Login dang nhap System Admin 2 buoc: mat khau roi ma TOTP.
function Admin-Login {
    $r = Invoke-Api -Method POST -Path "/api/v1/admin/auth/login" -Body @{
        email = $AdminEmail
        password = $AdminPassword
    }
    if ($r.Code -ne "200") { throw "buoc 1 dang nhap quan tri that bai ($($r.Code)): $($r.Raw)" }
    $step1 = $r.Raw | ConvertFrom-Json
    if ($step1.stage -ne "PASSWORD_OK") { throw "buoc 1 that bai: stage=$($step1.stage)" }
    # Ma TOTP duoc sinh bang lenh van hanh `iam-seed admin-totp-code`. Lenh nay
    # chi doc, khong reset 2FA nen khong thu hoi phien dang mo.
    $code = (& $SeedExe admin-totp-code | Select-Object -Last 1).Trim()
    if ($code -notmatch '^\d{6}$') { throw "khong lay duoc ma TOTP: '$code'" }
    $r2 = Invoke-Api -Method POST -Path "/api/v1/admin/auth/login" -Body @{
        email = $AdminEmail
        password = $AdminPassword
        totp_code = $code
    }
    if ($r2.Code -ne "200") { throw "buoc 2 dang nhap quan tri that bai ($($r2.Code)): $($r2.Raw)" }
    $step2 = $r2.Raw | ConvertFrom-Json
    if ($step2.stage -ne "COMPLETE") { throw "buoc 2 that bai: stage=$($step2.stage)" }
    return $step2.access_token
}

$matKhau = "MatKhauKiemChung@2026"

# Nap bien moi truong tu `infra/compose/.env` cho lenh van hanh `iam-seed`.
#
# Lenh `admin-totp-code` can `IAM_DATABASE_URL`, `IAM_ADMIN_EMAIL` va
# `IAM_ADMIN_TOTP_KEY`. Cac bien nay nam trong file `.env` cua ha tang, nen
# nap o day thay vi hard-code trong script.
$envFile = Join-Path $PSScriptRoot "..\infra\compose\.env"
if (Test-Path $envFile) {
    Get-Content $envFile | ForEach-Object {
        if ($_ -match '^\s*([^#=]+)=(.*)$') {
            $name = $matches[1].Trim()
            $value = $matches[2].Trim()
            if ($name -eq "POSTGRES_USER") { $env:IAM_DB_USER = $value }
            if ($name -eq "POSTGRES_PASSWORD") { $env:IAM_DB_PASSWORD = $value }
            if ($name -eq "POSTGRES_PORT") { $env:IAM_DB_PORT = $value }
            if ($name -eq "IAM_DATABASE_NAME") { $env:IAM_DB_NAME = $value }
            if ($name -eq "IAM_ADMIN_TOTP_KEY") { $env:IAM_ADMIN_TOTP_KEY = $value }
        }
    }
    $env:IAM_DATABASE_URL = "postgres://$($env:IAM_DB_USER):$($env:IAM_DB_PASSWORD)@127.0.0.1:$($env:IAM_DB_PORT)/$($env:IAM_DB_NAME)"
    $env:IAM_ADMIN_EMAIL = $AdminEmail
}

Write-Host "=== BUOC 0: dang nhap phat trien lam CEO (cap quan ly trong cay) ===" -ForegroundColor Cyan
$ceo = Dev-Login "ceo@apex.test"
$ceoToken = $ceo.access_token
Write-Host "token: $($ceoToken.Substring(0, 24))..."

Write-Host ""
Write-Host "=== BUOC 0b: dang nhap System Admin (mat khau + TOTP) ===" -ForegroundColor Cyan
$adminToken = Admin-Login
Write-Host "token quan tri: $($adminToken.Substring(0, 24))..."

Write-Host ""
Write-Host "=== BUOC 1: doc cau hinh han luu tru dang nhap ===" -ForegroundColor Cyan
$r = Invoke-Api -Method GET -Path "/api/v1/admin/session-settings" -Token $adminToken
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "200") { throw "doc cau hinh phien that bai" }
$settings = $r.Raw | ConvertFrom-Json
Write-Host "staff=$($settings.staff_session_days) ngay | admin=$($settings.admin_session_days) ngay | khoang=$($settings.min_session_days)..$($settings.max_session_days)"

Write-Host ""
Write-Host "=== BUOC 2: System Admin doi ca hai han thanh 360 ngay ===" -ForegroundColor Cyan
$r = Invoke-Api -Method PUT -Path "/api/v1/admin/session-settings" -Token $adminToken -Body @{
    staff_session_days = 360
    admin_session_days = 360
}
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "200") { throw "doi cau hinh phien that bai" }
$saved = $r.Raw | ConvertFrom-Json
if ($saved.staff_session_days -ne 360 -or $saved.admin_session_days -ne 360) {
    throw "han luu tru phai la 360 cho ca hai, nhan $($saved.staff_session_days)/$($saved.admin_session_days)"
}

Write-Host ""
Write-Host "=== BUOC 3: cap quan ly trong cay chi doi duoc han nhan su ===" -ForegroundColor Cyan
$r = Invoke-Api -Method PUT -Path "/api/v1/session-settings" -Token $ceoToken -Body @{
    staff_session_days = 120
    admin_session_days = 999
}
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "200") { throw "cap quan ly phai doi duoc han nhan su" }
$saved = $r.Raw | ConvertFrom-Json
if ($saved.staff_session_days -ne 120) { throw "han nhan su phai la 120, nhan $($saved.staff_session_days)" }
if ($saved.admin_session_days -ne 360) {
    throw "cap quan ly KHONG duoc doi han quan tri, nhan $($saved.admin_session_days)"
}
Write-Host "OK: han nhan su = 120, han quan tri giu nguyen 360"

# Tra lai han nhan su cho dung trang thai ban dau.
$r = Invoke-Api -Method PUT -Path "/api/v1/admin/session-settings" -Token $adminToken -Body @{
    staff_session_days = 30
    admin_session_days = 7
}
Write-Host "khoi phuc: HTTP $($r.Code)"

Write-Host ""
Write-Host "=== BUOC 4: gia tri ngoai khoang 1..360 bi tu choi ===" -ForegroundColor Cyan
$r = Invoke-Api -Method PUT -Path "/api/v1/admin/session-settings" -Token $adminToken -Body @{
    staff_session_days = 361
    admin_session_days = 7
}
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "400") { throw "han 361 ngay phai bi tu choi, nhan HTTP $($r.Code)" }

$r = Invoke-Api -Method PUT -Path "/api/v1/admin/session-settings" -Token $adminToken -Body @{
    staff_session_days = 0
    admin_session_days = 7
}
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "400") { throw "han 0 ngay phai bi tu choi, nhan HTTP $($r.Code)" }

Write-Host ""
Write-Host "=== BUOC 5: xem toan bo danh sach nhan su ===" -ForegroundColor Cyan
$r = Invoke-Api -Method GET -Path "/api/v1/personnel" -Token $ceoToken
Write-Host "HTTP $($r.Code)"
if ($r.Code -ne "200") { throw "doc danh sach nhan su that bai" }
$list = ($r.Raw | ConvertFrom-Json).personnel
foreach ($p in $list) {
    Write-Host ("  {0,-22} cap={1} status={2} co_mat_khau={3} google={4}" -f $p.email, $p.level, $p.status, $p.has_password, $p.google_bound)
}
$nv = $list | Where-Object { $_.email -eq "sale2@apex.test" } | Select-Object -First 1
if ($null -eq $nv) { throw "khong tim thay nhan su sale2@apex.test" }

Write-Host ""
Write-Host "=== BUOC 6: xem chi tiet mot nhan su ===" -ForegroundColor Cyan
$r = Invoke-Api -Method GET -Path "/api/v1/users/$($nv.id)" -Token $ceoToken
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "200") { throw "doc chi tiet nhan su that bai" }

Write-Host ""
Write-Host "=== BUOC 7: doi thong tin ho so ===" -ForegroundColor Cyan
$r = Invoke-Api -Method PUT -Path "/api/v1/users/$($nv.id)/profile" -Token $ceoToken -Body @{
    full_name = "Nguyen Van Sale Cap Nhat"
    department_function = "SALES"
}
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "200") { throw "doi thong tin ho so that bai" }

Write-Host ""
Write-Host "=== BUOC 8: quan ly dat lai mat khau cho nhan su ===" -ForegroundColor Cyan
$r = Invoke-Api -Method PUT -Path "/api/v1/users/$($nv.id)/password" -Token $ceoToken -Body @{
    new_password = $matKhau
}
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "200") { throw "dat lai mat khau that bai" }

Write-Host ""
Write-Host "=== BUOC 9: dang nhap bang email + mat khau ===" -ForegroundColor Cyan
$r = Invoke-Api -Method POST -Path "/api/v1/auth/login-password" -Body @{
    email = "sale2@apex.test"
    password = $matKhau
}
Write-Host "HTTP $($r.Code)"
if ($r.Code -ne "200") { throw "dang nhap bang mat khau that bai: $($r.Raw)" }
$login = $r.Raw | ConvertFrom-Json
Write-Host "access token: $($login.access_token.Substring(0, 24))... | user: $($login.user.email)"
$nvToken = $login.access_token

Write-Host ""
Write-Host "=== BUOC 10: mat khau sai bi tu choi ===" -ForegroundColor Cyan
$r = Invoke-Api -Method POST -Path "/api/v1/auth/login-password" -Body @{
    email = "sale2@apex.test"
    password = "MatKhauSai@2026Aa"
}
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "403") { throw "mat khau sai phai bi tu choi, nhan HTTP $($r.Code)" }

Write-Host ""
Write-Host "=== BUOC 11: doi mat khau thu hoi phien dang mo ===" -ForegroundColor Cyan
$r = Invoke-Api -Method GET -Path "/api/v1/me" -Token $nvToken
Write-Host "phien cu (truoc khi doi mat khau) -> HTTP $($r.Code)"
$r = Invoke-Api -Method PUT -Path "/api/v1/users/$($nv.id)/password" -Token $ceoToken -Body @{
    new_password = "MatKhauMoiCuaQuanLy@2026"
}
Write-Host "doi mat khau -> HTTP $($r.Code)"
$r = Invoke-Api -Method GET -Path "/api/v1/me" -Token $nvToken
Write-Host "phien cu (sau khi doi mat khau) -> HTTP $($r.Code)"
if ($r.Code -ne "401") { throw "phien cu phai bi thu hoi (401), nhan HTTP $($r.Code)" }

Write-Host ""
Write-Host "TAT CA BUOC KIEM CHUNG QUA" -ForegroundColor Green
