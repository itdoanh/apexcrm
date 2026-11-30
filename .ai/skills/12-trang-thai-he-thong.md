# SKILL 12: TRẠNG THÁI HỆ THỐNG HIỆN TẠI

## Mục đích

Đây là **nguồn sự thật duy nhất** về trạng thái hiện tại của hệ thống: cái gì đã có, cái gì đang chạy, cái gì chưa làm, cái gì đang lệch so với thiết kế.

Mọi phiên làm việc đều **phải cập nhật file này** khi có thay đổi trạng thái. Không cập nhật thì file này nhanh chóng thành thông tin sai, và mọi phiên sau sẽ dựa trên thông tin sai đó.

**Phân biệt rõ hai loại tài liệu:**

| Loại | Nguồn sự thật | Mô tả cái gì | Đổi khi nào |
|---|---|---|---|
| `yeucau.md`, `docs/` | Yêu cầu | Hệ thống **được thiết kế** như thế nào | Khi người dùng đổi yêu cầu |
| Skill 12 (file này) | Thực tế | Hệ thống **đang là** như thế nào | Sau **mỗi** phiên có thay đổi |

## Quy tắc bắt buộc

1. **Cập nhật sau mỗi phiên.** Nếu phiên đó có thay đổi trạng thái (thêm service, thêm endpoint, đổi schema, đổi hạ tầng, thêm/sửa test), phải cập nhật file này.
2. **Chỉ ghi điều đã kiểm chứng.** Mỗi dòng trạng thái phải có lệnh kiểm chứng đi kèm, hoặc ghi rõ là "chưa kiểm chứng".
3. **Ghi ngày và phiên.** Mục "Lịch sử thay đổi" ở cuối file ghi lại mỗi lần cập nhật, để truy vết được ai đổi gì khi nào.
4. **Cập nhật nhật ký phiên** (`.ai/logs/`) là việc riêng, không thay thế cho file này. Nhật ký ghi *quá trình*, file này ghi *kết quả*.

## 1. Tổng quan hệ thống

### 1.1 Phân hệ đã hiện thực

| # | Phân hệ | Ngôn ngữ | Thư mục | Trạng thái |
|---|---|---|---|---|
| 1 | Edge Gateway & BFF | Go 1.27 | `services/gateway-bff` | ✅ Đã code, có test, chưa chạy thật trong compose |
| 2 | IAM & Multi-Tree Org | Go 1.27 | `services/iam` | ✅ Chạy thật, có test |
| 3 | Lead Core (CRUD, Import, Webhook) | Go 1.27 | `services/leads` | ✅ Chạy thật, có test |
| 8 | Realtime & Notify (WebSocket Hub) | Go 1.27 | `services/notify` | ✅ Chạy thật, có test |
| 4 | Distribution Engine | Rust | `crates/apex-routing-rs` | ✅ Có code, kiểm thử ở mức crate |
| 5 | Pool Engine | Rust | `crates/apex-pool-rs` | ✅ Có code, kiểm thử ở mức crate |
| 6 | SLA Engine | Rust | `crates/apex-sla-rs` | ✅ Có code, kiểm thử ở mức crate |
| 7 | Audit Pipeline | Rust | `crates/apex-audit-rs` | ✅ Có code, đọc outbox PostgreSQL trực tiếp |
| — | Shared Domain (Rust) | Rust | `crates/apex-domain-rs` | ✅ Kiểu dữ liệu dùng chung |
| — | Web Frontend | React 19 + TS | `web/` | ✅ Có khung app + design tokens |

### 1.2 Phân hệ CHƯA có trong repo

| Phân hệ | Ghi chú |
|---|---|
| Mobile App (Android/iOS) | `yeucau.md` §11.1 xếp Giai đoạn 3 |
| Terraform (IaC) | Q6.4 đã chốt nhưng chưa viết |
| Kubernetes manifests | Chưa có, hiện dùng Docker Compose |
| WASM core | `crates/apex-domain-rs` mới là nền, chưa có bản WASM |

