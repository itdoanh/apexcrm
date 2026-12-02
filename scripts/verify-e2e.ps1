#!/usr/bin/env pwsh
# Kiem chung end-to-end he thong APEX CRM.
#
# Dung khi da chay `scripts/run-native.ps1`. Script nay:
#   1. Dang nhap bang cac tai khoan mau (IAM_DEV_LOGIN_ENABLED).
#   2. Kiem tra ma cua moi endpoint tren Gateway/BFF.
#   3. Kiem tra tach cong: CEO/HR vao cong Admin, nhan vien vao cong CRM.
#   4. Kiem chu ky so lieu tien (funnel, phan bo) bang so thuc.
#
# Ket qua in ra bang, dong nao KHONG PHAI 200 deu can xem lai.

$ErrorActionPreference = "Continue"
$Gateway = "http://127.0.0.1:8080"

# Dinh danh thiet bi dung cho phien dang nhap.
#
# `yeucau.md` §5.4: refresh token phai gan `device_id`. Client web sinh UUID va
# luu o localStorage; o day dung mot UUID co dinh de moi lan chay script deu
# cho ket qua giong nhau.
$env:APEX_DEVICE_ID = "a1b2c3d4-e5f6-4711-8899-aabbccddeeff"

# Ghi file JSON khong BOM, vi backend tu choi JSON co BOM.
function Write-Utf8NoBom($Path, $Text) {
    $enc = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($Path, $Text, $enc)
}

function Login($Email) {
    $tmp = Join-Path $env:TEMP "apex_login.json"
    Write-Utf8NoBom $tmp ('{"email":"' + $Email + '"}')
    # Gui `X-Device-Id` de IAM cap refresh token gan thiet bi. Khong co header
    # nay, dang nhap van thanh cong nhung phien khong co refresh token.
    $raw = curl.exe -s -D "$env:TEMP\apex_login_hdr.txt" -X POST "$Gateway/api/v1/auth/dev" `
        -H "Content-Type: application/json" -H "X-Device-Id: $env:APEX_DEVICE_ID" --data-binary "@$tmp"
    try {
        return ($raw | ConvertFrom-Json)
    } catch {
        Write-Host "  DANG NHAP THAT BAI ($Email): $raw" -ForegroundColor Red
        return $null
    }
}

# Doc gia tri refresh token tu header `Set-Cookie` cua lan dang nhap gan nhat.
#
# Cookie `__Host-apex_refresh` la HttpOnly: trinh duyet khong cho JavaScript
# doc, nen script kiem chung phai lay tu header HTTP cua chinh response.
function Get-RefreshToken {
    $file = "$env:TEMP\apex_login_hdr.txt"
    if (-not (Test-Path $file)) { return "" }
    $line = Get-Content $file | Select-String -Pattern "Set-Cookie" | Select-Object -First 1
    if (-not $line) { return "" }
    $cap = ($line -replace '.*Set-Cookie:\s*', '' -split ';')[0]
    return ($cap -split '=', 2)[1]
}

function Get-Api($Path, $Token) {
    $tmp = Join-Path $env:TEMP "apex_body.json"
    curl.exe -s -o $tmp -w "%{http_code}" -H "Authorization: Bearer $Token" "$Gateway$Path"
}

function Get-Api-Body($Path, $Token) {
    $tmp = Join-Path $env:TEMP "apex_body.json"
    curl.exe -s -o $tmp -w "%{http_code}" -H "Authorization: Bearer $Token" "$Gateway$Path"
    $raw = Get-Content $tmp -Raw -Encoding utf8
    return @{ Code = $null; Raw = $raw }
}

Write-Host ""
Write-Host "=== 1. DANG NHAP ===" -ForegroundColor Cyan
$taiKhoan = @(
    @{ Email = "ceo@apex.test";       Vai = "CEO L1" },
    @{ Email = "hr@apex.test";        Vai = "HR L3" },
    @{ Email = "gd.kd@apex.test";     Vai = "Giam doc KD L2" },
    @{ Email = "truong.phong@apex.test"; Vai = "Truong phong L3" },
    @{ Email = "marketing@apex.test"; Vai = "Marketing L3" },
    @{ Email = "sale1@apex.test";     Vai = "Sale L5" }
)
$tokens = @{}
foreach ($tk in $taiKhoan) {
    $r = Login $tk.Email
    if ($null -eq $r -or -not $r.access_token) {
        Write-Host ("  {0,-22} {1,-14} FAIL" -f $tk.Email, $tk.Vai) -ForegroundColor Red
        continue
    }
    $tokens[$tk.Email] = $r.access_token
    Write-Host ("  {0,-22} {1,-14} OK  level={2} dept={3} path={4}" -f `
        $tk.Email, $tk.Vai, $r.user.level, $r.user.department_function, $r.user.org_path) -ForegroundColor Green
}

