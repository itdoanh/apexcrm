# SKILL 11: HẠ TẦNG DOCKER VÀ MÔI TRƯỜNG

## Nguyên tắc

1. Docker Desktop đã chạy. Kiểm tra trước khi làm: `docker info`.
2. Hạ tầng chạy thật, không dùng dịch vụ giả thay thế (ví dụ không dùng "mock Kafka").
3. Cấu hình không chứa bí mật. Bí mật đọc từ `.env` (không commit) hoặc biến môi trường.
4. Phiên bản image cố định, không dùng `latest`.

## Bộ dịch vụ phase 1 (theo `docs/06`)

| Dịch vụ | Image đã kiểm chứng (`docker manifest inspect` ngày 2026-11-29) | Cổng nội bộ | Ghi chú |
|---|---|---|---|
| PostgreSQL 17 | `postgres:17-alpine` | 5432 | Cần extension `ltree`, `pgcrypto` (có sẵn trong image chính thức) |
| Valkey 8 | `valkey/valkey:8-alpine` | 6379 | Thay Redis 8 theo `docs/06`. Bật AOF. |
| Kafka (KRaft, 1 broker) | `apache/kafka:3.9.0` | 9092 | Không dùng Zookeeper |
| ClickHouse | `clickhouse/clickhouse-server:24.8-alpine` | 8123, 9000 | Audit log, user chỉ có INSERT và SELECT |
| Prometheus | `prom/prometheus:v3.1.0` | 9090 | Giám sát. Chờ quyết định Q6.1. |
| Grafana | `grafana/grafana:11.5.2` | 3000 | Dashboard. Chờ quyết định Q6.1. |
| Envoy | `envoyproxy/envoy:v1.33-latest` | 8080, 8443 | Tag `-latest` còn là tag trôi. Cần chốt bản vá cụ thể khi triển khai gateway. |
| MinIO | **CHƯA CÓ TAG HỢP LỆ** | 9000, 9001 | `minio/minio:latest`, `quay.io/minio/minio:latest` và một tag RELEASE đều không lấy được manifest. Chưa đưa vào compose. Cần chọn nguồn image khác (ví dụ image đã được cộng đồng build lại) và người dùng duyệt. |

Quy tắc: chỉ đưa vào compose image đã qua `docker manifest inspect` hoặc `docker pull` thành công. Không ghi tag từ trí nhớ.

## Cấu trúc

```
infra/
├── compose/
│   ├── docker-compose.yml        # hạ tầng dev
│   ├── docker-compose.test.yml   # profile test
│   └── config/                   # cấu hình dịch vụ (envoy.yaml, prometheus.yml)
├── init/
│   ├── postgres/                 # script khởi tạo DB, extension
│   └── clickhouse/               # tạo user INSERT+SELECT
└── k8s/                          # chưa dùng, Phase 1 triển khai sau
```

## Quy tắc Compose

- Mỗi dịch vụ có `healthcheck` thật (ví dụ `pg_isready`, `valkey-cli ping`).
- Dùng `depends_on` với `condition: service_healthy`.
- Volume có tên, không bind mount thư mục dữ liệu vào repo.
- Cổng bind vào `127.0.0.1` khi chạy dev, không mở ra mọi giao diện.
- Giới hạn tài nguyên (`mem_limit`) để không làm treo máy.
- `restart: unless-stopped` cho dịch vụ nền.

## Biến môi trường

- `.env.example` (commit) liệt kê mọi biến, giá trị mẫu không phải bí mật thật.
- `.env` (không commit) chứa giá trị thật cho máy dev.
- Biến bắt buộc: `POSTGRES_PASSWORD`, `CLICKHOUSE_PASSWORD`, `MINIO_ROOT_PASSWORD`, `JWT_SIGNING_KEY_PATH`, `WEBHOOK_HMAC_SECRET`.
- Khóa mã hóa PII dùng khóa riêng cho từng môi trường, không dùng chung.

## Kiểm tra trước khi báo xong

```powershell
docker compose -f infra/compose/docker-compose.yml config --quiet   # cú pháp đúng
docker compose -f infra/compose/docker-compose.yml up -d            # chạy thật
docker compose -f infra/compose/docker-compose.yml ps               # trạng thái healthy
```

Ghi lệnh và kết quả thật vào nhật ký. Nếu một dịch vụ không lên, xem log bằng `docker compose logs <tên>`, sửa nguyên nhân, không bỏ qua.

## Dọn dẹp an toàn

- `docker compose down` giữ volume. Không dùng `down -v` (xóa dữ liệu) khi chưa được người dùng cho phép.
- Không `docker system prune -a` khi chưa hỏi, vì có thể xóa image của dự án khác.
