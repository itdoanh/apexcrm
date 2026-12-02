# Hạ tầng Terraform + Kubernetes

Hạ tầng triển khai Apex Fintech CRM lên Kubernetes. Công cụ IaC là **Terraform**
(quyết định đã chốt trong tài liệu thiết kế hệ thống).

## Cấu trúc

```
infra/terraform/
├── versions.tf            # Backend, provider, biến, bảng cấu hình dịch vụ
├── namespace.tf           # Namespace, ResourceQuota, LimitRange
├── services.tf            # Khai báo 4 dịch vụ qua module `service`
├── web.tf                 # Deployment + Service cho Web App (Nginx tĩnh)
├── ingress.tf             # Ingress: `/api/` và `/ws/` -> Gateway/BFF, còn lại -> Web
├── network-policy.tf      # Chặn lưu lượng không thuộc luồng hợp lệ
├── outputs.tf             # Giá trị trả về sau `terraform apply`
├── modules/service/       # Module: Deployment + Service + PodDisruptionBudget
└── scripts/tao-secret.sh  # Tạo Secret từ biến môi trường
```

## Yêu cầu trước khi bắt đầu

- Terraform `>= 1.6`
- `kubectl` đã cấu hình đúng cụm đích
- Cụm đã có: ingress-nginx, cert-manager (ClusterIssuer), PostgreSQL, Valkey,
  Kafka, ClickHouse — hoặc chúng được cài bằng Helm trong stack riêng
- Namespace `apexcrm` đã có sẵn hoặc để Terraform tạo

## Bảo mật: bí mật KHÔNG nằm trong repo

Terraform chỉ **tham chiếu tên Secret**; giá trị thật do hai bước sau đưa vào cụm:

1. Chuẩn bị biến môi trường (file `infra/compose/.env` ở môi trường dev):

   ```bash
   set -a; source infra/compose/.env; set +a
   ```

2. Tạo Secret:

   ```bash
   ./infra/terraform/scripts/tao-secret.sh dev
   ```

Script dùng `kubectl create secret --dry-run=client | kubectl apply`, nên chạy
lại nhiều lần vẫn an toàn.

Trên môi trường thật, thay bước 2 bằng **External Secrets Operator** trỏ vào
vault/AWS Secrets Manager. Cấu trúc Secret giữ nguyên (một key `value`).

## Triển khai

```bash
cd infra/terraform

# Khởi tạo backend từ xa (chỉ lần đầu, cho từng môi trường).
terraform init -backend-config="bucket=apexcrm-tfstate" \
               -backend-config="key=apexcrm/dev/terraform.tfstate" \
               -backend-config="region=ap-southeast-1"

# Xem kế hoạch trước khi áp dụng.
terraform plan -var environment=dev

terraform apply -var environment=dev
```

## Biến đầu vào

| Biến | Mặc định | Ý nghĩa |
| --- | --- | --- |
| `environment` | — | `dev`, `staging` hoặc `prod` (bắt buộc) |
| `namespace` | `apexcrm` | Namespace chứa ứng dụng |
| `domain` | `crm.apexfintech.vn` | Tên miền phục vụ |
| `registry` | `registry.apexfintech.vn/apexcrm` | Registry chứa image |
| `image_tag` | `dev` | Thẻ version của image |
| `cluster_issuer` | `letsencrypt-prod` | ClusterIssuer của cert-manager |
| `kubeconfig_path` | `~/.kube/config` | Đường dẫn kubeconfig |
| `kube_context` | rỗng | Context cần dùng |

## Bảo mật đã cấu hình

- `run_as_non_root`, `seccomp_profile: RuntimeDefault`
- `read_only_root_filesystem`, `allow_privilege_escalation: false`, drop `ALL` capability
- `ResourceQuota` giới hạn tài nguyên theo namespace
- `NetworkPolicy` chặn lưu lượng ngoài luồng hợp lệ:
  - Chỉ ingress-nginx gọi được Gateway/BFF và Web App
  - Chỉ Gateway/BFF gọi được IAM/Lead/Notify
  - Web App **không** gọi thẳng được service nghiệp vụ
- Cookie refresh token dùng tiền tố `__Host-` + `Secure` (xem `versions.tf`)
- `PodDisruptionBudget` để thu hồi node không làm sập dịch vụ
- `RollingUpdate` với `max_unavailable: 0`: không gián đoạn khi triển khai

## Vận hành

```bash
# Trạng thái tài nguyên
kubectl -n apexcrm get deploy,svc,pods

# Nhật ký
kubectl -n apexcrm logs -l app.kubernetes.io/name=iam --tail=100 -f

# Sự kiện để rà soát
kubectl -n apexcrm get events --sort-by=.lastTimestamp
```

## Câu hỏi thường gặp

**Pod bị `CrashLoopBackOff` với lỗi thiếu Secret.**
Chưa chạy `scripts/tao-secret.sh` cho môi trường đó. Secret được tham chiếu
bằng `secretKeyRef`, không có giá trị mặc định.

**IAM không khởi động được.**
IAM chạy migration lúc khởi động, cần quyền ghi schema. Kiểm tra
`IAM_DATABASE_URL` trong Secret `iam-database-url` và quyền của user PostgreSQL.

**Ingress trả 502.**
Kiểm tra Web App hay Gateway/BFF đang `Ready`:
`kubectl -n apexcrm get pods`. Cả hai đều cần đi qua `readinessProbe` trước khi
nhận lưu lượng.
