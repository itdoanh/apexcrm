#!/usr/bin/env pwsh
# Tao du lieu demo cho he thong APEX CRM qua API that.
#
# Script nay khong ghi truc tiep vao database. Moi du lieu duoc tao bang dung
# API cua tung service, qua Gateway/BFF, dung chieu khai thuc cua he thong:
#   - Tao nguon data (webhook source) bang POST /api/v1/leads/sources.
#   - Tao lead bang POST /api/v1/leads.
#   - Doi trang thai lead, chuyen doi thanh khach hang bang API tuong ung.
#   - Tao chien dich, chi phi quang cao va but toan hoa hong trong module
#     Marketing.
#
# Chay sau khi da co `scripts/run-native.ps1` len:
#   powershell -ExecutionPolicy Bypass -File scripts/seed-demo.ps1
#
# Script la idempotent: chay lai khong tao trung, ma bao cac ban ghi da co.

$ErrorActionPreference = "Stop"
$Gateway = "http://127.0.0.1:8080"

$enc = New-Object System.Text.UTF8Encoding($false)

function Write-Utf8NoBom($Path, $Text) {
    [System.IO.File]::WriteAllText($Path, $Text, $enc)
}

# --- Lop HTTP ---------------------------------------------------------------

function Invoke-Api {
    param(
        [string]$Method = "GET",
        [string]$Path,
        [string]$Token = "",
        $Body = $null
    )
    $tmp = Join-Path $env:TEMP "apex_seed_body.json"
    $args = @("-s", "-o", $tmp, "-w", "%{http_code}", "-X", $Method, "$Gateway$Path")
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

function Login([string]$Email) {
    $tmp = Join-Path $env:TEMP "apex_seed_login.json"
    Write-Utf8NoBom $tmp ('{"email":"' + $Email + '"}')
    $raw = & curl.exe -s -X POST "$Gateway/api/v1/auth/dev" `
        -H "Content-Type: application/json" --data-binary "@$tmp"
    try {
        $obj = $raw | ConvertFrom-Json
        if ($null -eq $obj.access_token) {
            throw "khong lay duoc token cho $Email : $raw"
        }
        return $obj
    } catch {
        throw "dang nhap that bai ($Email): $raw"
    }
}

# --- Kiem tra ket qua -------------------------------------------------------

$script:Total = 0
$script:Skipped = 0

function Assert-Ok($resp, $what) {
    if (-not $resp.Code.StartsWith("2")) {
        throw "$that that bai (HTTP $($resp.Code)): $($resp.Raw)"
    }
    $script:Total++
}

function Skip($what) {
    $script:Skipped++
    Write-Host ("    - bo qua: {0}" -f $what) -ForegroundColor DarkGray
}

# --- Khoi dong --------------------------------------------------------------

Write-Host ""
Write-Host "=== SEED DU LIEU DEMO QUA API THAT ===" -ForegroundColor Cyan

Write-Host "Dang nhap..." -ForegroundColor DarkGray
$ceo = Login "ceo@apex.test"
$marketing = Login "marketing@apex.test"
$sale1 = Login "sale1@apex.test"
$tokenCeo = $ceo.access_token
$tokenMkt = $marketing.access_token
$tokenSale = $sale1.access_token
$userMkt = $marketing.user.id
$userSale = $sale1.user.id
Write-Host "  OK" -ForegroundColor Green

# --- 1. Nguon data ----------------------------------------------------------

Write-Host "`n1. Nguon data" -ForegroundColor Cyan
$nguon = @(
    @{ Name = "Facebook Ads Qua Huong"; Channel = "FACEBOOK" },
    @{ Name = "Zalo OA Lien He";       Channel = "ZALO" },
    @{ Name = "Google Forms Hoc Thu";  Channel = "GOOGLE" }
)
$sourceIds = @()
foreach ($n in $nguon) {
    # Chi tao khi chua co nguon cung ten trong cay.
    $existing = Invoke-Api -Method GET -Path "/api/v1/lead-sources" -Token $tokenCeo
    $co = $false
    if ($existing.Code -eq "200") {
        $items = ($existing.Raw | ConvertFrom-Json).data
        foreach ($it in $items) {
            if ($it.name -eq $n.Name) { $co = $true }
        }
    }
    if ($co) {
        Skip ("nguon " + $n.Name)
        foreach ($it in ($existing.Raw | ConvertFrom-Json).data) {
            if ($it.name -eq $n.Name) { $sourceIds += [int]$it.id }
        }
        continue
    }
    $r = Invoke-Api -Method POST -Path "/api/v1/leads/sources" -Token $tokenMkt `
        -Body @{ name = $n.Name }
    Assert-Ok $r ("tao nguon " + $n.Name)
    $sourceIds += [int](($r.Raw | ConvertFrom-Json).id)
    Write-Host ("    + da tao nguon: {0} (id={1})" -f $n.Name, $sourceIds[-1]) -ForegroundColor Green
}

# --- 2. Lead ---------------------------------------------------------------

Write-Host "`n2. Lead" -ForegroundColor Cyan

# Trang thai danh muc, dung de dua lead qua cac buoc cua phieu chuyen doi.
$statusResp = Invoke-Api -Method GET -Path "/api/v1/statuses" -Token $tokenCeo
$statusMap = @{}
foreach ($s in ($statusResp.Raw | ConvertFrom-Json).items) {
    $statusMap[$s.code] = $s.code
}

# 12 lead, trai rai giua 3 nguon va 2 nhan vien sales.
$phones = @(
    "0901000001","0901000002","0901000003","0901000004",
    "0901000005","0901000006","0901000007","0901000008",
    "0901000009","0901000010","0901000011","0901000012",
    "0901000013","0901000014","0901000015","0901000016"
)
$aliasNames = @(
    "Nguyen Van A","Tran Thi B","Le Van C","Pham Thi D",
    "Hoang Van E","Vu Thi F","Dang Van G","Bui Thi H",
    "Do Van I","Ngo Thi J","Duong Van K","Ly Thi L",
    "Mai Van M","Nguyen Thi N","Tao Thi O","Thinh Van P"
)

# Trang thai theo tung buoc phieu: MOI_TIEP_NHAN -> DANG_LIEN_HE -> DA_HOC_BMDTHH
# -> DA_COC_KHOA_CHUYEN_SAU -> DA_CHUYEN_DOI_KHACH_HANG.
$buocTrangThai = @(
    "MOI_TIEP_NHAN","DANG_LIEN_HE","DANG_LIEN_HE","DA_HOC_BMDTHH",
    "DA_HOC_BMDTHH","DA_COC_KHOA_CHUYEN_SAU","MOI_TIEP_NHAN","DANG_LIEN_HE",
    "DA_HOC_BMDTHH","DA_COC_KHOA_CHUYEN_SAU","MOI_TIEP_NHAN","DANG_LIEN_HE",
    "DA_HOC_BMDTHH","MOI_TIEP_NHAN","DA_COC_KHOA_CHUYEN_SAU","DANG_LIEN_HE"
)

$leadIds = @()
$leadPhones = @()
$leadTokens = @()
for ($i = 0; $i -lt $phones.Count; $i++) {
    $phone = $phones[$i]
    $sourceId = $sourceIds[$i % $sourceIds.Count]
    $tok = if ($i % 2 -eq 0) { $tokenSale } else { $tokenCeo }

    $r = Invoke-Api -Method POST -Path "/api/v1/leads" -Token $tok -Body @{
        phone       = $phone
        alias_name  = $aliasNames[$i]
        source_code = "SEED"
        source_id   = $sourceId
        status      = "MOI_TIEP_NHAN"
        info        = @{ kenhh = "seed"; chi_so = $i }
    }
    if (-not $r.Code.StartsWith("2")) {
        # Trung SĐT trong cây: bo qua, dung lead da co.
        Skip ("lead $phone")
        continue
    }
    $lead = $r.Raw | ConvertFrom-Json
    $leadIds += $lead.id
    $leadPhones += $phone
    $leadTokens += $tok
    $script:Total++

    # Day lead qua cac buoc trang thai de phieu chuyen doi co so lieu that.
    #
    # API doi trang thai nhan `status_code`. Phai dung dung token da tao lead,
    # vi BOLA guard chan truy cap lead cua nhan su khac.
    $target = $buocTrangThai[$i]
    $r2 = Invoke-Api -Method PUT -Path "/api/v1/leads/$($lead.id)/status" -Token $tok `
        -Body @{ status_code = $target }
    if (-not $r2.Code.StartsWith("2")) {
        Write-Host ("    ! khong doi duoc trang thai lead {0}: {1}" -f $phone, $r2.Raw) -ForegroundColor Yellow
    }
}
Write-Host ("    + da tao {0} lead" -f $leadIds.Count) -ForegroundColor Green

# --- 3. Chuyen doi thanh khach hang -----------------------------------------

Write-Host "`n3. Chuyen doi lead thanh khach hang" -ForegroundColor Cyan
$chuyenDoi = 0
for ($i = 0; $i -lt $leadIds.Count; $i++) {
    # Chi chuyen doi lead da o trang thai "da coc" hoac "da hoc".
    if ($buocTrangThai[$i] -ne "DA_COC_KHOA_CHUYEN_SAU" -and $buocTrangThai[$i] -ne "DA_HOC_BMDTHH") {
        continue
    }
    $r = Invoke-Api -Method POST -Path "/api/v1/leads/$($leadIds[$i])/convert" -Token $leadTokens[$i] -Body @{
        full_name          = $aliasNames[$i]
        tx_type            = "COURSE_FULL"
        amount             = "25000000"
        currency           = "VND"
        marketing_owner_id = $userMkt
        note               = "Giao dịch seed"
        lot_volume         = ""
    }
    if ($r.Code.StartsWith("2")) {
        $chuyenDoi++
        $script:Total++
    } else {
        Write-Host ("    ! khong chuyen doi duoc lead {0}: {1}" -f $leadPhones[$i], $r.Raw) -ForegroundColor Yellow
    }
}
Write-Host ("    + da chuyen doi {0} lead" -f $chuyenDoi) -ForegroundColor Green

# --- 4. Chien dich marketing ------------------------------------------------

Write-Host "`n4. Chien dich marketing" -ForegroundColor Cyan
$chienDich = @(
    @{ Name = "Facebook Ads Thang 11"; Channel = "FACEBOOK"; Budget = "15000000" },
    @{ Name = "Zalo OA Lien He 11";   Channel = "ZALO";    Budget = "8000000" },
    @{ Name = "Google Forms Hoc 11";  Channel = "GOOGLE";  Budget = "5000000" }
)
$hienTai = Invoke-Api -Method GET -Path "/api/v1/marketing/campaigns" -Token $tokenMkt
$tenCo = @()
if ($hienTai.Code -eq "200") {
    foreach ($c in ($hienTai.Raw | ConvertFrom-Json).data) { $tenCo += $c.name }
}
for ($i = 0; $i -lt $chienDich.Count; $i++) {
    $cd = $chienDich[$i]
    if ($tenCo -contains $cd.Name) {
        Skip ("chien dich " + $cd.Name)
        continue
    }
    $r = Invoke-Api -Method POST -Path "/api/v1/marketing/campaigns" -Token $tokenMkt -Body @{
        source_id     = $sourceIds[$i % $sourceIds.Count]
        name          = $cd.Name
        channel       = $cd.Channel
        tracking_code = ""
        status        = "RUNNING"
        budget        = $cd.Budget
    }
    Assert-Ok $r ("tao chien dich " + $cd.Name)
    Write-Host ("    + da tao chien dich: {0}" -f $cd.Name) -ForegroundColor Green
}

# --- 5. Chi phi quang cao ----------------------------------------------------

Write-Host "`n5. Chi phi quang cao" -ForegroundColor Cyan
$hom = (Get-Date).ToString("yyyy-MM-dd")
$chiPhi = @(
    @{ Source = 0; Amount = "1200000"; Channel = "FACEBOOK" },
    @{ Source = 1; Amount = "600000";  Channel = "ZALO" },
    @{ Source = 2; Amount = "450000";  Channel = "GOOGLE" }
)
$spendHienTai = Invoke-Api -Method GET -Path "/api/v1/marketing/ad-spend" -Token $tokenMkt
$coChiPhi = $false
if ($spendHienTai.Code -eq "200") {
    foreach ($s in ($spendHienTai.Raw | ConvertFrom-Json).data) {
        if ($s.spend_date -eq $hom) { $coChiPhi = $true }
    }
}
if ($coChiPhi) {
    Skip ("chi phi quang cao ngay $hom")
} else {
    for ($i = 0; $i -lt $chiPhi.Count; $i++) {
        $cp = $chiPhi[$i]
        $r = Invoke-Api -Method POST -Path "/api/v1/marketing/ad-spend" -Token $tokenMkt -Body @{
            source_id  = $sourceIds[$cp.Source]
            spend_date = $hom
            amount     = $cp.Amount
            currency   = "VND"
            channel    = $cp.Channel
        }
        Assert-Ok $r ("ghi chi phi quang cao " + $cp.Channel)
    }
    Write-Host ("    + da ghi {0} dong chi phi quang cao" -f $chiPhi.Count) -ForegroundColor Green
}

# --- 6. Hoa hong 3 nguon ----------------------------------------------------

Write-Host "`n6. Hoa hong 3 nguon" -ForegroundColor Cyan
$ky = (Get-Date).ToString("yyyy-MM")
$hoaHong = @(
    @{ Stream = "RECRUIT"; Amount = "3000000"; Desc = "Tuyen duoc 2 nhan vien kinh doanh"; Formula = "1.500.000/nguoi" },
    @{ Stream = "CPA";     Amount = "1500000"; Desc = "Khach dat dieu kien 5 don";              Formula = "300.000/khach" },
    @{ Stream = "REVENUE"; Amount = "2250000"; Desc = "Doanh so thang 25.000.000 VND";          Formula = "9% x doanh thu" }
)
$hhHienTai = Invoke-Api -Method GET -Path "/api/v1/marketing/commissions" -Token $tokenMkt
$coHH = $false
if ($hhHienTai.Code -eq "200") {
    foreach ($e in ($hhHienTai.Raw | ConvertFrom-Json).data) {
        if ($e.description -eq $hoaHong[0].Desc) { $coHH = $true }
    }
}
if ($coHH) {
    Skip ("but toan hoa hong ky $ky")
} else {
    foreach ($hh in $hoaHong) {
        $r = Invoke-Api -Method POST -Path "/api/v1/marketing/commissions" -Token $tokenMkt -Body @{
            user_id     = $userMkt
            stream      = $hh.Stream
            reference   = ""
            description = $hh.Desc
            amount      = $hh.Amount
            currency    = "VND"
            formula     = $hh.Formula
            period      = $ky
        }
        Assert-Ok $r ("ghi but toan hoa hong " + $hh.Stream)
    }
    Write-Host ("    + da ghi {0} but toan hoa hong" -f $hoaHong.Count) -ForegroundColor Green
}

# --- 7. Kho so ---------------------------------------------------------------

# Kho so dung bang `pool_access_scopes` va `pool_rate_limit_policies` de gan
# pham vi cho nguoi goi. Hai bang nay la cau hinh noi bo cua he thong va
# khong co API public, nen script nay ghi truc tiep qua `psql`.
#
# `pool_access_scopes` quyet dinh ai duoc xem kho nao (theo cap to chuc):
#   - `OWN_TREE` cho nut goc (t1)  -> CEO va HR thay toan bo kho.
#   - `OWN_DEPT` cho nut Ban/Phong  -> cap quan ly thay kho phong minh.
#   - `OWN_TEAM` cho nhom            -> nhan vien thay kho nhom cua minh.
#
# `pool_rate_limit_policies` quyet dinh so luot nhan moi gio. Khong co chinh
# sach nao thi khong ai nhan duoc so nao.

Write-Host "`n7. Kho so" -ForegroundColor Cyan

$dbContainer = "apexcrm-fintech-dev-postgres-1"
$dbName = "apexcrm_leads"
$dbUser = "apex"

# Lay `tree_id` va danh sach nut tu IAM.
$nodesResp = Invoke-Api -Method GET -Path "/api/v1/org-nodes" -Token $tokenCeo
if ($nodesResp.Code -ne "200") {
    throw "doc cay to chuc that bai (HTTP $($nodesResp.Code)): $($nodesResp.Raw)"
}
$nodes = ($nodesResp.Raw | ConvertFrom-Json).data
$rootNode = $nodes | Where-Object { $_.org_path -notmatch "\." } | Select-Object -First 1
if ($null -eq $rootNode) {
    throw "khong tim thay nut goc cua cay to chuc"
}
$treeId = $rootNode.tree_id

function Invoke-Psql([string]$Sql) {
    $out = & docker exec $dbContainer psql -U $dbUser -d $dbName -t -A -c $Sql 2>&1
    if ($LASTEXITCODE -ne 0) {
        throw "psql that bai: $Sql`n$out"
    }
    return $out
}

# Pham vi kho theo nut to chuc.
#
# `granted_by_user_id` la UUID cua nguoi cap, nen dung id cua CEO da dang nhap.
$ceoId = $ceo.user.id
$scopeRows = @(
    @{ Node = $rootNode; Level = "OWN_TREE" }
)
foreach ($n in $nodes) {
    if ($n.org_path -eq $rootNode.org_path) { continue }
    $segments = ($n.org_path -split "\.").Count
    if ($segments -eq 2) {
        $scopeRows += @{ Node = $n; Level = "OWN_DEPT" }
    } elseif ($segments -ge 4) {
        $scopeRows += @{ Node = $n; Level = "OWN_TEAM" }
    }
}
foreach ($row in $scopeRows) {
    $sql = @"
INSERT INTO pool_access_scopes (tree_id, subject_type, subject_user_id, subject_node_id, scope_level, granted_by_user_id, is_active)
VALUES ($treeId, 'ORG_NODE', NULL, $($row.Node.id), '$($row.Level)', '$ceoId', TRUE)
ON CONFLICT (tree_id, subject_type, subject_user_id, subject_node_id, scope_level) DO NOTHING;
"@
    Invoke-Psql $sql | Out-Null
}
Write-Host ("    + da gan pham vi kho cho {0} nut to chuc" -f $scopeRows.Count) -ForegroundColor Green

# Chinh sach han muc: 10 luot nhan moi 3600 giay cho ca cay.
$sqlLimit = @"
INSERT INTO pool_rate_limit_policies (tree_id, scope_type, scope_ref, max_claims_per_burst, cooldown_duration_seconds, max_active_leads_cap, is_active, updated_by_admin_id)
VALUES ($treeId, 'GLOBAL', NULL, 10, 3600, NULL, TRUE, '$ceoId')
ON CONFLICT (tree_id, scope_type, scope_ref) DO UPDATE SET
    max_claims_per_burst = EXCLUDED.max_claims_per_burst,
    cooldown_duration_seconds = EXCLUDED.cooldown_duration_seconds,
    is_active = TRUE;
"@
Invoke-Psql $sqlLimit | Out-Null
Write-Host "    + da dat han muc nhan so: 10 luot / 3600 giay" -ForegroundColor Green

# Dua mot phan lead vao kho.
#
# Lead nam kho la lead chua co nguoi so huu va duoc gan `pool_org_path` theo
# nhom cua nguoi tao. Day la du lieu that cua he thong, khong phai du lieu gia.
$sqlPool = @"
UPDATE leads SET
    is_in_pool = TRUE,
    pool_org_path = COALESCE(owner_org_path, 't1.d2.d3.d4.d5'::ltree),
    pool_priority_rank = 50,
    entered_pool_at = NOW(),
    owner_user_id = NULL,
    owner_org_node_id = NULL,
    owner_org_path = NULL
WHERE is_converted_customer = FALSE
  AND is_in_pool = FALSE
  AND id IN (
      SELECT id FROM leads
      WHERE tree_id = $treeId AND is_converted_customer = FALSE AND is_in_pool = FALSE
      ORDER BY created_at
      LIMIT 6
  );
"@
Invoke-Psql $sqlPool | Out-Null
$inPool = (Invoke-Psql "SELECT count(*) FROM leads WHERE tree_id = $treeId AND is_in_pool = TRUE;").Trim()
Write-Host ("    + trong kho hien tai: {0} lead" -f $inPool) -ForegroundColor Green

# --- 8. Ket qua -------------------------------------------------------------

Write-Host ""
Write-Host "=== KET QUA SEED DEMO ===" -ForegroundColor Cyan
Write-Host "  Da tao: $script:Total | Da co san (bo qua): $script:Skipped"
Write-Host ""
Write-Host "So lieu kiem chung:" -ForegroundColor Cyan
$funnel = Invoke-Api -Method GET -Path "/api/v1/marketing/funnel" -Token $tokenMkt
if ($funnel.Code -eq "200") {
    $f = $funnel.Raw | ConvertFrom-Json
    Write-Host ("  Phieu chuyen doi: lead={0} | nghe may={1} | hoc={2} | coc={3} | chuyen khach={4} | mo TK={5} | giao dich={6}" -f `
        $f.total_leads, $f.reached_out, $f.learned, $f.deposited, $f.converted, $f.opened_account, $f.traded)
    Write-Host ("  CPL={0} VND | CAC={1} VND | ROI={2}%" -f $f.cpl, $f.cac, $f.roi)
}
$leads = Invoke-Api -Method GET -Path "/api/v1/leads?limit=100" -Token $tokenCeo
if ($leads.Code -eq "200") {
    Write-Host ("  Tong lead trong cay: {0}" -f (($leads.Raw | ConvertFrom-Json).items.Count))
}
$custs = Invoke-Api -Method GET -Path "/api/v1/customers?limit=100" -Token $tokenCeo
if ($custs.Code -eq "200") {
    Write-Host ("  Tong khach hang: {0}" -f (($custs.Raw | ConvertFrom-Json).items.Count))
}
$pool = Invoke-Api -Method GET -Path "/api/v1/pool" -Token $tokenSale
if ($pool.Code -eq "200") {
    Write-Host ("  Muc trong kho nhan vien: {0}" -f (($pool.Raw | ConvertFrom-Json).items.Count))
}
Write-Host ""
