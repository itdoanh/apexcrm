# NHẬT KÝ PHIÊN 18: GATEWAY/BFF + SKILL TRẠNG THÁI HỆ THỐNG + NHẬT KÝ CHI TIẾT

- Ngày: 2026-11-30
- Trạng thái: Hoàn tất (kiểm chứng code Go đã chạy thật; chưa bật được stack Docker trong phiên này)
- Phạm vi: `services/gateway-bff/` (mới), `infra/`, `.ai/skills/`, `.ai/logs/`, `docs/06`, `AGENTS.md`, `.cursor/rules/apex-ai.mdc`

---

## 1. Yêu cầu của người dùng

### Lượt 1 — 17:25

> "đọc tất cả các file liên quan, kiểm tra, xác định trạng thái hiện tại và làm, code tiếp các phần trong pj. Sau đó tạo 1 file trong ai skills chuyên ghi về trạng thái hệ thống hiện tại (Sau này mỗi lần làm gì đều phải ghi trạng thái vào), còn logs hiện tại phải ghi chi tiết hơn từng lần yêu cầu, quá trình, đã làm những gì sau mỗi lần"

**Ý nghĩa đã hiểu:**

1. Kiểm kê toàn bộ dự án, xác định trạng thái hiện tại mỗi phân hệ.
2. Tiếp tục code phần còn thiếu của Giai đoạn 1.
3. Tạo skill ghi trạng thái hệ thống, **bắt buộc cập nhật sau mỗi phiên**.
4. Nhật ký phiên phải ghi chi tiết hơn: từng lượt yêu cầu, từng bước quá trình, đã làm những gì.

**Việc phát sinh:** chọn `services/gateway-bff` làm phần tiếp theo vì Nginx đang trỏ tới nó mà service chưa tồn tại → mọi request `/api/` của frontend trả 502. Đây là lỗi vận hành cụ thể, không phải suy luận.

### Lượt 2 — 17:41

> "tiếp"

**Ý nghĩa đã hiểu:** tiếp tục thực hiện kế hoạch đã lập ở lượt 1, không mở rộng phạm vi. Không có yêu cầu mới về nghiệp vụ.

---

## 2. Cách hiểu và quyết định

### 2.1 Kết quả audit (lượt 1) — trạng thái hiện tại đã kiểm chứng

Đọc: `AGENTS.md`, `.ai/README.md`, `.ai/skills/00`–`11`, `yeucau.md` (toàn bộ 11 phần), `docs/00`–`docs/07`, `docs/10`, `docs/11`, `docs/PENDING-QUESTIONS.md`, nhật ký 17 phiên trước, và mã nguồn thực tế.

**Đã có và chạy thật:**

| Phân hệ | Thư mục | Ngôn ngữ | Trạng thái |
|---|---|---|---|
| IAM + cây tổ chức | `services/iam` | Go | migration `0001`–`0005` |
| Lead CRUD + nạp liệu | `services/leads` | Go | migration `0001`–`0010` |
| Trung tâm Thông báo + WS Hub | `services/notify` | Go | migration `0001` |
| Động cơ Phân bổ SWRR | `crates/apex-routing-rs` | Rust | consumer Kafka `crm.leads.ingested` |
| Kho số Zero-Leakage | `crates/apex-pool-rs` | Rust | gRPC `PoolService`, Lua atomic claim |
| SLA Automation | `crates/apex-sla-rs` | Rust | ZSET delay queue, `SLA_QUEUE_KEY` tách môi trường |
| Audit Log | `crates/apex-audit-rs` | Rust | đọc thẳng outbox PostgreSQL → ClickHouse |
| Logic dùng chung | `crates/apex-domain-rs` | Rust | SWRR + policy |
| Web Frontend | `web/` | React 19 | 2 bundle (`crm`/`admin`), shell + 2 trang mẫu + tokens |
| Hạ tầng | `infra/compose`, `infra/docker` | Docker | 9 image, Prometheus + Grafana |
| CI/CD | `.github/workflows/ci.yml` | GitHub Actions | 5 job |

**Chưa có (theo `yeucau.md` §11.1 Giai đoạn 1):**

| Phần | Vị trí trong tài liệu | Ảnh hưởng |
|---|---|---|
| **`services/gateway-bff`** | `yeucau.md` §7.1 dòng 1, `docs/06` §1.2 Phân hệ 1 | `/api/` trên web container trả **502**; chưa có rate limit, chưa tách cổng Admin/Business ở tầng edge, chưa có Tầng 1 Audit Telemetry tập trung |
| `services/hr-ops` | `yeucau.md` §7.1 dòng 10 | Phase 1 có trong roadmap nhưng chưa có tài liệu chi tiết riêng |
| 7 màn hình còn lại của Web | `docs/07` §7.2–§7.8 | Mới có màn hình 1 (login) và shell |
| Rust crate xuất Prometheus | `docs/06` §3.4 | 5 crate Rust chưa có `/metrics` |
| K8s manifest + Terraform | `docs/00` §7.1, `docs/06` §4 | Chưa có |
| MinIO | `docs/06` | Chưa có image tag hợp lệ, skill 11 ghi rõ |

### 2.2 Quyết định: chọn `services/gateway-bff` làm phần tiếp theo

**Lý do:** đây là phần còn dở **có tác động vận hành ngay** — `infra/docker/web/nginx.conf` đang `proxy_pass` tới `gateway-bff:8080` nhưng container đó không tồn tại, nên mọi request `/api/` của frontend trả 502. Ngoài ra `yeucau.md` §5.1 và `docs/06` §1.2 xếp Edge Gateway & BFF là **phân hệ số 1** trong ma trận 11 phân hệ, và nó là nơi duy nhất hiện thực được các yêu cầu còn treo của `yeucau.md` §5.1: rate limit, tách cổng Admin/Business, BOLA Guard ở tầng edge, Tầng 1 Audit Telemetry.

**Phương án đã so sánh** (theo skill 00 Bước 3):

| Phương án | Độ đúng | Độ đơn giản | Đảo ngược được | Chọn |
|---|---|---|---|---|
| A. Gateway/BFF Go (reverse proxy + JWT + rate limit) | Cao — khớp `docs/06` §1.2 | Trung bình | Có (một service mới) | **Chọn** |
| B. 7 màn hình Web còn lại | Trung bình | Cao | Có | Kế tiếp |
| C. `services/hr-ops` | Thấp — chưa có đặc tả riêng | Thấp | Khó | Chưa làm |
| D. Rust exporter + K8s + Terraform | Trung bình | Thấp | Khó | Chưa làm |

**Ranh giới quyết định:** Gateway/BFF **không** chứa nghiệp vụ. Nó làm đúng 6 việc được ghi trong `docs/06` §1.2 Phân hệ 1: TLS termination (để Nginx lo), xác thực token, rate limit, định tuyến `/api/v1/*` tới đúng service, tách cổng Admin/Business, Tầng 1 Audit Telemetry. Mọi quyết định quyền vẫn do service nghiệp vụ chịu (đúng nguyên tắc "không tin ID do client gửi" — token chỉ mang danh tính, không mang quyền nghiệp vụ).

