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
| 1 | Edge Gateway & BFF | Go 1.27 | `services/gateway-bff` | ✅ Chạy thật (native), có test |
| 2 | IAM & Multi-Tree Org | Go 1.27 | `services/iam` | ✅ Chạy thật (native), có test |
| 3 | Lead Core (CRUD, Import, Webhook) | Go 1.27 | `services/leads` | ✅ Chạy thật (native), có test |
| 8 | Realtime & Notify (WebSocket Hub) | Go 1.27 | `services/notify` | ✅ Chạy thật (native), có test |
| 4 | Distribution Engine | Rust | `crates/apex-routing-rs` | ✅ Có code, kiểm thử ở mức crate |
| 5 | Pool Engine | Rust | `crates/apex-pool-rs` | ✅ Có code + gRPC server, kiểm thử ở mức crate |
| 6 | SLA Engine | Rust | `crates/apex-sla-rs` | ✅ Có code, kiểm thử ở mức crate |
| 7 | Audit Pipeline | Rust | `crates/apex-audit-rs` | ✅ Có code, đọc outbox PostgreSQL trực tiếp |
| — | Shared Domain (Rust) | Rust | `crates/apex-domain-rs` | ✅ Kiểu dữ liệu dùng chung |
| — | Web Frontend | React 19 + TS | `web/` | ✅ Build sạch, 2 cổng CRM + Admin. **Phiên 30**: tách 2 khoá token, sửa vòng lặp WebSocket, thêm trang `/account`. **Phiên 37**: bảng quản trị cây 4 tab cho System Admin. **Phiên 38**: thêm 3 tab (Trạng thái & SLA, Lead & Hoa hồng, Thông báo) ⇒ **7 tab**. **Phiên 39**: thêm trang Hộp thư chờ chia `/crm/distribution/queue` |

### 1.2 Phân hệ CHƯA có trong repo

| Phân hệ | Ghi chú |
|---|---|
| Mobile App (Android/iOS) | `yeucau.md` §11.1 xếp Giai đoạn 3 |
| WASM core | `crates/apex-domain-rs` mới là nền, chưa có bản WASM |

> **Cập nhật phiên 24**: Terraform + K8s manifests **đã có** trong `infra/terraform/`
> (xem mục 4.4). Docker image cho app **đã build xong** (xem mục 4.2).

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
| `/api/v1/auth/dev` | iam | — | Công khai (chỉ bật khi `IAM_DEV_AUTH_ENABLED=true`) |
| `/api/v1/invitations/accept` | iam | — | Công khai |
| `/api/v1/invitations/dev-accept` | iam | — | Công khai (chỉ bật khi `IAM_DEV_AUTH_ENABLED=true`) — phiên 31 |
| `/api/v1/me` | iam | Cả hai | Có |
| `/api/v1/session/manifest` | iam | Cả hai | Có |
| `/api/v1/session/logout` | iam | Cả hai | Có — **tăng `token_version`** |
| `/api/v1/session/refresh` | iam | Cả hai | Có |
| `/api/v1/directory/lookup` | iam | Cả hai | Có |
| `/api/v1/users` | iam | Cả hai | Có — `hr.personnel.manage` (phiên 35) |
| `/api/v1/personnel` | iam | Cả hai | Có — `hr.personnel.manage` (phiên 35) |
| `/api/v1/invitations` | iam | Cả hai | Có — `hr.invite.create` (phiên 35) |
| `/api/v1/users/{id}/approve-step1` | iam | Cả hai | Có — `hr.approve` (phiên 35) |
| `/api/v1/users/{id}/activate` | iam | Cả hai | Có — `hr.manage` (phiên 35) |
| `/api/v1/users/{id}/deactivate` | iam | Cả hai | Có — `hr.manage` (phiên 35) |
| `/api/v1/users/{id}/transfer` | iam | Cả hai | Có — `hr.manage` (phiên 35) |
| `/api/v1/users/{id}/reactivate` | iam | Cả hai | Có — `hr.personnel.manage` (phiên 35) |
| `/api/v1/users/{id}/profile` | iam | Cả hai | Có — `hr.personnel.manage` (phiên 35) |
| `/api/v1/users/{id}/password` | iam | Cả hai | Có — `hr.personnel.manage` (phiên 35) |
| `/api/v1/users/{id}` | iam | Cả hai | Có — `hr.personnel.manage` (phiên 35) |
| `/api/v1/org-nodes` | iam | **GET: cả hai**; ghi: **Admin** | Có |
| `/api/v1/feature-flags` | iam | **Admin** | Có |
| `/api/v1/leads` | leads | Cả hai | Có |
| `/api/v1/lead-sources` | leads | Cả hai | Có |
| `/api/v1/customers` | leads | Cả hai | Có |
| `/api/v1/statuses` | leads | Cả hai | Có |
| `/api/v1/sla-rules` | leads | Cả hai | Có |
| `/api/v1/audit-logs` | leads | **Admin** | Có |
| `/api/v1/distribution/policies` | iam | **GET: cả hai**; ghi/xoá: **Admin** | Có |
| `/api/v1/distribution/config` | iam | **GET: cả hai**; ghi/xoá: **Admin** | Có |
| `/api/v1/admin/auth/login` | iam | — | Công khai |
| `/api/v1/admin/*` | iam | **Chỉ token System Admin** | Có — `RequireAdmin` |
| `/api/v1/marketing/campaigns` | leads | Cả hai | Có |
| `/api/v1/marketing/ad-spend` | leads | Cả hai | Có |
| `/api/v1/marketing/commissions` | leads | Cả hai | Có |
| `/api/v1/marketing/funnel` | leads | Cả hai | Có |
| `/api/v1/webhooks/leads` | leads | — | Công khai (HMAC) |
| `/api/v1/notifications` | notify | Cả hai | Có |
| `/api/v1/ws` | notify | Cả hai | Có — token qua header `Sec-WebSocket-Protocol` |
| `/api/v1/pool` | pool (Rust gRPC) | Cả hai | Có |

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
- *Tách cổng có thể theo HTTP method.* `RouteSpec.Methods` cho phép cùng một tiền tố có hai luật: `GET` mở cho cả hai cổng, còn `POST`/`PUT`/`DELETE` chỉ mở cho cổng Admin. Nếu không có cơ chế này, màn hình chỉ đọc ở cổng CRM (xem chính sách phân bổ đang áp dụng, xem cây tổ chức) sẽ bị 403, còn nếu mở cả prefix cho CRM thì thao tác ghi cấu hình toàn hệ thống lọt sang cổng nghiệp vụ. `Router.Match` nhận cả path và method; route không khai báo `Methods` thì nhận mọi method.
- *Cổng suy ra từ claim, không tin header.* `PortalFor(level, dept)` trong `token.go` là **bản sao** của `domain.PortalFor` ở IAM. Hai bản sao là rủi ro lệch cấu hình — mọi thay đổi ở IAM phải sửa cả hai và ghi vào nhật ký phiên.
- *Fail open khi Valkey lỗi.* Rate limit và kiểm tra `token_version` là lớp phòng ngừa, không phải lớp bảo mật. Chặn nhầm người dùng hợp lệ tệ hơn là không chặn. An toàn dữ liệu nằm ở service phía sau.
- *Gateway không ghi `outbox_audit_events`.* Bảng đó thuộc sở hữu của Lead; Gateway không được truy cập bảng của service khác (ranh giới trong skill 03). Tầng 1 ghi vào nhật ký hệ thống dạng JSON. Tầng 2 vẫn do từng service nghiệp vụ ghi trong transaction.
- *Route công khai cũng bị giới hạn tần suất, theo IP.* Đăng nhập Google là nơi dễ bị thử mật khẩu hàng loạt, nên route công khai mà không giới hạn tần suất là lỗ hổng rõ ràng. Khoá đếm của route công khai là `ip:<địa chỉ>`, của route xác thực là `u:<user_id>`.
- *Giữ nguyên header `Authorization` khi chuyển tiếp.* Gateway không thay thế được việc kiểm tra quyền nghiệp vụ của service.
- *Tách cổng theo LOẠI TOKEN, không chỉ theo cổng.* Cờ `Route.RequireAdmin` (mục 2.2.3) chặn hai chiều: token nghiệp vụ không gọi được route quản trị, và token System Admin không gọi được route nghiệp vụ. Lý do: token System Admin có `portal` rỗng (nó nằm ngoài cây tổ chức), nên nếu chỉ kiểm tra cổng thì nó sẽ lọt qua mọi route dùng chung cho hai cổng.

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

**Migration:** `0001_init_schema`, `0002_vong_doi_nhan_su`, `0003_outbox_events`, `0004_org_node_manager`, `0005_feature_flags`, `0006_token_version`, `0007_dong_bo_chuoi_ma_nhan_vien`, `0008_distribution_policies`, `0009_refresh_tokens`, `0010_system_admins`, `0011_org_node_capabilities`.

**Endpoint:**

| Method | Đường dẫn | Cổng | Ghi chú |
|---|---|---|---|
| POST | `/api/v1/auth/google` | Công khai | Đăng nhập Google |
| POST | `/api/v1/auth/login-password` | Công khai | **Đăng nhập email + mật khẩu** — phiên 31 |
| POST | `/api/v1/auth/setup-password` | Công khai | **Đặt mật khẩu qua token trong thông báo** — phiên 31 |
| POST | `/api/v1/auth/dev` | Công khai | Đăng nhập phát triển — chỉ bật khi `IAM_DEV_AUTH_ENABLED=true` |
| POST | `/api/v1/invitations/dev-accept` | Công khai | **Đăng ký phát triển qua link mời** (không cần Google ID token) — phiên 31, chỉ bật khi `IAM_DEV_AUTH_ENABLED=true` |
| POST | `/api/v1/invitations/accept` | Công khai | Đăng ký qua link mời |
| GET | `/api/v1/me` | Cả hai | Thông tin phiên |
| GET | `/api/v1/session/manifest` | Cả hai | Tài liệu quyền theo cổng |
| GET | `/api/v1/session-settings` | Công khai | **Đọc hạn phiên** (cả 2 nhóm) — phiên 31 |
| PUT | `/api/v1/session-settings` | Admin | **Đặt hạn phiên nhân sự** (1..360 ngày) — phiên 31 |
| GET | `/api/v1/personnel` | Admin | **Danh sách toàn bộ nhân sự** — phiên 31 |
| GET | `/api/v1/users/{id}` | Admin | **Chi tiết một nhân sự** — phiên 31 |
| PUT | `/api/v1/users/{id}/profile` | Admin | **Sửa thông tin hồ sơ** — phiên 31 |
| PUT | `/api/v1/users/{id}/password` | Admin | **Đặt lại mật khẩu** (tăng `token_version`) — phiên 31 |
| POST | `/api/v1/session/logout` | Cả hai | **Tăng `token_version`** — token cũ chết ngay |
| POST | `/api/v1/session/refresh` | Cả hai | Làm mới phiên |
| GET | `/api/v1/directory/lookup` | Cả hai | Tra cứu theo mã NV |
| GET | `/api/v1/org-nodes` | Admin | Cây tổ chức |
| GET | `/api/v1/users` | Admin | Danh sách nhân sự |
| GET | `/api/v1/distribution/config` | Admin | Cấu hình phân bổ dữ liệu |
| GET | `/api/v1/distribution/policies` | Admin | Chính sách phân bổ |
| PUT | `/api/v1/feature-flags/system/{key}` | Admin | Cờ toàn hệ thống |
| PUT | `/api/v1/org-nodes/{id}/feature-flags/{key}` | Admin | Cờ theo nhánh |
| GET | `/api/v1/org-nodes/{id}/capabilities` | Admin | Quyền của nút (đã giải quyết kế thừa) — phiên 29 |
| PUT | `/api/v1/org-nodes/{id}/capabilities` | Admin | Bật/tắt/xoá quyền tại nút — phiên 29 |
| POST | `/api/v1/invitations` | Admin | Tạo link mời |
| POST | `/api/v1/users/{id}/approve-step1` | Admin | Duyệt bước 1 |
| POST | `/api/v1/users/{id}/activate` | Admin | Duyệt bước 2 (HR) |
| POST | `/api/v1/users/{id}/deactivate` | Admin | Nghỉ việc — **tăng `token_version`** |
| POST | `/api/v1/users/{id}/reactivate` | Admin | Tái kích hoạt — **tăng `token_version`** |
| POST | `/api/v1/users/{id}/transfer` | Admin | Chuyển vị trí — không đổi `token_version` |

**Token:** HS256, hạn **15 phút**, issuer `apex-iam`, audience `apex-crm-api`. Claim: `sub` (user_id), `tree_id`, `org_node_id`, `org_path`, `level`, `level_code`, `department_function`, **`token_version`**, **`email`**.

> Claim `email` được thêm ở phiên 20: nhật ký kiểm toán tầng 1 cần biết *ai* đã gọi API. Trước đó `actor_email` luôn rỗng vì token chỉ mang `sub` (mã người dùng), người đọc nhật ký phải tự tra bảng nhân sự.

**Quy tắc cổng** (`domain.PortalFor`): `level == 1` (CEO) **hoặc** `department_function == "HR"` → cổng Admin; còn lại → cổng Business.

**Biến môi trường:**

| Biến | Bắt buộc | Mặc định | Ý nghĩa |
|---|---|---|---|
| `IAM_DATABASE_URL` | **Có** | — | PostgreSQL của IAM |
| `IAM_HTTP_ADDR` | Không | `127.0.0.1:8081` | Địa chỉ lắng nghe |
| `IAM_GOOGLE_CLIENT_ID` | **Có** | — | Client ID Google |
| `IAM_JWT_SECRET` | **Có** | — | Khóa HS256, ≥ 32 ký tự |
| `IAM_KAFKA_BROKERS` | **Có** | — | Kafka broker |
| `IAM_VALKEY_ADDR` | Không | rỗng | Valkey để ghi bản sao `token_version`. Rỗng ⇒ không ghi bản sao |
| `IAM_VALKEY_PASSWORD` | Không | rỗng | Mật khẩu Valkey |
| `IAM_VALKEY_DB` | Không | `0` | Chỉ số database. **Phải trùng `GATEWAY_VALKEY_DB`** |
| `IAM_TOKEN_VERSION_TTL_SECONDS` | Không | `1800` | TTL bản ghi `token_version` |
| `IAM_TOKEN_VERSION_SYNC_LIMIT` | Không | `10000` | Số bản ghi đồng bộ lúc khởi động |
| `IAM_ADMIN_AUTH_ENABLED` | Không | `false` | Bật luồng System Admin (xem mục 2.2.3) |
| `IAM_ADMIN_TOTP_KEY` | Khi bật admin | — | Khóa AES-256-GCM 32 byte cho bí mật TOTP |

### 2.2.1 Hợp đồng `token_version` giữa IAM và Gateway

Đây là **hợp đồng dữ liệu giữa hai service**, chưa có dạng contract chính thức. Nếu một bên đổi thì bên kia phải đổi theo.

| Thuộc tính | Giá trị | Bên ghi | Bên đọc |
|---|---|---|---|
| Tiền tố key | `gw:tv:<user_id>` | `services/iam/internal/platform/valkeycache/cache.go` | `services/gateway-bff/internal/platform/valkeycache/cache.go` |
| Chỉ số database | `GATEWAY_VALKEY_DB` (mặc định 1) | `IAM_VALKEY_DB` | `GATEWAY_VALKEY_DB` |
| Nguồn sự thật | PostgreSQL `users.token_version` | Valkey chỉ là bản sao | — |
| Phép so sánh ở Gateway | `claim < giá trị hiệu lực` ⇒ từ chối | — | `proxy.go` → `isRevoked` |

**Quy tắc tăng `token_version`** (mỗi lần rời khỏi ACTIVE thì tăng 1):

| Sự kiện | `token_version` | Lý do |
|---|---|---|
| Tạo hồ sơ mới | `0` | Chưa có phiên nào |
| `ActivateByHR` (activate lần đầu) | không đổi | Chưa từng bị thu hồi |
| `Deactivate` (ACTIVE → INACTIVE) | **+1** | `yeucau.md` §5.4 — đá văng phiên dưới 1 giây |
| `Reactivate` (INACTIVE → ACTIVE) | **+1** | Token phát trước khi nghỉ việc không được sống lại |
| `TransferUser` | không đổi | Nhân sự vẫn đang hoạt động |

**Vì sao `Reactivate` cũng phải tăng:** Gateway từ chối token khi `claim < giá trị hiệu lực`. Nếu khi tái tuyển dụng mà giữ nguyên `token_version`, thì token cũ (đã phát trước khi nghỉ việc) mang đúng giá trị đó và sẽ **được chấp nhận lại**.

**Cơ chế chống ghi đè:** `SaveUser` **không** ghi cột `token_version`. Chỉ `BumpTokenVersion` đổi cột đó, dùng `SET token_version = token_version + 1` nguyên tử. Nếu `SaveUser` ghi giá trị đọc từ DB thì có thể ghi đè mất kết quả của lần tăng trong cùng transaction.

**Vai trò của Gateway:** Lead và Notify **chỉ xác minh chữ ký JWT**, không kiểm tra trạng thái hồ sơ hiện tại. Vì vậy đường thu hồi phiên nhanh duy nhất là Gateway đọc `token_version`. Nếu IAM không ghi bản sao lên Valkey, cơ chế thu hồi tức thì **không hoạt động**.

**Hành vi khi Valkey lỗi:** Gateway fail-open (cho request đi tiếp, ghi cảnh báo). IAM cũng vậy: lỗi ghi bản sao chỉ được ghi log, không làm hỏng nghiệp vụ. PostgreSQL vẫn là nguồn sự thật.

**Đồng bộ lúc khởi động:** bản ghi Valkey có TTL nên có thể biến mất. `Service.SyncTokenVersions` đọc lại những người có `token_version > 0` từ PostgreSQL và ghi lại bản sao. IAM gọi hàm này lúc khởi động nếu có cấu hình Valkey.

### 2.2.2 Refresh token xoay vòng (phiên 24)

Hiện thực đầy đủ `yeucau.md` §5.4. Trước đó `POST /api/v1/session/refresh` chỉ làm mới phiên trong Valkey — không có refresh token riêng, không phát hiện trình lại.

**Mã nguồn:**

| File | Vai trò |
|---|---|
| `services/iam/migrations/0009_refresh_tokens.sql` | Bảng `refresh_tokens` (`family_id`, `device_id`, `token_hash`, `expires_at`, `used_at`, `revoked_at`, `replaced_by`) |
| `services/iam/internal/domain/refresh_token.go` | Kiểu `domain.RefreshToken` + `DangHoatDong` |
| `services/iam/internal/service/refresh_token.go` | `CapRefreshToken`, `XoayVongRefreshToken`, `ThuHoiRefreshTokenTheoUser` |
| `services/iam/internal/repository/refresh_token.go` | Truy vấn SQL |
| `services/iam/internal/transport/httpapi/session.go` | Đặt/xoá cookie, đọc token |

**Nguyên tắc bảo mật:**

- **Secret thô không bao giờ lưu.** PostgreSQL chỉ chứa SHA-256 hash. Lộ bảng `refresh_tokens` cũng không cho dùng được token.
- **Cookie `HttpOnly` + `Secure` + `SameSite=Strict`, `Path=/`.** Mặc định tên `__Host-apex_refresh`. JS không đọc được secret.
- **Gắn `device_id`.** Client gửi header `X-Device-Id` (web sinh UUID lưu `localStorage`). Token cấp cho thiết bị A không dùng được trên thiết bị B.
- **Phát hiện trình lại (reuse).** Nếu refresh token đã từng dùng được trình lại ⇒ backend **thu hồi toàn bộ họ phiên** (`family_id`) và trả 401. Đây là dấu hiệu token bị sao chép.
- **Thu hồi theo người dùng.** `Deactivate`, `Reactivate`, `Logout` ⇒ tăng `token_version` **và** thu hồi mọi refresh token còn hiệu lực của người đó.

**Lỗi đã sửa trong quá trình làm (phiên 24):**

- *Phát hiện reuse trong cùng transaction làm mất hiệu lực.* `WithTx` rollback khi trả lỗi ⇒ lệnh `RevokeRefreshTokenFamily` cũng bị rollback ⇒ token vẫn còn hiệu lực. Sửa: bắt cờ `dungLai` rồi thu hồi họ phiên ở transaction riêng sau khi transaction chính đã rollback.
- *`ErrRefreshTokenInvalid` bị phân loại 500 thay vì 401.* Thêm vào nhánh 401 trong `httpapi.classify` → mã `PHIEN_KHONG_HOP_LE`.

**Cấu hình:**

| Biến | Mặc định | Ý nghĩa |
|---|---|---|
| `IAM_REFRESH_TOKEN_TTL_SECONDS` | 7 ngày (mã), 30 ngày (compose) | Thời gian sống refresh token |
| `IAM_REFRESH_COOKIE_NAME` | `__Host-apex_refresh` | Tên cookie |
| `IAM_REFRESH_COOKIE_INSECURE` | `false` | Tắt `Secure` — **chỉ dùng ở dev HTTP** |
| `IAM_TRUSTED_PROXY_HEADER` | rỗng | Header chứa IP client thật qua Nginx |

> **Lưu ý vận hành**: trình duyệt bỏ qua cookie `Secure` trên kết nối không mã hoá. Môi trường dev chạy HTTP thuần phải đổi tên cookie **và** tắt `Secure`, nếu không refresh token sẽ không bao giờ được gửi lại và phiên hết hạn sau 15 phút. Môi trường thật phải giữ nguyên mặc định.

**Frontend (phiên 24):**

- `web/src/shared/api/client.ts`: thêm `getDeviceId()` (UUID lưu `localStorage`), gửi `X-Device-Id` và `credentials: "include"` trên mọi request.
- **Interceptor 401 → refresh → thử lại.** `apiFetch` tự làm mới access token khi hết hạn (15 phút) thay vì đuổi người dùng ra trang đăng nhập.
- **Chống xoay vòng refresh token khi nhiều request song song.** Nhiều request cùng trả 401 sẽ cùng gọi refresh với cookie cũ ⇒ backend phát hiện reuse ⇒ đăng xuất oan. Ba lớp phòng vệ: (1) `refreshOnce()` dùng chung một promise; (2) so sánh token trước/sau — nếu token đã đổi thì thử lại ngay, không gọi refresh; (3) `refreshOnce` chỉ xoay vòng một lần.
- Test: `web/src/shared/api/client.test.ts` (7 test), `services/iam/internal/repository/refresh_token_integration_test.go` (7 test), `services/iam/internal/transport/httpapi/refresh_token_integration_test.go` (7 test).

### 2.2.3 System Admin + 2FA TOTP (phiên 25)

Tài khoản System Admin nằm **ngoài cây tổ chức**, có cổng đăng nhập riêng và JWT issuer riêng (`yeucau.md` §2.1 — Strict Identity Separation).

**Mã nguồn:**

| File | Vai trò |
|---|---|
| `services/iam/migrations/0010_system_admins.sql` | Bảng `system_admins` + `system_admin_login_logs` |
| `services/iam/internal/platform/password/argon2id.go` | Băm mật khẩu argon2id (PHC `$argon2id$v=19$m=65536,t=3,p=4$…`) |
| `services/iam/internal/platform/secretbox/secretbox.go` | AES-256-GCM mã hóa bí mật TOTP khi lưu |
| `services/iam/internal/platform/totp/totp.go` | TOTP RFC 6238 (HMAC-SHA1, 30s, 6 số, ±1 bước) |
| `services/iam/internal/domain/admin.go` | Kiểu `SystemAdmin`, `AdminActor`, `AdminLoginResult` |
| `services/iam/internal/repository/system_admin.go` | Truy vấn SQL |
| `services/iam/internal/service/system_admin.go` | `AdminLogin`, `AdminChangePassword`, `AdminSetActive`, `AdminResetTOTP`, `AdminCreate` |
| `services/iam/internal/transport/httpapi/admin_token.go` | `AdminTokenIssuer` — issuer `apex-admin-system`, audience `apex-admin-api`, hạn **10 phút** |
| `services/iam/internal/transport/httpapi/admin.go` | Handler + middleware `requireAdminAuth` |

**Quy tắc băm mật khẩu — KHÔNG dùng bcrypt:**

- Toàn hệ thống dùng **argon2id** với tham số OWASP: `time=3, memory=65536 KiB, threads=4, keyLen=32`.
- Định dạng lưu trong DB là **chuỗi PHC chuẩn**: `$argon2id$v=19$m=65536,t=3,p=4$<salt_base64>$<hash_base64>`.
- Hash của thuật toán khác (bcrypt, scrypt, PBKDF2) bị **từ chối** với lỗi `ErrAlgorithmMismatch` — không bao giờ âm thầm coi là hợp lệ. Test `TestVerifyHashBCryptBiTuChoi` bảo vệ quy tắc này.
- So sánh dùng `crypto/subtle.ConstantTimeCompare`.

**Luồng đăng nhập 2 bước:**

| Bước | Input | Kết quả |
|---|---|---|
| 1 | `email` + `password` | `stage = PASSWORD_OK`. Nếu 2FA chưa bật ⇒ trả `totp_secret` + `totp_provisioning_uri` để quét QR. Nếu 2FA đã bật ⇒ **không** trả secret |
| 2 | `email` + `password` + `totp_code` | `stage = COMPLETE` + access token `apex-admin-system` |

**Bí mật TOTP chỉ sinh MỘT LẦN.** Nếu sinh lại ở mỗi lần đăng nhập, mã người dùng vừa quét từ QR cũ sẽ không khớp với bí mật đang lưu ⇒ không bao giờ xác nhận được. Đây là lỗi đã phát hiện khi chạy test tích hợp thật ở phiên 25.

#### Xử lý lỗi đăng nhập — RFC 9457 + nhật ký thất bại (phiên 43)

**403 là hành vi ĐÚNG của backend.** Sai thông tin đăng nhập ⇒ `domain.ErrForbidden` ⇒
HTTP 403 với body kiểu RFC 9457 (`Content-Type: application/problem+json`).
Người dùng thấy 403 nhưng **không biết lý do** — đó là lỗi ở tầng frontend.

| Tầng | Lỗi trước phiên 43 | Đã sửa |
|---|---|---|
| `web/src/shared/api/client.ts` | `apiFetch` kiểm tra `Content-Type.includes("application/json")` ⇒ **`application/problem+json` không khớp** ⇒ payload bị ném đi | Thêm `docJson()` đọc được cả `application/json` lẫn `application/problem+json` |
| `web/src/shared/api/admin-client.ts` | `adminFetch` có lỗi tương tự | Dùng `docJson()` |
| `web/src/features/auth/AdminLoginForm.tsx` | Kiểm tra `err instanceof ApiError` nhưng luồng admin ném `AdminApiError` ⇒ **`instanceof` luôn false** | Đổi sang `AdminApiError` |
| `services/iam/internal/service/system_admin.go` | Ghi `tx.RecordAdminLogin` **bên trong** transaction đăng nhập, mà transaction đó rollback khi trả lỗi ⇒ **lần thử sai không bao giờ được ghi** | `ghiNhatKyDangNhapThatBai()` dùng **transaction riêng** |

Kết quả trước / sau (kiểm chứng bằng trình duyệt thật):

| Tình huống | Trước | Sau |
|---|---|---|
| Admin — sai mật khẩu | "Yêu cầu thất bại với mã 403." | "thông tin đăng nhập không đúng" |
| Admin — sai TOTP | "Đăng nhập thất bại. Vui lòng thử lại." | "mã xác thực hai yếu tố không đúng" |
| Nghiệp vụ — sai mật khẩu | "Yêu cầu thất bại với mã 403." | "thông tin đăng nhập không đúng" |

Thông điệp hiện dùng **chữ thường** vì lấy nguyên văn `detail` của backend.
`catChamNgoi()` trong `client.ts` cắt phần hậu tố kỹ thuật do Go bọc lỗi domain
(`": không có quyền thực hiện thao tác này"`).

**Bảng `system_admin_login_logs` sau khi sửa** (SQL trực tiếp):
`INVALID_PASSWORD` = 2, `INVALID_TOTP` = 1, `SUCCESS` = 63, `TOTP_REQUIRED` = 68.
Trước sửa `INVALID_PASSWORD` và `INVALID_TOTP` đều **0 dòng**.

**Endpoint (tất cả yêu cầu token System Admin trừ `/auth/login`):**

| Method | Đường dẫn | Ý nghĩa |
|---|---|---|
| POST | `/api/v1/admin/auth/login` | Đăng nhập 2 bước (công khai) |
| POST | `/api/v1/admin/auth/logout` | Đăng xuất — tăng `token_version`, thu hồi ngay access token đang cầm |
| POST | `/api/v1/admin/auth/password` | Đổi mật khẩu (yêu cầu mật khẩu cũ) |
| POST | `/api/v1/admin/auth/totp/reset` | Sinh lại bí mật TOTP, thu hồi mọi phiên |
| GET | `/api/v1/admin/me` | Hồ sơ tài khoản quản trị đang đăng nhập |
| GET | `/api/v1/admin/admins` | Danh sách tài khoản quản trị |
| PUT | `/api/v1/admin/admins/{id}/active` | Khoá / mở khoá tài khoản quản trị |
| GET | `/api/v1/admin/session-settings` | **Đọc hạn phiên (cả 2 nhóm)** — phiên 31 |
| PUT | `/api/v1/admin/session-settings` | **Đặt hạn phiên nhân sự + quản trị** (1..360 ngày) — phiên 31 |

**Biến môi trường:**

| Biến | Bắt buộc | Mặc định | Ý nghĩa |
|---|---|---|---|
| `IAM_ADMIN_AUTH_ENABLED` | Không | `false` | Bật luồng xác thực System Admin. Tắt ⇒ mọi endpoint quản trị trả 404 |
| `IAM_ADMIN_TOTP_KEY` | **Có** khi bật | — | Khóa AES-256-GCM, base64, giải mã ra **đúng 32 byte**. Không dùng chung với mục đích khác |

**Lệnh vận hành:**

```bash
# Tạo tài khoản System Admin (idempotent)
IAM_DATABASE_URL=... IAM_ADMIN_TOTP_KEY=... IAM_ADMIN_EMAIL=... IAM_ADMIN_PASSWORD=... \
  go run ./cmd/seed seed-admin

# Sinh lại bí mật TOTP khi người dùng mất thiết bị
IAM_DATABASE_URL=... IAM_ADMIN_TOTP_KEY=... IAM_ADMIN_EMAIL=... \
  go run ./cmd/seed reset-admin-totp
```

**Đã kiểm chứng (phiên 25, HTTP thật):**

- `scripts/verify-admin-login.ps1` — đăng nhập 2 bước qua IAM, mật khẩu sai trả 403, token quản trị **không** gọi được route nghiệp vụ (401).
- `scripts/verify-admin-gateway.ps1` — qua Gateway: token quản trị gọi được `/api/v1/admin/me`; token quản trị gọi route nghiệp vụ ⇒ **403**; token nghiệp vụ gọi route quản trị ⇒ **403**.
- `go test ./...` trong `services/iam`: tất cả xanh, gồm test tích hợp HTTP với PostgreSQL thật.


### 2.2.4 Quyền theo nút tổ chức — cấp, kế thừa, gỡ (phiên 29)

Quyền **không suy luận từ cấp bậc** một cách cứng nhắc. Quyền được **cấp tại từng nút** cây tổ chức và **kế thừa xuống**; cấp trên có thể **gỡ** quyền của cấp dưới.