## 2. Dịch vụ Go

### 2.1 `services/gateway-bff` — Edge Gateway & BFF

**Vai trò** (`yeucau.md` §7.1 dòng 1, `docs/06` §1.2 Phân hệ 1): tầng edge nhận mọi request `/api/v1/` từ Web App qua Nginx, xác thực token, giới hạn tần suất, tách cổng Admin/Business, ghi tầng 1 audit telemetry, rồi chuyển tiếp tới service phía sau.

**Cấu trúc mã:**

```
services/gateway-bff/
├── cmd/server/main.go                  # Bootstrap, signal handling, graceful shutdown, cờ -healthcheck
└── internal/
    ├── domain/
    │   ├── route.go                    # Router, Route, kiểm tra tách cổng
    │   ├── routing.go                  # BẢNG ĐỊNH TUYẾN (quy tắc nghiệp vụ, cố định trong mã)
    │   └── route_test.go
    ├── platform/
    │   ├── config/config.go            # Đọc & kiểm tra biến môi trường lúc khởi động
    │   ├── config/config_test.go
    │   ├── metrics/metrics.go          # Collector Prometheus `apex_gateway_*`
    │   └── valkeycache/cache.go        # Rate limit (Lua) + token_version
    └── transport/httpapi/
        ├── token.go                    # Xác minh JWT HS256, suy ra cổng từ claim
        ├── proxy.go                    # Định tuyến + reverse proxy + rate limit + thu hồi phiên
        ├── audit.go                    # Nhật ký tầng 1 (JSON, không PII)
        ├── middleware.go               # Mã yêu cầu, nhật ký truy cập, recovery, số đo, giới hạn body
        ├── problem.go                  # RFC 9457 Problem Details
        ├── router.go                   # Gắn endpoint, chuẩn hoá đường dẫn cho số đo
        └── proxy_test.go
```

**Bảng định tuyến** (`internal/domain/routing.go`, cố định trong mã, không nạp từ env):

| Tiền tố | Service | Cổng | Xác thực |
|---|---|---|---|
| `/api/v1/auth/google` | iam | — | Công khai |
| `/api/v1/invitations/accept` | iam | — | Công khai |
| `/api/v1/me` | iam | Cả hai | Có |
| `/api/v1/session/manifest` | iam | Cả hai | Có |
| `/api/v1/directory/lookup` | iam | Cả hai | Có |
| `/api/v1/users` | iam | **Admin** | Có |
| `/api/v1/invitations` | iam | **Admin** | Có |
| `/api/v1/org-nodes` | iam | **Admin** | Có |
| `/api/v1/feature-flags` | iam | **Admin** | Có |
| `/api/v1/leads` | leads | Cả hai | Có |
| `/api/v1/statuses` | leads | Cả hai | Có |
| `/api/v1/sla-rules` | leads | Cả hai | Có |
| `/api/v1/webhooks/leads` | leads | — | Công khai (HMAC) |
| `/api/v1/notifications` | notify | Cả hai | Có |
| `/api/v1/ws` | notify | Cả hai | Có |

**Biến môi trường:**

