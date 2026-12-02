# Script tạo Secret cho namespace K8s.
#
# Script này đọc biến môi trường rồi tạo Secret trong namespace. GIÁ TRỊ THẬT
# KHÔNG BAO GIỜ NẰM TRONG REPO — chỉ tên biến nằm trong đây.
#
# Dùng:
#   set -a; source infra/compose/.env; set +a
#   ./infra/terraform/scripts/tao-secret.sh dev
#
# Mọi Secret dùng chung định dạng: một key `value` chứa toàn bộ giá trị.
# Terraform tham chiếu đúng key này (xem `modules/service/main.tf`).

#!/usr/bin/env bash
set -euo pipefail

ENVIRONMENT="${1:-dev}"
NAMESPACE="${NAMESPACE:-apexcrm}"

if ! command -v kubectl >/dev/null 2>&1; then
  echo "khong tim thay kubectl. Cai dat kubectl truoc khi chay script nay." >&2
  exit 1
fi

if ! kubectl get namespace "$NAMESPACE" >/dev/null 2>&1; then
  echo "namespace $NAMESPACE chua ton tai. Chay 'terraform apply' truoc." >&2
  exit 1
fi

# tao_secret <ten-secret> <ten-bien-moi-truong> [nhan]
#
# `nhan` la nhan moi truong de phan biet cum dev voi prod.
tao_secret() {
  local ten_secret="$1"
  local ten_bien="$2"
  local nhan="${3:-$ENVIRONMENT}"
  local gia_tri="${!ten_bien:-}"

  if [[ -z "$gia_tri" ]]; then
    echo "THIEU: bien moi truong $ten_bien khong duoc dat. Secret $ten_secret se khong duoc tao." >&2
    return 1
  fi

  # `--dry-run=client` + apply: lenh idempotent, chay lai nhieu lan khong loi.
  kubectl -n "$NAMESPACE" create secret generic "$ten_secret" \
    --from-literal=value="$gia_tri" \
    --dry-run=client -o yaml | kubectl apply -f - >/dev/null

  echo "da tao secret $ten_secret (nhan: $nhan)"
}

echo "Tao secret cho namespace $NAMESPACE (moi truong: $ENVIRONMENT)"

# --- IAM ---------------------------------------------------------------------
tao_secret "iam-database-url"     "IAM_DATABASE_URL"
tao_secret "iam-jwt-secret"       "IAM_JWT_SECRET"
tao_secret "iam-google-client-id" "IAM_GOOGLE_CLIENT_ID"

# --- Gateway/BFF ------------------------------------------------------------
# IAM_JWT_SECRET dung chung HS256 giua IAM va Gateway: phai giong nhau.
tao_secret "gateway-jwt-secret"      "IAM_JWT_SECRET"
tao_secret "gateway-valkey-password" "VALKEY_PASSWORD"

# --- Leads ------------------------------------------------------------------
tao_secret "leads-database-url"   "LEADS_DATABASE_URL"
tao_secret "leads-jwt-secret"     "IAM_JWT_SECRET"
tao_secret "leads-phone-enc-key"  "LEADS_PHONE_ENC_KEY"
tao_secret "leads-phone-hmac-key" "LEADS_PHONE_HMAC_KEY"

# --- Notify -----------------------------------------------------------------
tao_secret "notify-database-url"    "NOTIFY_DATABASE_URL"
tao_secret "notify-jwt-secret"      "IAM_JWT_SECRET"
tao_secret "notify-valkey-password" "VALKEY_PASSWORD"

echo "Hoan tat. Kiem tra bang: kubectl -n $NAMESPACE get secrets"