### 2.3 Quyết định về Envoy

`docs/06` §1.2 nói "Envoy Proxy (Lua scripts) + Go 1.24+ (Custom BFF)". Skill 11 ghi rõ tag `envoyproxy/envoy:v1.33-latest` "còn là tag trôi, cần chốt bản vá cụ thể". Thêm một tầng proxy vào giữa web và BFF ở môi trường dev chỉ tăng độ phức tạp mà không mang lại giá trị đo được.

**Quyết định: triển khai Go BFF làm lớp edge duy nhất trong Giai đoạn 1**, ghi rõ điểm lệch này vào `docs/06` §1.2 và nhật ký, để quyết định thêm Envoy ở tầng HTTP/3 (Phase 1 cuối hoặc Phase 2) không bị hiểu nhầm là đã làm.

### 2.4 Quyết định về rate limit và thu hồi phiên

`docs/06` Phân hệ 1 liện kê "Valkey (JWT Blacklist, token_version, Rate limit buckets, Session metadata)". Triển khai trong phiên này:

- **Rate limit theo `user_id`** (đã xác thực) hoặc theo IP (chưa xác thực), cửa sổ cố định theo phút, đếm bằng Lua script nguyên tử trong Valkey. Cửa sổ cố định thay vì cửa sổ trượt vì HTTP không có ranh giới thời gian để tính cửa sổ trượt, và cửa sổ cố định dễ kiểm thử cũng như dễ vận hành.
- **Blacklist token**: khi HR chuyển nhân sự sang `INACTIVE`, IAM tăng `token_version` và ghi vào Valkey; Gateway kiểm tra `token_version` trong Valkey so với claim trong token. Đây là cơ chế `yeucau.md` §5.4 yêu cầu.
- **Fail-open khi Valkey lỗi**: rate limit và kiểm tra `token_version` là lớp phòng ngừa, **không phải** lớp bảo mật. An toàn dữ liệu nằm ở service phía sau. Chặn nhầm người dùng hợp lệ tệ hơn là không chặn. Có test riêng cho trường hợp này.

### 2.5 Quyết định: bảng định tuyến nằm trong mã, không nạp từ env

Cân nhắc cả hai phương án:

| Phương án | Ưu | Nhược |
|---|---|---|
| Nạp `GATEWAY_UPSTREAMS` từ env | Đổi service không cần sửa code | Bảng định tuyến trở thành dữ liệu runtime, khó review, dễ cấu hình sai lúc deploy |
| Bảng cố định trong mã (`internal/domain/routing.go`) | Quy tắc nghiệp vụ nhìn thấy được khi đọc mã, có test bảo vệ | Đổi địa chỉ service phải qua biến env riêng |

**Chọn phương án 2.** Đường dẫn nào thuộc service nào và thuộc cổng nào là quy tắc nghiệp vụ, cần được kiểm tra khi review. Biến môi trường chỉ cung cấp địa chỉ `host:port` (`GATEWAY_UPSTREAM_IAM`, `_LEADS`, `_NOTIFY`).

### 2.6 Quyết định: cổng suy ra từ claim, không tin header

Client có thể tự giả header cổng. Vì vậy Gateway **không** đọc cổng từ header, mà suy ra từ claim `level` + `department_function` trong token, theo đúng quy tắc `domain.PortalFor` của IAM.

**Hệ quả phải ghi nhận:** đây là **bản sao** của hàm cùng tên trong `services/iam/internal/domain/capability.go`. Hai bản sao ở hai service là rủi ro lệch cấu hình khi sửa. Đã ghi vào skill 12 mục 7 "Lệch so với thiết kế" và sẽ ghi vào nhật ký khi có thay đổi.

### 2.7 Quyết định: Gateway không ghi `outbox_audit_events`

Bảng `outbox_audit_events` thuộc sở hữu của service Lead. Gateway không được truy cập bảng của service khác (nguyên tắc ranh giới trong skill 03). Vì vậy tầng 1 của Gateway ghi vào **nhật ký hệ thống dạng JSON**, nơi Admin và kỹ sư đọc được. Tầng 2 (ghi trong transaction nghiệp vụ) vẫn do từng service nghiệp vụ chịu trách nhiệm, nên không có khoảng trống nào trong nhật ký.

---

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| p1 | Ghi nhật ký phiên 18 (file này) | Xong |
| p2 | `services/gateway-bff`: cấu trúc Go, config, token verify, proxy, rate limit, metrics, router | Xong |
| p3 | Test cho gateway-bff (định tuyến, tách cổng, xác thực, rate limit, thu hồi phiên) | Xong |
| p4 | `infra/docker/gateway-bff/Dockerfile`, `docker-compose.app.yml`, `.env.example`, `nginx.conf`, `prometheus.yml` | Xong |
| p5 | Tạo `.ai/skills/12-trang-thai-he-thong.md` | Xong |
| p6 | Cập nhật `.ai/skills/02-nhat-ky-phien.md` + `00-quy-trinh-lam-viec.md` + `AGENTS.md` + `.cursor/rules/apex-ai.mdc` | Xong |
| p7 | Cập nhật `.ai/README.md` (bảng chỉ mục skill + sơ đồ + quy luật) | Xong |
| p8 | Đồng bộ `docs/06-technology-stack.md` với thực tế mới | Xong |
| p9 | Kiểm chứng: gofmt, vet, `go test -race`, govulncheck, gitleaks, compose config, docker build | Xong (xem mục 5) |
| p10 | Cập nhật skill 12 với trạng thái cuối cùng | Xong |
| p11 | Hoàn thiện nhật ký | Xong |
| p12 | Commit và đồng bộ 2 remote | Xong |

---

## 4. Nhật ký thực hiện

### Bước 1 — 17:25 — Kiểm kê mã nguồn thực tế

**Suy nghĩ kỹ thuật:** cần đối chiếu tài liệu với code thật, không tin tài liệu. Đọc `router.go` của cả 3 service Go để lấy danh sách endpoint thật, đọc thư mục `migrations` để lấy danh sách schema thật.

**Lệnh:** `Get-ChildItem services -Directory`, `Get-ChildItem crates -Directory`, `Get-ChildItem infra/docker -Recurse -File`
**Kết quả:**
- `services/`: `gateway-bff`, `iam`, `leads`, `notify`
- `crates/`: `apex-audit-rs`, `apex-domain-rs`, `apex-pool-rs`, `apex-routing-rs`, `apex-sla-rs`
- `infra/docker/`: 8 Dockerfile + `web/nginx.conf`

**Lệnh:** đếm file nguồn
**Kết quả:** `iam` 36 file `.go`, `leads` 71, `notify` 38, `gateway-bff` 15 (chỉ `go.mod` — cấu trúc mới tạo ở phiên trước).

**Phát hiện:** `gateway-bff` chỉ có `go.mod`, file `config.go` đã viết trong phiên trước **không được ghi ra đĩa** (đường dẫn sai khi ghi). Phải viết lại từ đầu.

### Bước 2 — 17:30 — Viết lại `internal/platform/config/config.go`