**Yêu cầu người dùng (nguyên văn):** *"Ở các cấp không hiện các quyền mình được cấp hay k được cấp mà ẩn đi chỉ khi cấp trên bật quyền thì mới có quyền đó và cấp trên có thể quyết định cả quyền của các cấp dưới cùa cấp dưới trong cây nữa."*

**Mã nguồn:**

| File | Vai trò |
|---|---|
| `services/iam/migrations/0011_org_node_capabilities.sql` | Bảng `org_node_capabilities` + `org_node_capability_audit` |
| `services/iam/internal/domain/node_capability.go` | `NodeCapability`, `NodeCapabilityGrant`, `ResolveNodeCapabilities` — thuật toán kế thừa |
| `services/iam/internal/domain/capability.go` | `IsKnownCapability` — danh mục 17 mã quyền |
| `services/iam/internal/repository/node_capability.go` | Truy vấn SQL + ghi nhật ký thay đổi |
| `services/iam/internal/service/node_capability.go` | `GetNodeCapabilityView`, `SetNodeCapability`, phạm vi quyền |
| `services/iam/internal/service/manifest.go` | Ghi đè quyền mặc định bằng quyền theo nút |
| `services/iam/internal/transport/httpapi/node_capability.go` | DTO + 2 handler |

**Cấu trúc dữ liệu:**

- `org_node_capabilities` — `(org_node_id, capability)` unique, `effect` ∈ {`GRANT`, `DENY`}. Mỗi dòng = 1 quyền được quyết định tại 1 nút.
- `org_node_capability_audit` — nhật ký thay đổi quyền (ai, lúc nào, tác động trước/sau).

Kế thừa **không lưu vật lý** — tính lúc đọc từ đường `ltree` từ gốc tới nút. Nhờ vậy thêm/xoá nút không làm quyền các nhánh khác bị lệch.

**Thuật toán kế thừa:** duyệt chuỗi bản ghi từ gốc xuống, bản ghi gần nút đang xét nhất thắng. `GRANT` ⇒ có quyền; `DENY` ⇒ mất quyền; không có bản ghi ⇒ quyền đó **không hiệu lực** (ẩn đi, đúng yêu cầu).

**Quy tắc ủy quyền:**

| Thao tác | Điều kiện | Lý do |
|---|---|---|
| `GRANT` | Nút cha **đang có** quyền đó (ngoại lệ: nút gốc `t1` không có cha) | Không cho cấp dưới tự "nâng" quyền |
| `DENY` | Luôn cho phép | Cấp trên luôn có quyền gỡ quyền của cấp dưới |
| Xoá (`effect=""`) | Luôn cho phép | Đưa nút về trạng thái kế thừa từ nút cha |

> **Ngoại lệ nút gốc là bắt buộc.** Nếu không có, không ai cấp được quyền đầu tiên ở bất kỳ đâu ⇒ cả cây không bao giờ có quyền nào. Phát hiện khi chạy test tích hợp thật ở phiên 29.

**Chặn tự khoá mình ra khỏi hệ thống:** không cho người quản lý tự `DENY` quyền `org.tree.manage` của chính mình — nếu không, không ai còn sửa lại được.

**Phạm vi đọc/ghi:** CEO và HR thấy toàn bộ cây; cấp quản lý khác chỉ thấy nhánh của mình. Ràng buộc nằm ở **tầng SQL** (`n.tree_id = $1 AND n.org_path @> $2::ltree`), không kiểm tra sau khi đã đọc.

**Ảnh hưởng tới manifest:** nếu trên đường đi từ gốc tới nút của người dùng có **bất kỳ** bản ghi cấp quyền nào, quyền mặc định theo cấp bậc (`CapabilityFor(level, dept)`) bị **thay toàn bộ** bằng quyền giải quyết theo cây. Có bản ghi nào ⇒ cây đó dùng mô hình cấp quyền theo nút; không có ⇒ giữ nguyên hành vi cũ (không phá cây đang chạy).

**Đã kiểm chứng (phiên 29, HTTP thật + test tích hợp + trình duyệt thật):**

- 7 test đơn vị domain (`node_capability_test.go`) + 4 test tích hợp HTTP (`node_capability_integration_test.go`).
- Bật ở nút gốc ⇒ nút con `effect=GRANT inherited=True source_node_id=1`.
- Nút cha `DENY` ⇒ nút con `effect=DENY source_node_id=2` (cấp trên gỡ được quyền cấp dưới).
- Xoá cấu hình ở nút con ⇒ quyền quay về kế thừa.
- **Quan trọng:** nhân viên L6 bị nút cha `DENY` quyền `pool.claim` ⇒ manifest trả `pool.claim=false` và mục "Kho số" **biến mất khỏi menu**. Xoá cấu hình ⇒ quyền và menu trở lại. Đây là bằng chứng quyền theo nút thực sự chi phối giao diện.
- **Trên trình duyệt thật** (Cây tổ chức → chọn nút → tab "Quyền"): bật `pool.claim` ở nút gốc ⇒ nút con hiện badge **"Kế thừa"**; tắt ở nút cha ⇒ nút con hiện badge **"Đã chặn"**. Cả hai chiều đều đúng.

> **Hạn chế đã biết:** panel quyền không tự làm mới khi quyền ở nút khác thay đổi (cache React Query của nút con không bị vô hiệu hoá). Cần tải lại trang để thấy thay đổi từ nút khác.

### 2.2.5 Hạn phiên 360 ngày, quản lý nhân sự, đăng nhập mật khẩu, thông báo đặt mật khẩu (phiên 31)

Nhóm tính năng do người dùng yêu cầu, gộp 4 ý:

> *"sửa ở admin có phần cài cho tất cả các tài khoản nhân viên (bao gồm giám đốc và ở phần riêng là admin) lưu trạng thái đăng nhập trong bao nhiêu ngày (Tối đa 360 ngày). Admin có thể xem mọi thông tin về mọi nhân sự và có thể đổi thông tin, mật khẩu của mọi tài khoản nhân sự. Ở phần đăng nhập ngoài admin cũng phải hiện cả nhập email hoặc mật khẩu khi đăng nhập. Đăng ký vẫn chỉ hiện đăng ký bằng google và sau khi đăng ký được phê duyệt thành công thì tự động có thông báo đặt mật khẩu mới bấm vào ra trang đặt mật khẩu để lần sau có thể lựa chọn đăng nhập bằng google hoặc tài khoản."*

#### A. Hạn phiên — 2 nhóm tài khoản tách biệt

| Nhóm | Endpoint đọc | Endpoint sửa | Ai được sửa |
|---|---|---|---|
| **Nhân sự** (kể cả CEO/giám đốc) | `GET /api/v1/session-settings` | `PUT /api/v1/session-settings` | Cấp quản lý cấp cao (CEO/HR) |
| **System Admin** (tài khoản quản trị) | `GET /api/v1/admin/session-settings` | `PUT /api/v1/admin/session-settings` | System Admin (token `apex-admin-system`) |

**Khoảng hợp lệ: 1..360 ngày.** Giá trị ngoài khoảng trả **400 `SO_NGAY_KHONG_HOP_LE`**.

**Quy tắc phân tách quyền (bắt buộc):**

- Cấp quản lý trong cây **chỉ** đổi được hạn **nhân sự**. Không đổi được hạn nhóm System Admin — nếu không, cấp quản lý trong cây có thể tự hạn phiên của người kiểm soát hệ thống.
- System Admin đổi được **cả hai** (hạn nhân sự + hạn nhóm quản trị).
- Hạn áp dụng cho **phiên được cấp MỚI**. Phiên đang chạy giữ hạn cũ cho tới khi hết hạn — cơ chế thu hồi phiên là `token_version`, không phải đổi hạn.

**Ràng buộc kỹ thuật quan trọng:** trường ngày trong request transport là `*int` (con trỏ), **không** phải `int`. Lý do: phải phân biệt "trường bị bỏ qua" với "giá trị `0` tường minh". Nếu dùng `int`, giá trị `0` bị domain ép về mặc định ⇒ người dùng gõ 0 lại nhận 30 ngày thay vì lỗi. Xem `services/iam/internal/transport/httpapi/password.go` (`validateSessionDays`).

**Nhật ký kiểm toán của System Admin:** `audit_events.actor_id` có FK tới `users(id)`. System Admin nằm ở bảng `system_admins`, **không** có trong `users` ⇒ nếu ghi `actor_id = <admin_id>` sẽ vi phạm FK (HTTP 500). Giải pháp: System Admin ghi `actor_id = NULL` và lưu `admin_id` trong `detail` JSONB. Xem `services/iam/internal/service/password.go` (`SessionSettingsActor`).

#### B. Quản lý nhân sự toàn diện

| Method | Đường dẫn | Ý nghĩa |
|---|---|---|
| GET | `/api/v1/personnel` | Danh sách **toàn bộ** nhân sự (CEO/HR thấy hết; cấp quản lý khác bị giới hạn theo nhánh) |
| GET | `/api/v1/users/{id}` | Chi tiết một nhân sự (kèm `has_password`, `password_set_at`, `google_bound`) |
| PUT | `/api/v1/users/{id}/profile` | Sửa thông tin hồ sơ (họ tên, khối chức năng, cấp bậc…) |
| PUT | `/api/v1/users/{id}/password` | **Đặt lại mật khẩu** — tăng `token_version` ⇒ thu hồi mọi phiên đang mở của người đó |

**Frontend:** `web/src/pages/admin/AccountManagementPage.tsx` (route `/admin/users`) — bảng nhân sự + panel hồ sơ + hộp thoại sửa hồ sơ / đặt lại mật khẩu + hộp thoại chia sẻ link đăng ký. `web/src/features/auth/PersonnelSheets.tsx`.

#### C. Đăng nhập 2 lựa chọn (Google + email/mật khẩu)

- `POST /api/v1/auth/login-password` — **công khai** (email + mật khẩu là bằng chứng xác thực, không có access token).
- Frontend: `web/src/features/auth/PasswordLoginForm.tsx`, nhúng vào **cả** `/crm/login` và `/admin/login`.
- **Đăng ký vẫn chỉ Google** — `POST /api/v1/invitations/accept` không đổi.
- Mật khẩu băm bằng **argon2id** (không dùng bcrypt — xem mục 2.2.3).
- Mật khẩu sai ⇒ **403 `KHONG_DU_QUYEN`** (thông báo chung, không lộ ra hồ sơ có tồn tại hay không).
- Hồ sơ chưa có mật khẩu ⇒ cũng 403 với thông báo riêng "cần đặt mật khẩu".

#### D. Thông báo đặt mật khẩu sau khi phê duyệt

**Luồng đầy đủ:**

1. Nhân sự đăng ký qua link mời (Google) ⇒ hồ sơ `PENDING_DEPT_APPROVAL`.
2. Cấp quản lý duyệt bước 1 ⇒ `PENDING_HR_APPROVAL`.
3. HR kích hoạt (`POST /api/v1/users/{id}/activate`) ⇒ hồ sơ `ACTIVE` + cấp mã nhân viên.
4. `Service.activate` gọi `emitPasswordSetupRequired` ⇒ sinh token đặt mật khẩu và ghi sự kiện outbox `crm.iam.password_setup_required` **kèm `action_url`**.
5. Relay của IAM đẩy sự kiện lên Kafka. Trung tâm Thông báo (consumer group `apex-notify`, topic `crm.iam.password_setup_required`) đọc và tạo thông báo `PASSWORD_SETUP_REQUIRED` cho chính nhân sự đó, `payload.action_url = /<cổng>/setup-password?token=<secret>`.
6. Nhân sự bấm nút trong thông báo ⇒ mở trang `/crm/setup-password?token=…` ⇒ `POST /api/v1/auth/setup-password`.
7. Từ đó đăng nhập được bằng **Google hoặc** email + mật khẩu.

**Quy tắc bất biến:**

- **Hồ sơ đã có mật khẩu thì không phát lại thông báo.** Lý do: nhân sự đã có cách đăng nhậu bằng mật khẩu; gửi lặp chỉ gây nhiễu và mở nhiều link đặt mật khẩu đang có hiệu lực. Có test bảo vệ (`TestThongBaoDatMatKhau_KhongPhatKhiDaCoMatKhau`).
- **`action_url` có tiền tố cổng** (`/crm/...` hoặc `/admin/...`) vì mỗi cổng là một bundle riêng với `basepath` riêng. Cổng xác định bằng `domain.PortalFor(level, department_function)`.
- **Token đặt mật khẩu là secret.** Chỉ nằm trong payload sự kiện Kafka và trong thông báo của chính người nhận. **Không ghi vào log.**
- Token dùng **một lần**; dùng lại ⇒ 403.
- **IAM không ghi thẳng bảng thông báo của Notify** — ranh giới sở hữu dữ liệu (skill 03). Chỉ phát sự kiện.

**Mã nguồn:**

| File | Vai trò |
|---|---|
| `services/iam/internal/service/service.go` | `emitPasswordSetupRequired` — sinh token + ghi outbox |
| `services/iam/internal/service/events.go` | `TopicPasswordSetupRequired = "crm.iam.password_setup_required"` |
| `services/iam/internal/transport/httpapi/password.go` | `SetupPassword`, `validateSessionDays`, 2 handler session settings |
| `services/iam/internal/service/password.go` | `SessionSettingsActor`, `CapNhatSessionSettings` |
| `services/notify/internal/platform/kafka/consumer.go` | `TopicIAMEvents`, `EventPasswordSetupRequired`, đọc `action_url` |
| `services/notify/internal/domain/content.go` | `ResolveActionURL` — ưu tiên `action_url` từ sự kiện |
| `web/src/pages/shared/SetupPasswordPage.tsx` | Trang đặt mật khẩu (dùng chung 2 cổng) |

#### E. Route đăng ký phát triển (phiên 31)

`POST /api/v1/invitations/dev-accept` — bản tương đương `POST /api/v1/invitations/accept` nhưng **không cần Google ID token**.

**Lý do:** luồng đăng ký thật bắt buộc Google ID token có chữ ký hợp lệ. Máy dev không có Google OAuth client thật ⇒ **không kiểm chứng được** vòng đời "duyệt → thông báo đặt mật khẩu". Route này chạy **cùng use case thật** `SignupWithInvite` (kiểm tra link mời, trạng thái cây, tạo hồ sơ chờ duyệt) — không phải mock.

**Chỉ mở khi `IAM_DEV_LOGIN_ENABLED=true`**; tắt thì trả 404. Môi trường thật **phải** bảo đảm biến này không tồn tại.

#### E2. Trang đăng ký `/signup` (phiên 32)

**Lỗi phát hiện khi kiểm chứng trình duyệt thật:** link đăng ký chia sẻ trỏ tới `/signup?invite=<token>` nhưng **không có route `/signup`** ⇒ người được mời bấm link sẽ thấy "Not Found". Đường dẫn cũng thiếu tiền tố cổng (`/crm`, `/admin`) — hai cổng là hai bundle riêng.

**Đã sửa:**

| Hạng mục | Nội dung |
|---|---|
| Trang mới | `web/src/pages/shared/SignupPage.tsx` — dùng chung cho cả 2 cổng |
| API client | `signupWithInvite(idToken, inviteToken)` trong `web/src/features/auth/api.ts` → `POST /api/v1/invitations/accept` |
| Route CRM | `/crm/signup?invite=<token>` (`router.ts`) |
| Route Admin | `/admin/signup?invite=<token>` (`router.admin.ts`) |
| Đường dẫn chia sẻ | `registrationPath(token, portal)` → `/{portal}/signup?invite=<token>` |

**Nguyên tắc:** trang đăng ký **chỉ** có nút Google — không có ô email/mật khẩu (đúng yêu cầu "Đăng ký vẫn chỉ hiện đăng ký bằng google").

**Ngoài vòng bảo vệ token:** người được mời chưa có tài khoản ⇒ chắc chắn chưa đăng nhập được, nên route đăng ký phải nằm ngoài `beforeLoad` kiểm tra token (giống `/setup-password`).

**3 trạng thái của trang:**
1. Không có `invite` trong query ⇒ hiện "Link mời không hợp lệ" + link về trang đăng nhập.
2. Có `invite` ⇒ nút Google.
3. Đăng ký thành công ⇒ hiện "Đã ghi nhận hồ sơ đăng ký / đang chờ duyệt" (không đăng nhập được — hồ sơ còn chờ duyệt).

#### F. Đã kiểm chứng (phiên 31, HTTP thật)

- `scripts/verify-password-setup-notification.ps1` — **6/6 bước**: tạo link mời → đăng ký → duyệt 2 bước → **thông báo `PASSWORD_SETUP_REQUIRED` với `action_url` có token** → đặt mật khẩu → đăng nhập bằng email + mật khẩu.
- `scripts/verify-password-login.ps1` — **11/11 bước**: System Admin đổi hạn 360; cấp quản lý chỉ đổi được hạn nhân sự; `0` và `361` đều bị từ chối 400; xem toàn bộ danh sách + chi tiết nhân sự; sửa hồ sơ; đặt lại mật khẩu; đăng nhập email/mật khẩu; mật khẩu sai bị từ chối; đổi mật khẩu ⇒ **phiên cũ 401**.
- `services/iam/internal/transport/httpapi/password_notification_integration_test.go` — 2 test tích hợp (PostgreSQL thật): vòng đời đầy đủ + không phát lại thông báo khi đã có mật khẩu.
- Xác nhận qua Kafka: consumer group `apex-notify` đã đọc topic `crm.iam.password_setup_required` (`CURRENT-OFFSET 1`); bảng `user_notifications` có đúng 1 dòng `PASSWORD_SETUP_REQUIRED` với `action_url` đúng định dạng.

> **Sai lầm của script đã sửa (ghi nhớ):** `GET /api/v1/notifications` trả `{"items": [...]}`, **không** phải `{"notifications": [...]}`; và `action_url` nằm trong `payload` của thông báo, **không** ở top-level.

#### F2. Đã kiểm chứng lại (phiên 33) — HTTP + trình duyệt thật

**Script HTTP (chạy lại trên hệ thống đang bật):**

| Script | Kết quả |
|---|---|
| `scripts/verify-password-login.ps1` | ✅ **11/11 bước** |
| `scripts/verify-password-setup-notification.ps1` | ✅ **6/6 bước** |
| `scripts/verify-admin-login.ps1` | ✅ **4/4 bước** |
| `scripts/verify-admin-gateway.ps1` | ✅ **6/6 bước** |
| `scripts/seed-staff-passwords.ps1` | ✅ đặt mật khẩu cho 11 tài khoản qua API thật |
| `go test ./...` (iam / notify) | ✅ 8 + 3 package xanh |
| `npm test` (web) | ✅ **38/38** |
| `/healthz` × 4 | ✅ 200 (8080 / 8090 / 8081 / 8082) |

**Trình duyệt thật:**

| Trang | Kết quả |
|---|---|
| `/crm/login` | Google SSO + ô Email/Mật khẩu + Dev Login |
| `/admin/login` | Quản trị (2FA) + Google SSO + Nhân sự (email/mật khẩu) + Dev Login |
| `/admin/system-admin` | Đăng nhập 2FA thành công; **2 ô hạn phiên tách biệt** (nhân sự / quản trị), đều 1..360 ngày |
| `/admin/users` | **17 tài khoản**; bấm dòng mở panel hồ sơ chi tiết + 5 nút (sửa hồ sơ / đặt mật khẩu / chia sẻ link đăng ký / vô hiệu hóa / chuyển đơn vị) |
| `/crm/signup?invite=…` | **Chỉ nút Google**, không có ô email/mật khẩu |
| `/crm/setup-password?token=…` | 2 ô mật khẩu + nút Đặt mật khẩu |
| `/crm/login` → đăng nhập `sale1@apex.test` | ✅ thành công, vào thẳng `/crm/` ("Ngo Van Sale Mot · APX-000008 · L5 SALES") |

> **Sai lầm khi kiểm tra route SPA (ghi nhớ):** `Invoke-WebRequest` mặc định gửi `Accept: */*`. Plugin `dualEntryPlugin` (`web/vite.config.ts`) chỉ ghi đè URL khi yêu cầu **là trang HTML** ⇒ mọi route SPA trả **404 giả** nếu kiểm bằng `curl`/`Invoke-WebRequest` không có header. Phải gửi `Accept: text/html,application/xhtml+xml`. Hành vi của plugin là **đúng** (khớp Nginx production), không sửa.

#### G. Consumer Kafka tự phục hồi (phiên 32)

Lỗi nghiêm trọng chặn đúng yêu cầu số 4 (thông báo đặt mật khẩu tự động): consumer Kafka của Trung tâm Thông báo **chết vĩnh viễn** khi broker chậm, khiến thông báo không bao giờ tới.

**Triệu chứng:** sự kiện đã ghi vào `outbox_events` và đã publish lên Kafka, nhưng bảng `user_notifications` không có dòng tương ứng; giao diện không hiện bất kỳ lỗi nào.

**Nguyên nhân gốc:** `kgo.ErrGroupSession` bọc lỗi socket timeout bên trong. `laiLoiTamThoi` chỉ kiểm tra `kerr.IsRetriable` (mã lỗi protocol Kafka) — timeout socket **không** nằm trong danh sách đó ⇒ `Run` trả về lỗi ⇒ goroutine kết thúc ⇒ consumer chết, không ai đọc sự kiện nữa.

**Cách sửa (2 lớp):**

1. `services/notify/internal/platform/kafka/consumer.go` — `laiLoiTamThoi` giờ nhận diện thêm:
   - `kgo.ErrGroupSession` (không vào được nhóm consumer — mọi nguyên nhân đều tạm thời).
   - `os.ErrDeadlineExceeded` và `net.Error` có `Timeout() == true` (timeout tầng mạng).
2. `services/notify/cmd/server/main.go` — consumer chạy trong **vòng lặp giám sát**: tạo client → ping → chạy → nếu chết thì đóng, chờ 3 giây, dựng lại. Xử lý được cả lỗi không lường trước được (broker đổi cấu hình, client hỏng).

**Test hồi quy:** `TestKhôngVàoĐượcNhómConsumerĐượcCoiLàTạmThời` trong `services/notify/internal/platform/kafka/consumer_test.go`.

> **Bài học (ghi nhớ):** consumer Kafka phải có **hai** lớp bảo vệ: phân loại lỗi tạm thời *và* vòng lặp giám sát. Chỉ có một lớp thì một lỗi lạ đủ để khiến hệ thống im lặng vĩnh viễn mà không có dấu vết nào trên giao diện.

#### H. Đã kiểm chứng lại toàn hệ thống (phiên 32)

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Thông báo đặt mật khẩu E2E | `scripts/verify-password-setup-notification.ps1` | ✅ 6/6 bước (trước đây vướng bước 4) |
| Hạn phiên + personnel E2E | `scripts/verify-password-login.ps1` | ✅ 11/11 bước |
| Đăng nhập System Admin 2FA | `scripts/verify-admin-login.ps1` | ✅ 4/4 bước |
| Phân tách danh tính qua Gateway | `scripts/verify-admin-gateway.ps1` | ✅ 6/6 bước |
| E2E tổng thể | `scripts/verify-e2e.ps1` | ✅ xanh (route, refresh, logout, WebSocket) |
| Test Go | `go test ./...` × 4 service | ✅ tất cả xanh |
| Test web | `npm test` | ✅ 38/38 |

**Sửa thêm 2 script kiểm chứng bị vỡ** do giả định sai rằng tài khoản System Admin chưa bật 2FA. Khi 2FA đã xác nhận, server **không** trả lại bí mật (đúng nguyên tắc bảo mật) ⇒ script lấy mã TOTP hiện tại từ lệnh seed `admin-totp-code` (chỉ đọc, không đổi bí mật, không thu hồi phiên). `verify-admin-gateway.ps1` cũng được sửa cổng mặc định `8090` → `8080`.

### 2.2.6 Ma trận quyền chi tiết — bật/tắt theo toàn cây, nút tổ chức, tài khoản (phiên 34)

Yêu cầu người dùng (nguyên văn): *"kiểm tra trạng thái toàn hệ thống... hoàn thiện hệ thống, làm hoàn thiện giai đoạn đầu phải có đầy đủ các chức năng chi tiết, Admin có thể bật tắt mọi chức năng chi tiết toàn cây hay từng acc. ví dụ có thể tắt phần kinh doanh thì cả cấp đó hoặc cả cây hoặc những cấp được chọn hoặc những acc được chọn sẽ không thấy phần đó nữa, tương tự với mọi phần, chức năng khác của hệ thống"*

#### A. Ba tầng quyền

| Tầng | Nơi lưu | Phạm vi | Ai được ghi |
|---|---|---|---|
| **TREE** (toàn cây) | `org_node_capabilities` — nút gốc `t1` | Mọi tài khoản trong cây | Chỉ CEO (L1) hoặc HR |
| **NODE** (nút tổ chức) | `org_node_capabilities` — nút được chọn | Nút đó + toàn bộ nhánh con | Cấp quản lý trong nhánh |
| **USERS** (tài khoản) | `user_capabilities` | Đúng tài khoản đó | Cấp quản lý trong nhánh |

**Thứ tự ưu tiên (từ cụ thể nhất đến rộng nhất):**

```
TÀI KHOẢN  >  NÚT (gần nhất trên đường đi)  >  TOÀN CÂY  >  MẶC ĐỊNH THEO CẤP BẬC
```

Nhờ vậy "tắt phần kinh doanh cho cả cây" rồi "bật lại cho một nhánh con" hoạt động đúng như mong đợi.

#### B. Cơ chế khoá module (2 tầng bảo vệ)

Mỗi mã quyền module (ví dụ `module.sales`) là **một capability thật** trong danh mục ⇒ có thể ghi GRANT/DENY cho nó ở mọi phạm vi.

1. `ApplyModuleDefaults(caps)` — mở module theo quyền hành động đang có (quyền mới thêm vào module không cần sửa code).
2. `ApplyModuleGates(caps)` — **module đóng ⇒ mọi quyền hành động thuộc module đó bị tắt**, kể cả khi quyền hành động đang được cấp ở phạm vi khác.

10 module: `module.sales`, `module.pool`, `module.distribution`, `module.marketing`, `module.hr`, `module.org`, `module.sla`, `module.audit`, `module.notifications`, `module.policy`.

**Quyền dùng chung không thuộc module:** `status.read` — mọi người dùng đã xác thực đều cần đọc danh mục trạng thái để màn hình CRM hiển thị trạng thái lead. Tách riêng khỏi `sla.rule.configure` để tắt cấu hình SLA không làm mất màn hình CRM.

#### C. Bốn lớp chặn (multi-layer)

| Lớp | Nơi | Cơ chế | Kết quả |
|---|---|---|---|
| 1. Menu | `domain.NavigationFor(caps, portal)` | Lọc mục theo quyền | Mục **biến mất khỏi menu** |
| 2. Route guard | `web/src/shared/hooks/useCapabilityGuard.ts` | Ánh xạ path → capability, chuyển hướng `/unauthorized` | Vào thẳng URL cũng bị chặn |
| 3. Edge Gateway | `services/gateway-bff/internal/domain/routing.go` (`RequiredCapabilities`) | Đọc `gw:caps:<user_id>` trên Valkey, dự phòng bằng claim `caps` | **403 `KHONG_DU_QUYEN`** |
| 4. Service | `services/leads/internal/service/capability.go`, `services/notify/internal/service/capability.go` | Kiểm tra lại `Actor.Can(cap)` | 403 nếu gọi thẳng service, không qua Gateway |

**Nguồn quyền (theo thứ tự ưu tiên):**

1. Bản sao trên **Valkey** `gw:caps:<user_id>` — cập nhật tức thì khi Admin đổi quyền (`syncCapabilities`).
2. Claim **`caps`** trong access token do IAM phát hành — phương án dự phòng khi Valkey lỗi / bản ghi hết hạn.
3. Không có nguồn nào ⇒ Gateway **fail-open** (cho đi tiếp), vì chặn nhầm người dùng hợp lệ tệ hơn là bỏ qua kiểm tra; an toàn dữ liệu do lớp 4 đảm bảo.

#### D. API

| Method | Đường dẫn | Ý nghĩa |
|---|---|---|
| GET | `/api/v1/capabilities/catalog` | Danh mục quyền + module (frontend không tự chế danh sách) |
| GET | `/api/v1/capabilities/scope?scope=&org_node_ids=&user_ids=` | Trạng thái quyền **gán trực tiếp** ở phạm vi đang chọn (không tính kế thừa) |
| POST | `/api/v1/capabilities/scope` | Gán/thu quyền hàng loạt theo phạm vi (`scope`, `capability`, `effect`) |
| GET | `/api/v1/user-capabilities/{id}` | Quyền hiệu lực + nguồn quyết định của 1 tài khoản |
| PUT | `/api/v1/user-capabilities/{id}` | Bật/tắt/xoá 1 quyền cho 1 tài khoản |

`effect` rỗng = **xoá bản ghi** ⇒ đưa về trạng thái kế thừa (không phải ghi `effect = ''`, vì cột có ràng buộc `CHECK (effect IN ('GRANT','DENY'))`).

**Chặn tự khoá mình ra khỏi hệ thống:** không cho tự `DENY` `policy.manage` của chính mình.

#### E. Mã nguồn

| File | Vai trò |
|---|---|
| `services/iam/internal/domain/capability_module.go` | Danh mục 10 module + `ApplyModuleDefaults` + `ApplyModuleGates` |
| `services/iam/internal/domain/capability_resolve.go` | `ResolveEffectiveCapability` — phân quyền 3 tầng, `EffectiveCapability` |
| `services/iam/internal/domain/capability.go` | `CapabilityFor(level, dept)` — quyền mặc định theo cấp bậc |
| `services/iam/internal/service/user_capability.go` | `ApplyCapabilityScope`, `GetUserCapabilityView`, `SetUserCapability`, `resolveCapabilities`, `syncCapabilities` |
| `services/iam/internal/service/scope_capability.go` | `GetScopeCapabilityView` — đọc trạng thái gán trực tiếp theo phạm vi |
| `services/iam/internal/repository/user_capability.go` | SQL bảng `user_capabilities` |
| `services/iam/internal/repository/node_capability.go` | SQL bảng `org_node_capabilities` |
| `services/iam/internal/transport/httpapi/user_capability.go` | DTO + 4 handler |
| `services/iam/migrations/0013_user_capabilities.sql` | Bảng `user_capabilities` + `user_capability_audit` |
| `services/gateway-bff/internal/domain/routing.go` | `RequiredCapabilities` cho mọi route nghiệp vụ |
| `services/gateway-bff/internal/transport/httpapi/proxy.go` | `resolveCapabilities` + `route.RequireCapability(caps)` |
| `services/leads/internal/domain/capability.go` | `Actor.Can`, `Actor.ModuleEnabled`, `capabilityModuleMap` |
| `services/notify/internal/domain/actor.go` | `Actor.Can` + module thông báo |
| `web/src/pages/admin/CapabilityMatrixPage.tsx` | Trang quản lý ma trận quyền (chọn phạm vi → bật/tắt) |
| `web/src/shared/hooks/useCapabilityGuard.ts` | Route guard phía frontend |

#### F. Đã kiểm chứng (phiên 34, HTTP thật)

**Script:** `scripts/verify-capability-matrix.ps1` — **10/10 bước xanh**:

| Bước | Kiểm chứng | Kết quả |
|---|---|---|
| 1 | Tắt `module.marketing` ở nút `t1.m4` | Chỉ **1** tài khoản trong nhánh bị ảnh hưởng; Gateway trả **403** cho `/api/v1/marketing/campaigns`; `/api/v1/leads` vẫn **200** |
| 2 | Tắt `module.pool` cho **toàn cây** | **15** tài khoản bị ảnh hưởng; Gateway trả **403** cho `/api/v1/pool/quota` |
| 3 | Bật lại `module.pool` ở nút con | Nhánh con **200**, phần vị khác vẫn **403** (chứng minh thứ tự ưu tiên NODE > TREE) |
| 4 | Tắt `pool.claim` ở **tài khoản** | Chính tài khoản đó **403** |
| 5 | Xoá cấu hình ở tài khoản | Quay về kế thừa ⇒ **200** |
| 6 | Trở lại trạng thái ban đầu | Marketing **200**, kho số **200** |

