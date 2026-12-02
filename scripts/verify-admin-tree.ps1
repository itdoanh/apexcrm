# Kiem chung quang tri chi tiet cay to chuc cua System Admin (HTTP that).
#
# Script nay goi HTTP that qua Gateway (cong 8080) vao endpoint
# `/api/v1/admin/trees/{tree_id}/*` — phan "setup tat ca moi chuc nang nhu
# tong giam doc nhung day du hon", ma System Admin dung de tu chinh moi cay,
# moi thong so cua cay.
#
# Cach dung:
#   scripts/verify-admin-tree.ps1
#
# Bien moi truong dung:
#   IAM_TEST_ADMIN_URL / IAM_ADMIN_EMAIL / IAM_ADMIN_PASSWORD (khong bat buoc,
#   mac dinh lay tu `infra/compose/.env` va lenh seed).
param(
    [string]$BaseUrl = "http://127.0.0.1:8080",
    [string]$Email = "",
    [string]$Password = ""
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot

function Write-Step($msg) { Write-Host "=== $msg ===" -ForegroundColor Cyan }
function Write-Ok($msg) { Write-Host "  [OK] $msg" -ForegroundColor Green }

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

# ------------------------------------------------------------------ moi truong

$envMap = @{}
Get-Content (Join-Path $Root "infra/compose/.env") | ForEach-Object {
    if ($_ -match '^\s*([^#=]+)=(.*)$') { $envMap[$matches[1].Trim()] = $matches[2].Trim() }
}

if ($Email -eq "") {
    $Email = $(if ($envMap["IAM_ADMIN_EMAIL"]) { $envMap["IAM_ADMIN_EMAIL"] } else { "admin@apex.test" })
}
if ($Password -eq "") {
    $Password = $(if ($envMap["IAM_ADMIN_PASSWORD"]) { $envMap["IAM_ADMIN_PASSWORD"] } else { "QuanTriHeThong@2026" })
}

# ------------------------------------------------------------------ dang nhap

Write-Step "BUOC 1: dang nhap System Admin (mat khau + TOTP)"
$body1 = @{ email = $Email; password = $Password } | ConvertTo-Json
$r1 = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/auth/login" -Method Post -Body $body1 -ContentType "application/json"
if ($r1.stage -ne "PASSWORD_OK") { throw "buoc 1 that bai: stage=$($r1.stage)" }

$totpCode = $null
if ($r1.totp_secret) {
    $totpCode = Get-TotpCode -Base32Secret $r1.totp_secret
    Write-Host "  nguon ma TOTP: secret tra ve tu buoc 1"
} else {
    # Tai khoan da bat 2FA: ma phai lay tu lenh seed (chi DOC).
    $seed = Join-Path $Root ".run/iam-seed.exe"
    if (-not (Test-Path $seed)) { throw "khong tim thay $seed, hay chay scripts/run-native.ps1" }
    $env:IAM_DATABASE_URL = "postgres://$($envMap["POSTGRES_USER"]):$($envMap["POSTGRES_PASSWORD"])@127.0.0.1:$($envMap["POSTGRES_PORT"])/$($envMap["IAM_DATABASE_NAME"])"
    $env:IAM_ADMIN_EMAIL = $Email
    $env:IAM_ADMIN_TOTP_KEY = $envMap["IAM_ADMIN_TOTP_KEY"]
    $totpCode = (& $seed admin-totp-code).Trim()
}
if (-not $totpCode) { throw "khong lay duoc ma TOTP" }

$body2 = @{ email = $Email; password = $Password; totp_code = $totpCode } | ConvertTo-Json
$r2 = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/auth/login" -Method Post -Body $body2 -ContentType "application/json"
if ($r2.stage -ne "COMPLETE" -or -not $r2.access_token) { throw "buoc 2 that bai" }
$token = $r2.access_token
$headers = @{ Authorization = "Bearer $token" }
Write-Ok "da dang nhap, co access token"

# ------------------------------------------------------- tao cay de quan tri

Write-Step "BUOC 2: tao cong ty moi de quan tri"
$mau = "VT" + (Get-Date -Format "HHmmss")
$bodyTree = @{
    code = $mau
    name = "Cong ty kiem chung $mau"
    ceo  = @{ email = "ceo-$mau@apex.test"; full_name = "Tong Giam Doc $mau" }
} | ConvertTo-Json -Depth 4
$tree = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees" -Method Post -Body $bodyTree -ContentType "application/json" -Headers $headers
$treeId = $tree.tree.id
$rootUserId = $tree.root_user.id
Write-Ok "da tao cay id=$treeId, CEO=$rootUserId"

# ------------------------------------------------------- doc cay to chuc

Write-Step "BUOC 3: doc cay to chuc cua cay"
$nodes = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/org-nodes" -Headers $headers
if ($nodes.org_nodes.Count -lt 1) { throw "cay phai co it nhat mot nut" }
$nodeId = $nodes.org_nodes[0].id
Write-Ok "doc $((($nodes.org_nodes | Measure-Object).Count)) nut, nut goc id=$nodeId"

# ------------------------------------------------------- doc nhan su

Write-Step "BUOC 4: doc nhan su cua cay"
$users = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/users" -Headers $headers
if ($users.users.Count -lt 1) { throw "cay phai co CEO" }
Write-Ok "doc $($users.users.Count) nhan su"

# ------------------------------------------------------- cap quyen tren nut

Write-Step "BUOC 5: cap quyen tren nut to chuc"
$bodyCap = @{ capability = "lead.create"; effect = "GRANT" } | ConvertTo-Json
$cap = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/org-nodes/$nodeId/capabilities" `
    -Method Put -Body $bodyCap -ContentType "application/json" -Headers $headers
$hasDirect = @($cap.direct | Where-Object { $_.capability -eq "lead.create" }).Count -ge 1
if (-not $hasDirect) { throw "quyen phai nam trong danh sach direct" }
Write-Ok "cap quyen 'lead.create' tai nut goc"

Write-Step "BUOC 6: doc lai quyen tren nut"
$cap2 = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/org-nodes/$nodeId/capabilities" -Headers $headers
$hasEffective = @($cap2.effective | Where-Object { $_.capability -eq "lead.create" }).Count -ge 1
if (-not $hasEffective) { throw "quyen phai nam trong danh sach effective" }
Write-Ok "quyen 'lead.create' co trong effective"

# ------------------------------------------------------- cap quyen tai khoan

Write-Step "BUOC 7: cap quyen tai khoan"
$bodyUser = @{ capability = "lead.create"; effect = "GRANT" } | ConvertTo-Json
$capUser = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/user-capabilities/$rootUserId" `
    -Method Put -Body $bodyUser -ContentType "application/json" -Headers $headers
if (-not $capUser.user_id) { throw "phai tra ve user_id" }
Write-Ok "cap quyen 'lead.create' cho CEO"

# ------------------------------------------------------- chinh sach phan bo

Write-Step "BUOC 8: ghi chinh sach phan bo"
$bodyPolicy = @{
    scope_org_node_id = $nodeId
    source_id         = 0
    routing_mode      = "MANUAL"
    target_level      = 3
} | ConvertTo-Json
$policy = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/distribution/policies" `
    -Method Post -Body $bodyPolicy -ContentType "application/json" -Headers $headers
if ($policy.id -le 0) { throw "chinh sach phai co ma" }
Write-Ok "ghi chinh sach phan bo id=$($policy.id)"

Write-Step "BUOC 9: doc va xoa chinh sach phan bo"
$policies = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/distribution/policies" -Headers $headers
if (@($policies.data).Count -lt 1) { throw "phai co it nhat mot chinh sach" }
Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/distribution/policies/$($policy.id)" -Method Delete -Headers $headers | Out-Null
Write-Ok "doc va xoa chinh sach phan bo"

# ------------------------------------------------------- co bao tinh nang

Write-Step "BUOC 10: bat co bao tinh nang cua nut"
$bodyFlag = @{ enabled = $true } | ConvertTo-Json
Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/org-nodes/$nodeId/feature-flags/INTERNAL_MESSAGING" `
    -Method Put -Body $bodyFlag -ContentType "application/json" -Headers $headers | Out-Null
Write-Ok "bat co bao tinh nang INTERNAL_MESSAGING"

# ------------------------------------------------------- che do khoi tao

Write-Step "BUOC 11: tat che do khoi tao cua cay"
$bodyBootstrap = @{ enabled = $false } | ConvertTo-Json
$boot = Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/bootstrap" `
    -Method Put -Body $bodyBootstrap -ContentType "application/json" -Headers $headers
if ($boot.enabled) { throw "che do khoi tao phai duoc tat" }
Write-Ok "tat che do khoi tao"

# ------------------------------------------------------- bao loi

Write-Step "BUOC 12: bao loi duoc xu ly dung"
try {
    Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/abc/org-nodes" -Headers $headers | Out-Null
    throw "ma cay khong hop le phai bi tu choi"
} catch {
    $status = $_.Exception.Response.StatusCode.value__
    if ($status -ne 400) { throw "ma cay khong hop le phai tra 400, nhan $status" }
    Write-Ok "ma cay khong hop le tra 400"
}

try {
    Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/999999/org-nodes" -Headers $headers | Out-Null
    throw "cay khong ton tai phai bi tu choi"
} catch {
    $status = $_.Exception.Response.StatusCode.value__
    if ($status -ne 404) { throw "cay khong ton tai phai tra 404, nhan $status" }
    Write-Ok "cay khong ton tai tra 404"
}

Write-Step "BUOC 13: route quan tri yeu cau token quan tri"
try {
    Invoke-RestMethod -Uri "$BaseUrl/api/v1/admin/trees/$treeId/org-nodes" | Out-Null
    throw "route quan tri khong token phai bi tu choi"
} catch {
    $status = $_.Exception.Response.StatusCode.value__
    if ($status -ne 401) { throw "route quan tri khong token phai tra 401, nhan $status" }
    Write-Ok "route quan tri khong token tra 401"
}

Write-Host ""
Write-Host "TAT CA BUOC KIEM CHUNG QUA" -ForegroundColor Green