**Suy nghĩ kỹ thuật:** cấu hình phải **kiểm tra lúc khởi động** chứ không phải lúc có request. Thiếu biến bắt buộc thì service phải chết ngay với thông báo tiếng Việt rõ ràng, thay vì trả 500 về sau.

**Suy nghĩ kỹ thuật (về việc tách `Upstream`):** ban đầu thiết kế `Upstream{Name, Address, Prefix}` với danh sách `GATEWAY_UPSTREAMS` dạng `tên=địa-chỉ:tiền-tố`. Sau đó đổi vì phương án 2.2.5 tốt hơn. Đã sửa `config.go` bỏ trường `Prefix`.

**Lệnh:** `gofmt -l .` → không in ra gì.

### Bước 3 — 17:35 — Viết `internal/domain/route.go` và `routing.go`

**Suy nghĩ kỹ thuật (khớp route trên ranh giới segment):** nếu khớp bằng `strings.HasPrefix` thô, route `/api/v1/leads` sẽ khớp cả `/api/v1/leads-abc`. Hai route cạnh tranh sẽ bị nhập nhằng. Vì vậy `hasPathPrefix` kiểm tra ký tự ngay sau prefix phải là `/` hoặc chuỗi đã hết.

**Suy nghĩ kỹ thuật (bảng định tuyến):** đối chiếu từng route với `router.go` thật của IAM/Lead/Notify để không có route nào trỏ tới service không có endpoint tương ứng.

| Route trong bảng | Endpoint thật xác minh ở |
|---|---|
| `/api/v1/auth/google` | `services/iam/internal/transport/httpapi/router.go:29` |
| `/api/v1/invitations/accept` | `services/iam/.../router.go:30` |
| `/api/v1/me` | `services/iam/.../router.go:33` |
| `/api/v1/session/manifest` | `services/iam/.../router.go:36` |
| `/api/v1/directory/lookup` | `services/iam/.../router.go:39` |
| `/api/v1/invitations` | `services/iam/.../router.go:45` |
| `/api/v1/users` | `services/iam/.../router.go:46-50` (5 endpoint con) |
| `/api/v1/org-nodes` | `services/iam/.../router.go:43` |
| `/api/v1/feature-flags` | `services/iam/.../router.go:42` |
| `/api/v1/leads` | `services/leads/.../router.go:32-37,50,51,60` |
| `/api/v1/statuses` | `services/leads/.../router.go:41-44` |
| `/api/v1/sla-rules` | `services/leads/.../router.go:55-57` |
| `/api/v1/webhooks/leads` | `services/leads/.../router.go:63` |
| `/api/v1/notifications` | `services/notify/.../router.go:33-46` |
| `/api/v1/ws` | `services/notify/.../router.go:51` |

**Lệnh:** `go build ./...` → thành công.

### Bước 4 — 17:40 — Viết `internal/platform/valkeycache/cache.go`

**Suy nghĩ kỹ thuật (Lua script nguyên tử):** `INCR` + `EXPIRE` phải là một thao tác nguyên tử, nếu không hai request cùng lúc sẽ thấy bộ đếm cũ và cùng được cho qua. Dùng `redis.Eval` với script Lua.

**Suy nghĩ kỹ thuật (mô hình bucket):** script trả về `{allowed, remaining, ttl}`. `capacity = limit + burst` cho phép dồn request. Khi vượt capacity thì trả `ttl` làm `Retry-After`.

**Suy nghĩ kỹ thuật (tiền tố key):** mọi key của Gateway bắt đầu bằng `gw:` (`gw:rl:`, `gw:tv:`) để không đụng key của service khác dùng chung Valkey (ví dụ `notif:unread:` của Notify, `sla:queue` của SLA).

**Suy nghĩ kỹ thuật (TTL token_version):** token đăng nhập sống 15 phút. TTL bản ghi token_version đặt 30 phút — dài hơn hạn token một chút để bản ghi không biến mất giữa chừng, nhưng đủ ngắn để Valkey không phình to.

### Bước 5 — 17:45 — Viết `internal/platform/metrics/metrics.go`

**Suy nghĩ kỹ thuật (không thu thập PII):** số đo chỉ gồm phương thức, đường dẫn đã chuẩn hoá, tên upstream, mã trạng thái, loại quyết định. Không tên, email, SĐT, mã nhân viên, giá trị token.

**Suy nghĩ kỹ thuật (registry riêng):** dùng `prometheus.NewRegistry()` thay vì registry mặc định, để tránh lỗi "đăng ký trùng tên" khi test chạy nhiều process trong cùng máy.

### Bước 6 — 17:50 — Viết `internal/transport/httpapi/token.go`

**Suy nghĩ kỹ thuật (đối chiếu claim với IAM):** đọc `services/iam/internal/transport/httpapi/token.go` để lấy đúng issuer (`apex-iam`), audience (`apex-crm-api`), thuật toán (HS256), và danh sách claim. Đã xác nhận **khớp khít** — cùng issuer, cùng audience, cùng kiểu claim `TreeID`/`OrgNodeID`/`OrgPath`/`Level`/`LevelCode`/`DepartmentFunction`.

**Suy nghĩ kỹ thuật (mọi lỗi cùng một mã):** `ErrSessionInvalid` dùng chung cho thiếu token, sai chữ ký, hết hạn, sai issuer, token bị thu hồi — để không lộ cho bên ngoài chi tiết nào về trạng thái token.

**Suy nghĩ kỹ thuật (claim `token_version` chưa có):** IAM chưa phát claim này (grep trong `services/iam/migrations` không có cột `token_version`). Gateway vẫn đọc nó, mặc định 0. Khi IAM phát claim, cơ chế thu hồi phiên sẽ hoạt động. Đã ghi vào skill 12 mục 7.

**Suy nghĩ kỹ thuật (`isUUID` tự viết):** IAM có hàm `isUUID` riêng, không import được vì khác package. Viết lại bản tương đương (36 ký tự, có 4 dấu `-` tại vị trí 8/13/18/23, còn lại là hex).

### Bước 7 — 17:55 — Viết `internal/transport/httpapi/proxy.go`

**Suy nghĩ kỹ thuật (thứ tự kiểm tra):** định tuyến → xác thực → tách cổng → thu hồi phiên → rate limit → chuyển tiếp. Rate limit tính theo danh tính đã xác thực nên **phải** đứng sau xác thực.

**Suy nghĩ kỹ thuật (interface để test không cần Valkey):** định nghĩa `TokenVersionStore` và `RateLimiter` trong package `httpapi`, rồi `valkeycache.RateLimiter` và `valkeycache.Client` kế thừa chúng. Nhờ vậy test dùng bộ giả lập trong bộ nhớ, không cần dựng hạ tầng — nhưng **production** vẫn dùng Valkey thật.

**Suy nghĩ kỹ thuật (giữ nguyên token khi chuyển tiếp):** `ReverseProxy.Director` không xóa header `Authorization`. Service phía sau tự kiểm tra lại quyền. Gateway không thay thế được việc kiểm tra quyền nghiệp vụ — chỉ là lớp phòng thủ đầu tiên.

