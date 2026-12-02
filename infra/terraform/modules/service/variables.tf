# Module: một dịch vụ nghiệp vụ (Deployment + Service + PodDisruptionBudget).
#
# Module này gom phần lặp lại của 4 dịch vụ Go. Mỗi dịch vụ chỉ khác nhau ở
# cổng, số bản sao, biến môi trường, secret và giới hạn tài nguyên.
#
# Bảo mật:
# - Secret KHÔNG nằm trong module. Module chỉ tham chiếu `secretKeyRef` tới
#   Secret đã tồn tại trong namespace.
# - `run_as_non_root`, `read_only_root_filesystem`, drop `ALL` capability:
#   lớp bảo vệ chống container thoát ra ngoài mức cần thiết.

terraform {
  required_version = ">= 1.6.0"

  required_providers {
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.32"
    }
  }
}

variable "name" {
  description = "Tên dịch vụ, dùng cho tên Deployment, Service và nhãn."
  type        = string
}

variable "namespace" {
  description = "Namespace đặt tài nguyên."
  type        = string
}

variable "image" {
  description = "Ảnh container đầy đủ, gồm registry và thẻ version."
  type        = string
}

variable "port" {
  description = "Cổng HTTP mà container lắng nghe."
  type        = number
}

variable "replicas" {
  description = "Số bản sao của Deployment."
  type        = number
  default     = 2
}

variable "environment" {
  description = "Biến môi trường dạng thường (không chứa bí mật)."
  type        = map(string)
  default     = {}
}

variable "secrets" {
  description = "Map tên biến môi trường -> tên Secret chứa giá trị."
  type        = map(string)
  default     = {}
}

variable "cpu" {
  description = "Giới hạn CPU của container."
  type        = string
  default     = "500m"
}

variable "memory" {
  description = "Giới hạn bộ nhớ của container."
  type        = string
  default     = "512Mi"
}

variable "labels" {
  description = "Nhãn chung áp dụng cho mọi tài nguyên."
  type        = map(string)
  default     = {}
}

variable "startup_failure_threshold" {
  description = "Số lần probe khởi động được phép thất bại."
  type        = number
  default     = 30
}

variable "writable_tmp" {
  description = "Cấp thư mục tạm ghi được cho container."
  type        = bool
  default     = false
}