| Biến | Bắt buộc | Mặc định | Ý nghĩa |
|---|---|---|---|
| `GATEWAY_HTTP_ADDR` | Không | `127.0.0.1:8080` | Địa chỉ lắng nghe |
| `GATEWAY_JWT_SECRET` | **Có** | — | Khóa HS256 dùng chung với IAM, ≥ 32 ký tự |
| `GATEWAY_VALKEY_ADDR` | **Có** | — | `host:port` của Valkey |
| `GATEWAY_VALKEY_PASSWORD` | Không | rỗng | Mật khẩu Valkey |
| `GATEWAY_VALKEY_DB` | Không | `0` | Chỉ số database |
| `GATEWAY_UPSTREAM_IAM` | Không | — | `host:port` của IAM |
| `GATEWAY_UPSTREAM_LEADS` | Không | — | `host:port` của Lead |
| `GATEWAY_UPSTREAM_NOTIFY` | Không | — | `host:port` của Notify |
| `GATEWAY_RATE_LIMIT_PER_MINUTE` | Không | `120` | Ngưỡng request/phút/người |
| `GATEWAY_RATE_LIMIT_BURST` | Không | `30` | Số request dồn lại |
| `GATEWAY_UPSTREAM_TIMEOUT_MS` | Không | `30000` | Timeout chuyển tiếp |
| `GATEWAY_TOKEN_VERSION_TTL_SECONDS` | Không | `1800` | TTL bản ghi `token_version` |
| `GATEWAY_REQUIRE_TOKEN_VERSION` | Không | `false` | Bật kiểm tra thu hồi phiên |
| `GATEWAY_TRUSTED_PROXY_HEADER` | Không | rỗng | Header chứa IP client thật |

**Endpoint của chính Gateway:** `GET /healthz`, `GET /readyz`, `GET /metrics`.

**Số đo Prometheus:** `apex_gateway_http_requests_total`, `apex_gateway_http_request_duration_seconds`, `apex_gateway_http_requests_in_flight`, `apex_gateway_rate_limit_decisions_total`, `apex_gateway_upstream_errors_total`, `apex_gateway_auth_decisions_total`.

**Quyết định thiết kế đáng chú ý:**

- *Bảng định tuyến nằm trong mã, không nạp từ env.* Đường dẫn nào thuộc service nào và thuộc cổng nào là quy tắc nghiệp vụ, cần đọc được khi review. Env chỉ cung cấp địa chỉ `host:port`.
- *Cổng suy ra từ claim, không tin header.* `PortalFor(level, dept)` trong `token.go` là **bản sao** của `domain.PortalFor` ở IAM. Hai bản sao là rủi ro lệch cấu hình — mọi thay đổi ở IAM phải sửa cả hai và ghi vào nhật ký phiên.
- *Fail open khi Valkey lỗi.* Rate limit và kiểm tra `token_version` là lớp phòng ngừa, không phải lớp bảo mật. Chặn nhầm người dùng hợp lệ tệ hơn là không chặn. An toàn dữ liệu nằm ở service phía sau.
- *Gateway không ghi `outbox_audit_events`.* Bảng đó thuộc sở hữu của Lead; Gateway không được truy cập bảng của service khác (ranh giới trong skill 03). Tầng 1 ghi vào nhật ký hệ thống dạng JSON. Tầng 2 vẫn do từng service nghiệp vụ ghi trong transaction.
- *Route công khai cũng bị giới hạn tần suất, theo IP.* Đăng nhập Google là nơi dễ bị thử mật khẩu hàng loạt, nên route công khai mà không giới hạn tần suất là lỗ hổng rõ ràng. Khoá đếm của route công khai là `ip:<địa chỉ>`, của route xác thực là `u:<user_id>`.
- *Giữ nguyên header `Authorization` khi chuyển tiếp.* Gateway không thay thế được việc kiểm tra quyền nghiệp vụ của service.

**Lệnh kiểm chứng:**

```bash
cd services/gateway-bff
gofmt -l .                          # kỳ vọng: không in ra gì
go vet ./...                        # kỳ vọng: không in ra gì
go test ./...                       # kỳ vọng: tất cả ok
go test -race ./...                 # kỳ vọng: tất cả ok
```

### 2.2 `services/iam` — IAM & Multi-Tree Org

**Vai trò:** xác thực Google OAuth2, quản lý tài khoản và vòng đời nhân sự, cây tổ chức `ltree` 6 cấp, link mời, duyệt 2 bước, cờ tính năng, manifest phiên, danh bạ nội bộ.

**Migration:** `0001_init_schema`, `0002_vong_doi_nhan_su`, `0003_outbox_events`, `0004_org_node_manager`, `0005_feature_flags`.