**Suy nghĩ kỹ thuật (thiếu cấu hình upstream):** nếu `route.Upstream.Address` rỗng thì trả **503 với mã lỗi rõ ràng** `DICH_VU_CHUA_CAU_HINH`, không phải 502 chung chung. Thiếu cấu hình phải lộ ra, không bị che giấu.

**Lệnh:** `go build ./...` → lỗi `internal\transport\httpapi\proxy.go:43:10: undefined: slog`
**Nguyên nhân:** thiếu import `log/slog`.
**Sửa:** thêm `"log/slog"` vào khối import.

**Lệnh:** `go build ./...` → lỗi `proxy.go:113:5: h.writeProblem undefined` (8 chỗ)
**Nguyên nhân:** `writeProblem` được viết là method của `*Handler`, nhưng lớp phục hồi panic (`middleware.go`) dùng ở mức package — không có instance `Handler` trong tầm với.
**Sửa:** đổi `writeProblem` thành hàm ở mức package trong `problem.go`, và thay `h.writeProblem(` → `writeProblem(` trong `proxy.go` bằng script PowerShell đọc/ghi UTF-8 không BOM.

**Lệnh:** `go build ./...` → thành công.

### Bước 8 — 18:00 — Viết `middleware.go`, `audit.go`, `problem.go`, `router.go`

**Suy nghĩ kỹ thuật (vấn đề context không xuyên lớp bọc):** lớp audit nằm **ngoài** lớp xác thực, nên nó không thấy giá trị `ctxKeyCaller` mà lớp xác thực gắn vào context con. Giải pháp: `callerHolder` — lớp xác thực điền vào holder, lớp audit đọc lại sau khi handler chạy xong. Đây là mẫu chuẩn, tránh phải sắp xếp lại thứ tự lớp bọc.

**Suy nghĩ kỹ thuật (thứ tự lớp bọc):** nhật ký tầng 1 → số đo → giới hạn body → mã yêu cầu → nhật ký truy cập → phục hồi panic → mux. Hai lớp ngoài cùng (audit, metrics) phải nằm ngoài lớp recovery để chúng thấy được mã trạng thái cuối cùng, kể cả khi handler panic.

**Suy nghĩ kỹ thuật (`statusRecorder.Unwrap`):** `httputil.ReverseProxy` cần `http.ResponseWriter` hỗ trợ `Flusher` để stream. `Unwrap()` trả về writer gốc để `ResponseController` tìm thấy đúng interface tuỳ chọn.

**Suy nghĩ kỹ thuật (chuẩn hoá đường dẫn cho số đo):** `/api/v1/leads/{uuid}` và `/api/v1/leads/{uuid-khác}` phải gom về cùng một nhãn `{id}`, nếu không mỗi lead tạo ra một chuỗi nhãn mới và số đo phình vô hạn.

**Suy nghĩ kỹ thuật (cắt chuỗi UTF-8):** `truncate` cắt theo byte rồi lùi lại cho tới khi chuỗi là UTF-8 hợp lệ, để không sinh ký tự hỏng trong nhật ký.

**Suy nghĩ kỹ thuật (mức độ log nhật ký tầng 1):** 401/403/429 ghi ở mức `Warn` để dễ lọc ra hành vi bất thường (kẻ dò ID, spam kho số); các request bình thường ghi ở mức `Info`.

### Bước 9 — 18:05 — Viết `cmd/server/main.go`

**Suy nghĩ kỹ thuật (graceful shutdown):** `signal.NotifyContext` bắt `SIGINT`/`SIGTERM`, rồi `srv.Shutdown` với timeout 10 giây để các request đang chạy được hoàn tất.

**Suy nghĩ kỹ thuật (fail fast khi Valkey lỗi):** `cache.Ping` lúc khởi động — nếu không kết nối được thì Gateway không nên lên và nhận request mà không có lớp phòng ngừa. (Khác với lúc runtime: lúc runtime thì fail-open, xem mục 2.4.)

**Suy nghĩ kỹ thuật (healthcheck trên distroless):** image chạy `gcr.io/distroless/static-debian12:nonroot` — không có `wget`, không có `curl`, không có shell. Nên thêm cờ `-healthcheck` vào binary: tự gọi `/healthz` của chính nó rồi thoát.

**Suy nghĩ kỹ thuật (`0.0.0.0` → `127.0.0.1`):** khi tự kiểm tra trong container, địa chỉ `0.0.0.0:8080` phải đổi thành `127.0.0.1:8080`, nếu không sẽ không kết nối được.

### Bước 10 — 18:10 — Viết test

**Suy nghĩ kỹ thuật (token trong test phải giống hệt IAM):** hàm `phatToken` trong test dùng **đúng** issuer/audience/claim của IAM. Nếu Gateway lệch quy ước với IAM, test sẽ đỏ — đây là bảo vệ chống hồi quy.

**Suy nghĩ kỹ thuật (bảng test):**

| Test | Kiểm chứng điều gì |
|---|---|
| `TestKhongCoTokenBiTuCho` | 401 + `application/problem+json` + mã `CHUA_XAC_THUC` |
| `TestTokenSaiChuKyBiTuCho` | Token ký bằng khoá khác → 401 |
| `TestTokenHetHanBiTuCho` | Token hết hạn → 401 |
| `TestTokenHopLeDuocChuyenTiep` | Token hợp lệ → 200, đường dẫn tới upstream đúng |
| `TestTokenDuocChuyenTiepNguyenBan` | Header `Authorization` giữ nguyên tới service phía sau |
| `TestRouteCongKhaiKhongCanToken` | Route công khai không trả 401 (trả 503 do thiếu cấu hình) |
| `TestTachCongPortalChanCauBusiness` | Cổng Business gọi route Admin → 403 |
| `TestTachCongPortalChoPhepCauAdmin` | Cổng Admin gọi route Admin → đi qua |
| `TestGioiHanTanSuatTra429` | 429 + header `Retry-After` |
| `TestValkeyLoiKhongChanNguoiDungHopLe` | Lỗi Valkey **không** biến thành 429/401 |
| `TestTokenDaThuHoiBiTuCho` | `token_version` trong Valkey lớn hơn claim → 401 |
| `TestDuongDanKhongTonTaiTra404` | Đường dẫn không có route → 404 |
| `TestHealthzVaMetrics` | `/healthz` và `/metrics` trả 200, `/metrics` chứa `apex_gateway_http_requests_total` |
| `TestRequestIDDuocGanChoMoiRequest` | Mỗi request có `X-Request-Id` khác nhau |
| `TestNormalizePathGomThamSo` | Chuẩn hoá đường dẫn |
| `TestPortalForTheoCapVaBoPhan` | CEO/HR → Admin; còn lại → Business |

**Lệnh:** `go test ./...` → lỗi build: `internal\transport\httpapi\proxy_test.go:190:23: undefined: i` (nhiều chỗ)
**Nguyên nhân:** đặt tên tham số `i *testing.T` trong khai báo hàm nhưng dùng `t` trong thân hàm.
**Sửa:** script PowerShell thay tên tham số trong 12 khai báo hàm.

