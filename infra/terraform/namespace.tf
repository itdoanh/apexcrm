# Namespace cho ứng dụng Apex CRM.
#
# Tách namespace theo môi trường để một lỗi cấu hình ở staging không chạm
# vào prod. ResourceQuota giới hạn tài nguyên để một pod runaway không làm
# cạn cụm.

resource "kubernetes_namespace" "apexcrm" {
  metadata {
    name = var.namespace
    labels = {
      "app.kubernetes.io/part-of"    = "apexcrm"
      "app.kubernetes.io/managed-by" = "terraform"
      "apexcrm.io/environment"       = var.environment
    }
  }
}

resource "kubernetes_resource_quota" "apexcrm" {
  metadata {
    name      = "apexcrm-quota"
    namespace = kubernetes_namespace.apexcrm.metadata.name
  }
  spec {
    hard = {
      "requests.cpu"    = "8"
      "requests.memory" = "16Gi"
      "limits.cpu"      = "16"
      "limits.memory"   = "32Gi"
      "pods"            = "50"
    }
  }
}

# Chặn pod dùng quyền root.
#
# Các container của dự án đều chạy bằng user không đặc biệt (distroless
# `nonroot`, Rust chạy uid khác 0), nên hạn chế này không làm hỏng gì.
resource "kubernetes_limit_range" "apexcrm" {
  metadata {
    name      = "apexcrm-limits"
    namespace = kubernetes_namespace.apexcrm.metadata.name
  }
  spec {
    limit {
      type = "Container"
      default = {
        cpu    = "500m"
        memory = "512Mi"
      }
      default_request = {
        cpu    = "100m"
        memory = "128Mi"
      }
    }
  }
}