**Kiểm chứng tầng service (không qua Gateway):** tắt `module.sales` ở nút `t1.d2.d3.d4` ⇒ gọi thẳng `http://127.0.0.1:8082/api/v1/leads` và `/api/v1/customers` ⇒ **403** (lớp 4 hoạt động).

**Test tự động:** `services/iam/internal/domain/capability_resolve_test.go` (phân quyền 3 tầng + khoá module), `services/gateway-bff/internal/domain/capability_test.go` (route + module gating), `npx tsc -b` web sạch.

#### G. Hai lỗi thật đã phát hiện và sửa khi kiểm chứng (phiên 34)

1. **Hướng toán tử `ltree` bị ngược** — `ListUsersByCapabilityScope` dùng `org_path @> $2::ltree`, tức lấy tài khoản nằm ở *trên* nhánh đã chọn (bao gồm chính CEO ở `t1`). Đúng phải là `$2::ltree @> org_path`. Hậu quả: tắt quyền ở một nút con cũng ảnh hưởng **người ở nút cha** — vi phạm nguyên tắc "phạm vi con không đụng phạm vi cha".
2. **Xoá cấu hình ở tầng NODE/TREE ghi `effect = ''`** — vi phạm ràng buộc `CHECK (effect IN ('GRANT','DENY'))`; đúng ra phải **xoá bản ghi** để quyền kế thừa. Đã thêm helper `setOrClearNodeCapability` dùng chung cho cả 2 tầng.

### 2.2.7 Ma trận quyền HR 4 mức — tách quyền vòng đời nhân sự (phiên 35)

Yêu cầu người dùng: theo `yeucau.md` §2.4.B.1 và §2.2, quyền nhân sự phải tách theo 4 mức chức năng, **không** gộp tất cả vào một quyền `hr.manage`.

#### A. Bốn quyền hành động (thuộc module `module.hr`)

| Quyền | Ý nghĩa | Ai có (mặc định theo cấp bậc) |
|---|---|---|
| `hr.manage` | Vòng đời: kích hoạt bước 2, cho nghỉ việc, điều chuyển | **HR** (cấp quản lý) + **CEO** (L1) |
| `hr.invite.create` | Tạo link mời nhân sự | Cấp quản lý **L1..L4** + HR |
| `hr.approve` | Duyệt hồ sơ **bước 1** | Cấp quản lý **L1..L4** + HR |
| `hr.personnel.manage` | Xem/sửa hồ sơ, đặt lại mật khẩu, danh sách nhân sự, tái tuyển dụng | Cấp quản lý **L1..L4** + HR |

**Nguồn sự thật:** `services/iam/internal/domain/capability.go` (`CapabilityFor`) + `services/iam/internal/domain/capability_module.go` (`CapabilityModuleHR.Capabilities`).

**CEO có `hr.manage` dù không thuộc bộ phận HR** — vì `yeucau.md` §2.4.B.1 quy định *"Quyền can thiệp: trong suốt quá trình chờ duyệt, các cấp trên trực tiếp trong cùng nhánh cây (Giám đốc khối, CEO) đều có thể xem và duyệt thay nếu Trưởng phòng vắng mặt"*.

#### B. Tầng service theo nhánh cây

| Thao tác | Điều kiện ở tầng service |
|---|---|
| `CreateInviteLink` | Nút đích phải **nằm trong nhánh** của người tạo (`IsAncestorPath`), cấp mời **thấp hơn** cấp người tạo |
| `ApproveStep1` | Hồ sơ phải trong nhánh quản lý; cấp gán **thấp hơn** cấp người duyệt |
| `ActivateByHR` / `Deactivate` / `Transfer` | `Actor.CanManageHRLifecycle()` = **HR hoặc CEO** |
| `Reactivate` | Rộng hơn: mọi cấp quản lý trong nhánh (CEO/HR xem toàn cây) |
| `PersonnelDetail` / `CapNhatHoSoNhanSu` | `canManagePersonnel`: CEO + HR xem toàn cây; cấp quản lý khác chỉ trong nhánh |

Helper mới: `domain.CanManageHRLifecycle(level, dept)` + `Actor.CanManageHRLifecycle()` trong `services/iam/internal/domain/actor.go`.

#### C. Định tuyến Gateway — khớp mẫu `{id}`

`Route.Matches(path)` mới trong `services/gateway-bff/internal/domain/route.go`: route có thẻ `{...}` được khớp theo **mẫu** (mỗi thẻ = đúng MỘT segment), route không có thẻ khớp theo tiền tố trên ranh giới segment. Không có cơ chế này thì `/api/v1/users/{id}/approve-step1` và `/api/v1/users/{id}/activate` không phân biệt được.

#### D. Frontend

- `web/src/entities/manifest/types.ts` — thêm `hrInviteCreate`, `hrApprove`, `hrPersonnelManage`.
- `web/src/entities/org/capability.ts` — nhãn + nhóm "Nhân sự".
- `web/src/shared/hooks/useCapabilityGuard.ts` — route `/users` yêu cầu `hr.personnel.manage`.
- `web/src/app/router.ts` — **thêm route `/users` cho cổng CRM** (dùng chung component `AccountManagementPage`).
- `web/src/pages/admin/AdminAccountManagementPage.tsx` — bọc component để **bật ô cấu hình hạn phiên** ở cổng Admin; cổng CRM không có ô này vì cấu hình ghi cho toàn cây.

#### E. Đã kiểm chứng (phiên 35, HTTP thật)

Script mới `scripts/verify-hr-capability.ps1` — **7/7 bước xanh**:

| Bước | Kiểm chứng | Kết quả |
|---|---|---|
| 1 | Ma trận quyền theo cấp bậc (CEO L1 / GD L2 / TP L3 / HR L3 / NV L6) | 4 quyền đúng cấu hình; NV L6 **không có** quyền HR nào; `module.hr` đóng theo |
| 2 | Nhân viên L6 gọi API nhân sự | **403** ở tầng edge; Trưởng phòng L3 **200** |
| 3 | Trưởng phòng L3 tạo link mời **qua cổng CRM** | **200** (trước đây bị 403 vì route giới hạn cổng Admin); NV L6 **403** |
| 4 | Duyệt bước 1 | NV L6 **403**; Trưởng phòng L3 **200** trong nhánh của mình |
| 5 | Bước 2 / nghỉ việc / tái tuyển dụng | TP L3 **403** (thiếu `hr.manage`); HR L3 **200**; CEO kích hoạt lại hồ sơ đã ACTIVE → **409**; tái tuyển dụng: TP L3 **200** |
| 6 | Xem/sửa hồ sơ giới hạn theo nhánh | TP L3 xem hồ sơ ngoài nhánh **403**, trong nhánh **200**; sửa hồ sơ **200**; đặt lại mật khẩu **200** |
| 7 | Cấp quản lý đổi hạn phiên toàn hệ thống | **403** (giữ nguyên ranh giới cổng) |

**Kiểm chứng trình duyệt thật:** đăng nhập `truong.phong@apex.test` ở cổng CRM → `/crm/users` hiện danh sách 16 tài khoản (giới hạn theo nhánh) + nút "Tạo link đăng ký", menu có mục "Quản lý Tài khoản". Đăng nhập `ceo@apex.test` ở cổng Admin → `/admin/users` hiện **thêm** phần "Thời gian lưu trữ đăng nhập". Đăng nhập `sale2@apex.test` (L6) → vào thẳng `/crm/users` bị chuyển `/crm/unauthorized`, menu **không** có "Quản lý Tài khoản".

**Test tự động:** `go test ./...` xanh cho IAM + Gateway; web `tsc --noEmit` sạch + `npm test` **38/38**; `gofmt -l` sạch.

### 2.3 `services/leads` — Lead Core**Vai trò:** CRUD data, nhập Excel/CSV, nguồn data, trạng thái động, luật SLA, kho số, chuyển đổi khách hàng, webhook nạp lead, outbox audit tầng 2.

**Migration:** `0001_init_leads`, `0002_import_webhook`, `0003_lead_source`, `0004_pool`, `0005_pool_converted_customer`, `0006_status_dong`, `0007_sla_rules`, `0008_lead_owner_nullable_sla_constraint`, `0009_customer`, `0010_outbox_audit_events`, `0011_customer_owner_path`, `0012_marketing`, `0013_orphan_hold`, `0014_lead_holds`.

**Endpoint:** `/api/v1/leads` (CRUD, `import`, `sources`), `/api/v1/lead-sources`, `/api/v1/customers`, `/api/v1/statuses`, `/api/v1/sla-rules`, `/api/v1/leads/{id}/status`, `/transfer`, `/ownership-history`, `/activities`, `/convert`, `/api/v1/audit-logs`, `/api/v1/distribution/policies`, `/api/v1/distribution/config`, `/api/v1/marketing/{campaigns,ad-spend,commissions,funnel}`, `/api/v1/webhooks/leads/{token}`, `/api/v1/orphan-holds`, `/api/v1/holds`.

**Biến môi trường:** `LEADS_DATABASE_URL`, `LEADS_HTTP_ADDR`, `LEADS_JWT_SECRET`, `LEADS_KAFKA_BROKERS`, `LEADS_PHONE_ENC_KEY`, `LEADS_PHONE_HMAC_KEY`, `LEADS_PHONE_MASK`, `LEADS_PHONE_MASK_PREFIX`, `LEADS_PHONE_MASK_SUFFIX`, `CLICKHOUSE_AUDIT_WRITER_USER` (bắt buộc — dùng để bật engine ghi nhật ký kiểm toán).

### 2.3.1 ORPHAN_HOLD — data treo khi nhân sự nghỉ việc (phiên 27)

Khi một nhân sự nghỉ việc, các lead mà họ đang sở hữu **không được xoá và cũng không được tự động giao cho người khác** — chúng rơi vào trạng thái treo để quản lý bàn giao. Đây là yêu cầu bảo vệ dữ liệu của hệ thống.

**Cơ chế:**

1. IAM phát sự kiện Kafka `crm.iam.user_deactivated` kèm `user_id`, `tree_id`, `org_path`, `org_node_id`, `token_version`.
2. Consumer Kafka của service Lead (`services/leads/internal/platform/kafka/consumer.go`, group `apex-leads-orphan`) đọc sự kiện và đánh dấu các lead của người đó là treo.
3. Lead bị đánh dấu treo **không đi vào kho số** (không bị phân bổ lại cho người khác) và **không hiện** cho nhân sự khác trong nhánh.

**Mã nguồn:**

| File | Vai trò |
|---|---|
| `services/leads/migrations/0013_orphan_hold.sql` | Cột `is_orphan_hold`, `orphan_hold_user_id`, `orphan_hold_at` trên bảng `leads` |
| `services/leads/internal/domain/orphan.go` | Kiểu `domain.OrphanHold`, trạng thái `PENDING` / `TRANSFERRED` |
| `services/leads/internal/repository/orphan.go` | Truy vấn đánh dấu treo, liệt kê, chuyển giao |
| `services/leads/internal/service/orphan.go` | Nghiệp vụ treo / bàn giao / chuyển về kho |
| `services/leads/internal/transport/httpapi/orphan.go` | Handler HTTP |
| `services/leads/internal/platform/kafka/consumer.go` | Consumer `crm.iam.user_deactivated` |

**Endpoint:**

| Method | Đường dẫn | Ý nghĩa |
|---|---|---|
| GET | `/api/v1/orphan-holds` | Danh sách data treo trong phạm vi người gọi |
| POST | `/api/v1/orphan-holds/{id}/transfer` | Bàn giao cho người nhận khác |
| POST | `/api/v1/orphan-holds/{id}/to-pool` | Đưa về kho số để phân bổ lại |

**Quy tắc phân quyền:** nhân sự thường **không** được xem data treo của người khác (trả 403); chỉ quản lý mới liệt kê được toàn bộ.

> **Lưu ý vận hành (phiên 27):** consumer **bỏ qua** sự kiện không giải mã được và vẫn commit offset — nên một sự kiện cũ thiếu trường (ví dụ `tree_id` trước khi thêm vào payload) **không chặn partition**, nhưng lead tương ứng cũng sẽ **không** được đánh dấu treo. Sự kiện cũ trong topic `crm.iam.user_deactivated` (trước 30/11/2026) thiếu `tree_id` và đã bị bỏ qua. Payload hiện tại của IAM **có** `tree_id` (xem `services/iam/internal/service/service.go` — `s.emit(ctx, tx, TopicUserDeactivated, …)`).

### 2.3.2 Hộp thư chia thủ công (phiên 27, sửa ở phiên 39)

Khi **một cấp trong cây không bật tự động chia**, lead **dừng lại đúng cấp đó** trong một hộp thư chờ để quản lý bàn giao tay cho cấp dưới hoặc nhân viên.

**Hai lớp khác nhau, không trộn lẫn:**

| | ORPHAN_HOLD (mục 2.3.1) | Hộp thư chia thủ công (mục này) |
|---|---|---|
| **Lý do** | Nhân sự nghỉ việc | Cấp đó **không bật tự động chia** (`routing_mode = MANUAL`) |
| **Bảng** | Cột trên `leads` | Bảng `lead_holds` (migration `0014`) |
| **Ai sinh** | Consumer Kafka từ IAM | Engine phân bổ Rust (`crates/apex-routing-rs/src/phan_bo.rs`) |
| **Trạng thái lead** | `is_orphan_hold = TRUE` | `PENDING_MANUAL_DISTRIBUTION` |

**Mã nguồn:**

| File | Vai trò |
|---|---|
| `services/leads/migrations/0014_lead_holds.sql` | Bảng `lead_holds` + chỉ mục truy vấn hộp thư |
| `services/leads/internal/domain/hold.go` | Kiểu `domain.LeadHold`, trạng thái `PENDING` / `ASSIGNED` |
| `services/leads/internal/repository/hold.go` | Truy vấn SQL hộp thư |
| `services/leads/internal/service/hold.go` | Nghiệp vụ liệt kê / giao |
| `services/leads/internal/transport/httpapi/hold.go` | Handler HTTP |
| `crates/apex-routing-rs/src/phan_bo.rs` | `KetThucDongChay::DungLai`, `cho_lead_vao_hop_thu` — engine Rust ghi vào `lead_holds` |
| `crates/apex-routing-rs/src/routing.rs` | `policy_at_node`, `policy_for_cascade`, `entry_point` — tra cứu chính sách theo từng cấp |
| `crates/apex-domain-rs/src/routing.rs` | Hàm thuần `cascade` + `Buoc` / `KetThucDongChay` |
| `web/src/pages/crm/HoldQueuePage.tsx` | Màn hình hộp thư chờ chia (chọn data → chọn cấp dưới/nhân viên → gửi) |
| `web/src/entities/leads/holds.ts` | Kiểu dữ liệu + hook gọi API hộp thư |

**Endpoint:**

| Method | Đường dẫn | Ý nghĩa |
|---|---|---|
| GET | `/api/v1/holds` | Liệt kê hộp thư theo phạm vi cây |
| POST | `/api/v1/holds/assign` | Giao lead trong hộp thư cho một người nhận (cấp dưới hoặc nhân viên) |

**Quy tắc bất biến (có test bảo vệ):**

- *Một lead chỉ nằm trong hộp thư **một lần**.* Ghi lại lần hai trả về thành công nhưng không tạo bản ghi trùng (`ON CONFLICT (lead_id) DO NOTHING` ở Rust, kiểm tra `status = 'PENDING'` ở SQL).
- *Giao trùng bị từ chối.* Lần giao thứ hai cho cùng một lead trả lỗi, không chấp nhận "giao đè".
- *Quản lý khác nhánh không thấy hộp thư.* Phạm vi lọc theo `holder_org_path` (đường dẫn `ltree`).
- *Người nhận thông báo là quản lý của nút giữ hộp thư*, **không phải người tạo lead* (`yeucau.md` §8.3 loại 4A).

**Ghi chú vận hành (phiên 27):** `0014_lead_holds.sql` dùng `CREATE TABLE IF NOT EXISTS` và `CREATE INDEX IF NOT EXISTS` để migration không chết khi chạy lại trên database đã có bảng.

### 2.3.3 Dòng chảy phân bổ nhiều tầng (phiên 39)

> `yeucau.md` §3.2.A: lead mới gắn vào một cây, rồi đi xuống từng cấp. Ở cấp nào bật tự động chia thì lead **tự động đẩy xuống**, ở cấp nào không bật thì lead **giữ lại** và có thông báo cho quản lý cấp đó.

**Thuật toán cascade** (`crates/apex-domain-rs/src/routing.rs`, hàm thuần `cascade`):

```
điểm vào = nút CAO NHẤT trên đường dẫn tới nút người tạo có chính sách
vòng lặp tại nút hiện tại:
  chính sách = policy_for_cascade(nút hiện tại)     ← ưu tiên chính sách gắn ĐÚNG tại nút,
                                                        không có thì kế thừa từ tổ tiên gần nhất
  nếu chính sách là MANUAL:
      → DungLai { nút hiện tại }        (giữ ở hộp thư, thông báo quản lý nút đó)
  nếu không có chính sách:
      → Het { nút hiện tại }             (dừng, không đi được đâu)
  nếu tự động (AUTO_ROUND_ROBIN / AUTO_WEIGHTED / DIRECT_PASSTHROUGH):
      đích = SWRR chọn trong các nút cấp `target_level` thuộc cây con của nút hiện tại
      nếu không còn nút con ở cấp kế tiếp:
          → Het { đích }                  (giao cho quản lý trực tiếp của nút đích)
      nếu đi tiếp được:
          → DayXuong { từ, đến, cấp nhận }  rồi nút hiện tại = đích, lặp lại
```

**Quy tắc phân biệt chính sách (quan trọng):**

- *Tra cứu chính sách theo **nút hiện tại**, không theo nút gốc.* Hàm cũ `effective_policy` chọn chính sách **sâu nhất** trên đường đi — chỉ đúng cho **tính quyền cấu hình**, nhưng với cascade thì chính sách L3 sẽ "nuốt" chính sách L2 và L2 không bao giờ được áp dụng. Vì vậy cascade dùng `policy_at_node` / `policy_for_cascade`.
- *Điểm vào là nút cao nhất có chính sách, không phải nút của người tạo.* Nhân viên sâu trong cây tạo lead thì dòng chảy vẫn đi qua chính sách ở gốc — đúng dòng chảy `yeucau.md` §3.2.A.
- *Khóa cấp trên giữ vai trò riêng.* `check_locked_by_ancestor` quyết định cấp nào **không được cấu hình**, không quyết định dòng chảy.

**Ba sự kiện Kafka, một cho mỗi mốc của dòng chảy** (topic `crm.leads.lifecycle`):

| Sự kiện | Phát khi | Người nhận | Mã thông báo |
|---|---|---|---|
| `crm.leads.hold_enqueued` | lead dừng ở cấp MANUAL | quản lý nút giữ hộp thư | `MANUAL_DATA_ARRIVED` (4A) |
| `crm.leads.cascade_step` | mỗi bước tự động đẩy xuống | quản lý nút **vừa đẩy** data đi | `AUTO_DATA_DISTRIBUTED` (4B) |
| `crm.leads.distributed` | giao cho người nhận cuối | **người nhận cuối** | `LEAD_ASSIGNED_TO_ME` (4C) |

> **Lưu ý (phiên 39).** Trước phiên 39, `crm.leads.distributed` được map sang `AUTO_DATA_DISTRIBUTED` — sai, vì mã 4B dành cho cấp quản lý còn 4C mới dành cho người nhận. Đã tách: thêm `crm.leads.cascade_step` cho 4B, đổi `distributed` sang 4C.

**Tầng L6 là "người nhận", không phải "nút đích".** `org_nodes` chỉ chứa L1..L5; nhân viên L6 là **user** thuộc một nút. Nên nút đích ở cấp nhóm (L5) được giao cho **quản lý trực tiếp** của nhóm.

### 2.3.4 Kết thúc dòng chảy ở nhân sự cấp 6 (phiên 44)

> Yêu cầu PO: *"hiện tại các data được phân bạn phải biết nó kết thúc ở đâu ... khi đến cấp dưới là sale thì k được hiện bạn cần chia data mà phải bạn vừa nhận được 1 data mới và sale có thể xem, đổi trạng thái,.... với data đó chi tiết như trong yêu cầu"*.

**Vấn đề.** Trước phiên 44, dòng chảy cascade chỉ biết **nút cây tổ chức** (L1..L5). Ở cấp sâu nhất, lead dừng ở nút nhóm và được giao cho **quản lý trực tiếp** của nhóm — không ai biết chính xác data nằm ở tay **sale** nào, và sale không nhận được thông báo "bạn vừa nhận được 1 data mới".

**Giải pháp — thêm một kết thúc mới ở tầng người dùng.**

| Khái niệm | Vị trí | Ý nghĩa |
|---|---|---|
| `StaffMember { user_id, org_node_id, org_path, weight }` | `crates/apex-domain-rs/src/routing.rs` | Một nhân sự cấp 6 (`users.level = 6`) đang hoạt động, thuộc một nút nhóm |
| `KetThucDongChay::GiaoNhanSu { node_id, cap, user_id }` | cùng file | Kết thúc mới: lead dừng ở **người** |
| `KetQuaPhanBo::DaGiaoChoNhanSu` | `crates/apex-routing-rs/src/phan_bo.rs` | Kết quả phân bổ: gán `owner_user_id = staff_user_id`, giữ `owner_org_node_id` là nút nhóm |

**Ba điều kiện phải đồng thời đúng** mới giao cho nhân sự:

1. Dòng chảy dừng ở một **nút** (không phải hộp thư thủ công — `MANUAL` vẫn giữ ở quản lý cấp đó).
2. Nút đó **có nhân sự cấp 6 đang hoạt động** (không bị khóa).
3. Chính sách hiệu lực tại nút đó có `allow_subordinate_auto_mode = TRUE` **và** `target_level = 6`.

**Vòng tròn xoay (SWRR) của nhân sự dùng khoá Valkey riêng** `apex:dist:swrr:staff:{tree}:{node}:{source}` — tách khỏi vòng tròn xoay của node, tránh hai vòng tròn cùng nhau nhiều lần và tránh phá vỡ phân bổ theo cấp.

**Sự kiện thông báo.** Khi giao cho nhân sự, engine phát `crm.leads.distributed` với `recipient_user_id = staff_user_id` ⇒ `services/notify` map sang mã `LEAD_ASSIGNED_TO_ME` ("bạn vừa nhận được 1 data mới"), giao tức thời và bật âm thanh.

**Ghi chú chăm sóc của nhân viên** (`services/leads`): `POST /api/v1/leads/{id}/notes` ghi **append-only** vào `lead_activities` với `action = "GHI_CHU"`, tối đa 2000 ký tự, có **BOLA guard** — nhân viên cấp 6 chỉ ghi được lên lead có `owner_user_id` là chính mình (lead của người khác trả 404).

> **Lưu ý (phiên 44).** `DiemBatDau { path, node_id }` được thêm vào `apex-domain-rs/src/routing.rs` để gom tham số cho `cascade_with_staff` (clippy giới hạn 7 tham số).
> **Lưu ý (phiên 44, xác nhận 03/12).** Các bộ test Rust và Go dùng **chung** DB
> kiểm thử (`apexcrm_leads_test`, `apexcrm_routing_test`) và **chung** Valkey
> (`127.0.0.1:56379`) cho bộ đếm SWRR. Nếu chạy song song, chúng ghi đè lẫn
> nhau ⇒ 3 test `apex-routing-rs` fail (`so_buoc` lệch 1 vs 3), 3 test
> `kafka_consumer` fail, 8 test `services/leads` fail với 404 `KHONG_TIM_THAY`.
> **Quy tắc: chạy từng bộ tuần tự** (Rust trước, Go sau), không chạy song song.
### 2.4 `services/notify` — Realtime & Notify

**Vai trò:** trung tâm thông báo, chính sách thông báo, thông báo hàng loạt, WebSocket hub tại `/api/v1/ws/notify`.

**Migration:** `0001_notification`.

**Endpoint:** `/api/v1/notifications` (danh sách, `unread-count`, `broadcasts`, `policies`, `{id}`, `{id}/read`, `{id}/pin`), `/api/v1/ws/notify`.

**Kênh WebSocket `/api/v1/ws/notify` — quy tắc xác thực:**

- Token truyền qua header **`Sec-WebSocket-Protocol`**, KHÔNG qua query string và KHÔNG qua header `Authorization`.

  Lý do không dùng query string: RFC 6455 không cho trình duyệt gửi header tùy biện trong yêu cầu WebSocket, nên `Authorization` không dùng được. Trước đây dùng `?token=<access_token>` thì **Nginx ghi nguyên dòng request vào `error_log`** mỗi khi upstream lỗi (502/503 lúc restart), làm rò rỉ access token ra ngoài — `access_log off` không chặn được vì `error_log` ghi `$request`.

  Header `Sec-WebSocket-Protocol` không nằm trong dòng request nên Nginx không ghi nó vào log. RFC 6455 §4.1 cho phép client gửi danh sách subprotocol; server phải trả lại đúng một subprotocol đã được đề nghị.

- Route này **không** bọc middleware `auth()` ở `services/notify/internal/transport/httpapi/router.go`. Handler `h.WebSocket` tự đọc token từ header subprotocol và tự xác minh.
- Gateway có cờ `Route.TokenInSubprotocol` (`services/gateway-bff/internal/domain/route.go`) để đọc token từ header subprotocol thay vì header `Authorization`.
- Notify phải **echo lại** subprotocol trong phản hồi 101: `wshub.Hub.ServeHTTP` nhận tham số `subprotocol` và đặt `Sec-WebSocket-Protocol` vào response header. Thiếu bước này thì trình duyệt từ chối kết nối (đã kiểm chứng trên trình duyệt thật).
- `statusRecorder` ở `services/notify/internal/transport/httpapi/middleware.go` phải hiện thực `http.Hijacker`, nếu không WebSocket upgrade sẽ trả 500.
- **Không** ghi access token vào log: Nginx có `access_log off` cho block WebSocket; Gateway và Notify chỉ ghi path đã chuẩn hoá.

**Client WebSocket ở frontend — quy tắc:**

- Client nằm ở `web/src/shared/api/ws-client.ts` (`NotifySocket`), hook React ở `web/src/shared/hooks/useNotifySocket.ts`.
- Client **phải** truyền token qua subprotocol: `new WebSocket(url, [token])`. Token **không** được đưa vào URL.

  ```typescript
  const socket = new WebSocket(notifySocketUrl(), [token]);
  ```

  Đưa token vào query string sẽ bị Gateway trả 401 (route đọc token từ header), đưa vào header `Authorization` cũng bị 401 (trình duyệt không gửi header tùy biện).
- Client **không** dùng polling. Kênh WebSocket là ngôn ngữ duy nhất cho sự kiện thời gian thực; badge được backend đẩy qua `Hub.PushUnreadCount`.
- **Không đóng socket khi nó đang `CONNECTING`.** Xem mục 5.5 (phiên 30). Đây là nguyên nhân dòng cảnh báo "WebSocket is closed before the connection is established".
- **Client WebSocket chỉ dùng token nghiệp vụ.** Token System Admin không mở được kênh này (Gateway trả 401). Xem mục 5.4 (phiên 30).
- `service.PushSender` phải có `PushUnreadCount`. `Service.refreshBadge` chạy sau mỗi thao tác làm đổi số thông báo chưa đọc (có thông báo mới, đánh dấu đã đọc, ghim, xóa) và gọi `PushUnreadCount` **sau** khi đọc PostgreSQL — nếu kiểm tra `s.badge == nil` ở đầu hàm, khi cache Valkey lỗi thì badge cũng không được đẩy.
- Chuông trên thanh trên là `Link` tới `/notifications`, kèm badge số đếm chưa đọc (giới hạn `99+`).

**Lệnh kiểm chứng kênh WebSocket** (raw TCP socket, in toàn bộ header phản hồi 101):

```powershell
.run/wscheck.ps1 -Url "ws://127.0.0.1:8080/api/v1/ws/notify" -Token <access_token>
.run/wscheck.ps1 -Url "ws://127.0.0.1:8080/api/v1/ws/notify"                 # phải 401
.run/wscheck.ps1 -Url "ws://127.0.0.1:8080/api/v1/ws/notify?token=<token>"   # phải 401
.run/wsdump.ps1 -Url "ws://127.0.0.1:8080/api/v1/ws/notify" -Token <token>  # xem header 101
```

> `scripts/verify-e2e.ps1` cung cấp sẵn 4 trường hợp này trong mục "5. KÊNH WEBSOCKET THỜI GIAN THỰC".

**Biến môi trường:** `NOTIFY_DATABASE_URL`, `NOTIFY_HTTP_ADDR`, `NOTIFY_JWT_SECRET`, `NOTIFY_KAFKA_BROKERS`, `NOTIFY_VALKEY_ADDR`, `NOTIFY_VALKEY_PASSWORD`, `NOTIFY_VALKEY_DB`.

### 2.4.1 Consumer Kafka phải tự phục hồi khi broker lỗi

**Quy tắc bắt buộc:** consumer **không** được chết khi gặp lỗi tạm thời của broker.

**Lý do.** Broker Kafka có thể khởi động lại (hoặc đổi vị trí coordinator) khi hệ thống đang chạy. Lúc đó broker trả về lỗi tạm thời như `NOT_COORDINATOR` (16), `COORDINATOR_NOT_AVAILABLE` (15), `UNKNOWN_MEMBER_ID` (25), `REBALANCE_IN_PROGRESS` (27). Nếu coi lỗi đó là lỗi chết được thì consumer nằm im cho tới khi tiến trình được khởi động lại, và mọi sự kiện phát sinh trong lúc đó nằm im trong topic chờ được đọc. Hệ quả: thông báo không được tạo, badge không tăng, SLA không hẹn giờ, lead không được phân bổ — mà không có lỗi nào hiện ra ngoài ngoài log.

**Cách triển khai (đã xong):**

| Tầng | Hình thức | Tập tin |
|---|---|---|
| Notify (Go, `franz-go`) | `laiLoiTamThoi(err)` phân loại lỗi tạm thời, `Run` chờ 3 giây rồi thử lại | `services/notify/internal/platform/kafka/consumer.go` |
| Distribution (Rust, `samsa`) | `chay_vo_lap` vòng lặp `chay_mot_lan`, `lai_loi_tam_thoi` phân loại lỗi tạm thời | `crates/apex-routing-rs/src/consumer.rs` |
| SLA (Rust, `samsa`) | Như trên | `crates/apex-sla-rs/src/consumer.rs` |

**Ranh giới phân loại (Go):**

- `kerr.IsRetriable(err)` — lỗi broker yêu cầu client thử lại ngay.
- Mã lỗi nhóm mà `franz-go` **không** đánh dấu retriable nhưng nghĩa là "vào lại nhóm": `22` (`ILLEGAL_GENERATION`), `25` (`UNKNOWN_MEMBER_ID`), `27` (`REBALANCE_IN_PROGRESS`).
- `*kgo.ErrFirstReadEOF` — broker đóng kết nối ngay sau khi mở, trước cả bước thương lượng API version. `franz-go` mặc định **không** thử lại lỗi này (vì thường do cấu hình TLS/SASL sai). Trong hệ thống này broker dùng PLAINTEXT và không SASL, nên nguyên nhân duy nhất là broker restart ⇒ phải tự thử lại.
- `io.EOF`, `io.ErrUnexpectedEOF`, `net.ErrClosed` — kết nối bị đóng giữa chừng.