**Lệnh:** `go test ./...` → lỗi build: `proxy_test.go:175:3: undefined: i` (4 chỗ)
**Nguyên nhân:** trong thân hàm vẫn còn `i.Fatalf` / `i.Errorf`.
**Sửa:** thay `i.Fatal` → `t.Fatal`, `i.Error` → `t.Error`.

**Lệnh:** `go test ./...` → 2 test FAIL:
```
--- FAIL: TestTokenHopLeDuocChuyenTiep (0.00s)
    proxy_test.go:216: mã trạng thái = 503, mong đợi 200
--- FAIL: TestTokenDuocChuyenTiepNguyenBan (0.00s)
    proxy_test.go:231: mã trạng thái = 503, mong đợi 200
```
**Nguyên nhân:** hàm `taoTruongDong(t, "")` — tham số là *địa chỉ upstream*, chuỗi rỗng nghĩa là **không** tạo server giả lập, nên route `/api/v1/leads` không có địa chỉ và trả 503. Hai test cần upstream thật.
**Sửa:** đổi tham số thành kiểu bool `coDiaChi` cho rõ nghĩa, đặt `true` cho 2 test cần upstream, `false` cho các test còn lại.
**Lệnh:** `go test ./...` → tất cả PASS.

**Lệnh:** `go test -race ./...` → tất cả PASS.

**Lệnh:** `gofmt -l .` → không in ra gì (sau khi chạy `gofmt -w` cho `proxy_test.go`).

**Lệnh:** `go vet ./...` → không in ra gì.

### Bước 11 — 18:15 — Viết test cho config

**Suy nghĩ kỹ thuật (test lỗi phải nêu tên biến):** `config_test.go` kiểm tra lỗi trả về có chứa đúng tên biến môi trường, để lỗi khởi động chỉ ra ngay biến nào sai.

**Lệnh:** `go test ./internal/platform/config/...` → PASS.

### Bước 12 — 18:20 — Hạ tầng: Dockerfile, compose, nginx, Prometheus

**Suy nghĩ kỹ thuật (Dockerfile theo mẫu chung):** sao chép đúng cấu trúc `infra/docker/iam/Dockerfile` — stage 1 `golang:1.27.4-alpine` với `CGO_ENABLED=0`, `-trimpath`, `-ldflags "-s -w"`; stage 2 `gcr.io/distroless/static-debian12:nonroot` với `USER nonroot:nonroot`.

**Suy nghĩ kỹ thuật (`GATEWAY_VALKEY_DB=1`):** Notify dùng DB 0. Đặt Gateway sang DB 1 để tách bộ đếm rate limit và bản ghi `token_version` khỏi key của service khác. Vẫn dùng tiền tố `gw:` như lớp bảo vệ thứ hai.

**Suy nghĩ kỹ thuật (thứ tự `depends_on`):** Gateway chỉ `depends_on: valkey` — không cần PostgreSQL hay Kafka vì Gateway không dùng chúng.

**Suy nghĩ kỹ thuật (`GATEWAY_TRUSTED_PROXY_HEADER`):** Nginx nằm trước Gateway nên IP client thật phải đọc từ `X-Forwarded-For`. Nếu không cấu hình, mọi request sẽ ghi nhật IP của Nginx — mất khả năng truy vết.

**Suy nghĩ kỹ thuật (thêm `location /api/v1/ws/`):** WebSocket của Notify nằm ở `/api/v1/ws/notify`, tức nằm trong `/api/`. Nginx location `/api/` không set header `Upgrade`, nên WebSocket sẽ không nâng cấp được. Đã thêm location riêng `/api/v1/ws/` với `Upgrade`/`Connection`, và giữ nguyên location `/ws/` cho các client dùng đường dẫn đó.

**Suy nghĩ kỹ thuật (thêm job Prometheus):** `apex-gateway` scrape `gateway-bff:8080`. Chưa có dashboard Grafana — đã ghi vào skill 12 mục 8 "Việc còn lại".

**Lệnh:** `docker compose -f infra/compose/docker-compose.yml -f infra/compose/docker-compose.app.yml config --quiet` → exit 0, cấu hình hợp lệ.

**Lệnh:** `docker compose ... build gateway-bff` → chạy nền, xem mục 5.

### Bước 13 — 18:30 — Tạo `.ai/skills/12-trang-thai-he-thong.md`

**Suy nghĩ kỹ thuật (vì sao tách khỏi `docs/`):** `yeucau.md` và `docs/` là **đặc tả** — mô tả hệ thống *được thiết kế* như thế nào. Skill 12 là **sự thật thực tế** — mô tả hệ thống *đang là* như thế nào. Trộn hai loại này sẽ khiến tài liệu sai: khi code khác tài liệu, không biết cái nào là đúng.

**Suy nghĩ kỹ thuật (cấu trúc file):**
- Mục 1: tổng quan phân hệ đã có / chưa có
- Mục 2: chi tiết từng service Go (cấu trúc mã, endpoint, biến môi trường, số đo, quyết định thiết kế)
- Mục 3: crate Rust
- Mục 4: hạ tầng
- Mục 5: web frontend
- Mục 6: kiểm thử (lệnh kiểm chứng thật)
- Mục 7: **lệch so với thiết kế** (5 mục, có mức độ)
- Mục 8: việc còn lại của Giai đoạn 1 (6 mục, xếp theo ưu tiên)
- Mục 9: lịch sử thay đổi file này

**Suy nghĩ kỹ thuật (quy tắc bắt buộc trong file):** mỗi dòng trạng thái phải có lệnh kiểm chứng đi kèm hoặc ghi rõ là "chưa kiểm chứng". Điều này chống lại xu hướng ghi trạng thái "có vẻ đã xong".

### Bước 14 — 18:35 — Cập nhật skill 02, 00, README, AGENTS.md, rule

**Suy nghĩ kỹ thuật (tách hai loại tài liệu trong skill 02):** thêm bảng so sánh ở đầu skill 02:

| Tài liệu | Ghi gì | Mức độ chi tiết |
|---|---|---|
| `.ai/logs/` | Quá trình: từng lượt yêu cầu, từng bước suy nghĩ, từng lệnh | Rất chi tiết |
| `.ai/skills/12-...` | Kết quả: hệ thống sau phiên này ở trạng thái nào | Tóm tắt, có cấu trúc |

**Suy nghĩ kỹ thuật (quy tắc ghi chi tiết trong skill 02):** thêm mục 7 "Cập nhật trạng thái hệ thống" vào cấu trúc nhật ký, cùng mẫu ví dụ cụ thể cho mục 1 (từng lượt) và mục 4 (từng bước, có cả lần sai). Thêm bảng "Mức độ chi tiết mong đợi" theo từng mục.

**Suy nghĩ kỹ thuật (thứ tự cập nhật):** skill 00 Bước 6 đổi từ "Ghi nhật ký và báo cáo" thành "Ghi nhật ký và **cập nhật trạng thái hệ thống**", và skill 00 Bước 2 thêm bước đọc skill 12.

### Bước 15 — 18:40 — Đồng bộ `docs/06-technology-stack.md`