**Endpoint:**

| Method | Đường dẫn | Cổng | Ghi chú |
|---|---|---|---|
| POST | `/api/v1/auth/google` | Công khai | Đăng nhập Google |
| POST | `/api/v1/invitations/accept` | Công khai | Đăng ký qua link mời |
| GET | `/api/v1/me` | Cả hai | Thông tin phiên |
| GET | `/api/v1/session/manifest` | Cả hai | Tài liệu quyền theo cổng |
| GET | `/api/v1/directory/lookup` | Cả hai | Tra cứu theo mã NV |
| PUT | `/api/v1/feature-flags/system/{key}` | Admin | Cờ toàn hệ thống |
| PUT | `/api/v1/org-nodes/{id}/feature-flags/{key}` | Admin | Cờ theo nhánh |
| POST | `/api/v1/invitations` | Admin | Tạo link mời |
| POST | `/api/v1/users/{id}/approve-step1` | Admin | Duyệt bước 1 |
| POST | `/api/v1/users/{id}/activate` | Admin | Duyệt bước 2 (HR) |
| POST | `/api/v1/users/{id}/deactivate` | Admin | Nghỉ việc |
| POST | `/api/v1/users/{id}/reactivate` | Admin | Tái kích hoạt |
| POST | `/api/v1/users/{id}/transfer` | Admin | Chuyển vị trí |

**Token:** HS256, hạn **15 phút**, issuer `apex-iam`, audience `apex-crm-api`. Claim: `sub` (user_id), `tree_id`, `org_node_id`, `org_path`, `level`, `level_code`, `department_function`.

**Quy tắc cổng** (`domain.PortalFor`): `level == 1` (CEO) **hoặc** `department_function == "HR"` → cổng Admin; còn lại → cổng Business.

**Biến môi trường:** `IAM_DATABASE_URL`, `IAM_HTTP_ADDR`, `IAM_GOOGLE_CLIENT_ID`, `IAM_JWT_SECRET`, `IAM_KAFKA_BROKERS`.

### 2.3 `services/leads` — Lead Core

**Vai trò:** CRUD data, nhập Excel/CSV, nguồn data, trạng thái động, luật SLA, kho số, chuyển đổi khách hàng, webhook nạp lead, outbox audit tầng 2.

**Migration:** `0001_init_leads`, `0002_import_webhook`, `0003_lead_source`, `0004_pool`, `0005_pool_converted_customer`, `0006_status_dong`, `0007_sla_rules`, `0008_lead_owner_nullable_sla_constraint`, `0009_customer`, `0010_outbox_audit_events`.

**Endpoint chính:** `/api/v1/leads` (CRUD, `sources`, `import`), `/api/v1/statuses`, `/api/v1/sla-rules`, `/api/v1/leads/{id}/status`, `/transfer`, `/ownership-history`, `/convert`, `/api/v1/webhooks/leads/{token}`.

**Biến môi trường:** `LEADS_DATABASE_URL`, `LEADS_HTTP_ADDR`, `LEADS_JWT_SECRET`, `LEADS_KAFKA_BROKERS`, `LEADS_PHONE_ENC_KEY`, `LEADS_PHONE_HMAC_KEY`, `LEADS_PHONE_MASK`, `LEADS_PHONE_MASK_PREFIX`, `LEADS_PHONE_MASK_SUFFIX`.

### 2.4 `services/notify` — Realtime & Notify

**Vai trò:** trung tâm thông báo, chính sách thông báo, thông báo hàng loạt, WebSocket hub tại `/api/v1/ws/notify`.

**Migration:** `0001_notification`.

**Endpoint:** `/api/v1/notifications` (danh sách, `unread-count`, `broadcasts`, `policies`, `{id}`, `{id}/read`, `{id}/pin`), `/api/v1/ws/notify`.

