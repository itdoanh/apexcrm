#!/usr/bin/env pwsh
# Dat mat khau cho cac tai khoan mau de nguoi thu thuong ngay duoc.
#
# Script dung API that cua IAM qua Gateway/BFF, khong ghi truc tiep vao DB:
#   - Dang nhap bang endpoint phat trien (IAM_DEV_LOGIN_ENABLED=true).
#   - Goi PUT /api/v1/users/{id}/password bang token cua cap quan ly.
#
# Chay sau khi da co `scripts/run-native.ps1` len:
#   powershell -ExecutionPolicy Bypass -File scripts/seed-staff-passwords.ps1
#
# Script la idempotent: chay lai van cho ket qua giong nhau.

param(
    [string]$Gateway = "http://127.0.0.1:8080",
    [string]$Password = "NhanVien@Apex2026"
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
    $tmp = Join-Path $env:TEMP "apex_staffpwd_body.json"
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

Write-Host ""
Write-Host "=== DAT MAT KHAU CHO TAI KHOAN MAU ===" -ForegroundColor Cyan

# --- 1. Dang nhap cap quan ly ------------------------------------------------

$tmp = Join-Path $env:TEMP "apex_staffpwd_login.json"
Write-Utf8NoBom $tmp '{"email":"ceo@apex.test"}'
$raw = & curl.exe -s -X POST "$Gateway/api/v1/auth/dev" `
    -H "Content-Type: application/json" --data-binary "@$tmp"
$ceo = $raw | ConvertFrom-Json
if ($null -eq $ceo.access_token) {
    throw "dang nhap phat trien that bai: $raw"
}
$token = $ceo.access_token
Write-Host "  dang nhap: ceo@apex.test" -ForegroundColor Green

# --- 2. Lay danh sach nhan su -----------------------------------------------

$r = Invoke-Api -Method GET -Path "/api/v1/personnel" -Token $token
if ($r.Code -ne "200") {
    throw "doc danh sach nhan su that bai (HTTP $($r.Code)): $($r.Raw)"
}
# Response dung khoa `personnel` (khong phai `items`).
$people = ($r.Raw | ConvertFrom-Json).personnel
if ($null -eq $people) { $people = @() }
Write-Host ("  tim thay {0} nhan su" -f $people.Count) -ForegroundColor Green

# --- 3. Dat mat khau --------------------------------------------------------
#
# Luu y quan trong: `PUT /api/v1/users/{id}/password` TANG `token_version` cua
# tai khoan bi doi — day chinh la co che thu hoi phien ngay lap tuc. Neu ta doi
# mat khau cho CHINH tai khoan dang dung (ceo@apex.test) thi token cua script
# bi thu hoi ngay tu buoc do => cac buoc sau nhan 401 `PHIEN_KHONG_HOP_LE`.
#
# Vi vay script DANG NHAP LAI truoc moi lan goi API. Do la hieu ung do
# co biet cua co che thu hoi phien, khong phai loi.
$count = 0
foreach ($p in $people) {
    if ($p.has_password -eq $true) {
        Write-Host ("    = {0} (da co mat khau)" -f $p.email) -ForegroundColor DarkGray
        continue
    }

    # Dang nhap lai cap quan ly truoc moi thao tac.
    $raw = & curl.exe -s -X POST "$Gateway/api/v1/auth/dev" `
        -H "Content-Type: application/json" --data-binary "@$tmp"
    $token = ($raw | ConvertFrom-Json).access_token
    if (-not $token) {
        Write-Host ("    ! khong dang nhap lai duoc, dung buoc nay" -f $p.email) -ForegroundColor Yellow
        continue
    }

    $r2 = Invoke-Api -Method PUT -Path "/api/v1/users/$($p.id)/password" -Token $token -Body @{
        new_password = $Password
    }
    if ($r2.Code.StartsWith("2")) {
        $count++
        Write-Host ("    + {0}" -f $p.email) -ForegroundColor Green
    } else {
        Write-Host ("    ! {0}: HTTP {1} {2}" -f $p.email, $r2.Code, $r2.Raw) -ForegroundColor Yellow
    }
}

Write-Host ""
Write-Host ("  Da dat mat khau cho {0} tai khoan." -f $count) -ForegroundColor Cyan
Write-Host "  Mat khau: $Password" -ForegroundColor Cyan
Write-Host ""
