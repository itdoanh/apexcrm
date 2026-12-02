# Deployment và Service cho dịch vụ nghiệp vụ.

resource "kubernetes_deployment" "this" {
  metadata {
    name      = var.name
    namespace = var.namespace
    labels    = merge(var.labels, { "app.kubernetes.io/name" = var.name })
  }
  spec {
    replicas = var.replicas
    selector {
      match_labels = { "app.kubernetes.io/name" = var.name }
    }
    strategy {
      type = "RollingUpdate"
      rolling_update {
        # Không hạ pod cũ trước khi pod mới sẵn sàng: tránh gián đoạn dịch vụ.
        max_surge       = "1"
        max_unavailable = "0"
      }
    }
    template {
      metadata {
        labels = merge(var.labels, { "app.kubernetes.io/name" = var.name })
        annotations {
          "kubectl.kubernetes.io/default-container" = var.name
        }
      }
      spec {
        security_context {
          run_as_non_root = true
          seccomp_profile {
            type = "RuntimeDefault"
          }
        }
        container {
          name              = var.name
          image             = var.image
          image_pull_policy = "IfNotPresent"

          port {
            name           = "http"
            container_port = var.port
          }

          dynamic "env" {
            for_each = var.environment
            content {
              name  = env.key
              value = env.value
            }
          }

          dynamic "env" {
            for_each = var.secrets
            content {
              name = env.key
              value_from {
                secret_key_ref {
                  name = env.value
                  key  = "value"
                }
              }
            }
          }

          resources {
            requests = {
              cpu    = var.cpu
              memory = var.memory
            }
            limits = {
              cpu    = var.cpu
              memory = var.memory
            }
          }

          # Probe khởi động có lề dài: service cần thời gian chờ PostgreSQL,
          # Kafka và chạy migration. Probe sẵn sàng/liveness chỉ bắt đầu sau
          # khi khởi động thành công.
          startup_probe {
            http_get {
              path = "/healthz"
              port = var.port
            }
            failure_threshold = var.startup_failure_threshold
            period_seconds    = 2
          }
          readiness_probe {
            http_get {
              path = "/healthz"
              port = var.port
            }
            period_seconds  = 10
            timeout_seconds = 3
          }
          liveness_probe {
            http_get {
              path = "/healthz"
              port = var.port
            }
            period_seconds  = 20
            timeout_seconds = 3
            failure_threshold = 3
          }

          security_context {
            allow_privilege_escalation = false
            read_only_root_filesystem   = true
            capabilities {
              drop = ["ALL"]
            }
          }

          dynamic "volume_mounts" {
            for_each = var.writable_tmp ? ["tmp"] : []
            content {
              name       = volume_mounts.value
              mount_path = "/tmp"
            }
          }
        }

        dynamic "volumes" {
          for_each = var.writable_tmp ? ["tmp"] : []
          content {
            name = volumes.value
            empty_dir {}
          }
        }
      }
    }
  }
}

resource "kubernetes_service" "this" {
  metadata {
    name      = var.name
    namespace = var.namespace
    labels    = merge(var.labels, { "app.kubernetes.io/name" = var.name })
  }
  spec {
    selector = { "app.kubernetes.io/name" = var.name }
    port {
      name        = "http"
      port        = var.port
      target_port = var.port
    }
  }
}

# Cho phép thu hồi node mà không làm sập dịch vụ.
resource "kubernetes_pod_disruption_budget" "this" {
  metadata {
    name      = var.name
    namespace = var.namespace
    labels    = var.labels
  }
  spec {
    min_available = 1
    selector {
      match_labels = { "app.kubernetes.io/name" = var.name }
    }
  }
}

output "service_name" {
  description = "Tên Service dùng cho DNS nội bộ."
  value       = kubernetes_service.this.metadata[0].name
}

output "deployment_name" {
  description = "Tên Deployment."
  value       = kubernetes_deployment.this.metadata[0].name
}
