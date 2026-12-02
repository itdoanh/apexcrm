# Khai báo 4 dịch vụ nghiệp vụ bằng module `service`.
#
# Mỗi service nhận:
# - `image`: registry + thẻ version.
# - `environment`: biến môi trường thường (không bí mật).
# - `secrets`: map tên biến -> tên Secret trong namespace.
#
# IAM cần `writable_tmp = true` vì chạy migration lúc khởi động và ghi file
# tạm; các service còn lại chạy filesystem chỉ đọc.

module "gateway_bff" {
  source = "./modules/service"

  name      = "gateway-bff"
  namespace = kubernetes_namespace.apexcrm.metadata.name
  image     = "${var.registry}/gateway-bff:${var.image_tag}"
  port      = local.services.gateway-bff.port
  replicas  = local.services.gateway-bff.replicas
  cpu       = local.services.gateway-bff.cpu
  memory    = local.services.gateway-bff.memory
  labels    = local.labels

  environment = local.services.gateway-bff.environment
  secrets     = local.services.gateway-bff.secrets
}

module "iam" {
  source = "./modules/service"

  name      = "iam"
  namespace = kubernetes_namespace.apexcrm.metadata.name
  image     = "${var.registry}/iam:${var.image_tag}"
  port      = local.services.iam.port
  replicas  = local.services.iam.replicas
  cpu       = local.services.iam.cpu
  memory    = local.services.iam.memory
  labels    = local.labels

  environment = local.services.iam.environment
  secrets     = local.services.iam.secrets

  # IAM chạy migration lúc khởi động nên cần ghi được vào thư mục tạm.
  writable_tmp = true
}

module "leads" {
  source = "./modules/service"

  name      = "leads"
  namespace = kubernetes_namespace.apexcrm.metadata.name
  image     = "${var.registry}/leads:${var.image_tag}"
  port      = local.services.leads.port
  replicas  = local.services.leads.replicas
  cpu       = local.services.leads.cpu
  memory    = local.services.leads.memory
  labels    = local.labels

  environment = local.services.leads.environment
  secrets     = local.services.leads.secrets
}

module "notify" {
  source = "./modules/service"

  name      = "notify"
  namespace = kubernetes_namespace.apexcrm.metadata.name
  image     = "${var.registry}/notify:${var.image_tag}"
  port      = local.services.notify.port
  replicas  = local.services.notify.replicas
  cpu       = local.services.notify.cpu
  memory    = local.services.notify.memory
  labels    = local.labels

  environment = local.services.notify.environment
  secrets     = local.services.notify.secrets
}
