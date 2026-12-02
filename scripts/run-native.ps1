#!/usr/bin/env bash
# Khoi chay toan bo he thong APEX CRM tren may Windows ma khong can Docker build.
#
# Ly do: Docker Desktop tren may dev chi cap 2GB RAM / 2 CPU, nen viec bien
# dich Go trong container (go build) bi treo. Phuong phap nay bien dich truc
# tiep bang Go/Cargo tren host, chi dung Docker cho ha tang du lieu (PostgreSQL,
# Valkey, Kafka, ClickHouse) voi image da co san.
#
# Cach dung:
#   scripts/run-native.ps1          # khoi dong day du
#   scripts/run-native.ps1 -Stop    # dung toan bo
#
# Cac dich vu:
#   IAM        127.0.0.1:8081
#   Lead       127.0.0.1:8082
#   Notify     127.0.0.1:8083
#   Gateway    127.0.0.1:8080
#   Web        127.0.0.1:5173  (Vite dev server)
#
# Luu y: web dev server cua Vite tu chuyen tiep /api toi Gateway.

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Run  = Join-Path $Root ".run"
$Log  = Join-Path $Root ".run/logs"

function Write-Step($msg) { Write-Host "==> $msg" -ForegroundColor Cyan }

function Stop-All {
    Write-Step "Dung toan bo dich vu"
    $names = @("iam", "leads", "notify", "gateway-bff", "apex-pool", "apex-sla", "apex-distribution", "apex-audit")
    Get-Process -Name $names -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue

    # Dev server Vite cua lan chay truoc van chay, nen no giu cong 5173 va Vite
    # lan moi se tu chon cong 5174, khong dung dia chi da in ra cho nguoi dung.
    # Nen dung cac tien trinh dang lang nghe tren cong cua web truoc khi khoi dong lai.
    foreach ($port in @(5173, 5174, 5175)) {
        $conns = Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue
        foreach ($c in $conns) {
            Stop-Process -Id $c.OwningProcess -Force -ErrorAction SilentlyContinue
        }
    }
    Write-Step "Da dung"
}

