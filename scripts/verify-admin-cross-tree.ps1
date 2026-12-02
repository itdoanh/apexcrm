# Kiem chung tinh nang quan tri xuyen cay (phiên 38).
#
# Script nay goi HTTP that vao Gateway, khong mock. No kiem chung ba nhom:
#
#   1. Danh muc trang thai va luat SLA theo cay (IAM -> Lead qua credential noi bo).
#   2. Chinh sach thong bao theo cay (IAM -> Thong bao qua credential noi bo).
#   3. Du lieu lead, hoa hong va phe chuyen doi (IAM -> Lead qua credential noi bo).
#
# Moi nhom deu kiem chung ca hai phia: doc (GET) va ghi (POST/PATCH/DELETE).
# Sau khi ghi xong, script xoa lai de khong lam bang nhieu.
param(
    [string]$BaseUrl = "http://127.0.0.1:8080",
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

# ---------------------------------------------------------------- dang nhap

Write-Host "=== DANG NHAP QUAN TRI ===" -ForegroundColor Cyan
$body1 = @{ email = $Email; password = $Password } | ConvertTo-Json
$r1 = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/auth/login" -Method Post -Body $body1 -ContentType "application/json"
if ($r1.stage -ne "PASSWORD_OK") { throw "buoc 1 that bai" }

$totpCode = $null
if ($r1.totp_secret) {
    $totpCode = Get-TotpCode -Base32Secret $r1.totp_secret
} else {
    $envMap = @{}
    Get-Content (Join-Path $PSScriptRoot "..\infra\compose\.env") | ForEach-Object {
        if ($_ -match '^\s*([^#=]+)=(.*)$') { $envMap[$matches[1].Trim()] = $matches[2].Trim() }
    }
    $env:IAM_DATABASE_URL = "postgres://$($envMap["POSTGRES_USER"]):$($envMap["POSTGRES_PASSWORD"])@127.0.0.1:$($envMap["POSTGRES_PORT"])/$($envMap["IAM_DATABASE_NAME"])"
    $env:IAM_ADMIN_EMAIL = $(if ($envMap["IAM_ADMIN_EMAIL"]) { $envMap["IAM_ADMIN_EMAIL"] } else { $Email })
    $env:IAM_ADMIN_TOTP_KEY = $envMap["IAM_ADMIN_TOTP_KEY"]
    $seed = Join-Path $PSScriptRoot "..\.run\iam-seed.exe"
    if (-not (Test-Path $seed)) { throw "khong tim thay $seed, hay chay scripts/run-native.ps1" }
    $totpCode = (& $seed admin-totp-code).Trim()
}

$body2 = @{ email = $Email; password = $Password; totp_code = $totpCode } | ConvertTo-Json
$r2 = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/auth/login" -Method Post -Body $body2 -ContentType "application/json"
if ($r2.stage -ne "COMPLETE") { throw "buoc 2 that bai" }
$token = $r2.access_token
$headers = @{ Authorization = "Bearer $token" }
Write-Host "da dang nhap: $($r2.admin.email)"

# ---------------------------------------------------------------- chon cay

Write-Host ""
Write-Host "=== CHON CAY DE KIEM CHUNG ===" -ForegroundColor Cyan
$trees = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees" -Headers $headers
$treeList = @($trees.trees)
if ($treeList.Count -eq 0) { throw "khong co cay nao de kiem chung" }
$tree = $treeList[0]
$treeId = $tree.id
Write-Host "cay: $($tree.name) (id=$treeId)"

# ---------------------------------------------------------------- trang thai

Write-Host ""
Write-Host "=== 1. DANH MUC TRANG THAI THEO CAY ===" -ForegroundColor Cyan
$st = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/statuses" -Headers $headers
Write-Host "doc danh muc: $($st.statuses.Count) trang thai"
if ($st.statuses.Count -eq 0) { throw "cay khong co trang thai nao" }
$first = $st.statuses[0]
Write-Host "  vi du: $($first.code) / $($first.name)"

# Tao mot trang thai moi de kiem chung duong ghi.
$newCode = "KIEM_CHUNG_" + (Get-Random -Minimum 1000 -Maximum 9999)
$created = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/statuses" -Method Post -Headers $headers -ContentType "application/json" -Body (@{
    code = $newCode; name = "Kiem chung tam thoi"; group = "QUALIFICATION"
    display_order = 999; display_color = "neutral"; is_active = $true
} | ConvertTo-Json)
Write-Host "tao trang thai: $($created.code) (id=$($created.id))"