**Biến môi trường:** `NOTIFY_DATABASE_URL`, `NOTIFY_HTTP_ADDR`, `NOTIFY_JWT_SECRET`, `NOTIFY_KAFKA_BROKERS`, `NOTIFY_VALKEY_ADDR`, `NOTIFY_VALKEY_PASSWORD`, `NOTIFY_VALKEY_DB`.

## 3. Crate Rust

| Crate | Vai trò | Trạng thái |
|---|---|---|
| `apex-domain-rs` | Kiểu dữ liệu dùng chung: lead, org path, phân bổ, SLA | Nền tảng, dùng bởi các crate khác |
| `apex-routing-rs` | Engine phân bổ: Round-Robin, Weighted SWRR, Manual, Passthrough | Có policy engine + test |
| `apex-pool-rs` | Engine kho số: tìm kiếm, xếp hạng, claim nguyên tử | Có + gRPC server |
| `apex-sla-rs` | Engine SLA: hàng đợi hẹn giờ, đếm ngược, hành động | Có + worker Valkey SortedSet |
| `apex-audit-rs` | Pipeline kiểm toán: đọc outbox PostgreSQL → ClickHouse | Có, đọc outbox trực tiếp, không qua Kafka |

## 4. Hạ tầng

### 4.1 Docker Compose

| File | Nội dung |
|---|---|
| `infra/compose/docker-compose.yml` | Hạ tầng dữ liệu: PostgreSQL, Valkey, Kafka, ClickHouse |
| `infra/compose/docker-compose.app.yml` | Ứng dụng: `gateway-bff`, `iam`, `leads`, `notify`, `distribution`, `pool`, `sla`, `audit`, `web` |
| `infra/compose/docker-compose.observability.yml` | Prometheus, valkey-exporter, Grafana |
| `infra/compose/.env` | Biến môi trường thật (**không** commit) |
| `infra/compose/.env.example` | Mẫu biến môi trường |

**Lệnh chạy đầy đủ:**

```bash
docker compose -f infra/compose/docker-compose.yml \
               -f infra/compose/docker-compose.app.yml \
               -f infra/compose/docker-compose.observability.yml up -d
```

### 4.2 Dockerfile

Mỗi service có Dockerfile riêng trong `infra/docker/<tên>/Dockerfile`. Mẫu chung: stage 1 build Go/Rust với `CGO_ENABLED=0`, `-trimpath`, `-ldflags "-s -w"`; stage 2 chạy `gcr.io/distroless/static-debian12:nonroot`.

Danh sách: `audit`, `distribution`, `gateway-bff`, `iam`, `leads`, `notify`, `pool`, `sla`, `web`.

### 4.3 Nginx (Web)

`infra/docker/web/nginx.conf` phục vụ 2 bundle tách biệt (`index.crm.html` cho Business Portal, `index.admin.html` cho System Admin Portal) và chuyển tiếp `/api/` + `/ws/` + `/api/v1/ws/` tới `gateway-bff:8080`.

Dùng `proxy_pass http://$gateway` với `resolver 127.0.0.11` để Nginx không chết khi container gateway chưa chạy (DNS phân giải lúc runtime).

### 4.4 Prometheus

`infra/monitoring/prometheus/prometheus.yml` scrape: `prometheus`, `apex-gateway` (`gateway-bff:8080`), `apex-iam` (`iam:8081`), `apex-leads` (`leads:8082`), `apex-notify` (`notify:8083`), `valkey` (qua exporter), `clickhouse` (`:9363`).

## 5. Web Frontend

- Công cụ: React 19 + TypeScript + Tailwind v4 + Vite.
- Cấu trúc: `web/src/{app,entities,features,pages,shared,widgets}` (đúng cấu trúc FSD trong `docs/07`).
- `VITE_API_BASE_URL=/api/v1` — frontend gọi qua Nginx, không gọi thẳng service.
- Hai cổng dùng chung một bundle build, phân tách ở tầng route/menu theo manifest của IAM.

