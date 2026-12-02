# Kiem chung thuc te co che bat/tat quyen 3 tam (toan cay / nut / tai khoan).
#
# Script nay goi HTTP that vao IAM + Gateway (khong mock). Noi dung:
#   1. Tan thu: TAM module cho mot nut -> chi tai khoan trong nhanh bi anh huong.
#   2. TAM module cho TOAN CAY -> moi tai khoan trong cay bi anh huong.
#   3. BAT LAI o nut con -> nhanh con co lai, phan vi khac van bi chan.
#   4. TAM o TAI KHOAN -> chan dung tai khoan do.
#   5. XOA cau hinh (effect rong) -> tro ve trang thai ke thua.
#   6. Xac nhan 403 cua Gateway cho route bi khoa.
#
# Chay sau khi da co `scripts/run-native.ps1` len:
#   powershell -ExecutionPolicy Bypass -File scripts/verify-capability-matrix.ps1
param(
    [string]$IamUrl = "http://127.0.0.1:8081",
    [string]$GatewayUrl = "http://127.0.0.1:8080",
    [string]$CeoEmail = "ceo@apex.test",
    [string]$MarketingEmail = "marketing@apex.test",
    [string]$SaleEmail = "sale2@apex.test"
)

$ErrorActionPreference = "Stop"