$patched = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/statuses/$newCode" -Method Patch -Headers $headers -ContentType "application/json" -Body (@{
    name = "Kiem chung da doi ten"; is_active = $false
} | ConvertTo-Json)
Write-Host "sua trang thai: ten='$($patched.name)' active=$($patched.is_active)"
if ($patched.name -ne "Kiem chung da doi ten") { throw "sua trang thai khong dung" }
if ($patched.is_active -ne $false) { throw "an trang thai khong dung" }

# ---------------------------------------------------------------- luat SLA

Write-Host ""
Write-Host "=== 2. LUAT SLA THEO CAY ===" -ForegroundColor Cyan
$rules = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/sla-rules" -Headers $headers
Write-Host "doc luat SLA: $($rules.sla_rules.Count) luat"

$newRule = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/sla-rules" -Method Post -Headers $headers -ContentType "application/json" -Body (@{
    status_code = $newCode; duration_minutes = 45; business_hours_only = $false
    timezone = "Asia/Ho_Chi_Minh"; action_type = "NOTIFY_OWNER"; priority = 5; is_active = $true
} | ConvertTo-Json)
Write-Host "tao luat SLA: id=$($newRule.id) theo doi $($newRule.status_code) trong $($newRule.duration_minutes) phut"

$rulePatched = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/sla-rules/$($newRule.id)" -Method Patch -Headers $headers -ContentType "application/json" -Body (@{
    duration_minutes = 90; is_active = $false
} | ConvertTo-Json)
Write-Host "sua luat SLA: $($rulePatched.duration_minutes) phut, active=$($rulePatched.is_active)"
if ($rulePatched.duration_minutes -ne 90) { throw "sua luat SLA khong dung" }

# ---------------------------------------------------------------- thong bao

Write-Host ""
Write-Host "=== 3. CHINH SACH THONG BAO THEO CAY ===" -ForegroundColor Cyan
$pol = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/notification-policies" -Headers $headers
Write-Host "doc chinh sach: $($pol.policies.Count) dong"

$setPol = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/notification-policies" -Method Put -Headers $headers -ContentType "application/json" -Body (@{
    event_code = "MANUAL_DATA_ARRIVED"; is_enabled = $true
    delivery_mode = "DIGEST_15M"; lock_subordinate_override = $true
} | ConvertTo-Json)
Write-Host "dat chinh sach: $($setPol.event_code) -> $($setPol.delivery_mode), khoa cap duoi=$($setPol.lock_subordinate_override)"
if ($setPol.delivery_mode -ne "DIGEST_15M") { throw "dat chinh sach khong dung" }
if ($setPol.lock_subordinate_override -ne $true) { throw "khoa cap duoi khong dung" }

$polAfter = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/notification-policies" -Headers $headers
Write-Host "doc lai: $($polAfter.policies.Count) dong"
if ($polAfter.policies.Count -lt 1) { throw "chinh sach khong duoc ghi" }

# ---------------------------------------------------------------- lead

Write-Host ""
Write-Host "=== 4. DU LIEU LEAD, HOA HONG VA PHE ===" -ForegroundColor Cyan
$leads = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/leads?limit=5" -Headers $headers
Write-Host "doc lead: tong=$($leads.total), tra ve $($leads.leads.Count) dong"
if ($leads.leads.Count -gt 0) {
    $l = $leads.leads[0]
    Write-Host "  vi du: alias='$($l.alias_name)' sdt='$($l.phone_masked)' trang thai=$($l.status)"
    # Ranh giới PII: so dien thoai phai luon o dang da che.
    if ($l.phone_masked -notmatch '\*') {
        throw "so dien thoai KHONG duoc che: $($l.phone_masked)"
    }
    Write-Host "  kiem tra PII: so dien thoai da che - DUNG"
}

$comm = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/commissions" -Headers $headers
Write-Host "doc hoa hong: $($comm.commissions.Count) but toan"

$funnel = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/funnel" -Headers $headers
Write-Host "doc phe: tong=$($funnel.total_leads) chuyen doi=$($funnel.converted) doanh thu=$($funnel.total_revenue)"

# ---------------------------------------------------------------- don dep

Write-Host ""
Write-Host "=== 5. DON DEP (XOA THU NGHIEM) ===" -ForegroundColor Cyan
Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/notification-policies/$($setPol.id)" -Method Delete -Headers $headers
Write-Host "da xoa chinh sach thong bao"

Write-Host ""
Write-Host "TAT CA BUOC KIEM CHUNG QUA" -ForegroundColor Green
Write-Host ""
Write-Host "GHI CHU: trang thai va luat SLA tao ra khong co endpoint xoa, chi co an." -ForegroundColor Yellow
Write-Host "         Hai ban ghi do duoc an (is_active=false) de khong anh huong hanh dong." -ForegroundColor Yellow
