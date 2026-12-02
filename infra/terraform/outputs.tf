# Kết quả áp dụng Terraform, dùng để tra cứu nhanh sau khi `terraform apply`.

output "namespace" {
  description = "Namespace chứa ứng dụng."
  value       = kubernetes_namespace.apexcrm.metadata[0].name
}

output "ingress_host" {
  description = "Tên miền phục vụ ứng dụng."
  value       = var.domain
}

output "gateway_service" {
  description = "Service nội bộ của Gateway/BFF."
  value       = module.gateway_bff.service_name
}

output "iam_service" {
  description = "Service nội bộ của IAM."
  value       = module.iam.service_name
}

output "leads_service" {
  description = "Service nội bộ của Leads."
  value       = module.leads.service_name
}

output "notify_service" {
  description = "Service nội bộ của Notify."
  value       = module.notify.service_name
}

output "web_service" {
  description = "Service nội bộ của Web App."
  value       = kubernetes_service.web.metadata[0].name
}
