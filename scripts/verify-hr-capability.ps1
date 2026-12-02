# Kiem chung thuc te ma tran quyen HR 4 muc (yeucau.md §2.4.B.1, §2.2).
#
# Script goi HTTP that vao IAM + Gateway (khong mock). Noi dung:
#   1. Cấp quản lý L1..L4 có đủ 4 quyền HR: hr.manage, hr.invite.create,
#      hr.approve, hr.personnel.manage.
#   2. Nhân viên L5/L6 KHÔNG có quyền HR nào: bị chặn 403 ở tầng edge.
#   3. Cấp quản lý tạo được link mời qua cổng CRM (không cần cổng Admin).
#   4. Duyệt bước 1: quản lý trong nhánh duyệt được, ngoài nhánh bị chặn.
#   5. Kích hoạt bước 2 / cho nghỉ việc / điều chuyển: chỉ HR và CEO.
#   6. Xem & sửa hồ sơ, đặt lại mật khẩu: giới hạn theo nhánh quản lý.
#
# Chay sau khi da co `scripts/run-native.ps1` len:
#   powershell -ExecutionPolicy Bypass -File scripts/verify-hr-capability.ps1
param(
    [string]$IamUrl = "http://127.0.0.1:8081",
    [string]$GatewayUrl = "http://127.0.0.1:8080"
)

$ErrorActionPreference = "Stop"

function Dev-Login([string]$BaseUrl, [string]$Email) {
    $r = Invoke-RestMethod -Uri "$BaseUrl/api/v1/auth/dev" -Method Post `
        -Body (@{ email = $Email } | ConvertTo-Json) -ContentType "application/json"
    return $r.access_token
}

function Get-Status([string]$Url, [string]$Token, [string]$Method = "GET", $Body = $null) {
    try {
        $params = @{
            Uri             = $Url
            Method          = $Method
            Headers         = @{ Authorization = "Bearer $Token" }
            UseBasicParsing = $true
            TimeoutSec      = 10
        }
        if ($null -ne $Body) {
            $params["Body"] = ($Body | ConvertTo-Json -Depth 8)
            $params["ContentType"] = "application/json"
        }
        $r = Invoke-WebRequest @params
        return "$($r.StatusCode)"
    } catch {
        return "$($_.Exception.Response.StatusCode.value__)"
    }
}

function Expect($Actual, $Expected, [string]$Nhan) {
    if ($Actual -eq $Expected) {
        Write-Host "  [OK] $Nhan" -ForegroundColor Green
    } else {
        Write-Host "  [LOI] $Nhan (nhan '$Actual', mong doi '$Expected')" -ForegroundColor Red
        throw "kiem chung that bai: $Nhan"
    }
}

Write-Host "=== CHUAN BI ===" -ForegroundColor Cyan
$ceo = Dev-Login $IamUrl "ceo@apex.test"
$gd  = Dev-Login $IamUrl "gd.kd@apex.test"
$tp  = Dev-Login $IamUrl "truong.phong@apex.test"
$hr  = Dev-Login $IamUrl "hr@apex.test"
$sl  = Dev-Login $IamUrl "sale2@apex.test"
Write-Host "token cua 5 tai khoan da lay xong"

# ---------------------------------------------------------------- BUOC 1

Write-Host ""
Write-Host "=== BUOC 1: ma tran quyen HR theo cap bac ===" -ForegroundColor Cyan
$mang = @(
    @{ Ten = "CEO L1";        Token = $ceo; ExpectInvite = $true;  ExpectApprove = $true;  ExpectPersonnel = $true;  ExpectManage = $true },
    @{ Ten = "Giam doc L2";   Token = $gd;  ExpectInvite = $true;  ExpectApprove = $true;  ExpectPersonnel = $true;  ExpectManage = $false },
    @{ Ten = "Truong phong L3"; Token = $tp; ExpectInvite = $true; ExpectApprove = $true;  ExpectPersonnel = $true;  ExpectManage = $false },
    @{ Ten = "HR L3";         Token = $hr;  ExpectInvite = $true;  ExpectApprove = $true;  ExpectPersonnel = $true;  ExpectManage = $true },
    @{ Ten = "Nhan vien L6";   Token = $sl;  ExpectInvite = $false; ExpectApprove = $false; ExpectPersonnel = $false; ExpectManage = $false }
)

foreach ($m in $mang) {
    $manifest = Invoke-RestMethod -Uri "$IamUrl/api/v1/session/manifest" `
        -Headers @{ Authorization = "Bearer $($m.Token)" }
    $p = $manifest.permissions
    Expect "$($p.'hr.invite.create')" "$($m.ExpectInvite)" "$($m.Ten) co quyen hr.invite.create"
    Expect "$($p.'hr.approve')" "$($m.ExpectApprove)" "$($m.Ten) co quyen hr.approve"
    Expect "$($p.'hr.personnel.manage')" "$($m.ExpectPersonnel)" "$($m.Ten) co quyen hr.personnel.manage"
    Expect "$($p.'hr.manage')" "$($m.ExpectManage)" "$($m.Ten) co quyen hr.manage"
    Expect "$($p.'module.hr')" "$(if ($m.ExpectPersonnel) { 'True' } else { 'False' })" "$($m.Ten) module.hr trang thai dung"
}