**Ranh giới phân loại (Rust, `samsa`):**

- Mã lỗi `KafkaCode` tuyệt đối: `NotCoordinatorForGroup`, `GroupCoordinatorNotAvailable`, `GroupLoadInProgress`, `UnknownMemberId`, `IllegalGeneration`, `RebalanceInProgress`, `RequestTimedOut`, `BrokerNotAvailable`, `NetworkException`, `LeaderNotAvailable`, `NotLeaderForPartition`, `UnknownTopicOrPartition`.
- `samsa::prelude::Error::IoError` và `MissingData` — mất kết nối giữa chừng, thường là lúc broker restart.
- `samsa::prelude::Error::AssignmentStrategyNotSupported` — **không phải** lỗi cấu hình sai. `samsa` 0.1.8 **bỏ qua `error_code`** của phản hồi `JoinGroup` (dòng comment trong `samsa-0.1.8/src/consumer_group.rs`), nên khi broker trả lỗi tạm thời thì `protocol_name` rỗng và `assignor::assign` trả lỗi này. Nó là triệu chứng của một lỗi JoinGroup tạm thời đã bị nuốt mất ⇒ phải coi là lỗi tạm thời.
- `NoConnectionForBroker`, `MetadataNeedsSync` — trạng thái tạm thời của metadata.

**Lỗi KHÔNG được coi là tạm thời:** `OFFSET_OUT_OF_RANGE` (mã 1) — lỗi dữ liệu, chờ thêm cũng không giải quyết được. Nếu coi cả lỗi là tạm thời thì consumer quay vòng vô hạn với một lỗi cấu hình sai mà không bao giờ tự hết.

**Đã kiểm chứng:** restart container `apexcrm-fintech-dev-kafka-1` ⇒ cả 3 consumer group vẫn tồn tại, không có lỗi trong log, và tạo lead mới vẫn được xử lý (unread-count 60 → 61).

### 2.5 Chay he thong bang tien trinh native

**Viet tai sao.** Docker daemon tren may dev treo nen build image cho app khong
xong. Thay vi vay, chi ha tang du lieu (PostgreSQL, Valkey, Kafka, ClickHouse) chay
trong Compose; con ung dung chay truc tiep tren host.

**Kich ban dung:** `scripts/run-native.ps1`

| Lenh | Tac dung |
|---|---|
| `scripts/run-native.ps1` | Build va khoi dong toan bo he thong |
| `scripts/run-native.ps1 -Stop` | Dung toan bo dich vu |
| `scripts/seed-demo.ps1` | Nap du lieu demo qua API that |
| `scripts/seed-staff-passwords.ps1` | Dat mat khau cho tai khoan mau qua API that (de thu ngay dang nhap email/mat khau) |
| `scripts/verify-e2e.ps1` | Kiem chung end-to-end moi endpoint |

**Cong chay:**

| Tien trinh | Dia chi |
|---|---|
| Gateway BFF | `http://127.0.0.1:8080` |
| IAM | `http://127.0.0.1:8081` |
| Leads | `http://127.0.0.1:8082` |
| Notify | `http://127.0.0.1:8083` |
| gRPC Pool | `127.0.0.1:9090` |
| Web CRM | `http://127.0.0.1:5173/` |
| Web Admin | `http://127.0.0.1:5173/admin/` |

**Bien moi truong quan trong:** `CLICKHOUSE_AUDIT_WRITER_USER=apex_audit_writer` —
khong co bien nay thi Leads khong khoi dong duoc (khong tao duoc engine ghi nhat ky).

**Buoc bat buoc khi chay lai: don nhom consumer Kafka.**

`scripts/run-native.ps1` goi `Clear-KafkaConsumerGroups` de xoa cac nhom
`apex-distribution`, `apex-sla`, `apex-notify` truoc khi khoi dong lai cong.

Ly do: client Kafka cua crate Rust (`samsa` 0.1.8) **khong kiem tra
`error_code`** cua `JoinGroup` va `SyncGroup`. Khi mot process bi dung giua
chung, thanh vien cu con tren broker chua het session timeout; lan chay sau ghep
them thanh vien moi va broker rebalance lien tuc. Thanh vien moi khong bao gio
duoc chon lam leader, nen no khong nhan duoc danh sach phan bo phan vung, va
client vong lap join khong duong. Symptom: `AssignmentStrategyNotSupported("")`
va consumer khong theo kip topic.

Xoa group chi xoa metadata cua consumer — khong xoa du lieu trong topic va khong
xoa offset da commit.

> **Lưu ý (phiên 23).** Sau khi sửa consumer tự phục hồi (mục 2.4.1), bước xoá
> group này **không còn bắt buộc** để tránh lỗi — nhưng vẫn nên giữ lại vì nó
> làm lần chạy mới bắt đầu từ trạng thái sạch, tránh phân bổ trùng lead cũ.
> Lỗi `AssignmentStrategyNotSupported("")` giờ đã được phân loại là lỗi tạm
> thời ở cả hai crate Rust, nên consumer tự vào lại nhóm thay vì chết.

**Chay lai he thong:**

```powershell
scripts/run-native.ps1          # build + khoi dong day du
scripts/run-native.ps1 -Stop    # dung toan bo
```

**Trang thái phiên 42 (2026-12-02):** đang chạy. 4 service Go + 4 crate Rust + Vite,
health 200/200/200/200, web CRM và web Admin 200, dev login trả token
(`expires_in: 900`), engine `apex-distribution` đang consume `crm.leads.lifecycle`.

> **Lưu ý (phiên 43): tiến trình có thể bị dừng khi máy không hoạt động.**
> Khi bắt đầu phiên 43, cả **8 tiến trình service đã bị dừng** (khoảng 1,5 giờ
> không ai chạy) trong khi hạ tầng Docker vẫn còn 9 container `healthy`. Triệu
> chứng: `Invoke-WebRequest http://127.0.0.1:8080/health` báo *"Unable to connect
> to the remote server"* nhưng `docker ps` vẫn ra đủ container.
> ⇒ **Trước khi test, luôn kiểm tra tiến trình** (`Get-Process -Name iam,
> gateway-bff, leads, notify, apex-*`) và chạy lại `scripts/run-native.ps1` nếu
> đã chết. Trình duyệt sẽ báo `chrome-error://chromewebdata/` khi Vite đã tắt.

> **Bắt buộc: build lại release Rust trước khi chạy.**
> `scripts/run-native.ps1` **không** build crate Rust — nó chỉ chạy sẵn
> `crates/target/release/*.exe`. Nếu vừa sửa crate Rust mà không build lại
> release, hệ thống sẽ chạy **code cũ** và mọi kiểm chứng đều sai.
> Lệnh: `cd crates; cargo build --release --workspace` (~2 phút).

> **Trạng thái dữ liệu phân bổ (phiên 42):** bảng `distribution_policies` trong
> `apexcrm_iam` đang **rỗng (0 dòng)** — đã xác nhận bằng SQL trực tiếp và
> `GET /api/v1/distribution/policies` (trả `{"data":[]}`). Theo dòng chảy đa tầng
> (mục 2.3.3), lead mới sẽ đi xuống tới **nút cao nhất có chính sách**; không có
> chính sách nào thì lead dừng ở nút gốc `t1` và chờ phân bổ thủ công.
> ⇒ Muốn kiểm chứng cascade đa cấp trên máy dev thì **phải tạo chính sách
> phân bổ trước** (giao diện: *Quản trị cây → Phân bổ data*).

### 2.2.8 Bảng điều khiển quản trị hệ thống — tách khỏi cổng nghiệp vụ (phiên 36)

**Vấn đề đã sửa:** sau khi đăng nhập System Admin, người dùng chỉ thấy **một trang cấu hình** (hồ sơ + bảo mật + phiên), tưởng là lỗi đăng nhập. Nguyên nhân: `SystemAdminConsolePage` chỉ có một màn hình, thiếu bảng điều khiển quản trị thật.

**Sự phân tách System Admin / Tổng Giám Đốc:**

| | System Admin | Tổng Giám Đốc (CEO) |
|---|---|---|
| Bảng dữ liệu | `system_admins` | `users` |
| Vị trí | Ngoài cây tổ chức, không có `tree_id` | Nút gốc cây `t1`, cấp `L1`, bộ phận `EXECUTIVE` |
| Cổng | `/admin/system-admin` | `/admin/*` |
| Token | `apex.admin.access_token`, issuer `apex-admin-system` | `apex.access_token`, issuer `apex-iam` |
| Phạm vi | **Toàn hệ thống** | **Duy nhất công ty của mình** |
| 2FA | Bắt buộc (TOTP) | Không bắt buộc |
| Manifest quyền nghiệp vụ | Không dùng (không có quyền nghiệp vụ) | Có |

**Endpoint quản lý toàn hệ thống (mới ở phiên 36):**

| Method | Đường dẫn | Ý nghĩa |
|---|---|---|
| GET | `/api/v1/admin/overview` | Số đo toàn hệ thống: công ty, Tổng Giám Đốc, nhân sự, tài khoản quản trị |
| GET | `/api/v1/admin/trees` | Danh sách công ty (cây tổ chức) kèm CEO gốc và số nhân sự |
| POST | `/api/v1/admin/trees` | **Tạo công ty mới kèm tài khoản Tổng Giám Đốc** (mật khẩu khởi tạo tuỳ chọn) |

**Mã nguồn:**

| File | Vai trò |
|---|---|
| `services/iam/internal/domain/system_overview.go` | Kiểu `TreeOverview`, `TreeRootUser`, `SystemOverviewCounts` |
| `services/iam/internal/repository/system_overview.go` | Truy vấn SQL ghép `org_trees` với `users` (`level = 1`) và đếm số |
| `services/iam/internal/service/system_overview.go` | `ListTreeOverviews`, `SystemOverviewCounts` |
| `services/iam/internal/service/system_admin.go` | `RecordAdminAction` (ghi nhật ký), `SetRootUserPassword` |
| `services/iam/internal/transport/httpapi/admin_system.go` | DTO + 4 handler |
| `web/src/pages/admin/SystemAdminConsolePage.tsx` | Bảng điều khiển 4 tab |
| `web/src/pages/admin/system/SystemAdminCompaniesPanel.tsx` | Danh sách công ty + biểu mẫu tạo công ty |
| `web/src/pages/admin/system/SystemAdminAccountsPanel.tsx` | Danh sách tài khoản quản trị + tạo + khoá/mở |
| `web/src/features/auth/admin-api.ts` | Client: `adminOverview`, `adminListTrees`, `adminCreateTree`, `adminCreateAdmin`, `adminSetAdminActive`, `adminListAdmins` |

**4 tab của bảng điều khiển:**

| Tab | Nội dung |
|---|---|
| Tổng quan | 4 thẻ KPI (công ty / Tổng Giám Đốc / nhân sự / tài khoản quản trị), hồ sơ tài khoản quản trị, khối "Phạm vi trách nhiệm" nêu rõ khác biệt hai loại tài khoản |
| Công ty & Tổng Giám Đốc | Danh sách công ty + biểu mẫu tạo công ty mới kèm CEO |
| Tài khoản quản trị | Danh sách tài khoản, badge "chưa xác nhận 2FA", nút khoá/mở, biểu mẫu tạo tài khoản mới |
| Bảo mật & Cấu hình | Đổi mật khẩu, sinh lại mã TOTP, hạn phiên nhân sự + quản trị |

**Nhãn cổng nghiệp vụ đã sửa:** `AdminHomePage` trước đây mang tiêu đề *"Cổng quản trị hệ thống"* — trùng tên với System Admin, chính là nguồn gây nhầm. Nay là **"Quản lý doanh nghiệp"** kèm dòng *"Phạm vi: công ty của bạn. Quản lý toàn hệ thống … thuộc về System Admin tại cổng quản trị hệ thống."*

**Đã kiểm chứng (phiên 36, HTTP thật + trình duyệt thật):**

- `go test ./internal/transport/httpapi/ -run "TestAdmin_"` ⇒ 11/11 PASS (file `admin_system_integration_test.go`).
- `go test ./...` trong `services/iam` ⇒ tất cả package xanh.
- `scripts/verify-admin-gateway.ps1` ⇒ tất cả kiểm chứng qua.
- Gọi thật qua Gateway: `GET /admin/overview` trả `tree_count=2`, `GET /admin/trees` trả 2 công ty kèm CEO `L1`, `GET /admin/admins` trả 2 tài khoản; `POST /admin/trees` tạo công ty thật (CEO `ACTIVE`, `L1`, cây ở chế độ khởi tạo); `POST /admin/admins` tạo tài khoản quản trị thật.
- Ranh giới 2 cổng: token nghiệp vụ gọi route quản trị ⇒ **403**; token quản trị gọi route nghiệp vụ ⇒ **403**; CEO chỉ thấy **1 nhân sự** của công ty mình (công ty có 21 nhân sự không hiện).
- Trình duyệt thật: đăng nhập System Admin (2 bước có 2FA) ⇒ ra `/admin/system-admin` với đủ 4 tab và số đo thật.
- Trình duyệt thật (bổ sung): **khoá** + **mở lại** tài khoản quản trị từ giao diện — badge đổi "Đã khóa"/"Đang hoạt động", nút đổi "Khóa"/"Mở lại", thông báo "Mọi phiên đang mở đã bị thu hồi"; xác nhận thêm bằng API (`is_active: true`).
- Trình duyệt thật (bổ sung): **đổi mật khẩu** từ giao diện — token cũ bị thu hồi ⇒ **401**; mật khẩu mới đăng nhập được; mật khẩu cũ bị từ chối ⇒ **403**.
- Trình duyệt thật (bổ sung): **sinh lại mã TOTP** — trả `totp_secret` + `totp_provisioning_uri` mới, `totp_confirmed` về `false`, đăng nhập lại vẫn được.
- Ô hạn phiên hiển thị 2 nhóm tách biệt: nhân sự **30** ngày, quản trị **7** ngày.
- Chuẩn hoá: `gofmt -l ./services/iam` ⇒ 0 file; `go build ./...` + `go vet` sạch; test `TestAdmin_*` pass lại sau format. File văn bản `.ai` + mã nguồn đều UTF-8 không BOM, LF.

**Script phụ trợ mới:** `scripts/seed-with-env.ps1` — nạp `infra/compose/.env` rồi chạy `go run ./cmd/seed <lệnh>`. Cần thiết vì các lệnh seed (`admin-totp-code`, `reset-admin-totp`) đòi `IAM_DATABASE_URL` + `IAM_JWT_SECRET` mà `run-native.ps1` chỉ nạp trong phạm vi tiến trình của nó.

**Lưu ý khi gọi API trong script kiểm chứng:** `web/vite.config.ts` có plugin `dualEntryPlugin` chỉ trả HTML khi request có header `Accept: text/html`. `Invoke-WebRequest` mặc định gửi `Accept: */*` ⇒ nhận **404** dù Vite vẫn chạy. Phải thêm `-Headers @{ Accept = "text/html" }`.

### 2.2.9 Quản trị chi tiết từng cây tổ chức của System Admin (phiên 37)

**Yêu cầu PO (phiên 37):** *"admin phải có phần setup tất cả mọi chức năng như tổng giám đốc nhưng còn cần phải đầy đủ, chi tiết, nhiều hơn. Admin cũng tùy chỉnh được mọi cây, thông số như của tổng giám đốc"*.

**Vì sao cần lớp riêng (không dùng lại endpoint nghiệp vụ):**

| | Endpoint nghiệp vụ (`/api/v1/org-nodes/...`) | Endpoint quản trị (`/api/v1/admin/trees/{tree_id}/...`) |
|---|---|---|
| Token | `apex.access_token` (nghiệp vụ, issuer `apex-iam`) | `apex.admin.access_token` (quản trị, issuer `apex-admin-system`) |
| Phạm vi | Chỉ trong cây của tài khoản, chỉ trong nhánh được phép | **Mọi cây**, mọi nhánh, không giới hạn |
| `tree_id` | Lấy từ claim của token | **Trong đường dẫn** (token quản trị không có `tree_id` vì nằm ngoài cây) |
| Nhật ký | `actor_id` = user nghiệp vụ | `actor_admin_id` = tài khoản quản trị thật |

**11 endpoint mới** (tất cả dưới `requireAdminAuth`):

| Method | Đường dẫn | Ý nghĩa |
|---|---|---|
| GET | `/api/v1/admin/trees/{tree_id}/org-nodes` | Toàn bộ nút tổ chức của cây kèm headcount + người quản lý |
| GET | `/api/v1/admin/trees/{tree_id}/users` | Nhân sự của cây (lọc theo `status`) |
| GET | `/api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities` | Quyền hiệu lực + gán trực tiếp + danh mục còn lại của một nút |
| PUT | `/api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities` | Cấp / chặn / xoá quyền tại một nút |
| GET | `/api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}` | Quyền hiệu lực + nguồn quyết định của một tài khoản |
| PUT | `/api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}` | Cấp / chặn / xoá quyền cho một tài khoản trong cây |
| GET | `/api/v1/admin/trees/{tree_id}/distribution/policies` | Chính sách phân bổ của cây |
| POST | `/api/v1/admin/trees/{tree_id}/distribution/policies` | Ghi chính sách phân bổ (cặp nút+nguồn là duy nhất) |
| DELETE | `/api/v1/admin/trees/{tree_id}/distribution/policies/{id}` | Xoá chính sách phân bổ |
| PUT | `/api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/feature-flags/{key}` | Bật/tắt cờ tính năng của nhánh |
| PUT | `/api/v1/admin/trees/{tree_id}/bootstrap` | Bật/tắt chế độ khởi tạo của cây |

**Quy tắc kế thừa quyền (giữ nguyên như tầng nghiệp vụ):** `GRANT` tại một nút chỉ được chấp nhận khi **nút cha đã có** quyền đó (ngoại lệ nút gốc `t1` — không có ngoại lệ thì không ai cấp được quyền đầu tiên). `DENY` luôn cho phép. Xoá bản ghi (`effect = ""`) đưa nút/tài khoản về kế thừa. Frontend hiển thị rõ quy tắc này trong khung "Quyền theo nút tổ chức" và giữ nguyên lý do backend trong thông báo lỗi.

**Mã nguồn:**

| File | Vai trò |
|---|---|
| `services/iam/internal/service/admin_tree.go` | 13 phương thức quản trị cây (`AdminTreeActor`, `AdminListTreeNodes`, `AdminSetNodeCapability`, `AdminSetUserCapability`, `AdminUpsertTreeDistributionPolicy`, `AdminSetNodeFeatureFlag`, `AdminSetTreeBootstrap`…) |
| `services/iam/internal/transport/httpapi/admin_tree.go` | DTO + 11 handler |
| `services/iam/internal/transport/httpapi/router.go` | Đăng ký 11 route dưới `adminAuth` |
| `web/src/features/auth/admin-api.ts` | 13 hàm gọi API + kiểu dữ liệu |
| `web/src/pages/admin/system/SystemAdminTreePanel.tsx` | Bảng quản trị cây 4 tab (component mới) |
| `web/src/pages/admin/system/SystemAdminCompaniesPanel.tsx` | Nút "Quản trị cây" mở bảng quản trị dưới mỗi công ty |

**4 tab của bảng quản trị cây:**

| Tab | Nội dung |
|---|---|
| Cây tổ chức | Cây nhánh thụt cấp (đường dẫn `ltree`), thông tin nhánh đang chọn, **cờ tính năng theo nhánh** (5 cờ: `INTERNAL_MESSAGING`, `DIRECT_CHAT_BY_CODE`, `CREATE_CUSTOM_GROUP`, `OCR_BIEND_LAI`, `WEBGPU_CHARTS`), **chế độ khởi tạo của cây** |
| Ma trận quyền | 2 cột: quyền theo nút tổ chức (35 quyền, 4 trạng thái: Chưa cấp / Kế thừa / Cấp tại nút / Đã chặn) và quyền theo tài khoản (kèm nguồn quyết định) |
| Phân bổ data | Biểu mẫu ghi chính sách (nút phạm vi, 4 chế độ, cấp đích, nguồn) + danh sách chính sách đã có kèm nút xoá |
| Nhân sự | Tìm kiếm theo tên/email/mã nhân viên, danh sách kèm cấp bậc và trạng thái |

**Đã kiểm chứng (phiên 37, HTTP thật + trình duyệt thật):**

- `scripts/verify-admin-tree.ps1` (**script mới**) ⇒ **13/13 bước xanh** qua Gateway thật: đăng nhập 2FA → tạo công ty mới → đọc cây (1 nút) → đọc nhân sự (1) → cấp quyền tại nút → đọc lại (`effective` có mã quyền) → cấp quyền tại tài khoản → ghi chính sách phân bổ → đọc + xoá → bật cờ tính năng → tắt chế độ khởi tạo → `tree_id` sai ⇒ 400 → cây không tồn tại ⇒ 404 → route quản trị không token ⇒ 401.
- `admin_tree_integration_test.go` (file mới) ⇒ **8/8 PASS** với PostgreSQL thật.
- `go test ./...` xanh cho toàn bộ IAM (repository 107s, httpapi 152s); Gateway BFF build + test xanh.
- Web: `tsc --noEmit` sạch, `npm run build` thành công, `vitest` **38/38**.
- **Trình duyệc thật** (`/admin/system-admin` → tab "Công ty & Tổng Giám Đốc" → nút "Quản trị cây"):
  - Cây tổ chức hiện đủ **8 nút thật** (Tổng Giám đốc, Ban Kinh doanh, Phong Kinh doanh 1, Nhom Kinh doanh 1/2, Phong Marketing, Phong Nhan su, Khoi Van hanh) kèm headcount.
  - Ma trận quyền hiện **35 quyền** có nhãn tiếng Việt; chọn nút ⇒ tải đúng view của nút đó (đường dẫn `t1.d2.d3`).
  - Cấp quyền `lead.create` tại **nút gốc** ⇒ badge chuyển "Cấp tại nút", nút đổi thành "Chặn".
  - Cấp quyền tại **nút con** khi nút cha chưa có ⇒ backend từ chối **400** với lý do *"nút cha chưa có quyền"*; cấp ở nút gốc trước rồi cấp lại ở nút con ⇒ **thành công** ⇒ đúng quy tắc kế thừa.
  - Phân bổ data: lưu chính sách từ giao diện ⇒ danh sách hiện *"1 chính sách trong cây"* (t1, Chia tay, L3, nguồn 0, Đang hiệu lực).
  - Nhân sự: hiện đủ nhân sự kèm mã nhân viên, email, đường dẫn cây, cấp bậc, trạng thái.
- Đã dọn dữ liệu kiểm chứng: xoá chính sách phân bổ tạo trong phiên, trả `lead.create` về kế thừa ở cây 1.

**Điểm khác biệt so với Tổng Giám Đốc:** CEO chỉ thấy và sửa được công ty của mình, trong nhánh được phép. System Admin thấy và sửa được **mọi cây, mọi nhánh** — đúng yêu cầu *"admin làm mọi thứ mà mọi cấp có"*, nhưng vượt xa phạm vi của CEO.

**Script kiểm chứng:** `scripts/verify-admin-tree.ps1` — **13/13 bước xanh** qua Gateway thật (`http://127.0.0.1:8080`):

| Bước | Kiểm chứng | Kết quả |
|---|---|---|
| 1 | Đăng nhập System Admin 2 bước (mật khẩu + TOTP) | **200**, nhận access token quản trị |
| 2 | Tạo công ty mới qua `POST /admin/trees` | **201**, cây mới có 1 nút gốc + CEO `L1` |
| 3 | Đọc cây: `GET /admin/trees/{id}/org-nodes` | Trả đủ nút kèm headcount |
| 4 | Đọc nhân sự: `GET /admin/trees/{id}/users` | Trả danh sách nhân sự của cây |
| 5 | Cấp quyền tại nút: `PUT /admin/trees/{id}/org-nodes/{nid}/capabilities` | **200** |
| 6 | Đọc lại view quyền của nút | `effective` chứa mã quyền vừa cấp |
| 7 | Cấp quyền tại tài khoản: `PUT /admin/trees/{id}/user-capabilities/{uid}` | **200** |
| 8 | Ghi chính sách phân bổ: `POST /admin/trees/{id}/distribution/policies` | **200/201** (đã sửa lỗi `locked_levels` NULL) |
| 9 | Đọc danh sách chính sách | Trả về chính sách vừa ghi |
| 10 | Xoá chính sách: `DELETE /admin/trees/{id}/distribution/policies/{pid}` | **204/200**, danh sách rỗng |
| 11 | Bật cờ tính năng: `PUT /admin/trees/{id}/org-nodes/{nid}/feature-flags/{key}` | **200** |
| 12 | Tắt chế độ khởi tạo: `PUT /admin/trees/{id}/bootstrap` | **200** |
| 13 | Xử lý lỗi: `tree_id` không phải số ⇒ 400; cây không tồn tại ⇒ 404; không token ⇒ 401 | Đúng mã lỗi mong đợi |

**Test tích hợp:** `services/iam/internal/transport/httpapi/admin_tree_integration_test.go` — **8/8 PASS** với PostgreSQL thật (đọc cây, đọc nhân sự, view/cấp quyền nút, view/cấp quyền tài khoản, từ chối token sai issuer, CRUD chính sách phân bổ, cờ tính năng, chế độ khởi tạo, và các ca 400/404).

### 2.2.10 Quản trị xuyên cây: trạng thái, SLA, lead, hoa hồng, thông báo (phiên 38)

**Yêu cầu PO (phiên 38):** *"admin phải xem được cả lead/data khách hàng và báo cáo hoa hồng"* + *"admin tùy chỉnh được mọi cây, thông số như của tổng giám đốc"* (mở rộng từ phiên 37).

**Bài toán kỹ thuật — vì sao phải có cầu nối nội bộ:**

Tài khoản System Admin nằm **ngoài cây tổ chức** (`yeucau.md` §2.1): token của nó không mang `tree_id` và không có `user_id` nghiệp vụ. Trong khi đó, route nghiệp vụ của service Lead và service Thông báo tra quyền theo `user_id` nghiệp vụ ⇒ token quản trị **không đi qua được** các route đó.

| | Đường nghiệp vụ | Đường quản trị (phiên 38) |
|---|---|---|
| Xác thực | Bearer token do IAM phát, `user_id` nghiệp vụ | `X-Internal-Token` — credential dùng chung giữa IAM và service đích |
| Điểm vào | `/api/v1/leads/...` (Gateway) | `/api/v1/admin/trees/{tree_id}/...` (Gateway) → IAM → service đích |
| Quyền | `user_id` + `tree_id` + BOLA theo nhánh | System Admin: đọc/ghi cấu hình của **mọi cây** |
| Ghi chú | — | Dữ liệu khách hàng: **chỉ đọc**, không có endpoint ghi |

**Cầu nối nội bộ (tuỳ chọn — thiếu thì phần còn lại vẫn chạy bình thường):**

| Biến môi trường | Ý nghĩa |
|---|---|
| `IAM_LEADS_URL` | Gốc địa chỉ service Lead (mặc định trong compose: `http://leads:8082`) |
| `IAM_LEADS_INTERNAL_TOKEN` | Credential dùng chung IAM ↔ Lead |
| `LEADS_INTERNAL_TOKEN` | Cùng credential, phía service Lead |
| `IAM_NOTIFY_URL` | Gốc địa chỉ service Thông báo (mặc định: `http://notify:8083`) |
| `IAM_NOTIFY_INTERNAL_TOKEN` | Credential dùng chung IAM ↔ Thông báo |
| `NOTIFY_INTERNAL_TOKEN` | Cùng credential, phía service Thông báo |

Rỗng ⇒ các endpoint nội bộ trả **401** cho mọi request. Đã nối trong `infra/compose/docker-compose.app.yml` và `scripts/run-native.ps1`.

**Endpoint mới (tất cả dưới `/api/v1/admin/trees/{tree_id}/`, Gateway yêu cầu token `apex-admin-system`):**

| Endpoint | Nhóm | Cấu hình sở hữu bởi |
|---|---|---|
| `GET/POST /statuses`, `PATCH /statuses/{code}` | Danh mục trạng thái của cây | service Lead |
| `GET/POST /sla-rules`, `PATCH /sla-rules/{id}` | Luật SLA của cây | service Lead |
| `GET /leads` | Data khách hàng (SĐT **đã che**) | service Lead |
| `GET /commissions` | Sổ cái hoa hồng | service Lead |
| `GET /funnel` | Phễu chuyển đổi | service Lead |
| `GET/PUT/DELETE /notification-policies` | Chính sách thông báo cấp cây | service Thông báo |

**Mã nguồn:**

| File | Vai trò |
|---|---|
| `services/iam/internal/transport/httpapi/admin_tree_status.go` | Handler trạng thái + luật SLA của cây |
| `services/iam/internal/transport/httpapi/admin_tree_lead.go` | Handler lead, hoa hồng, phễu |
| `services/iam/internal/transport/httpapi/admin_tree_notify.go` | Handler chính sách thông báo của cây |
| `services/iam/internal/platform/leadclient/` | HTTP client tới service Lead + adapter |
| `services/iam/internal/platform/notifyclient/` | HTTP client tới service Thông báo + adapter |
| `services/leads/internal/transport/httpapi/admin_tree.go` | Endpoint nội bộ của service Lead (xác thực `X-Internal-Token`) |
| `services/notify/internal/domain/tree_policy.go` | Nội dung dung chính sách thông báo theo cây + test |
| `web/src/features/auth/admin-api.ts` | 12 hàm gọi API mới + kiểu dữ liệu |
| `web/src/pages/admin/system/SystemAdminTreePanel.tsx` | 3 component mới: `WorkflowStudio`, `DataStudio`, `NotifyStudio` |

**3 tab mới của bảng quản trị cây (tổng cộng 7 tab):**

| Tab | Nội dung |
|---|---|
| Trạng thái & SLA | Danh mục trạng thái (mã, tên, nhóm, thứ tự, màu, trần đếm, khoảng cách tối thiểu) + luật SLA (thời gian, hành động, phạm vi kho, giờ hành chính, độ ưu tiên). Biểu mẫu thêm mới + bật/tắt |
| Lead & Hoa hồng | Phễu chuyển đổi 7 bước + tổng chi tiêu/doanh thu; danh sách lead (SĐT đã che, trạng thái, nhánh, nguồn, badge kho số/chuyển đổi/giữ treo); sổ cái hoa hồng (mã bút toán, dòng tiền, kỳ, trạng thái). Có ô tìm kiếm |
| Thông báo | Chọn mã sự kiện → đặt chế độ giao, bật/tắt, khoá cấp dưới. Danh sách chính sách của cây kèm nút xoá. Sự kiện bắt buộc bị khoá UI (luôn tức thời, không tắt được) |

**Thứ tự ưu tiên chính sách thông báo (đã kiểm chứng bằng unit test `tree_policy_test.go`):**

`GLOBAL_ADMIN` (khoá) → `TREE` (khoá) → `ORG_NODE_ANCESTOR` (khoá) → `USER_PERSONAL` → `ORG_NODE_ANCESTOR` → `TREE` → mặc định.

Sự kiện bắt buộc (`LEAD_ASSIGNED_TO_ME`, `PAYROLL_LOCKED`, `SLA_COMPLIANCE_ALERT`, `LEAD_RECLAIMED_TO_POOL`, `PASSWORD_SETUP_REQUIRED`) luôn bị ép `REALTIME`.

