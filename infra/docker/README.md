# Đóng gói ứng dụng thành Docker image

Mỗi dịch vụ có một Dockerfile riêng trong `infra/docker/<ten-dich-vu>/Dockerfile`.
Cách dùng chung cho mọi dịch vụ:

```bash
# Build một dịch vụ
docker build -f infra/docker/iam/Dockerfile -t apex-iam:local .

# Build toàn bộ (PowerShell)
$services = @('iam','gateway-bff','leads','notify','pool','sla','audit','distribution','web')
foreach ($s in $services) {
  docker build -f "infra/docker/$s/Dockerfile" -t "apex-$s`:local" .
}
```

## Nguyên tắc đóng gói

| Nguyên tắc | Lý do |
| --- | --- |
| Build nhiều tầng (multi-stage) | Image cuối không chứa toolchain |
| Image cuối là `distroless/static` | Không có shell, không có package manager, giảm bề mặt tấn công |
| Chạy bằng `USER nonroot` (uid 65532) | Container không chạy bằng quyền root |
| `CGO_ENABLED=0`, `-trimpath`, `-ldflags="-s -w"` | Binary tĩnh, nhỏ, không lộ đường dẫn máy |
| Không bake secret vào image | Bí mật truyền qua biến môi trường lúc chạy |

## Vì sao `go mod download` được tách riêng

```dockerfile
COPY services/iam/go.mod services/iam/go.sum ./
RUN go mod download
COPY services/iam/ ./
```

Sao chép `go.mod`/`go.sum` trước nên lớp `go mod download` được cache. Chỉ khi
dependency đổi mới tải lại; thay đổi trong mã nguồn không làm mất cache.

## Chạy bằng Docker Compose

```bash
# Hạ tầng dữ liệu (PostgreSQL, Valkey, Kafka, ClickHouse)
docker compose -f infra/compose/docker-compose.yml up -d

# Ứng dụng
docker compose -f infra/compose/docker-compose.yml \
               -f infra/compose/docker-compose.app.yml up -d --build
```

File `.env` trong `infra/compose/` cung cấp bí mật. Xem `.env.example` để biết
biến nào cần đặt.

## Triển khai lên Kubernetes

Image trong Terraform được tham chiếu bằng `var.registry` + `var.image_tag`:

```bash
cd infra/terraform
terraform apply -var environment=prod \
  -var registry=registry.apexfintech.vn/apexcrm \
  -var image_tag="$(git rev-parse --short HEAD)"
```

Trước khi apply, tạo Secret trong namespace (xem `infra/terraform/README.md`).

## Xử lý sự cố

**Build Go bị treo lâu trên Windows.**
Docker Desktop trên Windows dùng WSL2, và build `golang:alpine` lần đầu phải
tải module. Lần build sau có cache nên nhanh hơn nhiều. Nếu build treo quá
30 phút, `docker system prune` rồi build lại.

**`failed to receive status: rpc error: code = Unavailable desc = error reading from server: EOF`.**
Docker daemon bị treo. Khởi động lại Docker Desktop, rồi build lại.

**Image build xong nhưng container thoát ngay.**
Kiểm tra log: `docker logs <ten-container>`. Với image `distroless`, không có
shell để vào trong — phải dùng `docker logs` hoặc `kubectl logs`.
