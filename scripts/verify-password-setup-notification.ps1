# Kiem chung end-to-end luong thong bao "dat mat khau".
#
# Kich ban:
#   1. Cap quan ly tao link moi cho nhan su moi.
#   2. Nhan su mo link, dang ky bang Google.
#   3. Cap quan ly duyet va kich hoat ho so.
#   4. He thong phat su kien `crm.iam.password_setup_required`.
#   5. Trung tam thong bao tao thong bao co nut bam.
#   6. Bam nut -> trang dat mat khau -> dat mat khau -> dang nhap duoc bang email.
#
# Chay sau khi da co `scripts/run-native.ps1` len:
#   powershell -ExecutionPolicy Bypass -File scripts/verify-password-setup-notification.ps1
param(
    [string]$BaseUrl = "http://127.0.0.1:8080",
    [string]$IamUrl = "http://127.0.0.1:8081"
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
        $Body = $null,
        [string]$Url = ""
    )
    if ($Url -eq "") { $Url = $BaseUrl }
    $tmp = Join-Path $env:TEMP "apex_e2e_body.json"
    $args = @("-s", "-o", $tmp, "-w", "%{http_code}", "-X", $Method, "$Url$Path")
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
    $r = Invoke-Api -Method POST -Path "/api/v1/auth/dev" -Body @{ email = $Email } -Url $IamUrl
    if ($r.Code -ne "200") { throw "dev login '$Email' that bai ($($r.Code)): $($r.Raw)" }
    return ($r.Raw | ConvertFrom-Json)
}

$matKhau = "MatKhauThongBao@2026"

# Email của nhân sự thử nghiệm phải **mới mỗi lần chạy**.
#
# `users.google_sub` có ràng buộc duy nhất, và ở luồng đăng ký phát triển
# `google_sub` suy ra từ email. Chạy lại script với cùng email sẽ đụng
# ràng buộc ⇒ HTTP 409.
$emailNhanSu = "nhanvu.thongbao.$([DateTimeOffset]::UtcNow.ToUnixTimeSeconds())@apex.test"

Write-Host "=== BUOC 1: cap quan ly tao link moi ===" -ForegroundColor Cyan
$ceo = Dev-Login "ceo@apex.test"
$ceoToken = $ceo.access_token

$r = Invoke-Api -Method POST -Path "/api/v1/invitations" -Token $ceoToken -Body @{
    node_id = 4
    department_function = "SALES"
    level = 6
    ttl_hours = 24
}
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "201") { throw "tao link moi that bai" }
$invite = $r.Raw | ConvertFrom-Json

Write-Host ""
Write-Host "=== BUOC 2: nhan su mo link moi va dang ky bang Google ===" -ForegroundColor Cyan
# Nhan su moi chua co ho so: phai dang ky qua link moi truoc.
#
# Luong that (`/api/v1/invitations/accept`) yeu cau Google ID token that, ma may
# dev khong co Google OAuth client that. Endpoint phat trien
# `/api/v1/invitations/dev-accept` chay cung day use case that
# (`SignupWithInvite`) — hieu luc link moi va trang thai ho so giong het.
$r = Invoke-Api -Method POST -Path "/api/v1/invitations/dev-accept" -Body @{
    email = $emailNhanSu
    invite_token = $invite.token
} -Url $IamUrl
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "201") { throw "dang ky qua link moi that bai" }
$userId = ($r.Raw | ConvertFrom-Json).user.id

Write-Host ""
Write-Host "=== BUOC 3: cap quan ly duyet va kich hoat ho so ===" -ForegroundColor Cyan
# Cây đã kết thúc chế độ khởi tạo nên phải đi đủ hai bước: cấp quản lý duyệt
# bước 1, rồi HR kích hoạt (bước 2) — cấp mã nhân viên và phát thông báo
# đặt mật khẩu.
$r = Invoke-Api -Method POST -Path "/api/v1/users/$userId/approve-step1" -Token $ceoToken -Body @{
    level = 6
    activate_directly = $false
}
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "200") { throw "duyet buoc 1 that bai" }

$hr = Dev-Login "hr@apex.test"
$r = Invoke-Api -Method POST -Path "/api/v1/users/$userId/activate" -Token $hr.access_token -Body $null
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "200") { throw "kich hoat ho so that bai" }

# Ho so moi kich hoat xong moi dang nhap duoc. Den day moi can token de doc
# thong bao trong Trung tam thong bao.
$nhanSu = Dev-Login $emailNhanSu
$nhanSuToken = $nhanSu.access_token
Write-Host "ho so: $($nhanSu.user.email)"

Write-Host ""
Write-Host "=== BUOC 4: su kien dat mat khau duoc phat ===" -ForegroundColor Cyan
# Trung tam thong bao tao thong bao tu su kien Kafka. Can mot khoang cho
# relay cua IAM day su kien len broker va consumer cua Trung tam thong bao
# doc va ghi thong bao.
$found = $false
for ($i = 0; $i -lt 20; $i++) {
    $r = Invoke-Api -Method GET -Path "/api/v1/notifications?limit=50" -Token $nhanSuToken
    if ($r.Code -eq "200") {
        $list = ($r.Raw | ConvertFrom-Json).items
        # `action_url` nam trong `payload` cua thong bao.
        $match = $list | Where-Object { $_.payload.action_url -like "*setup-password*" } | Select-Object -First 1
        if ($null -ne $match) {
            $found = $true
            $notif = $match
            break
        }
    }
    Start-Sleep -Seconds 2
}
if (-not $found) { throw "khong tim thay thong bao dat mat khau trong 40 giay" }
Write-Host "thong bao: id=$($notif.id)"
Write-Host "tieu de: $($notif.title)"
Write-Host "link: $($notif.payload.action_url)"

Write-Host ""
Write-Host "=== BUOC 5: bam nut -> trang dat mat khau -> dat mat khau ===" -ForegroundColor Cyan
$token = ($notif.payload.action_url -split "token=")[1]
if ([string]::IsNullOrWhiteSpace($token)) { throw "action_url khong co token" }

$r = Invoke-Api -Method POST -Path "/api/v1/auth/setup-password" -Body @{
    token = $token
    password = $matKhau
} -Url $IamUrl
Write-Host "HTTP $($r.Code): $($r.Raw)"
if ($r.Code -ne "200") { throw "dat mat khau that bai" }

Write-Host ""
Write-Host "=== BUOC 6: dang nhap bang email + mat khau ===" -ForegroundColor Cyan
$r = Invoke-Api -Method POST -Path "/api/v1/auth/login-password" -Body @{
    email = $emailNhanSu
    password = $matKhau
} -Url $IamUrl
Write-Host "HTTP $($r.Code)"
if ($r.Code -ne "200") { throw "dang nhap bang mat khau that bai: $($r.Raw)" }
$login = $r.Raw | ConvertFrom-Json
Write-Host "OK: dang nhap thanh cong voi $($login.user.email)"

Write-Host ""
Write-Host "TAT CA BUOC KIEM CHUNG QUA" -ForegroundColor Green