function Clear-KafkaConsumerGroups {
    # Xoa cac nhom consumer cua he thong de moi lan chay bat dau tu trang thai
    # sach.
    #
    # Ly do: khi mot process bi dung doi (vi du do script bi treo roi chay lai),
    # thanh vien cua nhom Kafka cu chua het session timeout van con tren broker.
    # Lan chay sau se ghep them thanh vien moi, broker rebalance lien tuc, va
    # client cua `samsa` khong kiem tra `error_code` cua `JoinGroup` nen no
    # vong lap join khong duong va chet. Symptom: consumer bao loi
    # `AssignmentStrategyNotSupported("")` va khong theo kip topic.
    #
    # Group cu offset da commit se duoc broker giu lai; xoa group chi xoa
    # metadata cua consumer, khong xoa du lieu trong topic.
    $kafkaContainer = "apexcrm-fintech-dev-kafka-1"
    $groups = @("apex-distribution", "apex-sla", "apex-notify")

    $running = docker ps --format "{{.Names}}" 2>$null | Select-String -SimpleMatch $kafkaContainer
    if (-not $running) {
        # Docker chua chay hoac container khac ten. Bo qua buoc nay.
        return
    }

    foreach ($g in $groups) {
        # `-Delete` xoa group. Group khong ton tai thi lenh tra loi nhung khong
        # lam script dung, nen bo qua output.
        docker exec $kafkaContainer /opt/kafka/bin/kafka-consumer-groups.sh `
            --bootstrap-server localhost:19092 --delete --group $g 2>&1 | Out-Null
    }
    Write-Step "Da xoa nhom consumer Kafka cu"
}

if ($args -contains "-Stop") {
    Stop-All
    exit 0
}

New-Item -ItemType Directory -Force -Path $Run  | Out-Null
New-Item -ItemType Directory -Force -Path $Log | Out-Null
Stop-All

# ---------------------------------------------------------------- bien moi truong

$Env = @{}
Get-Content (Join-Path $Root "infra/compose/.env") | ForEach-Object {
    if ($_ -match '^\s*([^#=]+)=(.*)$') { $Env[$matches[1].Trim()] = $matches[2].Trim() }
}

$pw   = $Env["POSTGRES_PASSWORD"]
$user = $Env["POSTGRES_USER"]
$pgPort = $Env["POSTGRES_PORT"]
$vkPort = $Env["VALKEY_PORT"]
$kkPort = $Env["KAFKA_PORT"]
$chPort = $Env["CLICKHOUSE_HTTP_PORT"]
$iamDb = $Env["IAM_DATABASE_NAME"]
$leadDb = $Env["LEADS_DATABASE_NAME"]
$notifyDb = $Env["NOTIFY_DATABASE_NAME"]

$env:IAM_DATABASE_URL   = "postgres://${user}:${pw}@127.0.0.1:${pgPort}/${iamDb}"
$env:LEADS_DATABASE_URL = "postgres://${user}:${pw}@127.0.0.1:${pgPort}/${leadDb}"
$env:NOTIFY_DATABASE_URL = "postgres://${user}:${pw}@127.0.0.1:${pgPort}/${notifyDb}"
$env:IAM_HTTP_ADDR     = "127.0.0.1:8081"
$env:LEADS_HTTP_ADDR   = "127.0.0.1:8082"
$env:NOTIFY_HTTP_ADDR  = "127.0.0.1:8083"
$env:IAM_JWT_SECRET    = $Env["IAM_JWT_SECRET"]
$env:LEADS_JWT_SECRET  = $Env["IAM_JWT_SECRET"]
$env:NOTIFY_JWT_SECRET = $Env["IAM_JWT_SECRET"]
$env:GATEWAY_JWT_SECRET = $Env["IAM_JWT_SECRET"]
$env:IAM_GOOGLE_CLIENT_ID   = $Env["IAM_GOOGLE_CLIENT_ID"]
$env:LEADS_KAFKA_BROKERS    = "127.0.0.1:${kkPort}"
$env:IAM_KAFKA_BROKERS      = "127.0.0.1:${kkPort}"
$env:NOTIFY_KAFKA_BROKERS   = "127.0.0.1:${kkPort}"
$env:SLA_KAFKA_BROKERS      = "127.0.0.1:${kkPort}"
$env:DISTRIBUTION_KAFKA_BROKERS = "127.0.0.1:${kkPort}"
$env:IAM_VALKEY_ADDR     = "127.0.0.1:${vkPort}"
$env:IAM_VALKEY_PASSWORD = $Env["VALKEY_PASSWORD"]
$env:IAM_VALKEY_DB       = $Env["GATEWAY_VALKEY_DB"]
$env:NOTIFY_VALKEY_ADDR  = "127.0.0.1:${vkPort}"
$env:NOTIFY_VALKEY_PASSWORD = $Env["VALKEY_PASSWORD"]
$env:NOTIFY_VALKEY_DB    = $Env["NOTIFY_VALKEY_DB"]
$env:GATEWAY_VALKEY_ADDR = "127.0.0.1:${vkPort}"
$env:GATEWAY_VALKEY_PASSWORD = $Env["VALKEY_PASSWORD"]
$env:GATEWAY_VALKEY_DB   = $Env["GATEWAY_VALKEY_DB"]
$env:GATEWAY_REQUIRE_TOKEN_VERSION = $Env["GATEWAY_REQUIRE_TOKEN_VERSION"]
$env:GATEWAY_UPSTREAM_IAM   = "127.0.0.1:8081"
$env:GATEWAY_UPSTREAM_LEADS = "127.0.0.1:8082"
$env:GATEWAY_UPSTREAM_NOTIFY = "127.0.0.1:8083"
$env:LEADS_PHONE_ENC_KEY   = $Env["LEADS_PHONE_ENC_KEY"]
$env:LEADS_PHONE_HMAC_KEY  = $Env["LEADS_PHONE_HMAC_KEY"]
$env:LEADS_PHONE_MASK      = $Env["LEADS_PHONE_MASK"]
$env:LEADS_PHONE_MASK_PREFIX = $Env["LEADS_PHONE_MASK_PREFIX"]
$env:LEADS_PHONE_MASK_SUFFIX = $Env["LEADS_PHONE_MASK_SUFFIX"]
$env:POOL_DATABASE_URL     = $env:LEADS_DATABASE_URL
$env:POOL_VALKEY_URL       = "redis://127.0.0.1:${vkPort}"
$env:POOL_GRPC_ADDR       = "127.0.0.1:9090"
$env:POOL_PHONE_ENC_KEY    = $Env["LEADS_PHONE_ENC_KEY"]
$env:LEADS_POOL_GRPC_ADDR  = "127.0.0.1:9090"
$env:SLA_DATABASE_URL      = $env:LEADS_DATABASE_URL
$env:SLA_VALKEY_URL        = "redis://127.0.0.1:${vkPort}"
$env:SLA_QUEUE_KEY         = $Env["SLA_QUEUE_KEY"]
$env:DISTRIBUTION_IAM_DATABASE_URL   = $env:IAM_DATABASE_URL
$env:DISTRIBUTION_LEADS_DATABASE_URL = $env:LEADS_DATABASE_URL
$env:DISTRIBUTION_VALKEY_URL = "redis://127.0.0.1:${vkPort}"
$env:AUDIT_DATABASE_URL     = $env:LEADS_DATABASE_URL
$env:AUDIT_CLICKHOUSE_URL  = "http://127.0.0.1:${chPort}"
# Tai khoan doc nhat ky: `apex_audit_writer` co quyen INSERT + SELECT.
# Bien nay co the thieu o file .env cua may dev, nen lay gia tri mac dinh.
$env:AUDIT_CLICKHOUSE_USER = $(if ($Env["CLICKHOUSE_AUDIT_WRITER_USER"]) { $Env["CLICKHOUSE_AUDIT_WRITER_USER"] } else { "apex_audit_writer" })
$env:AUDIT_CLICKHOUSE_PASSWORD = $Env["CLICKHOUSE_AUDIT_WRITER_PASSWORD"]
$env:AUDIT_CLICKHOUSE_DATABASE = "audit"
$env:IAM_DEV_LOGIN_ENABLED = "true"

# --- Luong xac thuc System Admin (2FA TOTP) ------------------------------------
# Khong xuat bien nay thi `h.adminTokens == nil`, nen cung route
# `/api/v1/admin/*` bi tra 404 — cong quan tri hoat dong nhung khong dung
# duoc. Gia tri lay tu `infra/compose/.env` de khop voi Docker.
$env:IAM_ADMIN_AUTH_ENABLED = $(if ($Env["IAM_ADMIN_AUTH_ENABLED"]) { $Env["IAM_ADMIN_AUTH_ENABLED"] } else { "false" })
$env:IAM_ADMIN_TOTP_KEY     = $Env["IAM_ADMIN_TOTP_KEY"]

# --- Cai noi noi bo cho tang quan tri xuyen cay (phiên 38) ----------------------
# IAM goi thang vao service Lead va service Thong bao qua mang noi bo, xac thuc
# bang credential dung chung (`X-Internal-Token`).
#
# Ly do: tai khoan System Admin nam ngoai cay to chuc (`yeucau.md` §2.1), nen
# token cua no khong mang `tree_id` va khong co `user_id` nghiep vu. Route
# nghiep vu cua hai service kia tra quyen theo `user_id` nghiep vu, nen token
# quan tri khong the di qua do. IAM lam cau noi noi bo.
#
# Bien rong thi cac endpoint noi bo tra 401 cho moi request — tinh nang quan tri
# xuyen cay khong dung duoc, phan con lai van chay binh thuong.
$env:IAM_LEADS_URL             = "http://127.0.0.1:8082"
$env:IAM_LEADS_INTERNAL_TOKEN  = $Env["LEADS_INTERNAL_TOKEN"]
$env:LEADS_INTERNAL_TOKEN      = $Env["LEADS_INTERNAL_TOKEN"]
$env:IAM_NOTIFY_URL            = "http://127.0.0.1:8083"
$env:IAM_NOTIFY_INTERNAL_TOKEN = $Env["NOTIFY_INTERNAL_TOKEN"]
$env:NOTIFY_INTERNAL_TOKEN     = $Env["NOTIFY_INTERNAL_TOKEN"]

# ---------------------------------------------------------------- bien dich

function Build-Go {
    Write-Step "Bien dich dich vu Go"
    foreach ($s in @("iam", "leads", "notify", "gateway-bff")) {
        Push-Location (Join-Path $Root "services/$s")
        go build -trimpath -o (Join-Path $Run "$s.exe") ./cmd/server
        if ($LASTEXITCODE -ne 0) { Pop-Location; throw "Bien dich that bai: $s" }
        Pop-Location
    }
    Push-Location (Join-Path $Root "services/iam")
    go build -trimpath -o (Join-Path $Run "iam-seed.exe") ./cmd/seed
    if ($LASTEXITCODE -ne 0) { Pop-Location; throw "Bien dich that bai: iam-seed" }
    Pop-Location
}

function Start-Proc($name, $exe, $workdir) {
    Write-Step "Khoi dong $name"
    Start-Process -FilePath $exe -WorkingDirectory $workdir `
        -RedirectStandardOutput (Join-Path $Log "$name.out.log") `
        -RedirectStandardError  (Join-Path $Log "$name.err.log") `
        -WindowStyle Hidden
}

# ---------------------------------------------------------------- ha tang du lieu

Write-Step "Kiem tra ha tang du lieu (Docker)"
docker info --format "{{.ServerVersion}}" 2>&1 | Out-Null
if ($LASTEXITCODE -ne 0) {
    throw "Docker daemon khong phan hoi. Hay mo Docker Desktop truoc khi chay script nay."
}

Push-Location (Join-Path $Root "infra/compose")
docker compose --env-file .env -f docker-compose.yml up -d | Out-Null
Pop-Location

Start-Sleep -Seconds 12
Write-Step "Ha tang du lieu da len"

# Xoa nhom consumer Kafka cu truoc khi khoi dong lai cong.
#
# Thanh vien cu con tren broker se lam rebalance lien tuc, gay loi
# `AssignmentStrategyNotSupported("")` cho client `samsa`.
Clear-KafkaConsumerGroups

# ---------------------------------------------------------------- bien dich va chay

Build-Go

# Seed du lieu mau truoc, de co san tai khoan de thu.
Write-Step "Tao du lieu mau (cay to chuc + tai khoan)"
& (Join-Path $Run "iam-seed.exe") 2>&1 | ForEach-Object { Write-Host $_ }
if ($LASTEXITCODE -ne 0) { throw "Seed du lieu that bai" }

Start-Proc "iam"        (Join-Path $Run "iam.exe")        (Join-Path $Root "services/iam")
Start-Proc "leads"      (Join-Path $Run "leads.exe")      (Join-Path $Root "services/leads")
Start-Proc "notify"     (Join-Path $Run "notify.exe")     (Join-Path $Root "services/notify")
Start-Proc "gateway-bff" (Join-Path $Run "gateway-bff.exe") (Join-Path $Root "services/gateway-bff")

Start-Sleep -Seconds 6

$Crates = Join-Path $Root "crates/target/release"
Start-Proc "apex-pool"        (Join-Path $Crates "apex-pool.exe")        $Crates
Start-Proc "apex-distribution" (Join-Path $Crates "apex-distribution.exe") $Crates
Start-Proc "apex-sla"         (Join-Path $Crates "apex-sla.exe")         $Crates
Start-Proc "apex-audit"       (Join-Path $Crates "apex-audit.exe")       $Crates

# ---------------------------------------------------------------- web

Write-Step "Khoi dong web (Vite dev server)"
$env:VITE_GOOGLE_CLIENT_ID = $Env["IAM_GOOGLE_CLIENT_ID"]
$env:VITE_API_BASE_URL = "/api/v1"
$env:VITE_PROXY_TARGET = "http://127.0.0.1:8080"
# Tren Windows `npm` la file `.cmd`, nen phai chay qua `cmd /c`.
Start-Process -FilePath "cmd.exe" `
    -ArgumentList "/c", "npm run dev" `
    -WorkingDirectory (Join-Path $Root "web") `
    -RedirectStandardOutput (Join-Path $Log "web.out.log") `
    -RedirectStandardError  (Join-Path $Log "web.err.log") `
    -WindowStyle Hidden

Start-Sleep -Seconds 10

# ---------------------------------------------------------------- kiem chung

Write-Step "Kiem chung cac dich vu"

# Cho moi dich vu toi da 60 giay de len. Dich vu nao chay migration truoc khi
# lang nghe (vi du Lead chay migration 0015) can them mot vai giay, nen mot
# lan kiem chung don le duong se bao "KHONG PHAI" du dich vu van hoat dong
# binh thuong.
$healthTimeoutSeconds = 60
$healthPollSeconds   = 2

foreach ($p in @(
    @{ Name = "IAM";     Url = "http://127.0.0.1:8081/healthz"; Html = $false },
    @{ Name = "Lead";    Url = "http://127.0.0.1:8082/healthz"; Html = $false },
    @{ Name = "Notify";  Url = "http://127.0.0.1:8083/healthz"; Html = $false },
    @{ Name = "Gateway"; Url = "http://127.0.0.1:8080/healthz"; Html = $false },
    @{ Name = "Web CRM";   Url = "http://127.0.0.1:5173/"; Html = $true },
    @{ Name = "Web Admin"; Url = "http://127.0.0.1:5173/admin/"; Html = $true }
)) {
    # Trang HTML phai gui header `Accept: text/html`, neu khong Vite dev
    # server tra 404 vi khong nhan biet yeu cau la tai trang.
    $headers = @{}
    if ($p.Html) { $headers["Accept"] = "text/html" }

    $deadline   = (Get-Date).AddSeconds($healthTimeoutSeconds)
    $lastError  = ""
    $ok         = $false

    while ((Get-Date) -lt $deadline) {
        try {
            $r = Invoke-WebRequest -Uri $p.Url -UseBasicParsing -TimeoutSec 8 -Headers $headers
            Write-Host ("  {0,-10} {1} {2}" -f $p.Name, $r.StatusCode, $p.Url) -ForegroundColor Green
            $ok = $true
            break
        } catch {
            $lastError = $_.Exception.Message
            Start-Sleep -Seconds $healthPollSeconds
        }
    }

    if (-not $ok) {
        Write-Host ("  {0,-10} KHONG PHAI {1} ({2})" -f $p.Name, $p.Url, $lastError) -ForegroundColor Red
    }
}

Write-Host ""
Write-Host "HE THONG DA LEN." -ForegroundColor Green
Write-Host "  Web CRM    : http://127.0.0.1:5173/"
Write-Host "  Web Admin  : http://127.0.0.1:5173/admin/"
Write-Host "  Gateway    : http://127.0.0.1:8080/healthz"
Write-Host "  Nhat ky    : $Log"
Write-Host ""