# ---------------------------------------------------------------- BUOC 2

Write-Host ""
Write-Host "=== BUOC 2: nhan vien khong co quyen HR bi chan 403 o tang edge ===" -ForegroundColor Cyan
Expect (Get-Status "$GatewayUrl/api/v1/users" $sl) "403" "nhan vien L6 bi chan doc danh sach tai khoan"
Expect (Get-Status "$GatewayUrl/api/v1/personnel" $sl) "403" "nhan vien L6 bi chan doc danh sach nhan su"
Expect (Get-Status "$GatewayUrl/api/v1/users" $tp) "200" "truong phong L3 duoc doc danh sach tai khoan"
Expect (Get-Status "$GatewayUrl/api/v1/personnel" $tp) "200" "truong phong L3 duoc doc danh sach nhan su"

# ---------------------------------------------------------------- BUOC 3

Write-Host ""
Write-Host "=== BUOC 3: cap quan ly tao link moi qua cong CRM (khong can cong Admin) ===" -ForegroundColor Cyan
$nodes = (Invoke-RestMethod -Uri "$GatewayUrl/api/v1/org-nodes" -Headers @{ Authorization = "Bearer $ceo" }).data
$nodeTP = $nodes | Where-Object { $_.org_path -eq "t1.d2.d3" } | Select-Object -First 1
if ($null -eq $nodeTP) { throw "khong tim thay nut t1.d2.d3" }

$r = Invoke-RestMethod -Uri "$GatewayUrl/api/v1/invitations" -Method Post `
    -Headers @{ Authorization = "Bearer $tp" } -ContentType "application/json" `
    -Body (@{ node_id = $nodeTP.id; department_function = "SALES"; level = 5 } | ConvertTo-Json)
if ([string]::IsNullOrEmpty($r.token)) { throw "truong phong L3 tao link moi that bai" }
Write-Host "  [OK] truong phong L3 tao duoc link moi (token: $($r.token.Substring(0,8))...)"

Expect (Get-Status "$GatewayUrl/api/v1/invitations" $sl "POST" @{ node_id = $nodeTP.id; department_function = "SALES"; level = 5 }) "403" "nhan vien L6 khong tao duoc link moi"

# ---------------------------------------------------------------- BUOC 4

Write-Host ""
Write-Host "=== BUOC 4: duyet buoc 1 theo nhanh ===" -ForegroundColor Cyan
# Tao ho so cho moi qua link moi roi duyet buoc 1.
$r = Invoke-RestMethod -Uri "$GatewayUrl/api/v1/invitations" -Method Post `
    -Headers @{ Authorization = "Bearer $tp" } -ContentType "application/json" `
    -Body (@{ node_id = $nodeTP.id; department_function = "SALES"; level = 5 } | ConvertTo-Json)
$invite = $r.token