**Đã kiểm chứng (phiên 38, HTTP thật + trình duyệt thật):**

- `scripts/verify-admin-cross-tree.ps1` (**script mới**) ⇒ **toàn bộ bước xanh** qua Gateway thật: đăng nhập 2FA → đọc cây → đọc 14 trạng thái → tạo trạng thái (`POST /statuses`) → sửa trạng thái (`PATCH /statuses/{code}`, đổi tên + ẩn) → đọc 2 luật SLA → tạo luật SLA → sửa luật SLA → đặt chính sách thông báo (`PUT`, `DIGEST_15M` + khoá cấp dưới) → đọc lại → đọc 23 lead (kiểm tra SĐT **đã che**) → đọc 3 bút toán hoa hồng → đọc phễu (23/21/7/7/7) → xoá chính sách.
- `go build ./...` + `go vet ./...` sạch cho cả 4 service Go (iam, leads, notify, gateway-bff).
- `go test ./...` xanh: IAM (repository 89s, httpapi 131s với PostgreSQL thật), Leads, Notify, Gateway BFF.
- Web: `tsc -b --noEmit` sạch, `vite build` thành công (258 module).
- **Trình duyệt thật** (`/admin/system-admin` → "Công ty & Tổng Giám Đốc" → "Quản trị cây"):
  - Bảng quản trị cây hiện đủ **7 tab** có nhãn tiếng Việt.
  - Tab **Trạng thái & SLA**: hiện 16 trạng thái (14 mặc định + 2 thử nghiệm) kèm nhóm tiếng Việt, badge "đếm tối đa 3", badge "Chuyển đổi"; 4 luật SLA kèm thời gian và hành động đã dịch.
  - Tab **Lead & Hoa hồng**: phễu hiện 23 / 21 / 7 / 7 / 7 / 0 / 0; 23 lead với SĐT hiển thị `*****`, badge "Trong kho số" và "Đã chuyển đổi"; 3 bút toán hoa hồng (2250000 / 1500000 / 3000000 VND).
  - Tab **Thông báo**: đặt chính sách từ giao diện ⇒ danh sách hiện *"1 dòng cấu hình của cây"*; xoá ⇒ bảng trống, `notification_tree_policies` còn **0 dòng**.
- Đã dọn dữ liệu kiểm chứng: xoá chính sách thông báo, xoá 2 trạng thái + 2 luật SLA thử nghiệm (`KIEM_CHUNG_*`).

**Sửa lỗi phát hiện trong phiên này:**

| Lỗi | Nguyên nhân | Cách sửa |
|---|---|---|
| Service Lead **không khởi động được**: *"người dùng không thuộc cây tổ chức nào"* | `Actor.Authorize()` chặn `TreeID <= 0`, nhưng `SystemActor()` dùng `TreeID = 0` (cây mẫu chứa danh mục trạng thái và luật SLA mặc định — migration 0015). Thao tác tự động lúc khởi động nhắm vào cây mẫu nên bị từ chối oan | `services/leads/internal/domain/actor.go` — thêm ngoại lệ: chỉ **người dùng hệ thống** (`domain.SystemUserID`) được phép trỏ tới cây mẫu; mọi tài khoản thật vẫn phải có `TreeID > 0`. `TreeID < 0` vẫn bị từ chối. Thêm test hồi quy `services/leads/internal/domain/actor_test.go` (4 test) |

## 3. Crate Rust

| Crate | Vai trò | Trạng thái |
|---|---|---|
| `apex-domain-rs` | Kiểu dữ liệu dùng chung: lead, org path, phân bổ, SLA | Nền tảng, dùng bởi các crate khác |
| `apex-routing-rs` | Engine phân bổ: Round-Robin, Weighted SWRR, Manual, Passthrough | Có policy engine + test. **Phiên 27**: thêm `Decision::HoldForManual` — giữ lead trong hộp thư chờ thủ công (`cho_lead_vao_hop_thu`). **Phiên 39–40**: dòng chảy **đa cấp** — đi từng cấp một (`level + 1`), trần tính theo nhánh hiện tại, khoá SWRR theo nút hiện tại, `AUTO_WEIGHTED` đi thẳng tới đích đã cấu hình. Kiểm thử: 18 unit + 18 integration + 3 Kafka, tất cả pass với PostgreSQL/Valkey/Kafka thật |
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

**Phiên 24**: đã build thành công image `apex-iam:local`. Hướng dẫn build và xử lý sự cố treo build trên Windows xem `infra/docker/README.md`.

> **Lưu ý môi trường dev**: build Go trong container trên Windows/WSL2 **rất chậm** (lần đầu có thể > 15 phút). Nếu build treo và Docker daemon trả `500 Internal Server Error`, khởi động lại Docker Desktop rồi build lại. Kịch bản chạy ổn định trên máy dev hiện tại là tiến trình native (`scripts/run-native.ps1`).

### 4.3 Nginx (Web)

`infra/docker/web/nginx.conf` phục vụ 2 bundle tách biệt (`index.crm.html` cho Business Portal, `index.admin.html` cho System Admin Portal) và chuyển tiếp `/api/` + `/ws/` + `/api/v1/ws/` tới `gateway-bff:8080`.

Dùng `proxy_pass http://$gateway` với `resolver 127.0.0.11` để Nginx không chết khi container gateway chưa chạy (DNS phân giải lúc runtime).

### 4.4 Prometheus

`infra/monitoring/prometheus/prometheus.yml` scrape: `prometheus`, `apex-gateway` (`gateway-bff:8080`), `apex-iam` (`iam:8081`), `apex-leads` (`leads:8082`), `apex-notify` (`notify:8083`), `valkey` (qua exporter), `clickhouse` (`:9363`).

### 4.5 Terraform + Kubernetes (phiên 24)

**Quyết định Q6.4**: Terraform là công cụ IaC. Thư mục `infra/terraform/`.

| File | Nội dung |
|---|---|
| `versions.tf` | Backend S3, provider, biến, **bảng cấu hình dịch vụ** (cổng, replicas, env, secret) |
| `namespace.tf` | Namespace + `ResourceQuota` + `LimitRange` |
| `services.tf` | Khai báo 4 dịch vụ qua module `service` |
| `modules/service/` | Module: Deployment + Service + PodDisruptionBudget |
| `web.tf` | Deployment + Service cho Web App (Nginx tĩnh) |
| `ingress.tf` | `/api/` và `/ws/` → Gateway/BFF; còn lại → Web App. TLS qua cert-manager |
| `network-policy.tf` | Chặn lưu lượng ngoài luồng hợp lệ |
| `scripts/tao-secret.sh` | Tạo Secret trong namespace từ biến môi trường |

**Bảo mật đã cấu hình:**
- Secret **không** nằm trong repo. Terraform chỉ tham chiếu tên Secret
  (`secretKeyRef` với key `value`); giá trị thật do `scripts/tao-secret.sh` đưa vào
  cụm, hoặc do External Secrets Operator trên môi trường thật.
- `run_as_non_root`, `seccomp_profile: RuntimeDefault`, `read_only_root_filesystem`,
  `allow_privilege_escalation: false`, drop `ALL` capability.
- `NetworkPolicy`: chỉ ingress-nginx gọi được Gateway/BFF và Web App; chỉ
  Gateway/BFF gọi được IAM/Lead/Notify; Web App **không** gọi thẳng service nghiệp vụ.
- `RollingUpdate` với `max_unavailable: 0` → không gián đoạn khi triển khai.
- `PodDisruptionBudget` (`min_available: 1`) → thu hồi node không làm sập dịch vụ.
- Cookie refresh token dùng tiền tố `__Host-` + `Secure` (mặc định an toàn).

**Chưa kiểm chứng**: Terraform chưa chạy `apply` (chưa có cụm K8s thật trên máy
dev, và máy dev chưa cài `terraform` CLI). Xem `infra/terraform/README.md`.

### 4.6 Hai remote git — cây công khai không được nhắc file nội bộ (phiên 41)

Repo này đẩy lên **hai remote**, mục đích khác nhau:

| Remote | Nhánh | Cây | Dành cho |
|---|---|---|---|
| `itdoanh/apexcrm` | `main` | 617 file — **đầy đủ** | Nội bộ: `.ai/`, `.cursor/`, `AGENTS.md`, `yeucau.md`, `docs/PENDING-QUESTIONS*` |
| `apexfintech/crm` | `main` (nguồn: nhánh `public`) | 559 file — **đã lọc** | Công khai |

Script `scripts/sync_remotes.py` là nơi duy nhất khai báo danh sách loại
(`EXCLUDED_PATHS`). Nó dùng `GIT_INDEX_FILE` tạm + `git commit-tree` nên **không**
đụng cây làm việc.

**Quy tắc bắt buộc (phiên 41):** mọi tài liệu đẩy lên `apexfintech` — `README.md`,
`docs/*.md`, `infra/**/*.md` — **không được nhắc tới** bất kỳ file nào trong
`EXCLUDED_PATHS`. Cách đã dùng: đổi `` `yeucau.md` §X `` → `yêu cầu nghiệp vụ §X`
(giữ số mục để vẫn tra được đặc tả gốc).

**Đã kiểm chứng** (phiên 41): quét **mọi** file `.md` trên `apexfintech/main`
thông qua `git worktree add --detach` ⇒ 0 tham chiếu. `itdoanh/main` vẫn có đủ
`.ai/`, `yeucau.md`, `AGENTS.md`.

**Chưa làm:** ~250 tham chiếu `yeucau.md` còn trong **comment mã nguồn** (Rust/Go/
TS/SQL/YAML/PS1) — người dùng đã chủ động chọn giữ lại (dấu vết truy xuất nguồn).

## 5. Web Frontend

- Công cụ: React 19 + TypeScript + Tailwind v4 + Vite.
- Cấu trúc: `web/src/{app,entities,features,pages,shared,widgets}` (đúng cấu trúc FSD trong `docs/07`).
- `VITE_API_BASE_URL=/api/v1` — frontend gọi qua Nginx, không gọi thẳng service.
- Hai cổng dùng chung một bundle build, phân tách ở tầng route/menu theo manifest của IAM.

### 5.1 Man hinh va duong dan (phiên 20)

**Cung Business Portal** (basepath `/crm`, duong dan day du tren trinh duyet `/crm/...`):

| Man hinh | Duong dan day du | File |
|---|---|---|
| Tong quan | `/crm` | `pages/crm/DashboardPage.tsx` |
| Khong gian lam viec Sales (Data cua toi) | `/crm/leads` | `pages/crm/LeadsWorkspacePage.tsx` |
| Data nhanh (nhánh) | `/crm/leads/branch` | `pages/crm/LeadsWorkspacePage.tsx` |
| Kho so | `/crm/pool` | `pages/crm/PoolArenaPage.tsx` |
| Phan bo data (chi doc) | `/crm/distribution` | `pages/crm/DataDistributionPage.tsx` |
| Khach hang | `/crm/customers` | `pages/crm/CustomersPage.tsx` |
| Cay to chuc (dung chung) | `/crm/org` | `pages/shared/OrgTreePage.tsx` |
| Marketing & Hoa hong (dung chung) | `/crm/marketing` | `pages/shared/MarketingGrowthPage.tsx` |
| Trung tam thong bao (dung chung) | `/crm/notifications` | `pages/shared/NotificationCenterPage.tsx` |
| Doc thong bao (rieng) (dung chung) | `/crm/notifications/$notificationId` | `pages/shared/NotificationDetailPage.tsx` |
| Tai khoan cua toi (dung chung) | `/crm/account` | `pages/shared/AccountProfilePage.tsx` — phiên 30 |
| Dat mat khau (dung chung) | `/crm/setup-password?token=<token>` | `pages/shared/SetupPasswordPage.tsx` — phiên 31 |
| Dang ky qua link moi (dung chung) | `/crm/signup?invite=<token>` | `pages/shared/SignupPage.tsx` — phiên 32 |

**Cung System Admin Portal** (basepath `/admin`):

| Man hinh | Duong dan day du | File |
|---|---|---|
| Tong quan | `/admin` | `pages/admin/AdminHomePage.tsx` |
| Trang thai & Luat SLA | `/admin/statuses` | `pages/admin/StatusBuilderPage.tsx` |
| Nhat ky kiem toan | `/admin/audit` | `pages/admin/AuditInspectorPage.tsx` |
| Phat thong bao & Bao tri | `/admin/broadcasts` | `pages/admin/BroadcastAdminPage.tsx` |
| Co tinh nang | `/admin/feature-flags` | `pages/admin/FeatureFlagsPage.tsx` |
| Phan bo Data & Khoa xuyen tang | `/admin/distribution` | `pages/admin/DataDistributionPage.tsx` |
| Cay to chuc (dung chung) | `/admin/org` | `pages/shared/OrgTreePage.tsx` |
| Marketing & Hoa hong (dung chung) | `/admin/marketing` | `pages/shared/MarketingGrowthPage.tsx` |
| Trung tam thong bao (dung chung) | `/admin/notifications` | `pages/shared/NotificationCenterPage.tsx` |
| Doc thong bao (rieng) (dung chung) | `/admin/notifications/$notificationId` | `pages/shared/NotificationDetailPage.tsx` |
| Quan ly Tai khoan | `/admin/users` | `pages/admin/AccountManagementPage.tsx` |
| Tai khoan cua toi (dung chung) | `/admin/account` | `pages/shared/AccountProfilePage.tsx` — phiên 30 |
| Bang dieu khien Quan tri He thong | `/admin/system-admin` | `pages/admin/SystemAdminConsolePage.tsx` — phiên 30 |
| Dat mat khau (dung chung) | `/admin/setup-password?token=<token>` | `pages/shared/SetupPasswordPage.tsx` — phiên 31 |
| Dang ky qua link moi (dung chung) | `/admin/signup?invite=<token>` | `pages/shared/SignupPage.tsx` — phiên 32 |

> Luu y: menu sinh boi `NavigationFor` (IAM) tro toi `/admin/feature-flags`, dung
> route cua router. Duong dan trong bang nay la **duong dan thuc te tren trinh
> duyet**; duong dan noi bo cua TanStack Router khong co `basepath`.

**Quy tac tach cong:** `portalOf(user)` trong `web/src/features/auth/api.ts` suy ra
`"admin"` khi `level === 1 || department_function === "HR"`, nguoc lai `"crm"` —
khop voi `domain.PortalFor` cua backend.

### 5.2 Ba loi frontend da sua (phiên 20)

Ba loi duoc phat hien khi kiem chung thuc te tren trinh duyet, khong lo ra khi
chi doc code:

| Loi | Hien tuong | Nguyen nhan | Sua |
|---|---|---|---|
| Link sidebar bi lap basepath | Bam "Nhat ky kiem toan" ra `/admin/admin/audit` | `item.href` tu backend la duong dan day du tren trinh duyet (`/admin/audit`), nhung TanStack Router `basepath` da tu ghi them `/admin` khi render `<Link to=...>` | `Sidebar.tsx` loai `router.basepath` khoi `href` truoc khi truyen vao `to` (`toInternal`) |
| CEO dang nhap sai cong | CEO vao `/crm/login` lai thay menu Admin | Manifest tra `portal = "admin"` nhung frontend khong kiem tra | `usePortalRedirect(expected)` trong `AppShell` va `AdminShell`: neu manifest khac cong thi `window.location.replace` sang dung cong |
| Nut dang xuat khong chuyen trang | Click "Dang xuat" chi xoa token, van o trang hien tai | `logout()` xoa `sessionStorage` nhung khong dieu huong | `Topbar.tsx` goi `window.location.replace("/crm/login" \| "/admin/login")` sau khi logout xong |

### 5.3 Nguyen tac dung chung man hinh hai cong

Ba man hinh dung chung giua hai cong: **Cay to chuc**, **Marketing & Hoa hong**,
**Trung tam thong bao**. Chúng nam o `web/src/pages/shared/` va duoc gan vao ca
`router.ts` (CRM) va `router.admin.ts` (Admin). Backend loc pham vi du lieu theo
quyen, nen frontend khong tu loc — cung mot component, cung mot nguon su that.

Nguoi dung CRM co `CapabilityOrgTreeManage` se thay muc "Cay to chuc" trong menu
CRM. Do `NavigationFor` sinh href theo cong dang dang nhap (`/crm/org` hoac
`/admin/org`), va `Sidebar` loai basepath, nen cung mot component phuc vu duoc ca
hai duong dan.

### 5.4 Tach hai loai token o frontend (phiên 30) — BAT BUOC

`yeucau.md` §2.1 (Strict Identity Separation) khong chi la yeu cau backend.
Frontend **phai** luu hai loai access token o **hai khoa `sessionStorage` khac nhau**.

| | Token nghiep vu | Token Quan tri He thong |
|---|---|---|
| File client | `web/src/shared/api/client.ts` | `web/src/shared/api/admin-client.ts` |
| Khoa `sessionStorage` | `apex.access_token` | `apex.admin.access_token` |
| Doc / ghi / xoa | `getToken()` / `setToken()` / `clearToken()` | `getAdminToken()` / `setAdminToken()` / `clearAdminToken()` |
| Base path route | `/session/*`, `/users`, `/invitations`, `/notifications/*`, `/ws/notify` | `/api/v1/admin/*` |
| Issuer / audience | `apex-iam` / `apex-crm-api` | `apex-admin-system` / `apex-admin-api` |

**LOI DA TUNG XAY RA (phiên 30) — ca mot cum loi trong bao cao nguoi dung deu
bat nguon tu mot loi duy nhat.** `AdminLoginForm` luu token quan tri vao cung khoa
`apex.access_token` cua app nghiep vu. Hau qua day chuyen:

1. Dang nhap System Admin ghi de token nghiep vu.
2. `AdminShell` tai `/session/manifest` bang token quan tri ⇒ **403**.
3. `useNotifySocket` mo WebSocket bang token quan tri ⇒ **401**.
4. Client reconnect lien tuc ⇒ bao loat dong loi "WebSocket is closed before the
   connection is established".
5. `POST /api/v1/invitations` bang token quan tri ⇒ **403** ⇒ khong tao duoc link
   dang ky.

**Quy tac khong duoc pham:**

- Moi loai danh tinh moi trong he thong deu phai tach **khoa luu tru**, **client
  goi API** va **trang dang nhap** — khong chi tach o tang backend.
- Backend da chan dung (403/401 chinh xac). Loi nam o **client goi sai route bang sai
  loai token**, khong phai loi phan quyen.
- `Topbar` chi render trong khung **nghiep vu** (`AppShell` va `AdminShell`), va
  ca hai deu dung token nghiep vu — ke ca CEO/HR o cong Admin (`/admin/...`).
  Bang dieu khien System Admin (`/admin/system-admin`) co header rieng.
  ⇒ Nut dang xuat **phai** chon endpoint theo **token dang co**, khong theo duong
  dan (`pathname.startsWith("/admin")` la sai).
- `AdminLoginForm` sau khi dang nhap 2FA thanh cong chuyen toi `/system-admin`,
  **khong** nhay vao khung nghiep vu.

**Test khoa lai co che tach biet:** `web/src/shared/api/token-separation.test.ts`
(6 test) — ghi/doc/xoa doc lap, khong ghi de lan nhau.

### 5.5 Vong doi WebSocket (phiên 30)

`web/src/shared/api/ws-client.ts`:

- **Khong goi `socket.close()` khi socket con dang `CONNECTING` (readyState = 0).**
  Trinh duyet in canh bao "WebSocket is closed before the connection is established".
  React 19 o StrictMode double-mount effect, nen khoang thoi gian socket vua tao xong
  bi dong chinh la khoang thoi gian hay gap nhat.
  Cach sua: dang ky listener `open` voi `{ once: true }`, chi dong socket sau khi bat
  tay thanh cong.
- **Lui luy tien (exponential backoff)** khi ket noi that bai: 3s → 6s → 12s → …,
  chan tran `NOTIFY_RECONNECT_MAX_DELAY_MS = 60_000`. Truoc day co dinh 3 giay ⇒
  bao loi khi token sai.

**Test:** `web/src/shared/api/ws-client.test.ts` (bo sung 6 test ve vong doi ket noi).

### 5.6 Trang Tai khoan cua toi (`/account`) (phiên 30)

Component dung chung: `web/src/pages/shared/AccountProfilePage.tsx`. Bento grid 4 o:

1. Thong tin ca nhan — ho ten, email, ma nhan vien, cap bac, khoi chuc nang, trang
   thai, ma dinh danh, duong dan to chuc.
2. Phien dang nhap — cong dang hoat dong, mat do hien thi, so quyen duoc cap.
3. **Quyen hieu luc** — danh sach quyen backend da tinh san theo cay to chuc va
   chinh sach ghi de cua cap tren. Trang nay **chi hien thi, khong tu quyet quyen**
   (dung nguyen tac da chot o phien 29).
4. Co tinh nang — cac feature flag dang bat.

Duong dan toi trang: muc cuoi Sidebar, nut bieu tuong nguoi dung o Topbar, va muc
"Mở Tài khoản của tôi" trong bang lenh Ctrl+K.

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

# Rust — bat buoc tro toi ha tang that, xem infra/compose/.env
export POOL_TEST_DATABASE_URL="postgres://apex:<pwd>@127.0.0.1:55432/apexcrm_pool_test"
export SLA_TEST_DATABASE_URL="postgres://apex:<pwd>@127.0.0.1:55432/apexcrm_sla_test"
export ROUTING_TEST_DATABASE_URL="postgres://apex:<pwd>@127.0.0.1:55432/apexcrm_routing_test"
export LEADS_TEST_DATABASE_URL="postgres://apex:<pwd>@127.0.0.1:55432/apexcrm_leads"
export AUDIT_TEST_DATABASE_URL="postgres://apex:<pwd>@127.0.0.1:55432/apexcrm_leads"
export POOL_TEST_VALKEY_URL="redis://127.0.0.1:56379"
export SLA_TEST_VALKEY_URL="redis://127.0.0.1:56379"
export ROUTING_TEST_VALKEY_URL="redis://127.0.0.1:56379"
export ROUTING_TEST_KAFKA_BROKERS="127.0.0.1:59092"
export AUDIT_TEST_CLICKHOUSE_URL="http://127.0.0.1:58123"
export AUDIT_TEST_CLICKHOUSE_USER="apex_admin"
export AUDIT_TEST_CLICKHOUSE_PASSWORD="<pwd>"
export AUDIT_TEST_CLICKHOUSE_WRITER_USER="apex_audit_writer"
export AUDIT_TEST_CLICKHOUSE_WRITER_PASSWORD="<pwd>"
for c in apex-domain-rs apex-routing-rs apex-pool-rs apex-sla-rs apex-audit-rs; do (cd crates/$c && cargo test); done

# Web
cd web && npm run build && npm run typecheck && npm test -- --run

