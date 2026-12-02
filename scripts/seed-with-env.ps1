#!/usr/bin/env pwsh
# Nap env tu infra/compose/.env va chay lenh seed cua IAM.
#
# Dung khi can lenh doc/ghi truc tiep DB nhu `admin-totp-code`.
param(
    [Parameter(Mandatory = $true)]
    [string[]]$SeedArgs
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot

$Env = @{}
Get-Content (Join-Path $Root "infra/compose/.env") | ForEach-Object {
    if ($_ -match '^\s*([^#=]+)=(.*)$') { $Env[$matches[1].Trim()] = $matches[2].Trim() }
}

$env:IAM_DATABASE_URL = "postgres://$($Env['POSTGRES_USER']):$($Env['POSTGRES_PASSWORD'])@127.0.0.1:$($Env['POSTGRES_PORT'])/$($Env['IAM_DATABASE_NAME'])"
$env:IAM_JWT_SECRET = $Env["IAM_JWT_SECRET"]

Set-Location (Join-Path $Root "services/iam")
& go run ./cmd/seed @SeedArgs