function Dev-Login([string]$BaseUrl, [string]$Email) {
    $r = Invoke-RestMethod -Uri "$BaseUrl/api/v1/auth/dev" -Method Post `
        -Body (@{ email = $Email } | ConvertTo-Json) -ContentType "application/json"
    return $r.access_token
}

function Set-Scope([string]$Token, [string]$Scope, $NodeIds, $UserIds, [string]$Capability, [string]$Effect) {
    $body = @{ scope = $Scope; capability = $Capability; effect = $Effect }
    if ($null -ne $NodeIds) { $body.org_node_ids = $NodeIds }
    if ($null -ne $UserIds) { $body.user_ids = $UserIds }
    return Invoke-RestMethod -Uri "$IamUrl/api/v1/capabilities/scope" -Method Post `
        -Headers @{ Authorization = "Bearer $Token" } `
        -Body ($body | ConvertTo-Json) -ContentType "application/json"
}

function Get-Status([string]$Url, [string]$Token) {
    try {
        $r = Invoke-WebRequest -Uri $Url -Headers @{ Authorization = "Bearer $Token" } `
            -UseBasicParsing -TimeoutSec 8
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
$ceo = Dev-Login $IamUrl $CeoEmail
$nodes = (Invoke-RestMethod -Uri "$IamUrl/api/v1/org-nodes" -Headers @{ Authorization = "Bearer $ceo" }).data
$mktNode = $nodes | Where-Object { $_.org_path -eq "t1.m4" } | Select-Object -First 1
if ($null -eq $mktNode) { throw "khong tim thay nut Marketing (t1.m4)" }
Write-Host "nut Marketing: id=$($mktNode.id) path=$($mktNode.org_path)"

$personnel = (Invoke-RestMethod -Uri "$IamUrl/api/v1/personnel" -Headers @{ Authorization = "Bearer $ceo" }).personnel
$mktUser = $personnel | Where-Object { $_.email -eq $MarketingEmail } | Select-Object -First 1
if ($null -eq $mktUser) { throw "khong tim thay tai khoan $MarketingEmail" }
$mktUserID = $mktUser.id
Write-Host "tai khoan Marketing: id=$mktUserID"

$saleUser = $personnel | Where-Object { $_.email -eq $SaleEmail } | Select-Object -First 1
if ($null -eq $saleUser) { throw "khong tim thay tai khoan $SaleEmail" }
$saleUserID = $saleUser.id
Write-Host "tai khoan Sale: id=$saleUserID"

# Don trang thai truoc khi kiem chung.
#
# Phai don TAT CA cac tang, ke ca tang tai khoan, vi buoc sau co the thay doi
# thu tu uu tien giua cac tang. Neu con ban ghi o tang nao do, thieu hieu
# nghiep vu se bi che.
Set-Scope $ceo "NODE" @($mktNode.id) $null "module.marketing" "" | Out-Null
Set-Scope $ceo "NODE" @($mktNode.id) $null "module.pool" "" | Out-Null
Set-Scope $ceo "TREE" $null $null "module.pool" "" | Out-Null
Set-Scope $ceo "USERS" $null @($mktUserID) "module.pool" "" | Out-Null
Set-Scope $ceo "USERS" $null @($mktUserID) "pool.claim" "" | Out-Null
Set-Scope $ceo "USERS" $null @($saleUserID) "module.pool" "" | Out-Null
Set-Scope $ceo "USERS" $null @($saleUserID) "pool.claim" "" | Out-Null
Write-Host "da don cau hinh thu nghiem"

Write-Host ""
Write-Host "=== BUOC 1: TAM module cho MOT NUT ===" -ForegroundColor Cyan
$res = Set-Scope $ceo "NODE" @($mktNode.id) $null "module.marketing" "DENY"
Expect "$($res.affected_count)" "1" "chi 1 tai khoan trong nhanh Marketing bi anh huong"

$mkt = Dev-Login $IamUrl $MarketingEmail
Expect (Get-Status "$GatewayUrl/api/v1/marketing/campaigns" $mkt) "403" "Gateway chan route Marketing"
Expect (Get-Status "$GatewayUrl/api/v1/leads" $mkt) "200" "route khac van binh thuong"

Write-Host ""
Write-Host "=== BUOC 2: TAM module cho TOAN CAY ===" -ForegroundColor Cyan
$res = Set-Scope $ceo "TREE" $null $null "module.pool" "DENY"
Write-Host "  anh huong $($res.affected_count) tai khoan trong cay"
if ($res.affected_count -lt 2) { throw "tam toan cay phai anh huong nhieu tai khoan" }
$sale = Dev-Login $IamUrl $SaleEmail
Expect (Get-Status "$GatewayUrl/api/v1/pool/quota" $sale) "403" "Gateway chan route kho so cho toan cay"

Write-Host ""
Write-Host "=== BUOC 3: BAT LAI O NUT CON ===" -ForegroundColor Cyan
$res = Set-Scope $ceo "NODE" @($mktNode.id) $null "module.pool" "GRANT"
Expect "$($res.affected_count)" "1" "chi nhanh con bi anh huong"
$mkt = Dev-Login $IamUrl $MarketingEmail
Expect (Get-Status "$GatewayUrl/api/v1/pool/quota" $mkt) "200" "nhanh con co lai kho so"
Expect (Get-Status "$GatewayUrl/api/v1/pool/quota" $sale) "403" "phan vi khac van bi chan"

Write-Host ""
Write-Host "=== BUOC 4: TAM O TAI KHOAN ===" -ForegroundColor Cyan
Set-Scope $ceo "USERS" $null @($mktUserID) "pool.claim" "DENY" | Out-Null
$mkt = Dev-Login $IamUrl $MarketingEmail
Expect (Get-Status "$GatewayUrl/api/v1/pool/quota" $mkt) "403" "tai khoan bi chan dung quyen"

Write-Host ""
Write-Host "=== BUOC 5: XOA CAU HINH -> KE THUA LAI ===" -ForegroundColor Cyan
Set-Scope $ceo "USERS" $null @($mktUserID) "pool.claim" "" | Out-Null
$mkt = Dev-Login $IamUrl $MarketingEmail
Expect (Get-Status "$GatewayUrl/api/v1/pool/quota" $mkt) "200" "xoa cau hinh tai khoan -> ke thua lai"

Write-Host ""
Write-Host "=== BUOC 6: TRONG TAI KHANH LAI, DON TRANG THAI ===" -ForegroundColor Cyan
Set-Scope $ceo "NODE" @($mktNode.id) $null "module.marketing" "" | Out-Null
Set-Scope $ceo "NODE" @($mktNode.id) $null "module.pool" "" | Out-Null
Set-Scope $ceo "TREE" $null $null "module.pool" "" | Out-Null
$mkt = Dev-Login $IamUrl $MarketingEmail
Expect (Get-Status "$GatewayUrl/api/v1/marketing/campaigns" $mkt) "200" "Marketing mo lai"
Expect (Get-Status "$GatewayUrl/api/v1/pool/quota" $mkt) "200" "kho so mo lai"

Write-Host ""
Write-Host "TAT CA BUOC KIEM CHUNG QUA" -ForegroundColor Green