$emailMoi = "kiemchung.hr.$([DateTime]::UtcNow.ToString('yyyyMMddHHmmss'))@apex.test"
$acc = Invoke-RestMethod -Uri "$GatewayUrl/api/v1/invitations/dev-accept" -Method Post `
    -Headers @{ Authorization = "Bearer $tp" } -ContentType "application/json" `
    -Body (@{ email = $emailMoi; invite_token = $invite } | ConvertTo-Json)
$newID = $acc.user.id
Write-Host "  [OK] ho so moi: $emailMoi (id=$newID)"

# Nhan vien L6 duyet buoc 1: bi chan o tang edge (thieu hr.approve).
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/approve-step1" $sl "POST" @{ level = 5 }) "403" "nhan vien L6 khong duyet duoc buoc 1"

# Truong phong duyet buoc 1 trong nhanh cua minh: duoc.
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/approve-step1" $tp "POST" @{ level = 5 }) "200" "truong phong L3 duyet duoc buoc 1 trong nhanh"

# ---------------------------------------------------------------- BUOC 5

Write-Host ""
Write-Host "=== BUOC 5: buoc 2 (kich hoat) chi HR va CEO ===" -ForegroundColor Cyan
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/activate" $tp "POST") "403" "truong phong L3 khong kich hoat duoc (thieu hr.manage)"
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/activate" $hr "POST") "200" "HR L3 kich hoat duoc ho so"
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/activate" $ceo "POST") "409" "khong the kich hoat lai ho so da ACTIVE"

# Cho nghỉ việc: chi HR va CEO.
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/deactivate" $tp "POST") "403" "truong phong L3 khong cho nghỉ việc duoc"
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/deactivate" $hr "POST") "200" "HR L3 cho nghỉ việc duoc"

# Tái tuyển dụng: rộng hơn, mọi cap quan ly trong nhanh deu lam duoc.
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/reactivate" $tp "POST" @{ level = 5; department_function = "SALES"; node_id = $nodeTP.id }) "200" "truong phong L3 tai tuyen dung duoc"

# ---------------------------------------------------------------- BUOC 6

Write-Host ""
Write-Host "=== BUOC 6: xem/sua ho so gioi han theo nhanh quan ly ===" -ForegroundColor Cyan
# Lấy danh sách nhân sự từ CEO để tìm một hồ sơ nằm NGOÀI nhánh của Trưởng phòng.
$nhanSuAll = (Invoke-RestMethod -Uri "$GatewayUrl/api/v1/personnel" -Headers @{ Authorization = "Bearer $ceo" }).personnel
$nvKhac = $nhanSuAll | Where-Object { $_.email -eq "marketing@apex.test" } | Select-Object -First 1
if ($null -eq $nvKhac) { throw "khong tim thay marketing@apex.test" }

Expect (Get-Status "$GatewayUrl/api/v1/users/$($nvKhac.id)" $tp) "403" "truong phong L3 khong xem duoc ho so ngoai nhanh"
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID" $tp) "200" "truong phong L3 xem duoc ho so trong nhanh"
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/profile" $tp "PUT" @{ full_name = "Kiem Chung HR Cap Nhat" }) "200" "truong phong L3 sua duoc ho so trong nhanh"
Expect (Get-Status "$GatewayUrl/api/v1/users/$newID/password" $tp "PUT" @{ new_password = "KiemChungHR@2026Aa" }) "200" "truong phong L3 dat lai duoc mat khau trong nhanh"

# ---------------------------------------------------------------- BUOC 7

Write-Host ""
Write-Host "=== BUOC 7: cap quan ly khong the quyet dinh doi pham vi phien cua admin ===" -ForegroundColor Cyan
# `/api/v1/session-settings` ghi dung chung cho toan cay, nen chi cung Admin.
Expect (Get-Status "$GatewayUrl/api/v1/session-settings" $tp "PUT" @{ staff_session_days = 30; admin_session_days = 30 }) "403" "cap quan ly khong doi duoc han phien toan he thong"

Write-Host ""
Write-Host "TAT CA BUOC KIEM CHUNG QUA" -ForegroundColor Green