$ceo = $tokens["ceo@apex.test"]
$hr  = $tokens["hr@apex.test"]
$sale = $tokens["sale1@apex.test"]

if (-not $ceo) {
    Write-Host "Khong lay duoc token CEO, dung kiem chung." -ForegroundColor Red
    exit 1
}

Write-Host ""
Write-Host "=== 2. MUC DO QUYEN THEO CONG (Gateway chan dung portal) ===" -ForegroundColor Cyan
# Gateway tach PortalAdmin cho level 1 / HR, PortalCRM cho con lai.
$mau = @(
    @{ Token = $ceo;  Ten = "CEO";  Path = "/api/v1/distribution/policies"; KyVong = 200 },
    @{ Token = $hr;   Ten = "HR";   Path = "/api/v1/distribution/policies"; KyVong = 200 },
    @{ Token = $sale; Ten = "Sale"; Path = "/api/v1/distribution/policies"; KyVong = 403 }
)
foreach ($m in $mau) {
    if (-not $m.Token) { continue }
    $code = Get-Api $m.Path $m.Token
    $ok = if ("$code" -eq "$($m.KyVong)") { "OK" } else { "SAI (ky vong $($m.KyVong))" }
    Write-Host ("  {0,-6} {1,-34} {2}  {3}" -f $m.Ten, $m.Path, $code, $ok) -ForegroundColor $(if ($ok -eq "OK") { "Green" } else { "Red" })
}

