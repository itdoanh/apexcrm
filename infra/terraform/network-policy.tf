# NetworkPolicy: giới hạn service nào được gọi vào service nào.
#
# Mô hình luồng thật:
# - Ingress controller (nginx) -> Gateway/BFF, Web App.
# - Gateway/BFF -> IAM, Leads, Notify.
# - IAM -> PostgreSQL, Kafka, Valkey.
# - Web App KHÔNG được gọi thẳng IAM/Lead/Notify.
#
# Chỉ những cặp quan hệ trên được mở. Pod bị lạ (ví dụ image bị thay thế)
# không gọi được database mà không phải qua Gateway.

# Ingress controller -> Gateway/BFF và Web App.
resource "kubernetes_network_policy" "allow_ingress_controller" {
  metadata {
    name      = "allow-ingress-controller"
    namespace = kubernetes_namespace.apexcrm.metadata.name
  }
  spec {
    pod_selector {
      match_labels = {
        "app.kubernetes.io/name" = "gateway-bff"
      }
    }
    policy_types = ["Ingress"]
    ingress {
      from {
        namespace_selector {
          match_labels = {
            "kubernetes.io/metadata.name" = "ingress-nginx"
          }
        }
      }
      ports {
        port    = local.services.gateway-bff.port
        protocol = "TCP"
      }
    }
  }
}

resource "kubernetes_network_policy" "allow_ingress_controller_web" {
  metadata {
    name      = "allow-ingress-controller-web"
    namespace = kubernetes_namespace.apexcrm.metadata.name
  }
  spec {
    pod_selector {
      match_labels = {
        "app.kubernetes.io/name" = "web"
      }
    }
    policy_types = ["Ingress"]
    ingress {
      from {
        namespace_selector {
          match_labels = {
            "kubernetes.io/metadata.name" = "ingress-nginx"
          }
        }
      }
      ports {
        port     = 8080
        protocol = "TCP"
      }
    }
  }
}

# Gateway/BFF -> IAM, Leads, Notify.
resource "kubernetes_network_policy" "allow_gateway_to_backend" {
  metadata {
    name      = "allow-gateway-to-backend"
    namespace = kubernetes_namespace.apexcrm.metadata.name
  }
  spec {
    pod_selector {
      match_expressions = {
        "app.kubernetes.io/name" = {
          operator = "In"
          values   = ["iam", "leads", "notify"]
        }
      }
    }
    policy_types = ["Ingress"]
    ingress {
      from {
        pod_selector {
          match_labels = {
            "app.kubernetes.io/name" = "gateway-bff"
          }
        }
      }
      ports {
        port     = 8081
        protocol = "TCP"
      }
      ports {
        port     = 8082
        protocol = "TCP"
      }
      ports {
        port     = 8083
        protocol = "TCP"
      }
    }
  }
}

# IAM -> PostgreSQL, Kafka, Valkey.
#
# IAM la service duy nhat can ghi token_version vao Valkey va phat su kien Kafka.
resource "kubernetes_network_policy" "allow_iam_to_data" {
  metadata {
    name      = "allow-iam-to-data"
    namespace = kubernetes_namespace.apexcrm.metadata.name
  }
  spec {
    pod_selector {
      match_labels = {
        "app.kubernetes.io/name" = "iam"
      }
    }
    policy_types = ["Egress"]
    egress {
      to {
        pod_selector {}
      }
      ports {
        port     = 5432
        protocol = "TCP"
      }
      ports {
        port     = 6379
        protocol = "TCP"
      }
      ports {
        port     = 19092
        protocol = "TCP"
      }
    }
    # Ra ngoai Internet de goi Google OAuth (xac minh ID token).
    egress {
      to {
        ip_block {
          cidr = "0.0.0.0/0"
        }
      }
      ports {
        port     = 443
        protocol = "TCP"
      }
    }
  }
}

# Gateway/BFF ra ngoai: chi can egress cho DNS (do CoreDNS phục vụ).
resource "kubernetes_network_policy" "allow_gateway_egress" {
  metadata {
    name      = "allow-gateway-egress"
    namespace = kubernetes_namespace.apexcrm.metadata.name
  }
  spec {
    pod_selector {
      match_labels = {
        "app.kubernetes.io/name" = "gateway-bff"
      }
    }
    policy_types = ["Egress"]
    egress {
      to {
        pod_selector {
          match_labels = {
            "app.kubernetes.io/name" = "iam"
          }
        }
      }
      ports {
        port     = 8081
        protocol = "TCP"
      }
    }
    egress {
      to {
        pod_selector {
          match_labels = {
            "app.kubernetes.io/name" = "leads"
          }
        }
      }
      ports {
        port     = 8082
        protocol = "TCP"
      }
    }
    egress {
      to {
        pod_selector {
          match_labels = {
            "app.kubernetes.io/name" = "notify"
          }
        }
      }
      ports {
        port     = 8083
        protocol = "TCP"
      }
    }
    egress {
      to {
        pod_selector {
          match_labels = {
            "app.kubernetes.io/name" = "web"
          }
        }
      }
      ports {
        port     = 8080
        protocol = "TCP"
      }
    }
    # DNS.
    egress {
      to {
        pod_selector {
          match_labels = {
            "k8s-app" = "kube-dns"
          }
        }
      }
      ports {
        port     = 53
        protocol = "UDP"
      }
      ports {
        port     = 53
        protocol = "TCP"
      }
    }
  }
}
