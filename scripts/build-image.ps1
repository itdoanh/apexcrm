# Script build image Docker mà KHÔNG biên dịch trong container.
#
# Vì sao cần script này:
#
# `docker build` với stage `FROM golang:alpine` phải tải toàn bộ module Go và
# biên dịch trong WSL2. Trên máy dev Windows, bước đó mất hơn 15 phút và thỉnh
# thoảng làm Docker daemon treo (lỗi `rpc error: code = Unavailable`). Đó là
# lý do trước đây phải chạy ứng dụng bằng tiến trình native.
#
# Cách này biên dịch bằng toolchain Go đã cài trên máy Windows (nhanh, ~30
# giây), sau đó chỉ còn đóng gói binary vào image. Container không cần cài Go.
#
# Dùng:
#   .\scripts\build-image.ps1 -Service iam
#   .\scripts\build-image.ps1 -Service all

param(
  [Parameter(Mandatory = $false)]
  [ValidateSet('iam', 'gateway-bff', 'leads', 'notify', 'pool', 'sla', 'audit', 'distribution', 'web', 'all')]
  [string]$Service = 'iam'
)

$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot

function Invoke-Checked {
  param([string]$Exe, [string[]]$CmdArgs, [string]$What)
  & $Exe @CmdArgs
  if ($LASTEXITCODE -ne 0) {
    throw "$What that bai voi ma loi $LASTEXITCODE"
  }
}

function Build-GoService {
  param([string]$Name, [string]$RelativeDir, [string]$BinaryName, [string]$OutDir)

  Write-Host "=== Build $Name (Linux/amd64) ===" -ForegroundColor Cyan
  Push-Location (Join-Path $repoRoot $RelativeDir)
  try {
    if (-not (Test-Path $OutDir)) {
      New-Item -ItemType Directory -Path $OutDir -Force | Out-Null
    }
    $out = Join-Path $OutDir $BinaryName
    # GOOS/GOARCH dat qua moi truong cua go command. Khong truyen qua `cmd /c`
    # vi dau cach bi eat va go bao loi "unsupported GOOS/GOARCH pair".
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'linux'
    $env:GOARCH = 'amd64'
    Invoke-Checked 'go' @('build', '-trimpath', '-ldflags=-s -w', '-o', $out, './cmd/server') "Build $Name"
  }
  finally {
    Pop-Location
    Remove-Item Env:GOOS -ErrorAction SilentlyContinue
    Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
    Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
  }
  return $out
}

function Build-WebBundle {
  Write-Host "=== Build web bundle ===" -ForegroundColor Cyan
  Push-Location (Join-Path $repoRoot 'web')
  try {
    Invoke-Checked 'npm' @('run', 'build') 'Build web'
  }
  finally {
    Pop-Location
  }
}

# Dich vụ Go: ten -> (thu muc, ten binary trong container)
$goServices = @{
  'iam'         = @('services/iam', 'iam-server')
  'gateway-bff' = @('services/gateway-bff', 'gateway-bff')
  'leads'       = @('services/leads', 'leads-server')
  'notify'      = @('services/notify', 'notify-server')
}

$targets = if ($Service -eq 'all') {
  @('iam', 'gateway-bff', 'leads', 'notify', 'pool', 'sla', 'audit', 'distribution', 'web')
} else {
  @($Service)
}

foreach ($target in $targets) {
  if ($goServices.ContainsKey($target)) {
    $info = $goServices[$target]
    $context = Join-Path $repoRoot "infra\docker\$target"
    $outDir = Join-Path $context 'bin'
    $binary = Build-GoService -Name $target -RelativeDir $info[0] -BinaryName $info[1] -OutDir $outDir
    $dockerfile = Join-Path $context 'Dockerfile.rl'
    Write-Host "=== Docker build $target ===" -ForegroundColor Cyan
    # Duong dan binary tuong doi voi build context (thu muc dich vu).
    $binaryRel = "bin/$($info[1])"
    Invoke-Checked 'docker' @(
      'build',
      '-f', $dockerfile,
      '-t', "apex-${target}:local",
      '--build-arg', "BINARY=$binaryRel",
      $context
    ) "Docker build $target"
  }
  elseif ($target -eq 'web') {
    Build-WebBundle
  }
  else {
    throw "Khong biet dich vu '$target'. Xem infra/docker/README.md"
  }
}

Write-Host "Xong." -ForegroundColor Green