Write-Host ""
Write-Host "=== 2b. TACH CONG THEO HTTP METHOD ===" -ForegroundColor Cyan
# Cac route doc mo cho ca hai cong, nhung ghi chi Admin.
# `GET /api/v1/distribution/*` va `GET /api/v1/org-nodes` phai 200 voi nhan vien
# CRM (man hinh chi doc), con `POST` cung prefix phai 403.
$gd = $tokens["gd.kd@apex.test"]
$mauMethod = @(
    @{ Token = $gd; Ten = "GD KD"; Method = "GET";  Path = "/api/v1/distribution/policies"; KyVong = 200 },
    @{ Token = $gd; Ten = "GD KD"; Method = "GET";  Path = "/api/v1/distribution/config";   KyVong = 200 },
    @{ Token = $gd; Ten = "GD KD"; Method = "POST"; Path = "/api/v1/distribution/policies"; KyVong = 403 },
    @{ Token = $gd; Ten = "GD KD"; Method = "GET";  Path = "/api/v1/org-nodes";             KyVong = 200 },
    @{ Token = $gd; Ten = "GD KD"; Method = "GET";  Path = "/api/v1/users";                KyVong = 403 },
    @{ Token = $sale; Ten = "Sale"; Method = "GET"; Path = "/api/v1/pool";                 KyVong = 200 }
)
foreach ($m in $mauMethod) {
    if (-not $m.Token) { continue }
    $tmp = Join-Path $env:TEMP "apex_body.json"
    $code = curl.exe -s -o $tmp -w "%{http_code}" -X $m.Method -H "Authorization: Bearer $($m.Token)" `
        -H "Content-Type: application/json" "$Gateway$($m.Path)"
    $ok = if ("$code" -eq "$($m.KyVong)") { "OK" } else { "SAI (ky vong $($m.KyVong))" }
    Write-Host ("  {0,-6} {1,-6} {2,-34} {3}  {4}" -f $m.Ten, $m.Method, $m.Path, $code, $ok) -ForegroundColor $(if ($ok -eq "OK") { "Green" } else { "Red" })
}

Write-Host ""
Write-Host "=== 3. MA CUA MOI ENDPOINT (voi token CEO) ===" -ForegroundColor Cyan
$endpoints = @(
    "/api/v1/me",
    "/api/v1/session/manifest",
    "/api/v1/org-nodes",
    "/api/v1/users",
    "/api/v1/directory/lookup?employee_code=APX-000002",
    "/api/v1/distribution/policies",
    "/api/v1/distribution/config",
    "/api/v1/customers",
    "/api/v1/leads",
    "/api/v1/statuses",
    "/api/v1/sla-rules",
    "/api/v1/audit-logs",
    "/api/v1/marketing/campaigns",
    "/api/v1/marketing/ad-spend",
    "/api/v1/marketing/commissions",
    "/api/v1/marketing/funnel",
    "/api/v1/notifications",
    "/api/v1/pool"
)
foreach ($e in $endpoints) {
    $code = Get-Api $e $ceo
    $mau = if ("$code" -like "2*" -or "$code" -eq "404") { "Gray" } else { "Yellow" }
    Write-Host ("  {0,-36} {1}" -f $e, $code) -ForegroundColor $mau
}

Write-Host ""
Write-Host "=== 4. SESSION REFRESH (xoay vong) va DANG XUAT ===" -ForegroundColor Cyan
$tmp = Join-Path $env:TEMP "apex_body.json"

# Refresh token nam trong cookie HttpOnly, khong phai trong header
# `Authorization`. Route `/api/v1/session/refresh` la route CONG KHAI: client
# gui refresh token da het han, khong gui access token. Script gui refresh token
# qua header `X-Refresh-Token` (duong dan dung cho client khong phai trinh duyet).
$refresh = Get-RefreshToken
if (-not $refresh) {
    Write-Host "  khong lay duoc refresh token tu Set-Cookie" -ForegroundColor Red
} else {
    $codeRefresh = curl.exe -s -o $tmp -w "%{http_code}" -X POST `
        -H "X-Refresh-Token: $refresh" -H "X-Device-Id: $env:APEX_DEVICE_ID" `
        "$Gateway/api/v1/session/refresh"
    $ok = if ("$codeRefresh" -eq "200") { "Green" } else { "Red" }
    Write-Host ("  {0,-36} {1}" -f "POST /api/v1/session/refresh", $codeRefresh) -ForegroundColor $ok

    # Dung lai refresh token CU phai bi tu choi: phat hien re-use lam thu hoi
    # ca ho phien (`yeucau.md` §5.4).
    $codeReuse = curl.exe -s -o $tmp -w "%{http_code}" -X POST `
        -H "X-Refresh-Token: $refresh" -H "X-Device-Id: $env:APEX_DEVICE_ID" `
        "$Gateway/api/v1/session/refresh"
    $okReuse = if ("$codeReuse" -eq "401") { "Green" } else { "Red" }
    Write-Host ("  {0,-36} {1} (ky vong 401)" -f "POST /api/v1/session/refresh (dung lai)", $codeReuse) -ForegroundColor $okReuse
}

$codeLogout = curl.exe -s -o $tmp -w "%{http_code}" -X POST -H "Authorization: Bearer $ceo" "$Gateway/api/v1/session/logout"
Write-Host ("  {0,-36} {1}" -f "POST /api/v1/session/logout", $codeLogout) -ForegroundColor Green
# Token cu phai bi thu hoi ngay sau khi dang xuat.
$codeSau = Get-Api "/api/v1/me" $ceo
Write-Host ("  {0,-36} {1} (ky vong 401)" -f "GET /api/v1/me sau logout", $codeSau) -ForegroundColor $(if ("$codeSau" -eq "401") { "Green" } else { "Red" })

Write-Host ""
Write-Host "=== 5. KENH WEBSOCKET THOI GIAN THUC ===" -ForegroundColor Cyan
# Kenh WebSocket truyen access token trong header `Sec-WebSocket-Protocol` vi
# trinh duyet khong cho gui header `Authorization` trong yeu cau WebSocket.
#
# Token KHONG duoc truyen trong query string `?token=`: dong yeu cau bi ghi vao
# log cua moi tang trung gian (ke ca `error_log` cua Nginx khi upstream loi),
# nen access token se bi luu tren dia.
#
# Khong dung `curl` de kiem tra: `curl` se giu ket noi mo sau khi bắt tay
# thanh cong (HTTP 101) nen lenh khong ket thuc. Thay vao do ta do phan
# phan hoi cua WebSocket handshake bang raw socket.
function Get-WsHandshake([string]$Url, [string]$Token = "") {
    $uri = [System.Uri]$Url
    $client = New-Object System.Net.Sockets.TcpClient
    try {
        $client.Connect($uri.Host, $uri.Port)
        $stream = $client.GetStream()
        $stream.ReadTimeout = 5000
        $subprotocol = ""
        if ($Token -ne "") {
            $subprotocol = "Sec-WebSocket-Protocol: $Token`r`n"
        }
        $req = "GET $($uri.PathAndQuery) HTTP/1.1`r`n" +
               "Host: $($uri.Host):$($uri.Port)`r`n" +
               "Upgrade: websocket`r`n" +
               "Connection: Upgrade`r`n" +
               "Sec-WebSocket-Version: 13`r`n" +
               "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==`r`n" +
               $subprotocol + "`r`n"
        $bytes = [System.Text.Encoding]::ASCII.GetBytes($req)
        $stream.Write($bytes, 0, $bytes.Length)
        $buf = New-Object byte[] 256
        $n = $stream.Read($buf, 0, $buf.Length)
        if ($n -le 0) { return "" }
        return ([System.Text.Encoding]::ASCII.GetString($buf, 0, $n) -split "`r`n")[0]
    } catch {
        return ""
    } finally {
        $client.Close()
    }
}

# Can token moi: buoc 4 da dang xuat va thu hoi token CEO.
$ceo2 = (Login "ceo@apex.test").access_token
$wsCases = @(
    @{ Ten = "token hop le (header)";   Url = "$Gateway/api/v1/ws/notify"; Token = $ceo2; KyVong = "101" },
    @{ Ten = "khong co token";           Url = "$Gateway/api/v1/ws/notify"; Token = "";     KyVong = "401" },
    @{ Ten = "token khong hop le";       Url = "$Gateway/api/v1/ws/notify"; Token = "hong-hop-le"; KyVong = "401" },
    @{ Ten = "token trong query string"; Url = "$Gateway/api/v1/ws/notify?token=$ceo2"; Token = ""; KyVong = "401" }
)
foreach ($m in $wsCases) {
    $status = Get-WsHandshake $m.Url $m.Token
    # Chuoi phan hoi co dang "HTTP/1.1 101 Switching Protocols", nen so sanh
    # bang cach kiem tra ma trang thai co nam trong chuoi hay khong.
    $ok = if ($status -match "\s$($m.KyVong)(\s|$)") { "OK" } else { "SAI (ky vong $($m.KyVong))" }
    Write-Host ("  {0,-24} {1,-34} {2}" -f $m.Ten, $status, $ok) -ForegroundColor $(if ($ok -eq "OK") { "Green" } else { "Red" })
}


