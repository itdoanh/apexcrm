# Web App: Nginx tĩnh phục vụ bundle Vite, chuyển tiếp `/api/` về Gateway/BFF.
#
# Bundle phục vụ hai cổng: `/crm/` (Business Portal) và `/admin/`
# (System Admin Portal). Không có state trong container nên `replicas` không
# cần thiết, nhưng vẫn để 2 bản sao để khi thu hồi node không gián đoạn.

resource "kubernetes_deployment" "web" {
  metadata {
    name      = "web"
    namespace = kubernetes_namespace.apexcrm.metadata.name
    labels    = merge(local.labels, { "app.kubernetes.io/name" = "web" })
  }
  spec {
    replicas = 2
    selector {
      match_labels = { "app.kubernetes.io/name" = "web" }
    }
    strategy {
      type = "RollingUpdate"
      rolling_update {
        max_surge       = "1"
        max_unavailable = "0"
      }
    }
    template {
      metadata {
        labels = merge(local.labels, { "app.kubernetes.io/name" = "web" })
      }
      spec {
        security_context {
          run_as_non_root = true
          seccomp_profile {
            type = "RuntimeDefault"
          }
        }
        container {
          name              = "web"
          image             = "${var.registry}/web:${var.image_tag}"
          image_pull_policy = "IfNotPresent"
          port {
            name           = "http"
            container_port = 8080
          }
          resources {
            requests = {
              cpu    = "50m"
              memory = "64Mi"
            }
            limits = {
              cpu    = "200m"
              memory = "128Mi"
            }
          }
          readiness_probe {
            http_get {
              path = "/healthz"
              port = 8080
            }
            period_seconds  = 10
            timeout_seconds = 3
          }
          liveness_probe {
            http_get {
              path = "/healthz"
              port = 8080
            }
            period_seconds  = 20
            timeout_seconds = 3
          }
          security_context {
            allow_privilege_escalation = false
            read_only_root_filesystem   = true
            capabilities {
              drop = ["ALL"]
            }
          }
          volume_mounts {
            name       = "tmp"
            mount_path = "/var/cache/nginx"
          }
        }
        volumes {
          name = "tmp"
          empty_dir {}
        }
      }
    }
  }
}

resource "kubernetes_service" "web" {
  metadata {
    name      = "web"
    namespace = kubernetes_namespace.apexcrm.metadata.name
    labels    = merge(local.labels, { "app.kubernetes.io/name" = "web" })
  }
  spec {
    selector = { "app.kubernetes.io/name" = "web" }
    port {
      name        = "http"
      port        = 80
      target_port = 8080
    }
  }
}