## 6. Kiểm thử

### 6.1 Nguyên tắc

- Không mock dữ liệu nghiệp vụ. Test dùng PostgreSQL/Valkey thật qua container.
- Mọi service có bộ test riêng, chạy bằng `go test ./...` trong thư mục service.
- Rust crate kiểm thử bằng `cargo test` trong thư mục crate.
- Test tích hợp HTTP nằm trong file `*_integration_test.go`.

### 6.2 Lệnh kiểm chứng toàn hệ thống

```bash
# Go
for s in iam leads notify gateway-bff; do (cd services/$s && go test ./...); done

# Rust
for c in apex-domain-rs apex-routing-rs apex-pool-rs apex-sla-rs apex-audit-rs; do (cd crates/$c && cargo test); done

# Web
cd web && npm run build && npm run lint && npm run typecheck

# Bảo mật
gitleaks detect --source . --no-banner
```

## 7. Lệch so với thiết kế (cần xử lý)

| # | Vấn đề | Mức độ | Ghi chú |
|---|---|---|---|
| 1 | Gateway chưa chạy thật trong compose | Trung bình | Code Go đã xanh mọi kiểm thử. Image Docker chưa build xong vì Docker daemon trên máy dev trả lỗi 500. Cần `up` và kiểm tra `/api/v1/me` từ Web |
| 2 | `token_version` chưa được IAM phát claim | Trung bình | IAM chưa có cột `token_version` trong migration. Gateway đọc claim này nhưng mặc định là 0. Cơ chế thu hồi phiên chỉ hoạt động khi IAM phát claim và ghi vào Valkey |
| 3 | `PortalFor` bị lặp ở 2 service | Thấp | `services/gateway-bff/internal/transport/httpapi/token.go` và `services/iam/internal/domain/capability.go`. Rủi ro lệch cấu hình khi sửa |
| 4 | Gateway chưa có test E2E WebSocket | Thấp | `httputil.ReverseProxy` của Go đã hỗ trợ upgrade, Nginx đã có location `/api/v1/ws/`, nhưng chưa có test xác nhận `/api/v1/ws/notify` qua Nginx thật |
| 5 | Chưa có Terraform / K8s manifests | Thấp | Q6.4 đã chốt Terraform; hiện dùng Docker Compose cho dev |
| 6 | Test tích hợp Rust cần hạ tầng | Thấp | `apex-pool-rs` (18 test) và `apex-audit-rs` (2 test) panic vì thiếu `POOL_TEST_DATABASE_URL`, `AUDIT_TEST_DATABASE_URL`, `AUDIT_TEST_CLICKHOUSE_URL`. Cần bật PostgreSQL + ClickHouse thật |

## 8. Việc còn lại của Giai đoạn 1

Ưu tiên theo thứ tự:

1. **Chạy Gateway thật trong compose** và kiểm tra luồng Web → Nginx → Gateway → IAM/Lead/Notify.
2. **Bổ sung `token_version` cho IAM**: thêm cột vào migration, phát claim trong `TokenIssuer.Issue`, ghi vào Valkey khi chuyển nhân sự sang `INACTIVE`. Đây là yêu cầu `yeucau.md` §5.4 và §5.6.
3. **Test E2E WebSocket** qua Nginx tới `/api/v1/ws/notify`.
4. **Grafana dashboard cho Gateway**: lưu lượng, độ trễ, tỷ lệ 401/403/429.
5. **Bổ sung endpoint `POST /api/v1/session/logout`** để Gateway hủy phiên khi người dùng đăng xuất.
6. **Bổ sung `POST /api/v1/session/refresh`** với refresh token xoay vòng (`yeucau.md` §5.6).

## 9. Lịch sử thay đổi file này

| Ngày | Phiên | Thay đổi |
|---|---|---|
| 2026-11-30 | 18 | Tạo file. Ghi trạng thái sau khi triển khai `services/gateway-bff`. |