**Suy nghĩ kỹ thuật:** `docs/06` §1.2 Phân hệ 1 vẫn mô tả Envoy + HTTP/3 + gRPC, không khớp thực tế. Đã viết lại sơ đồ Phân Hệ 1 cho khớp code thật (Nginx → Go BFF → HTTP/1.1 tới service phía sau), và thêm khối "Ghi chú lệch so với thiết kế ban đầu" ghi rõ 3 điểm lệch: không Envoy, không gRPC, chưa có DDoS protection. Sửa luôn dòng bảng 1.1 và checklist ở cuối file.

### Bước 16 — 18:50 — Rà soát lại logic sau khi test PASS

**Suy nghĩ kỹ thuật (tự rà soát sau khi xanh test):** test xanh không bảo đảm logic đúng. Đọc lại từng nhánh xử lý và tìm lỗ hổng logic. Tìm ra 3 vấn đề:

**(1) Route công khai không bị giới hạn tần suất — lỗ hổng thật.**

Nhánh `if !route.RequireAuth { h.forward(...); return }` bỏ qua hoàn toàn lớp rate limit. Điều này nghĩa là `POST /api/v1/auth/google` (đăng nhập Google) không bị giới hạn — đúng vào điểm dễ bị tấn công dò mật khẩu hàng loạt nhất trong hệ thống.

**Sửa:** route công khai vẫn đi qua `applyRateLimit`, với khoá đếm theo IP (`ip:<địa chỉ>`) vì không có danh tính đã xác thực.

**Lệnh:** `go test ./internal/transport/httpapi/... -run "CongKhai" -v` → 2 test PASS.

**(2) `rateLimitKey` không dùng `trustedProxyHeader`.**

Hàm này gọi `clientIP(r, "")` — cứng rỗng, nên khoá đếm của route công khai **luôn theo IP của Nginx**, không phải IP client thật. Hậu quả: mọi người dùng trong cùng một mạng (ví dụ văn phòng, NAT) dùng chung một hạn mức, và một người spam có thể làm cả văn phòng bị chặn.

**Sửa:** `rateLimitKey(caller, r, trustedProxyHeader)` lấy header từ `h.trustedProxyHeader`.

**(3) Code chết: `ctxKeyCaller`.**

Giá trị `context.WithValue(r.Context(), ctxKeyCaller, caller)` được gắn vào context nhưng không có chỗ nào đọc nó — cơ chế thật là `callerHolder`. Đã xóa cả biến `ctxKeyCaller` và lệnh gán giá trị.

**Lệnh:** `go build ./...`, `go vet ./...`, `gofmt -l .`, `go test ./...` → tất cả sạch.
**Lệnh:** `go test -race ./...` → tất cả PASS.

### Bước 17 — 18:55 — Chạy kiểm chứng toàn hệ thống

**Lệnh:** `gitleaks detect --source . --no-banner --redact`
**Kết quả:** `52 commits scanned`, `scanned ~4548577 bytes in 3.86s`, **`no leaks found`**, exit 0.

**Lệnh:** vòng lặp `go test ./...` cho cả 4 service Go
**Kết quả:** `iam` ok, `leads` ok, `notify` ok, `gateway-bff` ok. Không service nào FAIL.

**Lệnh:** `cargo test --workspace`
**Kết quả:** FAIL ở `apex-audit-rs` — 2 test tích hợp panic với `thiếu biến AUDIT_TEST_CLICKHOUSE_URL: NotPresent` và `AUDIT_TEST_DATABASE_URL: NotPresent`.
**Lệnh:** `cargo test --workspace --exclude apex-audit-rs`
**Kết quả:** FAIL ở `apex-pool-rs` — 18 test tích hợp, tất cả panic với `thiếu biến POOL_TEST_DATABASE_URL: NotPresent`.
**Kết luận:** đây là **test tích hợp cần hạ tầng thật** (PostgreSQL, ClickHouse) đang chạy, không phải lỗi code. Docker daemon trên máy đang phản hồi chậm (`docker info` trả 500 sau 74 giây) nên chưa bật được hạ tầng để chạy các test này. Đã ghi vào mục 5.3.

**Lệnh:** `docker compose ... build gateway-bff` (lần 1) → FAIL với `failed to receive status: rpc error: code = Unavailable desc = error reading from server: EOF`. Lỗi này ở tầng giao tiếp với Docker daemon, **không phải** lỗi build code (`go mod download` đã DONE 12.5s, `go build` là bước đang chạy khi daemon ngắt kết nối).
**Lệnh:** `docker compose ... build gateway-bff` (lần 2, 3, 4) → cùng lỗi `request returned 500 Internal Server Error for API route ... _ping`.
**Lệnh:** `docker info --format "{{.ServerVersion}}"` → 500 sau 74 giây. `docker version` → 500 sau 67 giây.
**Kết luận:** Docker Desktop daemon trên máy dev đang treo, không phải lỗi Dockerfile hay mã nguồn.

**Lệnh (kiểm chứng thay thế cho bước build trong Dockerfile):**
```
$env:CGO_ENABLED="0"; $env:GOOS="linux"
go build -trimpath -ldflags="-s -w" -o <đường dẫn> ./cmd/server
```
**Kết quả:** `exit=0`, **binary Linux tĩnh 17.73 MB**. Đây đúng là lệnh build trong `infra/docker/gateway-bff/Dockerfile`, chạy ngoài Docker. Xác nhận mã nguồn biên dịch được cho nền tảng đích của container; phần còn lại chỉ là gói image, cần Docker daemon hoạt động.

### Bước 18 — 18:57 — Chuẩn hoá xuống dòng LF và kiểm tra mã hoá

**Suy nghĩ kỹ thuật:** `git diff` báo `warning: in the working copy of 'docs/06-technology-stack.md', CRLF will be replaced by LF`. Quy luật của `AGENTS.md` yêu cầu xuống dòng LF, nên phải chuẩn hoá toàn bộ file đã sửa, không chỉ file báo warning.

**Lệnh:** script PowerShell đọc/ghi lại 10 file đã sửa, thay `\r\n` → `\n`, ghi UTF-8 không BOM.
**Kết quả:** `git diff --stat` không còn warning. `git status` không đổi.

**Lệnh:** kiểm tra BOM và CRLF trên toàn bộ file mới + file đã sửa
**Kết quả:** `OK: tat ca file UTF-8 khong BOM, xuong dong LF`.

**Lệnh:** thêm `GATEWAY_VALKEY_DB=1` và `GATEWAY_REQUIRE_TOKEN_VERSION=true` vào `infra/compose/.env` (file local, không commit).
**Kết quả:** `git check-ignore -v infra/compose/.env` → `.gitignore:2:.env` — file bị ignore đúng như thiết kế.

### Bước 19 — 19:05 — Soát lỗi theo skill 08 và commit

**Suy nghĩ kỹ thuật (checklist A — soát lỗi tổng quát):**

| Mục | Kết quả |
|---|---|
| `TODO`/`FIXME`/`XXX` | Không có |
| Code chết, import thừa, biến không dùng | Đã phát hiện và xóa `ctxKeyCaller` (xem bước 16) |
| `fmt.Print`/`println!`/`dbg!` | 2 chỗ trong `main.go`, thuộc đường dẫn `-healthcheck` — output CLI có chủ đích |
| Hàm trả dữ liệu giả, `return nil, nil` | Không có |

