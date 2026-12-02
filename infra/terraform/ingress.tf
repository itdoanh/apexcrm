# Ingress phục vụ Web App và định tuyến `/api/` về Gateway/BFF.
#
# Web App phục vụ hai bundle: `/crm/` (Business Portal) và `/admin/`
# (System Admin Portal). Gateway/BFF nhận mọi request `/api/v1/`.
#
# TLS: cert-manager cấp chứng chỉ từ ClusterIssuer, Ingress tham chiếu Secret
# do cert-manager tạo (`apexcrm-tls`).

resource "kubernetes_ingress" "apexcrm" {
  metadata {
    name      = "apexcrm"
    namespace = kubernetes_namespace.apexcrm.metadata.name
    labels    = local.labels
    annotations = {
      "cert-manager.io/cluster-issuer" = var.cluster_issuer
      "nginx.ingress.kubernetes.io/proxy-body-size" = "8m"
    }
  }

  spec {
    ingress_class_name = "nginx"

    tls {
      hosts = [
        var.domain,
        "www.${var.domain}",
      ]
      secret_name = "apexcrm-tls"
    }

    rule {
      host = var.domain
      http {
        path {
          path     = "/api"
          path_type = "Prefix"
        }
        backend {
          service {
            name = module.gateway_bff.service_name
            port {
              number = local.services.gateway-bff.port
            }
          }
        }
      }
    }

    rule {
      host = var.domain
      http {
        path {
          path     = "/ws"
          path_type = "Prefix"
        }
        backend {
          service {
            name = module.gateway_bff.service_name
            port {
              number = local.services.gateway-bff.port
            }
          }
        }
      }
    }

    rule {
      host = var.domain
      http {
        path {
          path     = "/"
          path_type = "Prefix"
        }
        backend {
          service {
            name = kubernetes_service.web.name
            port {
              number = 80
            }
          }
        }
      }
    }

    rule {
      host = "www.${var.domain}"
      http {
        path {
          path     = "/"
          path_type = "Prefix"
        }
        backend {
          service {
            name = kubernetes_service.web.name
            port {
              number = 80
            }
          }
        }
      }
    }
  }
}