# Bảo mật
gitleaks detect --source . --no-banner
```

**Lưu ý khi chạy test Rust:** test tích hợp **panic** (không phải fail) khi thiếu
biến môi trường trỏ tới hạ tầng. Lỗi có dạng `thiếu biến <TÊN>: NotPresent`.
Phải đặt **đủ** các biến ở trên, kể cả 4 biến ClickHouse, nếu không crate
`apex-audit-rs` sẽ panic ngay ở test đầu tiên.

**Lưu ý khi kiểm chứng E2E:** luôn **build lại và restart** service trước khi
chạy script kiểm chứng. Binary trong `.run/` có thể cũ hơn mã nguồn, và khi đó
script báo lỗi ở endpoint nào đó trong khi code nguồn đã đúng. Đối chiếu
`StartTime` của process với `LastWriteTime` của file `.exe` để phát hiện.

## 7. Lệch so với thiết kế (cần xử lý)

| # | Vấn đề | Mức độ | Ghi chú |
|---|---|---|---|
| 1 | Gateway chạy bằng tiến trình native, chưa đóng gói Docker | Thấp | Toàn bộ API đã kiểm chứng end-to-end qua Gateway. Image Docker cho app **đã build xong ở phiên 24** (xem mục 4.2) |
| 2 | Cơ chế thu hồi phiên khi nhân sự nghỉ việc chưa kiểm chứng tự động | Đã xử lý | **Phiên 26.** `token_version` đã đầy đủ (IAM + Gateway + Valkey). Đã thêm test tự động `services/gateway-bff/internal/transport/httpapi/session_revocation_test.go` cho nhánh deactivate/reactivate: token cũ bị từ chối (401) ngay khi `token_version` tăng, **token cấp trước khi nghỉ việc không được sống lại** khi tái tuyển dụng, token mới được chấp nhận (200), và Gateway **fail-open** khi Valkey lỗi. Test có cả phần chạy với Valkey thật (`GATEWAY_TEST_VALKEY_URL`) |
| 3 | `PortalFor` bị lặp ở 2 service | Thấp | `services/gateway-bff/internal/transport/httpapi/token.go` và `services/iam/internal/domain/capability.go`. Rủi ro lệch cấu hình khi sửa |
| 4 | Gateway chưa có test E2E WebSocket | Đã xử lý | Phiên 21: `/api/v1/ws/notify` **chưa bao giờ chạy được** vì route bị bọc `auth()` (bắt header `Authorization`) trong khi trình duyệt không gửi header đó cho WebSocket. Đã sửa ở 3 tầng: (1) `services/notify/internal/transport/httpapi/router.go` bỏ `auth()` khỏi route WebSocket; (2) `services/gateway-bff` thêm cờ `Route.TokenInQuery` để đọc token từ query string; (3) `statusRecorder` ở `services/notify` hiện thực `http.Hijacker` (trước đó không có nên WebSocket upgrade trả 500). Thêm `ws: true` cho proxy Vite. Đã kiểm chứng 101/401 qua Gateway, Vite và Nginx thật |
| 5 | Chưa có Terraform / K8s manifests | Đã xử lý | **Phiên 24.** Đã viết đầy đủ `infra/terraform/`: namespace, module service, 4 dịch vụ Go + Web App, Ingress, NetworkPolicy, script tạo Secret. Xem mục 4.5. Chưa chạy `apply` vì máy dev chưa có cụm K8s |
| 6 | Test tích hợp Rust cần hạ tầng | Đã xử lý | Chạy `cargo test` cho cả 5 crate với env trỏ tới PostgreSQL/Valkey/ClickHouse thật — toàn bộ xanh (phiên 20, xác nhận lại ở phiên 23) |
| 7 | Hợp đồng `gw:tv:` giữa IAM và Gateway chỉ bằng quy ước | Thấp | Hai service có `go.mod` riêng nên không dùng package chung. Hợp đồng được ghi ở mục 2.2.1 và trong chú thích cả hai file `valkeycache`. Đổi tiền tố key phải sửa cả hai |
| 8 | Test tích hợp Go cần PostgreSQL thật | Đã xử lý | PostgreSQL chạy trong Compose; `go test ./...` cho IAM và Leads đều xanh (phiên 20) |
| 9 | Phễu chuyển đổi tính theo trạng thái hiện tại | Đã xử lý | Lead đã chuyển đổi rời khỏi nhóm trạng thái nên rơi khỏi phễu. Sửa ở phiên 20: tính bước cao nhất từng đạt dựa trên `lead_activities` |
| 10 | Mốc ngày `nil` trong interface `any` | Đã xử lý | Đóng gói con trỏ nil vào `any` tạo interface khác nil ⇒ SQL luôn lọc với NULL ⇒ 0 dòng. Đổi sang `*time.Time` (phiên 20) |
| 11 | Tách cổng Gateway chỉ theo tiền tố, không theo method | Đã xử lý | Màn hình chỉ đọc ở cổng CRM (chính sách phân bổ, cây tổ chức) bị 403; mở nguyên prefix thì thao tác ghi lọt sang cổng nghiệp vụ. Đã thêm `RouteSpec.Methods` (phiên 20) |
| 12 | `pool_access_scopes` và `pool_rate_limit_policies` không có API public | Đã xử lý | Đây là cấu hình nội bộ. `scripts/seed-demo.ps1` ghi trực tiếp qua `psql`; màn hình `/crm/pool` trả 403 nếu thiếu dữ liệu này (phiên 20) |
| 13 | Access token của kênh WebSocket bị ghi vào log của Nginx | Đã xử lý | Phiên 21 thêm `access_log off` cho block WebSocket. **Phiên 23 phát hiện `access_log off` không đủ**: `error_log` ghi `$request` (dòng request đầy đủ, gồm query string) nên token vẫn rò rỉ mỗi lần upstream lỗi. Đã chuyển hẳn sang header `Sec-WebSocket-Protocol` — token không còn nằm trong dòng request nên Nginx không thể ghi nó. Đã kiểm chứng bằng Nginx thật trỏ vào upstream lỗi: log không chứa `token=` |
| 14 | `usePortalRedirect` không được gọi trong `AppShell` (cổng CRM) | Đã xử lý | Chỉ `AdminShell` gọi. CEO đăng nhập ở `/crm/login` bị giữ nguyên bundle CRM. Đã bổ sung `usePortalRedirect("crm")` (phiên 21) |
| 15 | Consumer `samsa` rơi vào vòng lặp rebalance nếu group Kafka còn thành viên cũ | Đã xử lý | `samsa` 0.1.8 **không kiểm tra `error_code`** của `JoinGroup`/`SyncGroup` nên bỏ qua lỗi broker và join lại vô hạn → `AssignmentStrategyNotSupported("")`. `scripts/run-native.ps1` đã thêm bước `Clear-KafkaConsumerGroups` xóa group cũ trước khi khởi động lại (phiên 21). **Phiên 23**: đã sửa tận gốc — `AssignmentStrategyNotSupported` được phân loại là lỗi tạm thời và consumer tự vào lại nhóm (mục 2.4.1) |
| 16 | Chưa có client WebSocket ở frontend — `web/src` không có mã nào kết nối `/api/v1/ws/notify` | Đã xử lý | Đã thêm `web/src/shared/api/ws-client.ts` (`NotifySocket`) và `web/src/shared/hooks/useNotifySocket.ts`. Hook gọi trong `AppShell` và `AdminShell` (phiên 22) |
| 17 | Badge thông báo không cập nhật realtime — `Hub.PushUnreadCount` tồn tại nhưng không ai gọi | Đã xử lý | `service.PushSender` đã thêm `PushUnreadCount`; `Service.refreshBadge` gọi nó sau khi đọc PostgreSQL. `Topbar` hiển thị badge số chưa đọc trên chuông (phiên 22) |
| 18 | Consumer Kafka chết vĩnh viễn khi gặp lỗi broker tạm thời | Đã xử lý | **Phiên 23.** `Consumer.Run` (Notify) và `chay` (Distribution, SLA) trả về lỗi ngay khi broker trả lỗi tạm thời ⇒ consumer chết, mọi sự kiện nằm im trong topic, không có lỗi nào hiện ra ngoài ngoài log. Đã sửa ở cả 3 tầng (mục 2.4.1), có test bảo vệ. Đã kiểm chứng: restart broker Kafka ⇒ cả 3 group còn sống, lead mới vẫn được xử lý |
| 19 | Refresh token chưa có cơ chế xoay vòng (chỉ làm mới phiên trong Valkey) | Đã xử lý | **Phiên 24.** Đã hiện thực đầy đủ `yeucau.md` §5.4: refresh token xoay vòng gắn `device_id`, lưu dạng hash SHA-256 trong PostgreSQL, cookie `HttpOnly` + `Secure` + `SameSite=Strict`, phát hiện trình lại (reuse) ⇒ thu hồi cả họ phiên. Xem mục 2.2.2 |
| 20 | Cookie refresh token dùng `__Host-` + `Secure` ⇒ không dùng được trên HTTP thuần | Đã xử lý | **Phiên 24.** Thêm `IAM_REFRESH_COOKIE_NAME` và `IAM_REFRESH_COOKIE_INSECURE`. Trình duyệt bỏ qua cookie `Secure` trên kết nối không mã hoá, nên môi trường dev HTTP phải đổi tên cookie và tắt `Secure`. Môi trường thật giữ nguyên mặc định |
| 21 | Chưa có tài khoản System Admin tách biệt với tài khoản nghiệp vụ | Đã xử lý | **Phiên 25.** `yeucau.md` §2.1 yêu cầu Strict Identity Separation. Đã có bảng `system_admins`, luồng đăng nhập 2 bước (mật khẩu argon2id + TOTP), JWT issuer riêng `apex-admin-system`, cổng `/api/v1/admin/*` chỉ nhận token quản trị. Xem mục 2.2.3 |
| 22 | Mật khẩu bị băm bằng bcrypt ở vài nơi | Đã xử lý | **Phiên 25.** Yêu cầu cấm tuyệt đối dùng bcrypt. Đã thay bằng argon2id (m=65536, t=3, p=4) với định dạng PHC chuẩn; hash của thuật toán khác bị từ chối với `ErrAlgorithmMismatch`. Test `TestVerifyHashBCryptBiTuChoi` bảo vệ quy tắc |
| 23 | Frontend chưa có màn hình đăng nhập System Admin riêng | Đã xử lý | **Phiên 26.** Đã thêm `web/src/features/auth/admin-api.ts` (client API) và `web/src/features/auth/AdminLoginForm.tsx` (form 2 bước: mật khẩu → mã TOTP 6 chữ số, hiện URI `otpauth://` khi tài khoản chưa xác nhận 2FA). `LoginPage.tsx` đã nhúng form này. Kèm endpoint `POST /api/v1/admin/auth/logout` — trước đó không có, nên nút "Đăng xuất" ở cổng Admin gọi `/session/logout` (chỉ nhận token nghiệp vụ) và **không thu hồi được** token quản trị. `Topbar.tsx` giờ chọn endpoint theo cổng đang chạy |
| 24 | Script kiểm chứng E2E có kỳ vọng sai về luồng refresh token | Đã xử lý | **Phiên 26.** Route `/api/v1/session/refresh` là route **công khai** (client gửi refresh token cookie, không gửi access token). Script cũ gửi `Authorization: Bearer` nên luôn nhận 401. Đã sửa: `Login()` gửi `X-Device-Id` (nếu không có thì IAM không cấp refresh token), `Get-RefreshToken` đọc cookie từ header `Set-Cookie` (cookie là HttpOnly nên JS không đọc được), và thêm ca kiểm chứng **dùng lại refresh token cũ phải bị từ chối 401** |
| 25 | Binary trong `.run/` có thể cũ hơn mã nguồn → kiểm chứng E2E báo lỗi giả | Đã xử lý | **Phiên 26.** Gateway chạy trên cổng 8080 là bản build 11:18 sáng (trước khi route refresh được thêm), nên `POST /api/v1/session/refresh` trả 401 dù code đã đúng. Đã build lại và restart → mọi kiểm chứng đều đạt. **Quy tắc:** luôn build lại và restart service trước khi chạy script kiểm chứng, và đối chiếu `StartTime` của process với `LastWriteTime` của file `.exe` |
| 26 | Chưa có test trình duyệt thật (Playwright/Cypress) | Chưa xử lý | Frontend mới chỉ kiểm chứng ở mức build + typecheck + unit test (**38 test** sau phiên 30). Chưa có bộ test end-to-end trên trình duyệt cho luồng đăng nhập CRM/Admin và các màn hình mới. **Phiên 30** đã kiểm chứng thủ công bằng trình duyệt thật (đăng nhập 2FA System Admin, tạo link đăng ký, mở `/account`, `/leads/branch`, chi tiết thông báo) nhưng chưa tự động hoá |
| 27 | Chưa build được Docker image cho 4 service Go | Chưa xử lý | Docker Desktop trên máy dev chỉ có 2 GB RAM / 2 CPU nên `go build` trong container bị treo. `infra/docker/*/Dockerfile.rl` đã có sẵn. Image `apex-iam:local` đã build được ở phiên 24; các image còn lại cần máy build riêng |
| 28 | Khi nhân sự nghỉ việc, lead của họ bị mất khỏi hệ thống hoặc bị giao nhầm cho người khác | Đã xử lý | **Phiên 27.** Triển khai ORPHAN_HOLD: migration `0013_orphan_hold.sql`, consumer Kafka `crm.iam.user_deactivated` (group `apex-leads-orphan`), domain/repository/service/HTTP ở `services/leads/internal/{domain,repository,service,transport/httpapi}/orphan.go`. Lead bị treo **không** đi vào kho số và **không** hiện cho nhân sự khác trong nhánh. Xem mục 2.3.1 |
| 29 | Chính sách phân bổ không tìm được người nhận ⇒ lead bị loại khỏi hệ thống | Đã xử lý | **Phiên 27.** Hộp thư chia thủ công: migration `0014_lead_holds.sql` (bảng `lead_holds`), đầy đủ domain/repository/service/HTTP ở `services/leads/internal/{domain,repository,service,transport/httpapi}/hold.go`, và engine Rust `crates/apex-routing-rs/src/phan_bo.rs` (`Decision::HoldForManual` + `cho_lead_vao_hop_thu`). Xem mục 2.3.2 |
| 30 | Lọc thông báo theo nhóm luôn lỗi 400 ⇒ "Không tải được thông báo" | Đã xử lý | **Phiên 28–29.** `unread-count` trả khoá nhóm rút gọn (`data`, `hr_sla`…) nhưng `ListNotifications` chỉ chấp nhận 7 mã danh mục chuẩn ⇒ 400. Đã thêm `domain.ResolveCategoryFilter` (nhận cả mã chuẩn lẫn nhóm gộp), đổi SQL sang `category = ANY($x::text[])`, và `unread-count` trả kèm metadata nhóm để frontend không phải tự map. Đã kiểm chứng: cả 5 nhóm + 7 mã chuẩn trả 200, mã lạ vẫn 400 |
| 31 | Quyền suy luận cứng từ cấp bậc — không ẩn quyền chưa được cấp, cấp trên không gỡ được quyền cấp dưới | Đã xử lý | **Phiên 29.** Quyền theo nút tổ chức: migration `0011_org_node_capabilities`, `domain.ResolveNodeCapabilities`, service `GetNodeCapabilityView`/`SetNodeCapability`, 2 endpoint `GET`/`PUT /api/v1/org-nodes/{id}/capabilities`. Quyền theo nút **ghi đè** quyền mặc định trong manifest. Đã kiểm chứng bằng HTTP thật: cấp trên `DENY` ⇒ mục menu của cấp dưới **biến mất**. Xem mục 2.2.4 |
| 32 | Chưa có trang quản lý tài khoản nhân sự, không có chỗ chia sẻ link đăng ký | Đã xử lý | **Phiên 29.** `web/src/pages/admin/AccountManagementPage.tsx` tại `/admin/users`: bảng nhân sự + panel hồ sơ (duyệt bước 1, kích hoạt, vô hiệu hóa, tái tuyển dụng, chuyển đơn vị) + hộp thoại tạo/chia sẻ link đăng ký (token trả một lần, có nút sao chép). Backend `POST /api/v1/invitations` đã có sẵn từ trước |
| 33 | Chưa có trang đọc thông báo riêng — chỉ có panel trong danh sách | Đã xử lý | **Phiên 28–29.** `web/src/pages/shared/NotificationDetailPage.tsx` tại `/notifications/$notificationId` (cả hai cổng): bố cục 70/30, khu vực dự phòng sự kiện trực tiếp, thanh hành động dính đáy trên mobile |
| 34 | Xoá bản ghi cấp quyền ghi `previous_effect = NULL` sai lệch | Chưa xử lý | **Phiên 29.** `ClearNodeCapability` ghi nhật ký với `previous_effect = NULL` thay vì đọc giá trị thật trước khi xoá. Ảnh hưởng nhỏ (chỉ lịch sử kiểm toán) nhưng nên sửa cho chính xác |
| 35 | Panel quyền không tự làm mới khi quyền ở nút khác thay đổi | Thấp | **Phiên 29.** Cache React Query của nút đang xem không bị vô hiệu hoá khi nút khác (cha/tổ chức) đổi quyền. Người dùng phải tải lại trang mới thấy. Backend đã đúng — `ResolveNodeCapabilities` tính lại từ gốc mỗi lần đọc |
| 36 | Frontend lưu chung một khoá `sessionStorage` cho cả token nghiệp vụ và token System Admin ⇒ cụm lỗi 403/401 | Đã xử lý | **Phiên 30.** `AdminLoginForm` ghi token quản trị vào khoá `apex.access_token` của app nghiệp vụ ⇒ `/session/manifest` 403, `/ws/notify` 401 + reconnect liên tục, `POST /api/v1/invitations` 403. Đã tách: `apex.admin.access_token` + `admin-client.ts` + `adminFetch`; `AdminLoginForm` chuyển tới `/system-admin`. Xem mục 5.4 |
| 37 | `socket.close()` khi socket còn `CONNECTING` ⇒ cảnh báo "WebSocket is closed before the connection is established" + bão lỗi | Đã xử lý | **Phiên 30.** React 19 StrictMode double-mount effect làm socket vừa tạo xong bị đóng. Đã đóng trễ sau khi bắt tay (listener `open` `{ once: true }`) và thêm lùi luỹ tiến 3s→6s→12s, chặn trần 60 giây. Xem mục 5.5 |
| 38 | Nút đăng xuất chọn endpoint theo đường dẫn ⇒ CEO ở cổng Admin gọi `/admin/auth/logout` bằng token nghiệp vụ | Đã xử lý | **Phiên 30.** `Topbar` chỉ render trong khung nghiệp vụ (`AppShell` + `AdminShell`) — kể cả khi CEO/HR dùng cổng Admin. Đã đổi sang chọn theo **token đang có**. Bảng điều khiển System Admin có header riêng, không dùng `Topbar` |
| 39 | Chưa có trang tài khoản cá nhân cho mỗi người dùng | Đã xử lý | **Phiên 30.** `web/src/pages/shared/AccountProfilePage.tsx` tại `/account` (cả hai cổng): Bento grid 4 ô — thông tin cá nhân, phiên đăng nhập, quyền hiệu lực (chỉ hiển thị, không tự quyết quyền), cờ tính năng. Link từ Sidebar, Topbar và bảng lệnh Ctrl+K. Xem mục 5.6 |
| 40 | Chưa có đường đăng ký không cần Google ⇒ không kiểm chứng được vòng đời "duyệt → thông báo đặt mật khẩu" trên máy dev | Đã xử lý | **Phiên 31.** Thêm `POST /api/v1/invitations/dev-accept` — chạy **cùng use case thật** `SignupWithInvite`, chỉ mở khi `IAM_DEV_LOGIN_ENABLED=true`, còn lại trả 404. Môi trường thật phải bảo đảm biến này không tồn tại. Xem mục 2.2.5.E |
| 41 | Chưa có test trình duyệt thật cho luồng "được duyệt → bấm thông báo → đặt mật khẩu → đăng nhập email/mật khẩu" | Chưa xử lý | **Phiên 31.** Luồng này **đã** kiểm chứng qua HTTP thật (`scripts/verify-password-setup-notification.ps1` 6/6 bước) và bằng test tích hợp PostgreSQL (`password_notification_integration_test.go`, 2 test). Còn thiếu phần kiểm chứng bằng trình duyệt thật — cùng hạng mục với mục 26 |
| 42 | Consumer Kafka của Trung tâm Thông báo **chết vĩnh viễn** khi broker chậm ⇒ thông báo đặt mật khẩu không bao giờ tới, không có lỗi nào hiện ra | Đã xử lý | **Phiên 32.** `kgo.ErrGroupSession` bọc lỗi socket timeout, không được `kerr.IsRetriable` đánh dấu ⇒ `laiLoiTamThoi` trả false ⇒ consumer chết. Đã sửa 2 lớp: (1) `laiLoiTamThoi` nhận diện `kgo.ErrGroupSession`, `os.ErrDeadlineExceeded`, `net.Error.Timeout()`; (2) `main.go` bọc consumer trong vòng lặp giám sát dựng lại client sau 3 giây. Test hồi quy: `TestKhôngVàoĐượcNhómConsumerĐượcCoiLàTạmThời`. Xem mục 2.2.5.G |
| 43 | Hai script kiểm chứng admin vỡ khi 2FA đã bật (server không trả lại bí mật TOTP) | Đã xử lý | **Phiên 32.** `verify-admin-login.ps1` và `verify-admin-gateway.ps1` lấy mã TOTP từ lệnh seed `admin-totp-code` (chỉ đọc) khi bước một không trả `totp_secret`. `verify-admin-gateway.ps1` sửa cổng mặc định `8090` → `8080` |
| 44 | Link đăng ký chia sẻ trỏ tới `/signup` nhưng **không có route này** ⇒ người được mời thấy "Not Found" | Đã xử lý | **Phiên 32.** Thêm `web/src/pages/shared/SignupPage.tsx` (chỉ nút Google, 3 trạng thái: thiếu mã mời / có nút Google / đã ghi nhận hồ sơ chờ duyệt), route `/crm/signup` + `/admin/signup`, và `registrationPath(token, portal)` trả `/{portal}/signup?invite=<token>`. Xem mục 2.2.5.E2 |
| 45 | 9 tài khoản mẫu **chưa có mật khẩu** ⇒ không kiểm chứng được luồng "đăng nhập bằng email + mật khẩu" trên máy dev (Google OAuth thật chưa có client) | Đã xử lý | **Phiên 33.** Thêm `scripts/seed-staff-passwords.ps1` — đặt mật khẩu qua **API thật** (`PUT /api/v1/users/{id}/password`), đặt cho 11 tài khoản. Xác nhận `POST /api/v1/auth/login-password` trả 200 và đăng nhập trên trình duyệt thành công. Mật khẩu mẫu: `NhanVien@Apex2026` |
| 46 | Không có cơ chế bật/tắt chức năng chi tiết theo **toàn cây / nút tổ chức / tài khoản** — quyền chỉ gán ở tầng nút (phiên 29) | Đã xử lý | **Phiên 34.** Ma trận quyền 3 tầng: TREE (nút gốc) > NODE (nút + nhánh con) > USERS (tài khoản), 10 module là capability thật có thể GRANT/DENY ở mọi phạm vi, cơ chế khoá `ApplyModuleGates` tắt mọi quyền hành động của module đang đóng. 4 lớp chặn (menu → route guard → Gateway 403 → service 403). Đã kiểm chứng thật qua HTTP (`scripts/verify-capability-matrix.ps1` 10/10 bước). Xem mục 2.2.6 |
| 47 | Truy vấn phạm vi tầng NODE lấy **ngược** chiều cây ⇒ tắt quyền ở nút con cũng ảnh hưởng người ở nút cha | Đã xử lý | **Phiên 34.** `ListUsersByCapabilityScope` dùng `org_path @> $2::ltree` (A là tổ tiên của B) ⇒ trả về tài khoản ở *trên* nhánh đã chọn, gồm cả CEO ở `t1`. Đúng phải là `$2::ltree @> org_path`. Đã sửa và kiểm chứng: tắt ở `t1.m4` chỉ ảnh hưởng **1** tài khoản (trước khi sửa là 2) |
| 48 | Xoá cấu hình quyền ở tầng NODE/TREE ghi `effect = ''` ⇒ vi phạm ràng buộc `CHECK` của DB | Đã xử lý | **Phiên 34.** Thêm helper `setOrClearNodeCapability` — `effect` rỗng thì **xoá bản ghi** thật (đưa về kế thừa), không ghi effect rỗng. Áp dụng chung cho cả tầng TREE và NODE |
| 49 | Service Thông báo chưa tự kiểm tra quyền — chỉ Gateway chặn | Đã xử lý | **Phiên 34.** Thêm `services/notify/internal/service/capability.go` (`requireCapability`) + `Actor.Can`/`Actor.Capabilities`; `CreateBroadcast` cần `notification.broadcast`, `SetPolicy` cần `notification.policy.configure` (+ `notification.policy.manage_subordinates` khi đặt cho cấp dưới). Gọi thẳng service không qua Gateway cũng bị chặn |
| 50 | Cấp quản lý ở cổng CRM **không tạo được link mời** và **không duyệt được hồ sơ bước 1** — vì route bị giới hạn cổng `PortalAdmin` và tất cả thao tác nhân sự gộp chung một quyền `hr.manage` | Đã xử lý | **Phiên 35.** `yeucau.md` §2.4.B.1: L4 trở lên được phép tạo link mời + duyệt bước 1. Tách module `module.hr` thành 4 quyền: `hr.manage` (HR + CEO), `hr.invite.create`, `hr.approve`, `hr.personnel.manage` (cấp quản lý L1..L4 + HR). Bỏ giới hạn cổng khỏi `/api/v1/invitations` và `/api/v1/users/*`; quyền do `RequiredCapabilities` + kiểm tra nhánh ở tầng service bảo đảm. Thêm `Route.Matches(path)` để phân biệt các subpath `{id}`. Xem mục 2.2.7 |
| 51 | Gateway không phân biệt được các subpath `/api/v1/users/{id}/<hành động>` — mọi subpath rơi vào cùng route `/api/v1/users` | Đã xử lý | **Phiên 35.** Thêm `Route.Matches(path)` + `hasPathPattern` — route có thẻ `{...}` khớp theo mẫu (mỗi thẻ = đúng MỘT segment), route không có thẽ khớp theo tiền tố trên ranh giới segment. Bảng định tuyến khai báo 10 route con của `/api/v1/users/{id}` với quyền khác nhau |
| 52 | Đăng nhập System Admin chỉ ra **trang cấu hình**, tưởng là lỗi đăng nhập | Đã xử lý | **Phiên 36.** `SystemAdminConsolePage` chỉ có một màn hình hồ sơ + bảo mật + phiên ⇒ không có bảng điều khiển quản trị thật. Đã viết lại thành **4 tab** (Tổng quan / Công ty & Tổng Giám Đốc / Tài khoản quản trị / Bảo mật & Cấu hình), bổ sung `SystemAdminAccountsPanel.tsx`, và bổ sung 3 endpoint quản lý toàn hệ thống (`GET /admin/overview`, `GET /admin/trees`, `POST /admin/trees`). Xem mục 2.2.8 |
| 53 | Cổng nghiệp vụ mang nhãn *"Cổng quản trị hệ thống"* — **trùng tên với System Admin**, là nguồn gây nhầm lẫn giữa 2 vai trò | Đã xử lý | **Phiên 36.** `AdminHomePage` đổi tiêu đề thành **"Quản lý doanh nghiệp"** + dòng *"Phạm vi: công ty của bạn. Quản lý toàn hệ thống (tạo công ty, quản lý tài khoản quản trị) thuộc về System Admin tại cổng quản trị hệ thống."* Bảng điều khiển System Admin cũng có khối "Phạm vi trách nhiệm" nêu rõ khác biệt hai loại tài khoản |
| 54 | Thông báo lỗi khi token hết hiệu lực hiển thị *"Yêu cầu thất bại với mã 401"* — không nói rõ phiên đã hết hạn, người dùng không biết phải đăng nhập lại | Chưa xử lý | **Ghi nhận ở phiên 36.** Gặp khi đổi mật khẩu (token bị thu hồi) nhưng người dùng vẫn ở trang bảng điều khiển. `web/src/shared/api/client.ts` và `admin-client.ts` nên hiển thị thông báo tiếng Việt kiểu *"Phiên đã hết hạn, vui lòng đăng nhập lại"* và chuyển về trang đăng nhập. Ngoài phạm vi yêu cầu tách 2 cổng nên chưa sửa |
| 55 | `web/vite.config.ts` plugin `dualEntryPlugin` chỉ trả HTML khi request có header `Accept: text/html` — script kiểm chứng gọi bằng `Invoke-WebRequest` (mặc định `Accept: */*`) nhận **404** dù Vite vẫn chạy | Chưa xử lý | **Ghi nhận ở phiên 36.** Dễ gây chẩn đoán nhầm "web đã chết". Script kiểm chứng phải thêm `-Headers @{ Accept = "text/html" }`. Cân nhắc nới điều kiện trong plugin để request không có header `Accept` cũng trả HTML |
| 56 | Ghi chính sách phân bổ từ giao diện trả **500** (`SQLSTATE 23502`) — cột `locked_levels` có ràng buộc `NOT NULL` nhưng JSON `null` biến thành SQL `NULL` | Đã xử lý | **Phiên 37.** `services/iam/internal/service/distribution.go` — `UpsertDistributionPolicy` chuẩn hoá `in.LockedLevels == nil` thành `[]int{}` trước khi ghi. Kiểm chứng lại bằng `scripts/verify-admin-tree.ps1` (bước ghi chính sách) và từ giao diện (tab "Phân bổ data") |
| 57 | `AdminTreeActor` để trống `UserID` ⇒ `Actor.Authorize()` thất bại ⇒ **403** khi System Admin thao tác trên cây | Đã xử lý | **Phiên 37.** `services/iam/internal/service/admin_tree.go` — `adminTreeActor` tra **CEO gốc của cây** (`treeRootCEO`) để đóng vai trò nghiệp vụ, đồng thời ghi `actor_admin_id` = tài khoản quản trị thật vào nhật ký kiểm toán. Kiểm chứng: `admin_tree_integration_test.go` 8/8 PASS |
| 58 | Frontend **không giải thích** quy tắc "nút chỉ được cấp quyền khi nút cha đã có" ⇒ người dùng bấm "Cấp" thì gặp lỗi 400 mà không hiểu vì sao | Đã xử lý | **Phiên 37.** `web/src/pages/admin/system/SystemAdminTreePanel.tsx` — thêm dòng giải thích ngay trên khung "Quyền theo nút tổ chức", và giữ nguyên **lý do do backend trả về** trong thông báo lỗi thay vì thông báo chung chung. Kiểm chứng trên trình duyệc thật: cấp ở nút con khi cha chưa có ⇒ thông báo nêu đúng *"nút cha chưa có quyền"* |
| 59 | Service Lead **không khởi động được** sau khi tách danh mục trạng thái theo cây: *"chèn danh mục trạng thái mặc định: người dùng không thuộc cây tổ chức nào: không đủ quyền"* | Đã xử lý | **Phiên 38.** `Actor.Authorize()` chặn `TreeID <= 0`, nhưng `SystemActor()` dùng `TreeID = 0` — cây mẫu chứa danh mục trạng thái và luật SLA mặc định. Thao tác tự động lúc khởi động nhắm vào cây mẫu nên bị từ chối oan. `services/leads/internal/domain/actor.go` — thêm ngoại lệ: chỉ **người dùng hệ thống** (`domain.SystemUserID`) được phép trỏ tới cây mẫu; mọi tài khoản thật vẫn phải có `TreeID > 0`; `TreeID < 0` vẫn bị từ chối. Test hồi quy: `services/leads/internal/domain/actor_test.go` (4 test) |
| 60 | Cấu hình `LEADS_INTERNAL_TOKEN` / `NOTIFY_INTERNAL_TOKEN` **chưa có** trong compose và script chạy ⇒ tính năng quản trị xuyên cây không dùng được trên máy dev | Đã xử lý | **Phiên 38.** Thêm vào `infra/compose/docker-compose.app.yml` (cả 3 service liên quan), `infra/compose/.env.example` (có hướng dẫn sinh bằng `openssl rand -hex 32`), và `scripts/run-native.ps1`. Sinh giá trị thật cho máy dev trong `infra/compose/.env` (file này không commit) |
| 61 | Cây mẫu (tree 0) chứa **36 trạng thái rác** mã `SLAT…` do các lần chạy thử trước ⇒ `SyncTreeCatalog` nhân bản sang **mọi cây**, mỗi cây có 50 trạng thái thay vì 14 | Đã xử lý | **Phiên 38.** Đây là **dữ liệu thử nghiệm còn sót**, không phải lỗi mã: `adminTreeID` và `AdminCreateTreeStatus` đều chặn `treeID <= 0` nên code hiện tại không ghi được vào cây mẫu. Đã dọn `statuses` + `status_sla_rules` + `sla_trigger_log` trong DB dev ⇒ cây mẫu còn 14 trạng thái / 2 luật SLA đúng mặc định. **Lưu ý vận hành:** bộ mẫu chỉ nên chứa danh mục mặc định; mọi trạng thái tùy chỉnh phải nằm ở cây thật |
| 62 | `scripts/run-native.ps1` **báo sai** service Lead hỏng ngay sau khi khởi động: dòng *"Lead KHONG PHAI http://127.0.0.1:8082/healthz (Unable to connect to the remote server)"* trong khi service chạy bình thường | Đã xử lý | **Phiên 38.** Bước kiểm chứng trong script gọi `Invoke-WebRequest` **một lần duy nhất**, không có vòng lặp chờ. Service Lead chạy migration (`0015_status_theo_cay.sql`) trước khi lắng nghe ⇒ cần thêm vài giây ⇒ lần kiểm chứng tới sớm báo hỏng oan. Đã sửa `scripts/run-native.ps1`: mỗi service được thử tối đa **60 giây**, poll mỗi **2 giây**, chỉ báo đỏ khi hết thời gian chờ. Kiểm chứng lại: `Lead 200`, và toàn bộ 4 service Go trả 200 |
| 63 | Tài liệu trên remote công khai (`apexfintech`) **nhắc tới file nội bộ** (`yeucau.md`, `.ai/`, `AGENTS.md`, `docs/PENDING-QUESTIONS*`) — dù các file đó đã bị loại khỏi cây | Đã xử lý | **Phiên 41.** ~35 tham chiếu trong `docs/*.md` + 6 trong `README.md` + 1 trong `infra/terraform/README.md`. Sửa bằng cách đổi `` `yeucau.md` §X `` → `yêu cầu nghiệp vụ §X` (giữ số mục) và bỏ hẳn các dòng trỏ file bị loại. Kiểm chứng trên **cây đã đẩy** (`git worktree add --detach apexfintech/main`): 0 tham chiếu trong mọi file `.md`. Xem mục 4.6 |
| 64 | ~250 tham chiếu `yeucau.md` còn trong **comment mã nguồn** (Rust/Go/TS/SQL/YAML/PS1) — cũng được đẩy lên remote công khai | Chưa xử lý | **Ghi nhận ở phiên 41.** PO **chủ động chọn giữ lại** (dấu vết truy xuất nguồn, không phải thông tin công khai). Nếu sau này đổi ý: thay theo cùng cách đã làm với tài liệu — `yêu cầu nghiệp vụ §X`. Lưu ý: `scripts/sync_remotes.py` **phải** giữ nguyên danh sách `EXCLUDED_PATHS` (đó là logic chức năng, không phải tài liệu) |

## 8. Việc còn lại của Giai đoạn 1

Ưu tiên theo thứ tự:

1. **Kiểm chứng `terraform apply` trên cụm K8s thật** — manifest đã viết nhưng chưa chạy thử.
2. **Test trình duyệt thật (Playwright)** cho luồng đăng nhập CRM/Admin và các màn hình mới.
3. **Chạy thử hệ thống bằng Docker image** thay vì tiến trình native (image `apex-iam` đã build xong, 3 image còn lại cần máy build riêng).
4. **Test lưu lượng** (đã tạm dừng theo yêu cầu).
5. **Test hồi quy frontend (React) cho bảng điều khiển System Admin** — `SystemAdminConsolePage`, `SystemAdminCompaniesPanel`, `SystemAdminAccountsPanel` hiện mới kiểm chứng bằng trình duyệt thật + test backend, chưa có test hồi quy tự động (phiên 36).
6. **Tạo chính sách phân bổ mẫu trên máy dev** — bảng `distribution_policies` đang **rỗng** (phiên 42). Không có chính sách thì lead mới dừng ở nút gốc `t1` và chờ phân bổ thủ công ⇒ **chưa kiểm chứng được** dòng chảy cascade đa tầng (mục 2.3.3) trên máy dev. Cần chốt: chính sách ở nút nào, `routing_mode` nào, đích đến đâu.

Đã xong: Grafana dashboard cho Gateway (phiên 24), test tự động cho nhánh
deactivate/reactivate (phiên 26), Git track Terraform + dashboard (phiên 26),
ORPHAN_HOLD + hộp thư chia thủ công (phiên 27), hạn phiên 360 ngày +
quản lý nhân sự + đăng nhập mật khẩu + thông báo đặt mật khẩu (phiên 31).

### 8.1 Tài khoản dùng để thử (sẵn sàng)

Sau khi chạy `scripts/run-native.ps1` (lệnh này tự seed lại cây tổ chức và tài khoản
mẫu), hệ thống có sẵn các tài khoản dưới đây.

**Đăng nhập phát triển** — ô "Email nội bộ" trên trang đăng nhập, chỉ hiện khi
`IAM_DEV_LOGIN_ENABLED=true` (mặc định trong `run-native.ps1`):

| Email | Cấp | Khối | Cổng | Menu thấy được |
|---|---|---|---|---|
| `ceo@apex.test` | L1 | Điều hành | Admin | Tổng quan, Trạng thái & Luật SLA, Nhật ký kiểm toán, Phát thông báo & Bảo trì, Cây tổ chức, Cờ tính năng, Phân bổ Data & Khóa xuyên tầng, Marketing & Hoa hồng, Thông báo, **Quản lý Tài khoản** |
| `gd.kd@apex.test` | L2 | Kinh doanh | CRM | Tổng quan, Data của tôi, Data nhánh, Kho số, Phân bổ data, Khách hàng, Marketing & Hoa hồng, Thông báo |
| `truong.phong@apex.test` | L3 | Kinh doanh | CRM | như trên + **Quản lý Tài khoản** (phiên 35) |
| `truong.nhom@apex.test` | L4 | Kinh doanh | CRM | như trên + **Quản lý Tài khoản** (phiên 35) |
| `sale1@apex.test` | L5 | Kinh doanh | CRM | Tổng quan, Data của tôi, Kho số, Khách hàng, Thông báo |
| `sale2@apex.test` | L6 | Kinh doanh | CRM | Tổng quan, Data của tôi, Kho số, Khách hàng, Thông báo |
| `marketing@apex.test` | L3 | Marketing | CRM | Tổng quan, Data của tôi, Data nhánh, Kho số, Phân bổ data, Khách hàng, Marketing & Hoa hồng, Thông báo |
| `vanhanh@apex.test` | L3 | Vận hành | CRM | như trên |
| `hr@apex.test` | L3 | Nhân sự | Admin | Tổng quan, **Quản lý Tài khoản**, Trạng thái & Luật SLA, Nhật ký kiểm toán, Phát thông báo & Bảo trì, Cây tổ chức, Cờ tính năng, Marketing & Hoa hồng, Thông báo |

Cây tổ chức 8 nút: `t1` Tổng Giám đốc → `t1.d2` Ban Kinh doanh → `t1.d2.d3` Phòng
Kinh doanh 1 → `t1.d2.d3.d4` Nhóm Kinh doanh 1 → `t1.d2.d3.d4.d5` Nhóm Kinh doanh 2;
`t1.m4` Phòng Marketing; `t1.n4` Phòng Nhân sự; `t1.v4` Khối Vận hành.

**System Admin** — tách hoàn toàn khỏi cây tổ chức (bảng `system_admins`, JWT issuer
`apex-admin-system`), đăng nhập 2 bước mật khẩu → TOTP:

- Email: `admin@apex.test`
- Mật khẩu: `QuanTriHeThong@2026`
- Bí mật TOTP hiện tại: `2B6LOYP4PRDTYYYJLKMTLDY3OWOODJAF` (base32, 30 giây, 6 chữ số)

> **Lưu ý:** bí mật TOTP trên đã được sinh lại bằng `iam-seed.exe reset-admin-totp` ở phiên
> 29 (lý do: server **không** trả lại bí mật sau lần xác nhận đầu tiên — đúng nguyên tắc
> bảo mật — nên `scripts/verify-admin-login.ps1` dừng ở bước 1). Khi cần mã TOTP mới:
> chạy `iam-seed.exe reset-admin-totp` với `IAM_DATABASE_URL` và `IAM_ADMIN_TOTP_KEY`
> trỏ đúng DB; lệnh in ra bí mật mới và thu hồi mọi phiên đang mở.

> **Phân biệt hai loại tài khoản khi kiểm thử (phiên 30).** Tài khoản **nghiệp vụ**
> (`ceo@apex.test`…) đăng nhập bằng ô "Email nội bộ" ở `/crm/login` hoặc `/admin/login`
> ⇒ vào khung nghiệp vụ, dùng token `apex.access_token`. Tài khoản **System Admin**
> (`admin@apex.test`) đăng nhập bằng form "Đăng nhập quản trị" (mật khẩu + TOTP)
> ⇒ vào `/admin/system-admin`, dùng token `apex.admin.access_token`.
> **Hai khoá token này tách biệt** — xem mục 5.4. Đăng nhập System Admin **không**
> được đưa người dùng vào khung nghiệp vụ, và ngược lại.

Đã kiểm chứng thật (HTTP, phiên 29): bước 1 trả `PASSWORD_OK`, mật khẩu sai → **403**,
bước 2 trả `COMPLETE` + access token, `/api/v1/admin/me` trả đúng admin, token quản trị
gọi route nghiệp vụ `/api/v1/me` → **401** (IAM chặn issuer khác).

**Đăng nhập bằng email + mật khẩu (phiên 31, cập nhật phiên 33).** Trang `/crm/login` và
`/admin/login` hiện cả Google SSO lẫn ô "Email + mật khẩu". Đăng ký **vẫn chỉ** Google.

- **Từ phiên 33, các tài khoản mẫu đều đã có mật khẩu** (đặt qua API thật bằng
  `scripts/seed-staff-passwords.ps1`) ⇒ ô "Email + mật khẩu" dùng được **ngay**:
  - Mật khẩu chung: `NhanVien@Apex2026` cho `ceo@apex.test`, `gd.kd@apex.test`,
    `hr@apex.test`, `marketing@apex.test`, `truong.phong@apex.test`,
    `truong.nhom@apex.test`, `vanhanh@apex.test`, `sale1@apex.test`, `sale2@apex.test`
    và các hồ sơ `nhanvu.thongbao.*` đã kích hoạt.
  - `sale2@apex.test` còn có thêm mật khẩu cũ `MatKhauNhanSu@2026` (đã bị thay khi
    chạy `verify-password-login.ps1`).
  - Muốn đặt lại mật khẩu cho bất kỳ ai: `/admin/users` → bấm tài khoản → "Đặt lại
    mật khẩu" (tăng `token_version` ⇒ thu hồi mọi phiên đang mở của người đó).
- Vẫn dùng được ô "Email nội bộ" (đăng nhập phát triển) nếu cần.

Dữ liệu demo (seed qua API thật bằng `scripts/seed-demo.ps1`): 23 lead, 7 khách hàng,
12 lead trong kho số, 3 chiến dịch marketing, 3 dòng chi phí quảng cáo, 3 dòng hoa
hồng, ~62 thông báo.

## 9. Lịch sử thay đổi file này

| Ngày | Phiên | Thay đổi |
|---|---|---|
| 2026-11-30 | 18 | Tạo file. Ghi trạng thái sau khi triển khai `services/gateway-bff`. |
| 2026-11-30 | 19 | Thêm `token_version` cho IAM: migration `0006_token_version`, claim `token_version` trong access token, tăng số thứ tự phiên khi nghỉ việc/tái tuyển dụng, ghi bản sao lên Valkey, đồng bộ lúc khởi động. Thêm mục 2.2.1 (hợp đồng giữa hai service). Cập nhật mục 7 và 8. |
| 2026-12-01 | 20 | Hoàn thiện toàn bộ API nghiệp vụ Giai đoạn 1 và chạy hệ thống bằng tiến trình native (không build Docker cho app). Xem mục 2.5, 5.1, 7, 8. |
| 2026-12-01 | 20b | Bổ sung phần còn lại của phiên 20: tách cổng Gateway theo HTTP method (`RouteSpec.Methods`), sửa 3 lỗi frontend (basepath lặp, đăng nhập sai cổng, đăng xuất không chuyển trang), dùng chung 3 màn hình giữa hai cổng, seed `pool_access_scopes` + `pool_rate_limit_policies`. Xem mục 2.1, 5.1, 5.2, 5.3, 7. |
| 2026-12-01 | 21 | Sửa kênh WebSocket `/api/v1/ws/notify` chưa bao giờ chạy được (route bọc `auth()` bắt header Bearer; `statusRecorder` thiếu `http.Hijacker`; Gateway chỉ đọc token từ header; proxy Vite thiếu `ws: true`). Thêm `Route.TokenInQuery`. Tắt access log của Nginx cho block WebSocket để không ghi access token. Bổ sung `usePortalRedirect("crm")` trong `AppShell`. Thêm test WebSocket cho notify + gateway và mục kiểm chứng WebSocket trong `scripts/verify-e2e.ps1`. Xem mục 2.4, 7. |
| 2026-12-01 | 22 | Viết client WebSocket ở frontend (`web/src/shared/api/ws-client.ts`, `web/src/shared/hooks/useNotifySocket.ts`). Thêm `PushUnreadCount` vào `service.PushSender` và gọi trong `refreshBadge` để badge thông báo cập nhật realtime. `Topbar` hiển thị badge số chưa đọc. Xem mục 2.4, 7. |
| 2026-12-01 | 23 | Chuyển xác thực WebSocket từ query string sang header `Sec-WebSocket-Protocol` (mục 2.4) — token không còn rò rỉ vào `error_log` của Nginx. Sửa consumer Kafka để tự phục hồi khi broker lỗi tạm thời, ở cả 3 tầng (mục 2.4.1 mới). Thêm `.run/wscheck.ps1` và `.run/wsdump.ps1`. Cập nhật mục 7 (sửa mục 13, 15; thêm 18). |
| 2026-12-01 | 24 | **Refresh token xoay vòng** (`yeucau.md` §5.4) — mục 2.2.2 mới: migration `0009_refresh_tokens`, xoay vòng + phát hiện trình lại + gắn `device_id`, cookie `HttpOnly`/`Secure`/`SameSite=Strict`. Frontend tự làm mới access token khi 401 (chống xoay vòng refresh token khi request song song). Thêm `IAM_REFRESH_COOKIE_NAME` / `IAM_REFRESH_COOKIE_INSECURE` cho môi trường dev HTTP. **Terraform + K8s** — mục 4.5 mới: `infra/terraform/` gồm namespace, module service, 4 dịch vụ + Web App, Ingress, NetworkPolicy, script tạo Secret. Build image Docker `apex-iam:local` thành công (mục 4.2). Cập nhật mục 1.2, 7 (mục 1, 5, thêm 19, 20), 8. |
| 2026-12-01 | 25 | **System Admin + 2FA TOTP** — mục 2.2.3 mới: bảng `system_admins` + `system_admin_login_logs` (migration `0010`), băm mật khẩu **argon2id** (PHC, m=65536/t=3/p=4 — không dùng bcrypt ở đâu cả), mã hóa bí mật TOTP bằng AES-256-GCM, TOTP RFC 6238. Luồng đăng nhập 2 bước, JWT issuer riêng `apex-admin-system` / audience `apex-admin-api` (hạn 10 phút). Gateway thêm cờ `Route.RequireAdmin`: chặn hai chiều giữa token quản trị và token nghiệp vụ. Lệnh `seed-admin` và `reset-admin-totp`. Thêm `scripts/verify-admin-login.ps1` và `scripts/verify-admin-gateway.ps1` — đã kiểm chứng thật qua HTTP. Cập nhật mục 2.1 (bảng định tuyến), 2.2 (migration + biến môi trường), 7 (thêm 21, 22, 23). |
| 2026-12-01 | 26 | **Kiểm chứng toàn hệ thống + test đá văng phiên + hoàn thiện đăng nhập quản trị ở frontend.** Thêm `services/gateway-bff/internal/transport/httpapi/session_revocation_test.go` (7 test: đá văng phiên khi nghỉ việc, token cũ không được sống lại khi tái tuyển dụng, token mới được chấp nhận, fail-open khi Valkey lỗi, và bản chạy với Valkey thật). Thêm `valkeycache.DeleteTokenVersion` và trường `err` cho bộ giả lập trong test. `go test ./...` xanh cho 4 service Go; `cargo test --workspace` **148 test xanh** với hạ tầng thật (PostgreSQL/Valkey/Kafka/ClickHouse); web build + typecheck + 26 unit test xanh; `gitleaks` không rò rỉ. Sửa `scripts/verify-e2e.ps1` mục 4 (kỳ vọng sai về route công khai refresh) và thêm ca kiểm chứng dùng lại refresh token cũ. **Thêm endpoint `POST /api/v1/admin/auth/logout`** (trước đó không có ⇒ nút đăng xuất ở cổng Admin không thu hồi được token quản trị) + 2 test. **Thêm frontend**: `web/src/features/auth/admin-api.ts`, `web/src/features/auth/AdminLoginForm.tsx` (form 2 bước mật khẩu → TOTP), nhúng vào `admin/LoginPage.tsx`, và sửa `Topbar.tsx` chọn endpoint đăng xuất theo cổng. Xác nhận không có bcrypt ở nơi triển khai — chỉ argon2id m=65536/t=3/p=4 theo định dạng PHC. Cập nhật mục 2.2.3, 6.2 (thêm 4 biến ClickHouse còn thiếu + 2 lưu ý), 7 (mục 2 và 23 đã xử lý; thêm 24, 25, 26, 27), 8, 9. |
| 2026-12-01 | 27 | **ORPHAN_HOLD + hộp thư chia thủ công + kiểm chứng lại toàn hệ thống.** Triển khai tầng đầy đủ cho hai nghiệp vụ bảo vệ dữ liệu: (1) **ORPHAN_HOLD** — migration `0013_orphan_hold.sql` (cột `is_orphan_hold`, `orphan_hold_user_id`, `orphan_hold_at`), consumer Kafka `crm.iam.user_deactivated` group `apex-leads-orphan` trong `services/leads/internal/platform/kafka/consumer.go`, và domain/repository/service/HTTP ở `services/leads/internal/{domain,repository,service,transport/httpapi}/orphan.go`; lead bị treo không đi vào kho số và không hiện cho nhân sự khác trong nhánh. (2) **Hộp thư chia thủ công** — migration `0014_lead_holds.sql` (bảng `lead_holds`), domain/repository/service/HTTP ở `services/leads/internal/{domain,repository,service,transport/httpapi}/hold.go`, và engine Rust `crates/apex-routing-rs/src/phan_bo.rs` với `Decision::HoldForManual` + `cho_lead_vao_hop_thu` (ghi idempotent bằng `ON CONFLICT (lead_id) DO NOTHING`). Xem mục 2.3.1 và 2.3.2 mới. Sửa `0014_lead_holds.sql` thành idempotent (`CREATE TABLE IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS`) để migration không chết khi chạy lại trên DB đã có bảng — đây chính là nguyên nhân Leads không khởi động được (`SQLSTATE 42P07`). **Kiểm chứng lại toàn hệ thống**: 4 service Go `/healthz` đều 200; `go test ./...` xanh cho cả 4 service **với PostgreSQL/Kafka thật** (`LEADS_TEST_ADMIN_URL`, `IAM_TEST_ADMIN_URL`, `LEADS_TEST_KAFKA_BROKERS`) — Leads 84.9s, IAM 81.2s; `cargo test --workspace` **146 test xanh**; web `typecheck` + `build` + **26 unit test** xanh; `gitleaks detect` — **không rò rỉ**; `scripts/verify-e2e.ps1` (6 nhóm kiểm chứng, gồm refresh xoay vòng + phát hiện dùng lại token + WebSocket 101/401), `scripts/verify-admin-login.ps1` và `scripts/verify-admin-gateway.ps1` đều đạt. Xác nhận **không có bcrypt ở nơi triển khai** — toàn bộ chỗ nhắc "bcrypt" đều là comment quy tắc hoặc test chủ động *từ chối* hash bcrypt. Ghi nhận: topic `crm.iam.user_deactivated` còn **một sự kiện cũ** (30/11/2026) thiếu `tree_id` — consumer bỏ qua và vẫn commit offset nên **không** chặn partition; payload IAM hiện tại đã có `tree_id`. Cập nhật mục 2.3 (migration + endpoint), 3 (bảng crate Rust), 7 (thêm 28, 29), 8, 9. |
| 2026-12-01 | 28 | **Sửa lỗi lọc thông báo theo nhóm + trang đọc thông báo riêng.** `unread-count` trả khoá nhóm rút gọn (`data`, `hr_sla`…) nhưng `ListNotifications` chỉ chấp nhận 7 mã danh mục chuẩn ⇒ lọc theo nhóm luôn trả 400 ⇒ frontend hiện "Không tải được thông báo". Đã thêm `domain.ResolveCategoryFilter` (nhận cả mã chuẩn lẫn nhóm gộp 2 danh mục), đổi SQL sang `category = ANY($x::text[])`, và `unread-count` trả kèm metadata nhóm để frontend không phải tự map. Thêm `web/src/pages/shared/NotificationDetailPage.tsx` — trang đọc thông báo riêng `/notifications/$notificationId` (bố cục 70/30, khu vực dự phòng sự kiện trực tiếp, thanh hành động dính đáy trên mobile). Xem mục 5.1 và 7 (thêm 30, 33). |
| 2026-12-01 | 29 | **Quyền theo nút tổ chức + trang quản lý tài khoản.** Mục 2.2.4 mới: migration `0011_org_node_capabilities` (bảng `org_node_capabilities` + `org_node_capability_audit`), `domain.ResolveNodeCapabilities` (thuật toán kế thừa — bản ghi gần nút nhất thắng), service `GetNodeCapabilityView`/`SetNodeCapability`, 2 endpoint `GET`/`PUT /api/v1/org-nodes/{id}/capabilities`. Quyền theo nút **ghi đè** quyền mặc định theo cấp bậc trong manifest. Quy tắc ủy quyền: `GRANT` cần nút cha đang có quyền đó (**ngoại lệ nút gốc `t1`** — không có ngoại lệ thì không ai cấp được quyền đầu tiên), `DENY` luôn cho phép (cấp trên gỡ được quyền cấp dưới), xoá bản ghi đưa nút về kế thừa. Chặn tự tắt quyền `org.tree.manage` của chính mình. Phạm vi ràng buộc ở tầng SQL (`ltree @>`). Frontend: `entities/org/capability.ts`, `pages/shared/NodeCapabilityPanel.tsx` (4 trạng thái: Chưa cấp / Kế thừa / Cấp tại nút / Đã chặn), thêm tab "Quyền" vào Org Tree Studio; `entities/account/api.ts` + `pages/admin/AccountManagementPage.tsx` — trang `/admin/users` chi tiết (bảng + panel hồ sơ + duyệt bước 1 / kích hoạt / vô hiệu hóa / tái tuyển dụng / chuyển đơn vị) kèm hộp thoại **chia sẻ link đăng ký** (token trả một lần, có nút sao chép). 7 test đơn vị + 4 test tích hợp HTTP. **Kiểm chứng HTTP thật**: bật ở nút gốc ⇒ nút con `inherited=true`; nút cha `DENY` ⇒ nút con bị chặn; **nhân viên L6 bị nút cha chặn `pool.claim` ⇒ manifest trả `false` và mục "Kho số" biến mất khỏi menu** (bằng chứng quyền theo nút thực sự chi phối giao diện). `go test ./...` xanh cho IAM; 4 service Go build xanh; `cargo build` xanh; web `typecheck` + `build` + 26 unit test xanh. Xác minh lại System Admin: bảng `system_admins` ≠ `users`, JWT issuer `apex-admin-system` ≠ `apex-iam` ⇒ tách biệt hoàn toàn. Cập nhật mục 2.2 (migration + endpoint), 2.2.4 mới, 5.1, 7 (thêm 31, 32, 34), 8, 9. |
| 2026-12-01 | 30 | **Sửa cụm lỗi 403 Admin + vòng lặp WebSocket + thêm trang tài khoản cá nhân.** **Mục 5.4 mới (bắt buộc đọc)**: frontend phải tách **hai khoá `sessionStorage`** — `apex.access_token` (token nghiệp vụ, `client.ts`) và `apex.admin.access_token` (token System Admin, `admin-client.ts` mới). Lỗi gốc: `AdminLoginForm` lưu token quản trị vào khoá của app nghiệp vụ ⇒ `/session/manifest` 403, `/ws/notify` 401 + reconnect liên tục, `POST /api/v1/invitations` 403. Sửa: `web/src/shared/api/admin-client.ts` (`adminFetch`, `AdminApiError`, khoá riêng), `features/auth/admin-api.ts` dùng `adminFetch`, `AdminLoginForm` chuyển tới `/system-admin` sau 2FA, thêm `pages/admin/SystemAdminConsolePage.tsx` + route `/admin/system-admin`. **Sửa lỗi đăng xuất chọn sai endpoint**: `Topbar` chỉ render trong khung nghiệp vụ (kể cả CEO/HR ở cổng Admin) ⇒ phải chọn theo **token đang có**, không theo `pathname.startsWith("/admin")`. **Mục 5.5 mới**: không gọi `socket.close()` khi socket đang `CONNECTING` (React 19 StrictMode double-mount) — đóng trễ sau khi bắt tay bằng listener `open` `{ once: true }`; thêm **lùi luỹ tiến** 3s→6s→12s, chặn trần 60 giây. **Mục 5.6 mới**: trang `/account` (dùng chung `pages/shared/AccountProfilePage.tsx`, Bento grid 4 ô: thông tin cá nhân / phiên / quyền hiệu lực / cờ tính năng — chỉ hiển thị, không tự quyết quyền), link từ Sidebar, Topbar và bảng lệnh Ctrl+K. **Test hồi quy mới**: `web/src/shared/api/token-separation.test.ts` (6 test) + 6 test vòng đời WebSocket trong `ws-client.test.ts` ⇒ web **38/38 test xanh**, `tsc --noEmit` sạch, `vite build` xanh. **Kiểm chứng trình duyệt thật**: `admin@apex.test` đăng nhập 2FA ⇒ `/admin/system-admin` với `apex.admin.access_token` có, `apex.access_token` **rỗng**; `ceo@apex.test` tạo link đăng ký ⇒ `POST /api/v1/invitations` = **201**; `/admin/notifications/{id}` tải được (hết lỗi "Không tải được thông báo"); `/crm/account` hiện hồ sơ + quyền hiệu lực 13/17; `/crm/leads/branch` mở được với SĐT đã che; theo dõi 20 giây ⇒ **không còn dòng lỗi WS proxy mới** trong `web.err.log`. Cập nhật mục 1.1, 2.4, 5.1, 5.3, 5.4–5.6 mới, 9. |
| 2026-12-01 | 31 | **Hạn phiên 360 ngày + quản lý nhân sự + đăng nhập mật khẩu + thông báo đặt mật khẩu.** **Mục 2.2.5 mới** ghi trọn 4 nhóm tính năng: (A) **Hạn phiên 1..360 ngày, 2 nhóm tách biệt** — nhân sự (`GET`/`PUT /api/v1/session-settings`) và System Admin (`GET`/`PUT /api/v1/admin/session-settings`); cấp quản lý trong cây **chỉ** đổi được hạn nhân sự, System Admin đổi được cả hai. Ràng buộc kỹ thuật: trường ngày trong request là `*int` để phân biệt "bỏ qua" với giá trị `0` tường minh (nếu dùng `int` thì `0` bị ép về 30 thay vì lỗi). Audit của System Admin ghi `actor_id = NULL` + `admin_id` trong `detail` vì `audit_events.actor_id` có FK tới `users(id)`. (B) **Quản lý nhân sự**: `GET /api/v1/personnel`, `GET /api/v1/users/{id}`, `PUT /api/v1/users/{id}/profile`, `PUT /api/v1/users/{id}/password` (tăng `token_version` ⇒ thu hồi phiên). (C) **Đăng nhập 2 lựa chọn**: `POST /api/v1/auth/login-password` (công khai), frontend `PasswordLoginForm` nhúng vào **cả** `/crm/login` và `/admin/login`; đăng ký **vẫn chỉ** Google. (D) **Thông báo đặt mật khẩu**: `Service.activate` → `emitPasswordSetupRequired` → outbox → Kafka `crm.iam.password_setup_required` → consumer `apex-notify` tạo thông báo `PASSWORD_SETUP_REQUIRED` với `payload.action_url = /<cổng>/setup-password?token=<secret>` → `POST /api/v1/auth/setup-password` → sau đó chọn được đăng nhập bằng Google hoặc email/mật khẩu. Hồ sơ **đã có mật khẩu** thì không phát lại thông báo. **Thêm route `POST /api/v1/invitations/dev-accept`** (chỉ bật khi `IAM_DEV_LOGIN_ENABLED=true`) chạy cùng use case thật `SignupWithInvite` — không có route này thì **không kiểm chứng được** vòng đời "duyệt → thông báo" trên máy dev. **Thêm test tích hợp** `services/iam/internal/transport/httpapi/password_notification_integration_test.go` (2 test, PostgreSQL thật). **Kiểm chứng**: `go test ./...` xanh cho cả 4 service Go; web `npm test` **38/38** + `npm run build` xanh; `gofmt -l .` sạch cho IAM + Gateway (11 file lệch định dạng đã sửa); `go vet` sạch; `scripts/verify-password-setup-notification.ps1` **6/6 bước**; `scripts/verify-password-login.ps1` **11/11 bước**; 4 `/healthz` = 200. Xác nhận qua Kafka: consumer group `apex-notify` đã đọc topic `crm.iam.password_setup_required`, bảng `user_notifications` có đúng 1 dòng `PASSWORD_SETUP_REQUIRED` với `action_url` đúng định dạng. Cập nhật mục 2.1 (bảng định tuyến), 2.2 (endpoint), 2.2.5 mới, 7 (thêm 40, 41), 8.1, 9. |
| 2026-12-01 | 32 | **Sửa consumer Kafka chết vĩnh viễn — khôi phục thông báo đặt mật khẩu.** Lỗi nghiêm trọng chặn đúng yêu cầu "tự động có thông báo đặt mật khẩu": consumer Kafka của Trung tâm Thông báo **chết vĩnh viễn** khi broker chậm, nên thông báo không bao giờ tới mà **không có lỗi nào hiện ra ngoài giao diện**. Điều tra: `outbox_events` đã ghi + `published_at` đã điền (IAM publish OK) nhưng `user_notifications` không có dòng tương ứng; log Notify ghi `consumer thông báo dừng lỗi` với `unable to join group session: i/o timeout` **trước** thời điểm sự kiện phát ra. Nguyên nhân gốc: `kgo.ErrGroupSession` bọc lỗi socket timeout, mà timeout socket **không** được `kerr.IsRetriable` đánh dấu ⇒ `laiLoiTamThoi` trả false ⇒ `Run` trả lỗi ⇒ goroutine kết thúc. Sửa **2 lớp**: (1) `services/notify/internal/platform/kafka/consumer.go` — `laiLoiTamThoi` nhận diện thêm `kgo.ErrGroupSession`, `os.ErrDeadlineExceeded`, `net.Error.Timeout()`; (2) `services/notify/cmd/server/main.go` — consumer chạy trong **vòng lặp giám sát** (tạo client → ping → chạy → chết thì đóng, chờ 3 giây, dựng lại) nên xử lý được cả lỗi không lường trước được. Test hồi quy: `TestKhôngVàoĐượcNhómConsumerĐượcCoiLàTạmThời`. Sửa 2 script bị vỡ do giả định sai rằng admin chưa bật 2FA (`verify-admin-login.ps1`, `verify-admin-gateway.ps1` — lấy mã TOTP từ lệnh seed `admin-totp-code` chỉ đọc; sửa cổng mặc định `8090` → `8080`). **Kiểm chứng**: `verify-password-setup-notification.ps1` **6/6 bước** (trước đây vướng bước 4), `verify-password-login.ps1` **11/11**, `verify-admin-login.ps1` **4/4**, `verify-admin-gateway.ps1` **6/6**, `verify-e2e.ps1` xanh; `go test ./...` xanh cho cả 4 service Go; web `npm test` **38/38**; `gofmt`/`go vet` sạch; 4 `/healthz` = 200. Xem mục 2.2.5.G, 2.2.5.H, 7 (thêm 42, 43), 9. |
| 2026-12-01 | 32b | **Thêm trang đăng ký `/signup` — sửa link mời bị "Not Found".** Kiểm chứng trình duyệt thật phát hiện link đăng ký chia sẻ (`registrationPath`) trỏ tới `/signup?invite=<token>` nhưng **không có route `/signup`** ⇒ người được mời bấm link thấy "Not Found"; đường dẫn cũng thiếu tiền tố cổng (hai cổng là hai bundle riêng). Đã thêm `web/src/pages/shared/SignupPage.tsx` (dùng chung 2 cổng) — **chỉ có nút Google**, không có ô email/mật khẩu, đúng yêu cầu "Đăng ký vẫn chỉ hiện đăng ký bằng google". 3 trạng thái: thiếu mã mời ⇒ "Link mời không hợp lệ"; có mã mời ⇒ nút Google; đăng ký xong ⇒ "Đã ghi nhận hồ sơ, đang chờ duyệt" (không đăng nhập được vì hồ sơ còn chờ duyệt). Route nằm **ngoài vòng bảo vệ token** (người được mời chưa có tài khoản), giống `/setup-password`. Thêm `signupWithInvite()` gọi `POST /api/v1/invitations/accept`; `registrationPath(token, portal)` trả `/{portal}/signup?invite=<token>`. Đăng ký route `/crm/signup` + `/admin/signup`. **Kiểm chứng**: web `tsc --noEmit` sạch, `npm test` **38/38**, `npm run build` xanh; mở trình duyệt thật `/crm/signup?invite=<token>` hiện đúng nút Google. Xem mục 2.2.5.E2, 5.1, 7 (thêm 44), 9. |
| 2026-12-02 | 33 | **Kiểm chứng lại toàn bộ 4 nhóm tính năng trên hệ thống đang chạy thật.** Yêu cầu không có tính năng mới (lặp lại lần 4 của phiên 31) ⇒ phiên này tập trung **kiểm chứng lại từ đầu**: 4 script HTTP (`verify-password-login` **11/11**, `verify-password-setup-notification` **6/6**, `verify-admin-login` **4/4**, `verify-admin-gateway` **6/6**), test Go (IAM 8 package + Notify 3 package xanh), test web **38/38**, health 4 service = 200, và **trình duyệt thật** (6 trang: `/crm/login`, `/admin/login`, `/admin/system-admin`, `/admin/users`, `/crm/signup`, `/crm/setup-password`). Đăng nhập System Admin 2FA **thành công trên trình duyệt** (mật khẩu → mã TOTP sinh từ lệnh seed chỉ đọc `admin-totp-code` → chuyển `/admin/system-admin`), xác nhận trang hiện **2 ô hạn phiên tách biệt**: "Tài khoản nhân sự (bao gồm giám đốc)" và "Tài khoản quản trị hệ thống", đều 1..360 ngày. `/admin/users` hiện **17 tài khoản** (khớp `SELECT count(*) FROM users`), bấm dòng mở panel hồ sơ chi tiết với 5 nút: Sửa thông tin hồ sơ / Đặt (hoặc đặt lại) mật khẩu / Chia sẻ link đăng ký / Vô hiệu hóa tài khoản / Chuyển đơn vị. **Sai lầm khi kiểm tra route đã sửa trong nhật ký**: `Invoke-WebRequest` không có header `Accept: text/html` ⇒ `dualEntryPlugin` (Vite) không ghi đè URL ⇒ trả **404 giả** cho mọi route SPA; phải gửi header đó mới kiểm được route thật. Sửa luôn lỗi format 2 dòng lịch sử 31/32 bị nối chuỗi bằng `||` thành 1 dòng. **Thêm `scripts/seed-staff-passwords.ps1`**: 9 tài khoản mẫu chưa có mật khẩu ⇒ không kiểm chứng được luồng "đăng nhập email/mật khẩu" trên máy dev; đặt mật khẩu qua **API thật** cho 11 tài khoản (mật khẩu chung `NhanVien@Apex2026`), xác nhận `POST /api/v1/auth/login-password` trả 200 và đăng nhập trên trình duyệt thành công. Hai sai lầm đã sửa trong script: (1) response `GET /api/v1/personnel` dùng khoá **`personnel`** chứ không phải `items`; (2) `PUT /api/v1/users/{id}/password` **tăng `token_version`** ⇒ thu hồi phiên của chính script ⇒ phải đăng nhập lại trước mỗi lần gọi API. Xem mục 2.2.5.E2, 2.2.5.F2, 5.1, 7 (thêm 44, 45), 8, 9. |
| 2026-12-02 | 34 | **Ma trận quyền chi tiết — Admin bật/tắt mọi chức năng theo toàn cây / nút tổ chức / tài khoản.** **Mục 2.2.6 mới** ghi trọn cơ chế: 3 tầng quyền (TREE = nút gốc `t1`, NODE = nút + nhánh con, USERS = tài khoản) với thứ tự ưu tiên `TÀI KHOẢN > NÚT > TOÀN CÂY > MẶC ĐỊNH THEO CẤP BẬC`; 10 module (`module.sales`, `module.pool`, `module.distribution`, `module.marketing`, `module.hr`, `module.org`, `module.sla`, `module.audit`, `module.notifications`, `module.policy`) là **capability thật** trong danh mục ⇒ tắt được ở mọi phạm vi; cơ chế khoá 2 bước `ApplyModuleDefaults` + `ApplyModuleGates` (module đóng ⇒ mọi quyền hành động thuộc module bị tắt). 4 lớp chặn: menu (`NavigationFor`) → route guard frontend (`useCapabilityGuard`) → edge Gateway (`RequiredCapabilities` + bản sao Valkey `gw:caps:<user_id>`, dự phòng bằng claim `caps`) → service (`Actor.Can` ở `leads` và `notify`). 5 endpoint mới (`GET /api/v1/capabilities/catalog`, `GET`/`POST /api/v1/capabilities/scope`, `GET`/`PUT /api/v1/user-capabilities/{id}`), migration `0013_user_capabilities.sql`, trang `web/src/pages/admin/CapabilityMatrixPage.tsx`. **Hai lỗi thật phát hiện khi kiểm chứng**: (1) `ListUsersByCapabilityScope` dùng **hướng sai** của toán tử `ltree` (`org_path @> $2` lấy tài khoản ở *trên* nhánh đã chọn, gồm cả CEO ở `t1`) ⇒ đã đổi thành `$2::ltree @> org_path`; (2) xoá cấu hình ở tầng NODE/TREE ghi `effect = ''` ⇒ vi phạm `CHECK (effect IN ('GRANT','DENY'))` ⇒ đã thêm helper `setOrClearNodeCapability` xoá bản ghi thật. **Kiểm chứng**: script mới `scripts/verify-capability-matrix.ps1` **10/10 bước xanh** (tắt ở nút con chỉ ảnh hưởng 1 tài khoản; tắt toàn cây ảnh hưởng 15; bật lại ở nút con ⇒ nhanh con 200 còn phần khác 403; tắt ở tài khoản ⇒ 403; xoá ⇒ kế thừa lại); kiểm chứng tầng service bằng cách gọi thẳng `127.0.0.1:8082` ⇒ 403; `go test ./...` xanh cho 4 service Go; web `tsc -b` sạch. Xem mục 2.2.6 mới, 7 (thêm 46), 9. |
| 2026-12-02 | 35 | **Ma trận quyền HR 4 mức — tách quyền vòng đời nhân sự theo `yeucau.md` §2.4.B.1.** Trước đây gộp mọi thao tác nhân sự vào một quyền `hr.manage`, khiến cấp quản lý ở cổng CRM (đăng nhập qua CRM portal) **không tạo được link mời** và **không duyệt được bước 1** dù `yeucau.md` §2.4.B.1 ghi rõ "Đây là cấp bậc tối thiểu được phép tạo Link mời đăng ký tài khoản và duyệt nhân sự Bước 1" (L4 trở lên). Tách thành **4 quyền** thuộc module `module.hr`: `hr.manage` (vòng đời: kích hoạt bước 2, nghỉ việc, điều chuyển — HR + CEO), `hr.invite.create` (tạo link mời — L1..L4 + HR), `hr.approve` (duyệt bước 1 — L1..L4 + HR), `hr.personnel.manage` (xem/sửa hồ sơ, đặt lại mật khẩu, danh sách — L1..L4 + HR). Thêm `Route.Matches(path)` + `hasPathPattern` ở Gateway để phân biệt các subpath `/api/v1/users/{id}/approve-step1` vs `/activate` (trước đó mọi subpath rơi vào cùng route `/api/v1/users`). Bỏ giới hạn cổng `PortalAdmin` khỏi `/api/v1/invitations` và `/api/v1/users/*` — quyền nghiệp vụ do `RequiredCapabilities` + kiểm tra nhánh cây ở tầng service đảm bảo, cổng chỉ còn là lớp phòng thủ. Tầng service: thêm `domain.CanManageHRLifecycle(level, dept)` + `Actor.CanManageHRLifecycle()` (HR **hoặc CEO** — vì §2.4.B.1 "Quyền can thiệp"), áp dụng cho `ActivateByHR`/`Deactivate`/`Transfer`; `Reactivate` đổi từ `isHR` sang `CanSeeWholeTree` (CEO + HR toàn cây, cấp quản lý khác trong nhánh). Frontend: thêm 3 capability vào `manifest/types.ts`, nhãn + nhóm vào `org/capability.ts`, guard `/users` → `hr.personnel.manage`, **thêm route `/users` cho cổng CRM** (dùng chung component), tách `AdminAccountManagementPage` để chỉ cổng Admin mới có ô cấu hình hạn phiên. **Kiểm chứng**: script mới `scripts/verify-hr-capability.ps1` **7/7 bước xanh** (ma trận quyền 5 tài khoản; NV L6 bị 403 ở edge; TP L3 tạo link mời qua cổng CRM được; NV L6 không duyệt bước 1, TP L3 duyệt được trong nhánh; TP L3 không kích hoạt/cho nghỉ việc được, HR L3 được; tái tuyển dụng TP L3 được; TP L3 xem hồ sơ ngoài nhánh bị 403; TP L3 không đổi được hạn phiên toàn hệ thống); `verify-capability-matrix.ps1` **10/10**; `verify-password-setup-notification.ps1` **6/6**; `go test ./...` xanh IAM + Gateway; web `tsc --noEmit` sạch + `npm test` **38/38**; `gofmt -l` sạch; kiểm chứng trình duyệt thật ở cả 2 cổng. Xem mục 2.2.7 mới, 2.1 (bảng định tuyến), 7 (thêm 47), 9. |
| 2026-12-02 | 36 | **Tách bảng điều khiển System Admin khỏi cổng nghiệp vụ — sửa lỗi "đăng nhập admin chỉ ra trang cấu hình".** Nguyên nhân: `SystemAdminConsolePage` chỉ có MỘT màn hình hồ sơ + bảo mật + phiên, không có bảng điều khiển quản trị thật ⇒ người dùng tưởng đăng nhập sai. Đã viết lại thành **bảng điều khiển 4 tab**: **Tổng quan** (4 thẻ KPI + hồ sơ + khối "Phạm vi trách nhiệm" nêu rõ khác biệt System Admin / Tổng Giám Đốc), **Công ty & Tổng Giám Đốc** (danh sách công ty + biểu mẫu tạo công ty kèm CEO), **Tài khoản quản trị** (danh sách + badge "chưa xác nhận 2FA" + nút khoá/mở + biểu mẫu tạo), **Bảo mật & Cấu hình** (đổi mật khẩu, sinh lại TOTP, hạn phiên 2 nhóm). Thêm panel `SystemAdminAccountsPanel.tsx`, sửa lỗi `thongBao` thiếu `useState` trong `SystemAdminCompaniesPanel.tsx`. **Nhãn cổng nghiệp vụ đã sửa**: `AdminHomePage` trước mang tiêu đề *"Cổng quản trị hệ thống"* — trùng tên với System Admin, chính là nguồn gây nhầm; nay là **"Quản lý doanh nghiệp"** + dòng *"Phạm vi: công ty của bạn. Quản lý toàn hệ thống … thuộc về System Admin"*. **Mục 2.2.8 mới** ghi rõ bảng phân tách 2 loại tài khoản (bảng dữ liệu / cổng / token / phạm vi / 2FA / manifest). **Kiểm chứng**: test tích hợp mới `admin_system_integration_test.go` **11/11 PASS** (tạo công ty, trùng mã 409, tạo admin, trùng email 409, thiếu trường 400, số đo toàn hệ thống, token nghiệp vụ bị 401 ở route quản trị, khoá tài khoản ⇒ token chết ngay); `go test ./...` xanh toàn IAM + Gateway; web `tsc -b` sạch, `vitest` **38/38**, `npm run build` thành công. **Kiểm chứng thật qua Gateway**: `GET /admin/overview` trả `tree_count=2`; `GET /admin/trees` trả 2 công ty kèm CEO `L1`/`ACTIVE`; `POST /admin/trees` tạo công ty thật (CEO `APX-000023`, cây ở chế độ khởi tạo); `POST /admin/admins` tạo tài khoản quản trị thật; `scripts/verify-admin-gateway.ps1` **6/6**. **Ranh giới 2 cổng kiểm chứng thật**: token nghiệp vụ gọi route quản trị ⇒ **403**; token quản trị gọi route nghiệp vụ ⇒ **403**; CEO công ty mới chỉ thấy **1 nhân sự** của công ty mình (công ty 21 nhân sự không hiện). **Trình duyệt thật**: đăng nhập System Admin 2 bước ⇒ `/admin/system-admin` có đủ 4 tab, KPI thật (2 công ty / 2 Tổng Giám Đốc / 22 nhân sự / 2 admin); đăng nhập bằng CEO ⇒ cổng nghiệp vụ hiện "Quản lý doanh nghiệp" với dòng phạm vi. **Kiểm chứng bổ sung (lượt tiếp theo)**: khoá + mở lại tài khoản quản trị từ giao diện (badge + nút + thông báo đổi đúng; xác nhận thêm bằng API `is_active: true`); đổi mật khẩu từ giao diện (token cũ **401**, mật khẩu mới đăng nhập được, mật khẩu cũ **403**); sinh lại mã TOTP (trả secret mới, `totp_confirmed` về `false`, đăng nhập lại được). Thêm `scripts/seed-with-env.ps1` để chạy lệnh seed ngoài `run-native.ps1`. `gofmt -l ./services/iam` ⇒ 0 file sau khi format `admin_system.go`; `go build`/`go vet` sạch; test `TestAdmin_*` pass lại. Xem mục 2.2.8 mới, 5.4, 7 (thêm 48), 9. |
| 2026-12-02 | 37 | **System Admin setup mọi cây, thông số như Tổng Giám Đốc — nhưng đầy đủ hơn.** Yêu cầu PO: *"admin phải có phần setup tất cả mọi chức năng như tổng giám đốc nhưng còn cần phải đầy đủ, chi tiết, nhiều hơn. Admin cũng tùy chỉnh được mọi cây, thông số như của tổng giám đốc"*. **Mục 2.2.9 mới** ghi trọn lớp quản trị cây: **11 endpoint** dưới `/api/v1/admin/trees/{tree_id}/…` (`org-nodes`, `users`, `org-nodes/{id}/capabilities`, `user-capabilities/{id}`, `distribution/policies`, `org-nodes/{id}/feature-flags/{key}`, `bootstrap`), xác thực bằng **token quản trị riêng** (`apex-admin-system`) chứ không dùng lại endpoint nghiệp vụ — vì token quản trị không có `tree_id` (tài khoản quản trị nằm ngoài cây) ⇒ `tree_id` phải nằm **trong đường dẫn**. Thao tác của Admin được ghi nhật ký với `actor_admin_id` = tài khoản quản trị thật. Mã nguồn: `services/iam/internal/service/admin_tree.go` (13 phương thức), `transport/httpapi/admin_tree.go` (DTO + 11 handler), `router.go` (đăng ký route), `web/src/features/auth/admin-api.ts` (13 hàm), `web/src/pages/admin/system/SystemAdminTreePanel.tsx` (**bảng quản trị cây 4 tab mới**: Cây tổ chức + cờ tính năng theo nhánh + chế độ khởi tạo cây / Ma trận quyền theo nút & theo tài khoản / Phân bổ data / Nhân sự), `SystemAdminCompaniesPanel.tsx` (nút "Quản trị cây" dưới mỗi công ty). **Sửa 2 lỗi thật**: (1) `locked_levels SMALLINT[] NOT NULL` nhận `NULL` từ JSON ⇒ `SQLSTATE 23502` (500) khi tạo chính sách phân bổ — chuẩn hoá `nil` → `[]int{}` trong `service/distribution.go`; (2) `AdminTreeActor` để trống `UserID` ⇒ `Actor.Authorize()` fail ⇒ 403 — sửa bằng cách tra CEO gốc của cây (`treeRootCEO`). **Quy tắc kế thừa được giữ nguyên**: `GRANT` tại nút con chỉ được chấp nhận khi **nút cha đã có** quyền đó (ngoại lệ nút gốc `t1`). Frontend giờ **hiện rõ quy tắc này** ngay trên khung "Quyền theo nút tổ chức" và giữ nguyên lý do backend trong thông báo lỗi. **Kiểm chứng**: script mới `scripts/verify-admin-tree.ps1` **13/13 bước xanh** qua Gateway thật (đăng nhập 2FA → tạo công ty → đọc cây/nhân sự → cấp quyền nút & tài khoản → ghi/xoá chính sách phân bổ → bật cờ tính năng → tắt chế độ khởi tạo → `tree_id` sai 400 → cây không tồn tại 404 → không token 401); `admin_tree_integration_test.go` **8/8 PASS** với PostgreSQL thật; `go test ./...` xanh cho toàn IAM + Gateway; web `tsc --noEmit` sạch + `npm run build` thành công + `vitest` **38/38**. **Kiểm chứng trình duyệc thật**: đăng nhập System Admin 2 bước ⇒ `/admin/system-admin` (KPI thật 3 công ty / 3 CEO / 23 nhân sự); mở "Quản trị cây" của Apex Fintech ⇒ cây hiện đủ **8 nút thật** kèm headcount, ma trận **35 quyền** có nhãn tiếng Việt, cấp `lead.create` ở nút gốc ⇒ badge "Cấp tại nút", cấp ở nút con khi cha chưa có ⇒ **400** kèm lý do *"nút cha chưa có quyền"*; cấu hình chính sách phân bổ từ giao diện ⇒ danh sách hiện *"1 chính sách trong cây"*; tab Nhân sự hiện đủ nhân sự kèm mã/email/đường dẫn/cấp bậc. Đã dọn dữ liệu kiểm chứng (xoá chính sách, trả `lead.create` về kế thừa). Xem mục 2.2.9 mới, 1.1, 7 (thêm 49), 9. |
| 2026-12-02 | 38 | **Quản trị xuyên cây: System Admin xem & tùy chỉnh trạng thái, SLA, lead, hoa hồng, thông báo của MỌI cây.** Yêu cầu PO: *"admin phải xem được cả lead/data khách hàng và báo cáo hoa hồng"* + *"admin tùy chỉnh được mọi cây, thông số như của tổng giám đốc"* (mở rộng từ phiên 37). **Mục 2.2.10 mới** ghi trọn lớp quản trị xuyên cây. **Bài toán kỹ thuật**: tài khoản System Admin nằm **ngoài cây tổ chức** ⇒ token không mang `tree_id`/`user_id` nghiệp vụ ⇒ không đi qua được route nghiệp vụ của service Lead / service Thông báo (tra quyền theo `user_id`). Giải pháp: **cầu nối nội bộ** — Gateway → IAM → service đích với header `X-Internal-Token`; **6 nhóm endpoint** dưới `/api/v1/admin/trees/{tree_id}/…` (`statuses`, `sla-rules`, `leads`, `commissions`, `funnel`, `notification-policies`) do Gateway yêu cầu token `apex-admin-system`. **Không rò rỉ PII**: SĐT trong `adminListTreeLeads` luôn **được che** (`phone_masked`); dữ liệu khách hàng **chỉ đọc**, không có endpoint ghi. **Quyền hiệu lực theo cây**: chính sách thông báo theo thứ tự `GLOBAL_ADMIN` (khoá) → `TREE` (khoá) → `ORG_NODE_ANCESTOR` (khoá) → `USER_PERSONAL` → `ORG_NODE_ANCESTOR` → `TREE` → mặc định; sự kiện bắt buộc (`LEAD_ASSIGNED_TO_ME`, `PAYROLL_LOCKED`, `SLA_COMPLIANCE_ALERT`, `LEAD_RECLAIMED_TO_POOL`, `PASSWORD_SETUP_REQUIRED`) luôn bị ép `REALTIME`. **Mã nguồn**: `services/iam/internal/platform/leadclient/`, `notifyclient/` (HTTP client + adapter), `services/iam/internal/transport/httpapi/admin_tree_{status,lead,notify}.go` (3 file handler), `services/leads/internal/transport/httpapi/admin_tree.go` (endpoint nội bộ, xác thực `X-Internal-Token`), `services/notify/internal/domain/tree_policy.go` (+ test), `web/src/features/auth/admin-api.ts` (12 hàm), `web/src/pages/admin/system/SystemAdminTreePanel.tsx` (**3 component mới** `WorkflowStudio` / `DataStudio` / `NotifyStudio` ⇒ bảng quản trị cây từ 4 lên **7 tab**). **Hạ tầng**: `LEADS_INTERNAL_TOKEN` + `NOTIFY_INTERNAL_TOKEN` + `IAM_LEADS_URL` + `IAM_NOTIFY_URL` thêm vào `infra/compose/docker-compose.app.yml`, `infra/compose/.env.example` (hướng dẫn sinh bằng `openssl rand -hex 32`) và `scripts/run-native.ps1`. **Sửa lỗi thật**: `Actor.Authorize()` chặn `TreeID <= 0` trong khi `SystemActor()` dùng `TreeID = 0` ⇒ **service Lead không khởi động được** ("người dùng không thuộc cây tổ chức nào") — sửa bằng ngoại lệ chỉ cho **người dùng hệ thống** trỏ tới cây mẫu (`services/leads/internal/domain/actor.go` + `actor_test.go` 4 test). **Kiểm chứng**: script mới `scripts/verify-admin-cross-tree.ps1` **toàn bộ bước xanh** qua Gateway thật (đăng nhập 2FA → đọc cây → đọc 14 trạng thái → tạo/sửa trạng thái → đọc 2 luật SLA → tạo/sửa luật SLA → đặt chính sách thông báo → đọc 23 lead (SĐT đã che) → đọc 3 bút toán hoa hồng → đọc phễu 23/21/7/7/7 → xoá chính sách); `go build`/`go vet` sạch cho cả 4 service Go; `go test ./...` xanh (IAM repository 89s, httpapi 131s với PostgreSQL thật); web `tsc -b --noEmit` sạch + `vite build` thành công. **Kiểm chứng trình duyệt thật** (`/admin/system-admin` → "Quản trị cây"): đủ **7 tab**; tab **Trạng thái & SLA** hiện 16 trạng thái + 4 luật SLA kèm nhãn tiếng Việt và nút bật/tắt; tab **Lead & Hoa hồng** hiện phễu 23/21/7/7/7, 23 lead với SĐT `*****`, 3 bút toán hoa hồng; tab **Thông báo** tạo được chính sách `MANUAL_DATA_ARRIVED → REALTIME` rồi xoá ⇒ `notification_tree_policies` còn **0 dòng**. Đã dọn dữ liệu kiểm chứng và **36 trạng thái rác** còn sót trong cây mẫu (mã `SLAT…`) do các lần chạy thử trước ⇒ `SyncTreeCatalog` nhân bản sang mọi cây. Xem mục 2.2.10 mới, 1.1, 7 (thêm 59–61), 9. |
| 2026-12-02 | 40 | **README toàn hệ thống + đồng bộ hai remote.** Viết lại `README.md` (10 mục: tổng quan, kiến trúc, cây tổ chức & phân bổ nhiều tầng, cấu trúc mã, yêu cầu môi trường, khởi động native + Docker Compose, hướng dẫn dùng, kiểm chứng, triển khai, tài liệu tham chiếu). Thêm `yeucau.md` vào `EXCLUDED_PATHS` của `scripts/sync_remotes.py`. Sửa engine phân bổ nhiều tầng: `cap_tran_cua_duong_dien` tính theo **nhánh đi xuống** (không theo đường đi của actor), `swrr_state_key` dùng **node hiện tại** (mỗi cấp một con trỏ xoay riêng), `AUTO_WEIGHTED` nhảy thẳng tới nút được cấu hình. Test Rust: 20 unit + 18 integration (PostgreSQL/Valkey) + 3 Kafka xanh. Xem mục 2.3.3, 9. |
| 2026-12-02 | 41 | **Sạch tham chiếu file nội bộ khỏi tài liệu công khai.** Yêu cầu PO: *"TẤT CẢ FILE REMOTE, doc có chứa thông tin về yeucau hay các file khác không commit lên apexfintech đều KHÔNG ĐƯỢC CÓ THÔNG TIN NÀO"*. Sửa 9 file: `README.md` (6 chỗ), `docs/00`, `docs/02` (3), `docs/03`, `docs/06` (3), `docs/07` (3), `docs/10` (2), `docs/11` (3), `infra/terraform/README.md` (1). Cách thay: `` `yeucau.md` §X `` → `yêu cầu nghiệp vụ §X` — giữ số mục để vẫn tra được đặc tả gốc mà không lộ tên file; bỏ hẳn các dòng trỏ `.ai/`, `.cursor/`, `AGENTS.md`, `docs/PENDING-QUESTIONS.md`. **Một lỗi làm trong lúc sửa**: `StrReplace` với `new_string` rỗng đã xoá mất mục 2 của danh sách "QUY TRÌNH ĐỔI SCHEMA" trong `docs/10`, lần sửa sau lại chèn sai vị trí (đè mục 3) ⇒ phát hiện nhờ `Read` lại file, đã khôi phục đủ cả 3 mục và xác nhận bằng `git diff`. Chuẩn hoá LF + không BOM cho 9 file (5 file bị CRLF do công cụ sửa văn bản). **Kiểm chứng**: quét mọi file `.md` trong cây làm việc ⇒ 0 tham chiếu; `git worktree add --detach apexfintech/main` quét lại **trên cây đã đẩy** ⇒ 0 tham chiếu; `git ls-tree -r apexfintech/main` = 559 file, không file bị loại nào; `itdoanh/main` = 617 file, **đầy đủ** (`.ai/`, `yeucau.md`, `AGENTS.md` còn nguyên). Đồng bộ: commit `0e5a27a` (tài liệu) + `809e24d` (gofmt/cargo fmt, 19 file). **Mục 4.6 mới** ghi quy tắc bắt buộc cho cây công khai. **Chưa làm** (PO chủ động chọn giữ): ~250 tham chiếu trong **comment mã nguồn** (Rust/Go/TS/SQL/YAML/PS1). **Lượt bổ sung**: PO yêu cầu **xoá mục 9.3 "Git và remote"** khỏi `README.md` (bảng hai remote + hai lệnh `sync_remotes.py` + giải thích nhánh `public`) — đây là thông tin đẩy code nội bộ, không thuộc hướng dẫn dùng hệ thống. Dọn thêm dòng treo ở mục 5 (Python "chỉ cần cho `scripts/sync_remotes.py`" → "một số script tiện ích"). Xem mục 4.6, 9. |
| 2026-12-02 | 42 | **Khởi động toàn hệ thống để PO test.** Yêu cầu PO: *"khởi động toàn hệ thống để tôi vào test"*. **Phát hiện quan trọng**: release binary của crate Rust được build lần cuối **12/01**, còn phiên 39 đã sửa engine phân bổ đa tầng (`apex-routing-rs/src/phan_bo.rs`, `apex-domain-rs/src/routing.rs`) ⇒ **build lại release trước khi chạy**, nếu không sẽ test nhầm code cũ. Đã chạy `cargo build --release --workspace` (1m50s, exit 0) rồi `scripts/run-native.ps1`. **Kiểm chứng**: health 4 service Go = 200/200/200/200; web CRM + web Admin = 200; dev login `POST /api/v1/auth/dev` trả token (`expires_in: 900`); 8/8 tiến trình đang chạy; engine `apex-distribution` đang consume `crm.leads.lifecycle` (offset 46/35/33). **Phát hiện trạng thái dữ liệu**: bảng `distribution_policies` **rỗng (0 dòng)** — xác nhận bằng SQL trực tiếp lẫn `GET /api/v1/distribution/policies` (`{"data":[]}`) ⇒ lead mới sẽ dừng ở nút gốc `t1`, **chưa kiểm chứng được** cascade đa tầng trên máy dev (thêm mục 8.6). Cấu trúc cây mẫu xác nhận đủ 6 cấp, 8 nút; 9 tài khoản mẫu. Ghi vào mục 2.5 (trạng thái đang chạy + cảnh báo phải build lại release) và mục 8.6. **Không sửa mã nguồn** trong phiên này. |
| 2026-12-02 | 43 | **Sửa lỗi 403 khi đăng nhập System Admin.** Yêu cầu PO: *"server lỗi 403 ở đăng nhập admin"*. **Chẩn đoán (phiên 43)**: 403 là hành vi **ĐÚNG** của backend — sai thông tin đăng nhập ⇒ `domain.ErrForbidden` ⇒ HTTP 403 với body RFC 9457 (`Content-Type: application/problem+json`). Vấn đề thật là frontend **không hiển thị được lý do**, do **3 lỗi độc lập**: (1) `web/src/shared/api/client.ts` kiểm tra `Content-Type.includes("application/json")` ⇒ **`application/problem+json` không khớp** ⇒ payload bị ném đi; (2) `web/src/shared/api/admin-client.ts` có lỗi tương tự; (3) `web/src/features/auth/AdminLoginForm.tsx` kiểm tra `err instanceof ApiError` trong khi luồng admin ném `AdminApiError` ⇒ **`instanceof` luôn false** ⇒ rơi vào nhánh dự phòng. **Sửa**: thêm `docJson()` (đọc được cả `application/json` lẫn `application/problem+json`) và `catChamNgoi()` (cắt hậu tố kỹ thuật do Go bọc lỗi domain) vào `client.ts`; `adminFetch`/`readMessage` dùng hai hàm đó; `AdminLoginForm` đổi sang `AdminApiError`. **Sửa lỗi audit log (phiên 43)**: `services/iam/internal/service/system_admin.go` ghi `tx.RecordAdminLogin` **bên trong** transaction đăng nhập, mà transaction đó rollback khi trả lỗi ⇒ bảng `system_admin_login_logs` **không bao giờ ghi được lần thử sai** (đã xác nhận bằng SQL: `INVALID_PASSWORD` và `INVALID_TOTP` đều 0 dòng) ⇒ thêm `ghiNhatKyDangNhapThatBai()` dùng **transaction riêng**, lỗi ghi log chỉ ghi `WarnContext` không làm hỏng luồng đăng nhập. **Một lỗi tự phát hiện trong lúc sửa**: lần ghi đầu đặt hàm mới *giữa* khối chú thích doc của `AdminLogin` làm chú thích bị cắt đôi ⇒ đã sửa lại (giữ khối chú thích liền mạch, đặt hàm phụ **sau** `AdminLogin`). **Một lỗi khác**: `admin-client.ts` bị ghi bằng CRLF (178 dòng) trong khi `.gitattributes` quy định `* text=auto eol=lf` ⇒ đã chuyển về LF, không BOM. **Kiểm chứng**: `gofmt -l` sạch, `go vet`/`go build` exit 0, `go test ./...` xanh toàn IAM; web `tsc --noEmit` sạch + `npm run build` exit 0; **trình duyệt thật**: sai mật khẩu ⇒ "thông tin đăng nhập không đúng", sai TOTP ⇒ "mã xác thực hai yếu tố không đúng", đúng cả hai ⇒ vào `/admin/system-admin` có token; nghiệp vụ sai mật khẩu ⇒ "thông tin đăng nhập không đúng". **SQL sau sửa**: `INVALID_PASSWORD` = 2, `INVALID_TOTP` = 1, `SUCCESS` = 63, `TOTP_REQUIRED` = 68. **Phát hiện thêm**: khi bắt đầu phiên, cả **8 tiến trình service đã bị dừng** (khoảng 1,5 giờ không ai chạy) trong khi 9 container Docker vẫn `healthy` ⇒ đã chạy lại `scripts/run-native.ps1` và ghi cảnh báo vào mục 2.5. **`npm run lint` chưa chạy được** — ESLint không có trong `web/node_modules` (thiếu dependency, không phải lỗi do thay đổi lần này). Xem mục 2.2.3 (mục con mới), 2.5, 9. |
| 2026-12-02 | 44 | **Giao data trực tiếp cho nhân sự cấp 6 + sửa 2 lỗi test tồn tại.** Yêu cầu PO: *"hiện tại các data được phân bạn phải biết nó kết thúc ở đâu ví dụ khi đến cấp dưới là sale thì k được hiện bạn cần chia data mà phải bạn vừa nhận được 1 data mới và sale có thể xem, đổi trạng thái,.... với data đó chi tiết như trong yêu cầu"*. **Bài toán**: kết thúc sâu nhất của dòng chảy phân bổ **không phải một nút cây tổ chức** (L1..L5) mà là **một người dùng** (`users.level = 6` thuộc một nút nhóm) ⇒ cần một kết thúc mới trong domain. **Đã làm**: (1) `crates/apex-domain-rs/src/routing.rs` — `StaffMember`, `KetThucDongChay::GiaoNhanSu { node_id, cap, user_id }`, trait `ChonNhanSu`, `valid_staff_targets`, `cascade_with_staff`, và `DiemBatDau` để gom tham số (clippy `too_many_arguments` giới hạn 7). Điều kiện giao cho nhân sự: dòng chảy dừng ở **nút** (không phải hộp thư thủ công) + nút có nhân sự cấp 6 đang hoạt động + chính sách tại nút có `allow_subordinate_auto_mode = TRUE` **và** `target_level = 6`. (2) `crates/apex-routing-rs/src/store.rs` — `TreeSnapshot.staff` nạp nhân sự cấp 6; `src/lib.rs` — `chon_nhan_su_nhan_duoc` dùng SWRR với **khoá Valkey riêng** `apex:dist:swrr:staff:{tree}:{node}:{source}` (không đụng vòng tròn xoay của node) + `ket_thuc_cuoi` nối vào cả hai điểm kết thúc; `src/phan_bo.rs` — `KetQuaPhanBo::DaGiaoChoNhanSu`, gán `owner_user_id = staff_user_id` (giữ `owner_org_node_id` là nút nhóm) và phát `crm.leads.distributed` với `recipient_user_id = staff_user_id` ⇒ `services/notify` map thành `LEAD_ASSIGNED_TO_ME` ("bạn vừa nhận được 1 data mới", giao tức thời + bật âm thanh). (3) `services/leads` — `POST /api/v1/leads/{id}/notes` (ghi chú chăm sóc **append-only**, `action = "GHI_CHU"`, tối đa 2000 ký tự, có BOLA guard: nhân viên cấp 6 chỉ ghi được lên lead của chính mình) + `domain.NormalizeNote`. (4) `web` — `useChangeLeadStatus` / `useUpdateLead` / `useAddNote` và `LeadsWorkspacePage.tsx`: đổi trạng thái trực tiếp (có xem trước bộ đếm), sửa biện danh, ghi chú (tắt `Ctrl+Enter`). **Sửa 2 lỗi test tồn tại** (đã xác nhận bằng `git stash` + chạy lại trên mã gốc: kết quả y hệt ⇒ **không phải do phiên này**): (a) helper seed trạng thái của test Go vẫn chèn vào cây 0 trong khi migration `0015_status_theo_cay.sql` đã tách danh mục trạng thái/luật SLA **theo cây** ⇒ 8 test fail với 404; đã thêm `testTreeID = 1` và truyền `tree_id` vào `seedPlainStatus`/`seedCounterStatus`. (b) `crates/apex-sla-rs/tests/integration.rs` chỉ áp migration 0001..0008 nên DB kiểm thử thiếu `statuses.tree_id`, trong khi worker SLA truy vấn luật theo `tree_id` ⇒ **16/19 test fail**; đã thêm `LEADS_SCHEMA_0015`, cho `tao_trang_thai`/`tao_luat`/`hen_gio_da_den_han` nhận `tree_id`. **Kiểm chứng thật** (PostgreSQL 17 :55432, Valkey :56379, Kafka :59092 — container `apexcrm-fintech-dev-*`): `go test ./...` xanh cho **cả 3 service Go** (Leads httpapi 41.6s, IAM httpapi 133.9s + repository 68.2s, Notify); `cargo test --workspace` xanh **191 test**; `cargo clippy --workspace --all-targets -- -D warnings` sạch; `cargo fmt --all -- --check` sạch; web `tsc --noEmit` sạch + `npm test` **38/38** + `npm run build` thành công; test mới `services/leads/internal/transport/httpapi/note_test.go` **3/3 PASS** (ghi chú thành công + hiện trong nhật ký; nhân viên khác bị 404; ghi chú rỗng bị 400). **Kiểm chứng lại (03/12, chạy tuần tự)**: `cargo test -p apex-routing-rs --test integration` **23/23 PASS**; `cargo test --workspace` PASS 0 fail; clippy + `cargo fmt --check` sạch; `go test ./...` xanh cho cả 3 service Go (Leads httpapi 46.9s, IAM httpapi 121.6s + repository 95.0s, Notify); web `tsc --noEmit` sạch + **38/38** Vitest + `npm run build` thành công. **Đã tìm ra nguyên nhân gốc của các lần fail trước**: các bộ test Rust và Go dùng chung DB kiểm thử + chung Valkey cho bộ đếm SWRR ⇒ **chạy song song là ghi đè lẫn nhau** (3 test routing fail, 3 test kafka fail, 8 test Leads fail 404). Chạy tuần tự là xanh toàn bộ, mã nguồn không sai. **Rủi ro còn lại**: các DB kiểm thử trên máy dev (`apexcrm_sla_test`…) được tạo **trước** migration 0015 nên thiếu cột `tree_id` — bộ test Rust nay tự áp migration nên không còn phụ thuộc trạng thái DB cũ. Xem mục 2.3.3, 2.3.4, 9. |