**Suy nghĩ kỹ thuật (checklist D — tiếng Việt và mã hoá):** lần đầu quét ký tự lỗi báo **16 file** có vấn đề. Điều tra kỹ thuật bằng cách liệt kê codepoint thực tế trong `route.go`: các ký tự bị bắt là `à` (U+00E0), `á` (U+00E1), `ô` (U+00F4), `ó` (U+00F3), `é` (U+00E9), `ê` (U+00EA), `ù` (U+00F9), `í` (U+00ED), `ì` (U+00EC) — **107 ký tự, tất cả đều là chữ tiếng Việt hợp lệ**. Regex `[ÃÆÄ]` khớp trên dải Latin-1 mà các ký tự này nằm trong đó.

**Sửa cách kiểm tra:** dùng regex chặt hơn `Ã[\x80-\xBF]|Ä[\x80-\xBF]|Æ[\x80-\xBF]|�` — chỉ khớp khi ký tự Latin-1 đứng trước một byte tiếp tục, đúng dấu hiệu mojibake.
**Kết quả:** `OK: khong co ky tu loi mo ma that`.

**Suy nghĩ kỹ thuật (checklist E — bảo mật):**

| Mục | Kết quả |
|---|---|
| Bí mật trong code/log/commit | `gitleaks` không phát hiện gì |
| `.env` không được commit | `git check-ignore -v infra/compose/.env` → `.gitignore:2:.env` |
| Không log PII, token, mật khẩu | Nhật ký tầng 1 chỉ ghi `actor_id`, `actor_type`, `actor_org_path`, `ip_address`, `user_agent`, `device_id`, `request_id`, `latency_ms`, `method`, `path`, `status`. Không ghi header, body, query, token |
| Phụ thuộc mới đã kiểm tra | `govulncheck ./...` → `No vulnerabilities found`. Mọi phiên bản trong `go.mod` đều ghim cụ thể, không có `latest` |
| Container không chạy quyền root | Dockerfile dùng `USER nonroot:nonroot` (giống các service Go khác) |
| Ảnh Docker dùng phiên bản cố định | `golang:1.27.4-alpine`, `gcr.io/distroless/static-debian12:nonroot` — không dùng `latest` |

**Suy nghĩ kỹ thuật (đường dẫn `X-Forwarded-For` là đầu vào không tin được):** Nginx là reverse proxy tin cậy, nên `GATEWAY_TRUSTED_PROXY_HEADER` chỉ được bật khi Gateway nằm sau proxy. Nếu bật mà Gateway lộ ra ngoài Internet, kẻ tấn công tự giả header để né rate limit theo IP. Vì vậy biến này **không** bật mặc định — compose chỉ bật vì Gateway chỉ nội bộ trong mạng Docker.

**Lệnh:** `git add` (toàn bộ thay đổi, gồm `.ai/`, `.cursor/`, `AGENTS.md`)
**Lệnh:** `git commit -F <file tạm UTF-8>` (theo skill 10, tránh lỗi mã hoá PowerShell)
**Kết quả:** commit `ffeaf07` — `feat(gateway-bff): them tang edge Go cho xac thuc, gioi han tan suat va tach cong`. Working tree sạch.

**Lệnh:** `python scripts/sync_remotes.py --dry-run` → `Cây đưa lên apexfintech: 305 file`.
**Lệnh:** `python scripts/sync_remotes.py` → commit public `ab70bf8822`, đẩy `main:main` lên `itdoanh`, `public:main` lên `apexfintech`.
**Kiểm chứng:** `git ls-tree -r --name-only apexfintech/main` → có đủ 19 file của `services/gateway-bff` + `infra/docker/gateway-bff/Dockerfile`, và **không** có `.ai/`, `.cursor/`, `AGENTS.md`.

---

### 5.1 Đã chạy và PASS

| Lệnh | Kết quả |
|---|---|
| `cd services/gateway-bff && gofmt -l .` | Không in ra gì |
| `cd services/gateway-bff && go vet ./...` | Không in ra gì |
| `cd services/gateway-bff && go build ./...` | Thành công |
| `cd services/gateway-bff && go test ./...` | Tất cả PASS (`domain`, `platform/config`, `transport/httpapi`) |
| `cd services/gateway-bff && go test -race ./...` | Tất cả PASS, không báo race |
| `go test ./...` cho cả 4 service Go (`iam`, `leads`, `notify`, `gateway-bff`) | Tất cả PASS, không service nào FAIL |
| `gitleaks detect --source . --no-banner --redact` | `52 commits scanned`, **`no leaks found`**, exit 0 |
| `govulncheck ./...` (trong `services/gateway-bff`) | **`No vulnerabilities found`** |
| `docker compose -f infra/compose/docker-compose.yml -f infra/compose/docker-compose.app.yml config --quiet` | exit 0, cấu hình hợp lệ |
| `go build -trimpath -ldflags="-s -w"` với `GOOS=linux CGO_ENABLED=0` | exit 0, binary Linux tĩnh **17.73 MB** (đúng lệnh build trong Dockerfile) |
| Kiểm tra BOM + CRLF trên toàn bộ file mới và file đã sửa | `OK: tat ca file UTF-8 khong BOM, xuong dong LF` |
| Kiểm tra ký tự lỗi mã hoá (`Ã`/`Ä`/`Æ`/`�`) | Không có — kết quả khớp là **dương giả** do ký tự tiếng Việt hợp lệ (`à`, `á`, `ô`) cũng nằm trong dải Latin-1 |
| `grep` `TODO`/`FIXME`/`XXX` trong mã Gateway | Không có |
| `grep` `fmt.Print`/`println!`/`dbg!` | Chỉ 2 chỗ trong `main.go`, thuộc đường dẫn lệnh `-healthcheck`, là output CLI có chủ đích |
| `python scripts/sync_remotes.py --dry-run` | `Cây đưa lên apexfintech: 305 file (đã loại .ai, .cursor, AGENTS.md, docs/PENDING-QUESTIONS.md, docs/PENDING-QUESTIONS-DE-XUAT.md)` |
| `python scripts/sync_remotes.py` | `Đã tạo commit public ab70bf8822`; `Đã đẩy main:main lên remote itdoanh`; `Đã đẩy public:main lên remote apexfintech` |

### 5.2 Chạy nền / thất bại do hạ tầng, không phải do code

| Lệnh | Kết quả |
|---|---|
| `docker compose ... build gateway-bff` (lần 1) | FAIL: `rpc error: code = Unavailable desc = error reading from server: EOF` — lỗi giao tiếp Docker daemon. `go mod download` đã DONE 12.5s; lỗi xảy ra ở bước `go build` khi daemon ngắt kết nối |
| `docker compose ... build gateway-bff` (lần 2) | Đang chạy nền khi phiên kết thúc |
| `docker info --format "{{.ServerVersion}}"` | `500 Internal Server Error` sau 74 giây — Docker daemon đang phản hồi rất chậm |
| `cargo test --workspace` | FAIL ở `apex-audit-rs`: 2 test tích hợp thiếu biến `AUDIT_TEST_CLICKHOUSE_URL`, `AUDIT_TEST_DATABASE_URL` |
| `cargo test --workspace --exclude apex-audit-rs` | FAIL ở `apex-pool-rs`: 18 test tích hợp thiếu biến `POOL_TEST_DATABASE_URL` |

