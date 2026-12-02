# Hạ tầng Terraform cho Apex Fintech CRM.
#
# Quyết định Q6.4: Terraform là công cụ IaC. Terraform ở đây tạo hạ tầng K8s
# (namespace, secret, configmap, ingress) và có thể gọi Helm để cài chart của
# dịch vụ.
#
# Nguyên tắc:
# - State lưu ngoài repo, ở backend từ xa (S3/GCS). File `backend.tf` chỉ mô tả
#   cấu hình, không chứa thông tin bí mật.
# - Secret KHÔNG nằm trong repo. Biến nhạy cảm đọc từ biến môi trường hoặc
#   từ secret store của cụm (External Secrets Operator).
# - Mọi tài nguyên có `namespace` cụ thể để tránh rò rỉ chéo môi trường.

terraform {
  required_version = ">= 1.6.0"

  required_providers {
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.32"
    }
    helm = {
      source  = "hashicorp/helm"
      version = "~> 2.14"
    }
  }

  # Backend từ xa do người vận hành cấu hình (biến môi trường).
  # Ví dụ:
  #   terraform init -backend-config="bucket=apexcrm-tfstate" \
  #                          -backend-config="key=apexcrm/prod/terraform.tfstate"
  backend "s3" {}
}

provider "kubernetes" {
  config_path    = var.kubeconfig_path
  config_context = var.kube_context
}

provider "helm" {
  kubernetes {
    config_path    = var.kubeconfig_path
    config_context = var.kube_context
  }
}

# Biến chung cho môi trường.
variable "environment" {
  description = "Tên môi trường: dev, staging hoặc prod."
  type        = string

  validation {
    condition     = contains(["dev", "staging", "prod"], var.environment)
    error_message = "environment phải là dev, staging hoặc prod."
  }
}

variable "namespace" {
  description = "Namespace K8s cho ứng dụng."
  type        = string
  default     = "apexcrm"
}

variable "cluster_issuer" {
  description = "Issuer của cert-manager dùng cho Ingress TLS."
  type        = string
  default     = "letsencrypt-prod"
}

variable "domain" {
  description = "Tên miền phục vụ ứng dụng."
  type        = string
  default     = "crm.apexfintech.vn"
}

variable "registry" {
  description = "Địa chỉ container registry chứa image của dịch vụ."
  type        = string
  default     = "registry.apexfintech.vn/apexcrm"
}

variable "image_tag" {
  description = "Thẻ version của image (git SHA hoặc semver)."
  type        = string
  default     = "dev"
}

variable "kubeconfig_path" {
  description = "Đường dẫn file kubeconfig dùng để kết nối cụm."
  type        = string
  default     = "~/.kube/config"
}

variable "kube_context" {
  description = "Context trong kubeconfig cần dùng. Rỗng thì dùng context mặc định."
  type        = string
  default     = ""
}

# Cổng dịch vụ: tên service trong K8s.
#
# Bảng này là nguồn sự thật cho các Deployment và Service. Gateway/BFF trỏ
# tới service nội bộ của K8s qua DNS: `<service>.<namespace>.svc.cluster.local`.
locals {
  # Nhãn chung áp dụng cho mọi tài nguyên, giúp `kubectl get all -l app.kubernetes.io/part-of=apexcrm`.
  labels = {
    "app.kubernetes.io/part-of"    = "apexcrm"
    "app.kubernetes.io/managed-by" = "terraform"
    "apexcrm.io/environment"       = var.environment
  }

  services = {
    gateway-bff = {
      port     = 8080
      replicas = 2
      memory   = "256Mi"
      cpu      = "250m"
      environment = {
        GATEWAY_HTTP_ADDR             = "0.0.0.0:8080"
        GATEWAY_UPSTREAM_IAM          = "iam.${var.namespace}.svc.cluster.local:8081"
        GATEWAY_UPSTREAM_LEADS        = "leads.${var.namespace}.svc.cluster.local:8082"
        GATEWAY_UPSTREAM_NOTIFY       = "notify.${var.namespace}.svc.cluster.local:8083"
        GATEWAY_TRUSTED_PROXY_HEADER  = "X-Forwarded-For"
        GATEWAY_REQUIRE_TOKEN_VERSION = "true"
        GATEWAY_VALKEY_ADDR           = "valkey.${var.namespace}.svc.cluster.local:6379"
        GATEWAY_VALKEY_DB             = "1"
      }
      # Map: tên biến môi trường -> tên Secret trong namespace.
      # Terraform chỉ khai báo tên, không chứa giá trị bí mật.
      secrets = {
        GATEWAY_JWT_SECRET      = "gateway-jwt-secret"
        GATEWAY_VALKEY_PASSWORD = "gateway-valkey-password"
      }
    }
    iam = {
      port     = 8081
      replicas = 2
      memory   = "512Mi"
      cpu      = "500m"
      environment = {
        IAM_HTTP_ADDR                 = "0.0.0.0:8081"
        IAM_KAFKA_BROKERS             = "kafka.${var.namespace}.svc.cluster.local:19092"
        IAM_VALKEY_ADDR               = "valkey.${var.namespace}.svc.cluster.local:6379"
        IAM_VALKEY_DB                 = "1"
        IAM_TRUSTED_PROXY_HEADER      = "X-Forwarded-For"
        IAM_REFRESH_TOKEN_TTL_SECONDS = "2592000"
        # Cookie refresh token: tiền tố `__Host-` + `Secure` là mặc định an toàn.
        # Chỉ khi cụm không có TLS mới đổi tên và tắt `Secure`.
        IAM_REFRESH_COOKIE_NAME     = "__Host-apex_refresh"
        IAM_REFRESH_COOKIE_INSECURE = "false"
      }
      secrets = {
        IAM_DATABASE_URL     = "iam-database-url"
        IAM_JWT_SECRET       = "iam-jwt-secret"
        IAM_GOOGLE_CLIENT_ID = "iam-google-client-id"
      }
    }
    leads = {
      port     = 8082
      replicas = 2
      memory   = "512Mi"
      cpu      = "500m"
      environment = {
        LEADS_HTTP_ADDR     = "0.0.0.0:8082"
        LEADS_KAFKA_BROKERS = "kafka.${var.namespace}.svc.cluster.local:19092"
      }
      secrets = {
        LEADS_DATABASE_URL    = "leads-database-url"
        LEADS_JWT_SECRET      = "leads-jwt-secret"
        LEADS_PHONE_ENC_KEY   = "leads-phone-enc-key"
        LEADS_PHONE_HMAC_KEY  = "leads-phone-hmac-key"
      }
    }
    notify = {
      port     = 8083
      replicas = 2
      memory   = "512Mi"
      cpu      = "500m"
      environment = {
        NOTIFY_HTTP_ADDR     = "0.0.0.0:8083"
        NOTIFY_KAFKA_BROKERS = "kafka.${var.namespace}.svc.cluster.local:19092"
        NOTIFY_VALKEY_ADDR   = "valkey.${var.namespace}.svc.cluster.local:6379"
      }
      secrets = {
        NOTIFY_DATABASE_URL    = "notify-database-url"
        NOTIFY_JWT_SECRET      = "notify-jwt-secret"
        NOTIFY_VALKEY_PASSWORD = "notify-valkey-password"
      }
    }
  }
}