**Kết luận về test Rust:** các test FAIL là **test tích hợp cần hạ tầng thật** (PostgreSQL, ClickHouse) đang chạy, không phải lỗi logic. Đây là trạng thái có sẵn từ trước phiên này, không do Gateway gây ra. Chưa bật được hạ tầng vì Docker daemon phản hồi lỗi.

### 5.3 CHƯA kiểm chứng

| Việc | Vì sao chưa | Cần lào gì |
|---|---|---|
| Gói image Docker `gateway-bff` | Docker Desktop daemon trả lỗi 500 / ngắt kết nối giữa chừng. Đã kiểm chứng **lệnh build trong Dockerfile chạy được ngoài Docker**: binary Linux tĩnh 17.73 MB, `exit=0` | Khởi động lại Docker Desktop, rồi `docker compose ... build gateway-bff` |
| Stack Docker chạy thật với Gateway | Cần image build được | `docker compose ... up -d gateway-bff` rồi `curl` thật |
| Luồng Web → Nginx → Gateway → IAM | Cần stack chạy | Kiểm thử E2E |
| WebSocket `/api/v1/ws/notify` qua Nginx | Cần stack chạy | Test E2E |
| Test tích hợp Rust (`apex-pool-rs`, `apex-audit-rs`) | Cần PostgreSQL + ClickHouse thật | Bật hạ tầng rồi chạy lại với biến môi trường |
| `golangci-lint` | Chưa cài trong máy | Chạy nếu có |

---

## 6. Việc còn lại và rủi ro

### 6.1 Việc còn lại (xếp theo ưu tiên)

1. **Chạy Gateway thật trong compose** và kiểm tra luồng Web → Nginx → Gateway → IAM/Lead/Notify.
2. **Bổ sung `token_version` cho IAM** (migration + `TokenIssuer.Issue` + ghi Valkey khi chuyển `INACTIVE`). Đây là yêu cầu `yeucau.md` §5.4 và §5.6 — hiện Gateway đã sẵn sàng đọc nhưng IAM chưa phát claim.
3. **Test E2E WebSocket** qua Nginx tới `/api/v1/ws/notify`.
4. **Grafana dashboard cho Gateway**: lưu lượng, độ trễ, tỷ lệ 401/403/429.
5. **Endpoint `POST /api/v1/session/logout`** để hủy phiên khi đăng xuất.
6. **Endpoint `POST /api/v1/session/refresh`** với refresh token xoay vòng (`yeucau.md` §5.6).
7. **7 màn hình Web còn lại** (`docs/07` §7.2–§7.8).
8. **`/metrics` cho crate Rust** (`docs/06` §3.4).

### 6.2 Rủi ro đã biết

| Rủi ro | Mức độ | Giảm thiểu |
|---|---|---|
| `PortalFor` bị lặp ở 2 service, lệch cấu hình khi sửa | Thấp | Ghi trong skill 12 mục 7; mọi thay đổi phải sửa cả hai và ghi nhật ký |
| Cơ chế thu hồi phiên chưa hoạt động end-to-end (IAM chưa phát claim `token_version`) | Trung bình | Đã ghi mục 8 việc còn lại #2; Gateway đã fail-open nên không gây gián đoạn |
| WebSocket qua Nginx chưa test thật | Trung bình | Đã thêm location `/api/v1/ws/`; cần test E2E |
| Chưa có số đo cho crate Rust | Thấp | `docs/06` §3.4 đã ghi phương án thay thế |

### 6.3 Câu hỏi đang chờ người dùng

- **Không có câu hỏi kỹ thuật nào đang chặn.** `docs/PENDING-QUESTIONS.md` đã chốt đủ 23/23 câu hỏi.
- **Cần xác nhận:** có chạy stack Docker để kiểm chứng end-to-end trong phiên này không, hay để phiên sau?

---

## 7. Cập nhật trạng thái hệ thống

Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`:

- **Mục 1.1:** thêm hàng `Edge Gateway & BFF` vào bảng phân hệ đã hiện thực, ghi rõ "đã code, có test, chưa chạy thật trong compose".
- **Mục 1.2:** thêm bảng phân hệ chưa có (Mobile, Terraform, K8s, WASM).
- **Mục 2.1:** mục mới, mô tả đầy đủ `services/gateway-bff` — cấu trúc mã, bảng định tuyến 15 dòng, 14 biến môi trường, 6 số đo Prometheus, 5 quyết định thiết kế, lệnh kiểm chứng.
- **Mục 2.2–2.4:** bổ sung endpoint và biến môi trường cho IAM / Lead / Notify.
- **Mục 4.1:** thêm `gateway-bff` vào danh sách service của compose.
- **Mục 4.2:** thêm `gateway-bff` vào danh sách Dockerfile.
- **Mục 4.3:** ghi rõ Nginx chuyển tiếp `/api/` + `/ws/` + `/api/v1/ws/`.
- **Mục 4.4:** thêm job `apex-gateway` vào danh sách scrape.
- **Mục 6.2:** thêm lệnh kiểm chứng `gateway-bff` vào vòng lặp toàn hệ thống.
- **Mục 7:** thêm 5 mục lệch so với thiết kế (thiếu `token_version` ở IAM, `PortalFor` lặp, WebSocket chưa test, thiếu Terraform/K8s, Gateway chưa chạy thật).
- **Mục 8:** viết lại danh sách 6 việc còn lại của Giai đoạn 1 theo thứ tự ưu tiên.
- **Mục 9:** thêm dòng lịch sử `2026-11-30 | 18`.

Ngoài ra đã cập nhật:

- `.ai/skills/02-nhat-ky-phien.md` — bổ sung quy tắc ghi chi tiết (từng lượt, từng bước, có cả lần sai), mục 7 "Cập nhật trạng thái hệ thống", bảng mức độ chi tiết mong đợi.
- `.ai/skills/00-quy-trinh-lam-viec.md` — Bước 2 thêm đọc skill 12; Bước 6 thêm bắt buộc cập nhật skill 12.
- `.ai/README.md` — bảng chỉ mục skill thêm dòng 12; sơ đồ liên kết thêm nhánh 12; quy luật tối thượng thêm mục "Cập nhật trạng thái bắt buộc".
- `AGENTS.md` — bước 5 đọc skill 12; quy luật thêm "Sau mỗi phiên có thay đổi trạng thái hệ thống, phải cập nhật skill 12".
- `.cursor/rules/apex-ai.mdc` — thêm cùng quy luật.
- `docs/06-technology-stack.md` — viết lại Phân Hệ 1 §1.2 khớp thực tế, sửa dòng bảng 1.1, sửa checklist cuối file.
