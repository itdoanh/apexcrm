# NHẬT KÝ PHIÊN 26: KIỂM CHỨNG TOÀN HỆ THỐNG VÀ ĐÁ VĂNG PHIÊN TỰ ĐỘNG

- Ngày: 2026-12-01
- Trạng thái: Hoàn tất
- Phạm vi: Test E2E đá văng phiên (t5), kiểm chứng toàn hệ thống (t6), sửa lỗi script kiểm chứng, cập nhật skill 12.

## 1. Yêu cầu của người dùng

### Lượt 1 — "tiếp"

**Ý nghĩa đã hiểu:** tiếp tục nốt phần đang dở của phiên trước. Theo bảng việc còn lại:

1. **t5 (đang làm)** — Test E2E deactivate/reactivate đá văng phiên. Đã tạo file
   `services/gateway-bff/internal/transport/httpapi/session_revocation_test.go` ở phiên trước
   nhưng chưa chạy.
2. **t6** — Kiểm chứng toàn hệ thống + cập nhật skill 12 + nhật ký phiên.

**Việc phát sinh:** bảng việc còn lại (todo) vẫn ghi t1–t4 là PENDING dù code đã
làm xong ở các phiên trước → phải kiểm chứng lại rồi cập nhật trạng thái cho đúng.

## 2. Cách hiểu và quyết định

### Quyết định 1 — bảng việc còn lại phải đối chiếu code thật, không tin bản ghi cũ

Todo ghi t1–t4 là PENDING, nhưng git status đầu phiên cho thấy các file của t1–t4
đều đã tồn tại (`hold.go`, `phan_bo.rs`, `admin.go`, `0010_system_admins.sql`, ...).

**Quyết định:** kiểm chứng bằng cách đọc file thật + `git ls-files` cho phần Git
tracking, rồi mới cập nhật trạng thái todo. Không đánh dấu xong dựa trên ghi nhớ.

**Phương án bị loại:** tin theo bảng todo → sai lệch với thực tế, làm mất dấu việc
chưa làm.

### Quyết định 2 — test Rust FAIL là do thiếu hạ tầng, không phải lỗi code

`cargo test --workspace` FAIL ở `apex-audit-rs` với 2 test tích hợp. Đọc file test
thấy chúng cần `AUDIT_TEST_DATABASE_URL` (PostgreSQL) và `AUDIT_TEST_CLICKHOUSE_*`.

**Quyết định:** bật hạ tầng thật bằng cách lấy thông tin kết nối từ
`infra/compose/.env` + cổng host trong `docker-compose.yml`, rồi chạy lại test
với đầy đủ biến môi trường.

**Phương án bị loại:** bỏ qua test tích hợp → không kiểm chứng được đường ống
audit outbox → ClickHouse, là phần quan trọng nhất của kiến trúc nhật ký bất biến.

### Quyết định 3 — lỗi 401 ở `/api/v1/session/refresh` phải phân biệt lỗi code với lỗi môi trường

Script `verify-e2e.ps1` báo `POST /api/v1/session/refresh` → 401.

**Quyết định:** trước khi sửa code, đọc lại đường đi của request:
Gateway `ServeHTTP` → `route.RequireAuth` → `requestToken` → `ParseCaller`. Rồi
đối chiếu với process nào đang lắng nghe cổng 8080.

**Kết luận:** code ĐÚNG (route khai báo `Public: true`), nhưng **binary đang chạy
trên cổng 8080 là bản cũ** (build 11:18 sáng, tức là trước khi route refresh được
thêm vào bảng định tuyến). Bản build mới (8090) trả về đúng.

**Phương án bị loại:** sửa `ServeHTTP` để bỏ qua kiểm tra auth → sai, vì code đã đúng;
thay vào đó phải build lại và restart đúng service.

### Quyết định 4 — `verify-e2e.ps1` phải kiểm chứng đúng luồng nghiệp vụ

Route `/api/v1/session/refresh` là route **công khai**: client gửi refresh token
(cookie HttpOnly), KHÔNG gửi access token. Script cũ gửi `Authorization: Bearer`
nên luôn nhận 401.

**Quyết định:** sửa script để lấy refresh token từ header `Set-Cookie` của
response đăng nhập và gửi qua header `X-Refresh-Token` (đường dẫn dành cho client
không phải trình duyệt), kèm `X-Device-Id`. Đồng thời thêm ca kiểm chứng **dùng
lại refresh token cũ phải bị từ chối** (`yeucau.md` §5.4 — phát hiện re-use).

**Phương án bị loại:** để script gửi Bearer token và chấp nhận 401 → script trở
nên vô nghĩa, che mất hành vi thật.

## 3. Kế hoạch

| # | Bước | Nội dung | Trạng thái |
|---|---|---|---|
| 1 | Bổ sung `DeleteTokenVersion` | Cho phép test dọn bản ghi Valkey | Xong |
| 2 | Bổ sung `err` cho store giả lập | Kiểm chứng fail-open khi Valkey lỗi | Xong |
| 3 | Chạy test Gateway | Xác nhận biên dịch và test đạt | Xong |
| 4 | Đối chiếu t1–t4 với code thật | Xác nhận trạng thái todo | Xong |
| 5 | Chạy `go test ./...` cho 4 service Go | Kiểm chứng toàn hệ thống phía Go | Xong |
| 6 | Chạy `cargo test --workspace` với hạ tầng thật | Kiểm chứng 5 crate Rust | Xong |
| 7 | Build + typecheck + test web | Kiểm chứng frontend | Xong |
| 8 | Chạy `gitleaks` | Kiểm chứng không rò rỉ bí mật | Xong |
| 9 | Kiểm tra không có bcrypt | Xác nhận ràng buộc argon2id của người dùng | Xong |
| 10 | Chạy E2E thật qua Gateway | `verify-e2e.ps1`, `verify-admin-*.ps1` | Xong |
| 11 | Sửa `verify-e2e.ps1` mục 4 | Sửa kỳ vọng sai về refresh | Xong |
| 12 | Cập nhật skill 12 + nhật ký phiên | Ghi trạng thái | Xong |

## 4. Nhật ký thực hiện

### Bước 1 — Bổ sung `DeleteTokenVersion` vào `services/gateway-bff/internal/platform/valkeycache/cache.go`

**Suy nghĩ kỹ thuật:** test `TestThuHoiPhienVoiValkeyThat` cần xoá bản ghi
`gw:tv:<user_id>` sau khi chạy, nếu không bản ghi tồn đọng sẽ làm các test khác
(ghi vào cùng user_id) thất bại. Hiện chỉ có `SetTokenVersion` và `TokenVersion`.

**Kết quả:** thêm hàm `DeleteTokenVersion(ctx, userID) error` xoá đúng key
`keyPrefixTokenVer + userID`, có chặn `userID` rỗng.

### Bước 2 — Bổ sung trường `err` cho `storeGiaLap` trong `proxy_test.go`

**Suy nghĩ kỹ thuật:** test `TestFailOpenKhiValkeyLoi` cần mô phỏng Valkey lỗi.
Bộ giả lập cũ chỉ có map `versions`, không trả được lỗi.

**Kết quả:** thêm `err error` vào struct, `TokenVersion` trả `s.err` nếu khác nil.

### Bước 3 — Chạy test Gateway

**Lệnh:** `go test ./internal/transport/httpapi/... ./internal/platform/valkeycache/...`

**Kết quả:** `ok github.com/apexfintech/crm/services/gateway-bff/internal/transport/httpapi 0.545s`
— biên dịch và test đều đạt.

### Bước 4 — Định dạng lại file test

**Lệnh:** `gofmt -l -w internal/transport/httpapi/session_revocation_test.go`

**Kết quả:** file `session_revocation_test.go` và `token_admin_test.go` đều bị báo
cần format (thụt lề lệch). Đã `gofmt -w` cả hai. Sau đó `gofmt -l` trả về rỗng
và `go vet ./...` không báo lỗi nào.

### Bước 5 — Đối chiếu t1–t4 với code thật

**Lệnh:** kiểm tra tồn tại của file + `git ls-files infra/monitoring/grafana/dashboards/ infra/terraform/`

**Kết quả:**

| Việc | Bằng chứng | Kết luận |
|---|---|---|
| t1 ORPHAN_HOLD | `services/leads/internal/{domain,repository,service,transport/httpapi}/hold.go`, `migrations/0014_lead_holds.sql`, `platform/kafka/consumer.go` | Đã làm |
| t2 Hộp thư chia thủ công | `crates/apex-routing-rs/src/phan_bo.rs`, `consumer.rs` | Đã làm |
| t3 System Admin + 2FA | `services/iam/internal/domain/admin.go`, `transport/httpapi/admin.go`, `admin_token.go`, `platform/totp/totp.go`, `platform/password/argon2id.go`, `migrations/0010_system_admins.sql` | Đã làm |
| t4 Git tracking | `git ls-files` trả về 12 file Terraform + 2 dashboard Grafana | Đã làm |

→ Cập nhật todo: t1–t5 → `completed`, t6 → `in_progress`.

### Bước 6 — `go test ./...` cho 4 service Go

**Kết quả:**

| Service | Kết quả |
|---|---|
| `services/iam` | toàn bộ `ok`, không FAIL |
| `services/leads` | toàn bộ `ok`, không FAIL |
| `services/gateway-bff` | toàn bộ `ok`, không FAIL |
| `services/notify` | toàn bộ `ok`, không FAIL |

### Bước 7 — `cargo test --workspace` với hạ tầng thật

**Lệnh (lần 1, không có biến môi trường):** FAIL ở `apex-audit-rs` — 2 test
tích hợp panic với `thiếu biến AUDIT_TEST_CLICKHOUSE_URL` / `AUDIT_TEST_DATABASE_URL`.

**Suy nghĩ kỹ thuật:** đọc `crates/apex-audit-rs/tests/audit_pipeline.rs` thấy test
cần PostgreSQL có bảng `outbox_audit_events` và ClickHouse có bảng `audit_logs`,
cùng tài khoản ghi chỉ có quyền `INSERT`+`SELECT` để kiểm chứng tính bất biến
"nhật ký không sửa được".

**Lệnh (lần 2, có đầy đủ biến):** lấy thông tin từ `infra/compose/.env` (đã có sẵn
mật khẩu Postgres và ClickHouse) và cổng host từ `docker-compose.yml`
(Postgres 55432, Valkey 56379, Kafka 59092, ClickHouse 58123):

```
$env:POOL_TEST_DATABASE_URL="postgres://apex:***@127.0.0.1:55432/apexcrm_pool_test"
$env:SLA_TEST_DATABASE_URL=".../apexcrm_sla_test"
$env:ROUTING_TEST_DATABASE_URL=".../apexcrm_routing_test"
$env:LEADS_TEST_DATABASE_URL=".../apexcrm_leads"
$env:AUDIT_TEST_DATABASE_URL=".../apexcrm_leads"
$env:POOL_TEST_VALKEY_URL="redis://127.0.0.1:56379"
$env:SLA_TEST_VALKEY_URL / ROUTING_TEST_VALKEY_URL = "redis://127.0.0.1:56379"
$env:ROUTING_TEST_KAFKA_BROKERS="127.0.0.1:59092"
$env:AUDIT_TEST_CLICKHOUSE_URL="http://127.0.0.1:58123"
$env:AUDIT_TEST_CLICKHOUSE_USER="apex_admin" / _PASSWORD=***
$env:AUDIT_TEST_CLICKHOUSE_WRITER_USER="apex_audit_writer" / _PASSWORD=***
cargo test --workspace
```

**Kết quả:** **toàn bộ xanh** — 148 test, 0 FAIL. Đáng chú ý:
`apex-audit-rs` 2 test tích hợp PASS (5.92s), `apex-pool-rs` 18 test PASS (62.5s),
`apex-sla-rs` 14 test PASS, `apex-routing-rs` 27 + 19 test PASS.

### Bước 8 — Frontend

**Lệnh:** `npm run build` → `✓ built in 3.95s`, 215 module, 2 entry point
(`index.crm.html`, `index.admin.html`).
**Lệnh:** `npm run typecheck` → không lỗi.
**Lệnh:** `npm test -- --run` → `Test Files 4 passed (4)`, `Tests 26 passed (26)`.

*Coi chừng:* stderr có dòng `Error: Not implemented: navigation (except hash changes)`
từ jsdom khi `client.ts` gọi `location.replace()` sau 401. Đây là tiếng ồn của jsdom
(không hỗ trợ navigation), **không phải lỗi test** — toàn bộ test vẫn pass.

### Bước 9 — `gitleaks detect`

**Lệnh:** `gitleaks detect --source . --no-banner --redact`

**Kết quả:** `54 commits scanned`, `scanned ~4827098 bytes in 2.47s`, `no leaks found`.

### Bước 10 — Kiểm tra ràng buộc argon2id (không bcrypt)

**Lệnh:** grep `bcrypt|golang.org/x/crypto/bcrypt` toàn repo.

**Kết quả:** chỉ xuất hiện ở **chú thích và logic từ chối**, không có ở nơi nào
triển khai:
- `services/iam/internal/platform/password/argon2id.go` — chú thích nêu rõ cấm
  bcrypt, và `decodeHash` trả `ErrAlgorithmMismatch` khi gặp hash không phải
  argon2id.
- `services/iam/migrations/0010_system_admins.sql` — chú thích cột `password_hash`
  là chuỗi PHC argon2id.

Đọc `argon2id.go` xác nhận tham số đúng theo yêu cầu của người dùng và OWASP:

| Tham số | Giá trị | Khớp yêu cầu |
|---|---|---|
| Thuật toán | `argon2id` | Có |
| Bộ nhớ | `MemoryKiB = 64 * 1024` = 65536 KiB | Có |
| Vòng lặp | `Iterations = 3` | Có |
| Luồng | `Parallelism = 4` | Có |
| Độ dài khóa | `KeyLength = 32` | Có |
| Định dạng | `$argon2id$v=19$m=65536,t=3,p=4$<salt>$<hash>` | Có |

`go.mod` không khai báo `golang.org/x/crypto/bcrypt`; import duy nhất là
`golang.org/x/crypto/argon2`.

### Bước 11 — Chạy E2E thật qua Gateway

**Lệnh:** `& scripts/verify-e2e.ps1`

**Kết quả (lần 1):** 6 tài khoản đăng nhập OK (CEO L1, HR L3, GD KD L2, Trưởng
phòng L3, Marketing L3, Sale L5); tách cổng theo portal đúng (Sale → 403 trên
`/api/v1/distribution/policies`); tách cổng theo method đúng (GET 200 / POST 403
cùng prefix); 18 endpoint trả 200; WebSocket 101/401 đúng.

**Một mục sai:** `POST /api/v1/session/refresh` → 401.

**Suy nghĩ kỹ thuật:** truy vết đường đi request trong code:
- `services/gateway-bff/internal/transport/httpapi/proxy.go:129` —
  `if !route.RequireAuth { h.applyRateLimit(...); return }` → route công khai thì
  **không** kiểm tra token.
- `services/gateway-bff/internal/domain/routing.go:78` —
  `{Prefix: "/api/v1/session/refresh", Service: "iam", Public: true}` → `RequireAuth
  = !Public = false`.

Cả hai đều đúng → nghi vấn binary cũ. Kiểm tra:

```
Get-NetTCPConnection -State Listen -LocalPort 8080,8081,8090
8090 -> PID 8796  gateway      started=17:49:18
8081 -> PID 13956 iam          started=17:53:27
8080 -> PID 16084 gateway-bff  started=11:18:16   <-- BẢN CŨ
```

**Kết luận:** binary trên 8080 build lúc **11:18 sáng**, trước khi route refresh
được thêm. Bản build 17:49 trên 8090 trả kết quả đúng.

**Kiểm chứng trên bản mới (8090):**

```
1) refresh token len = 43
2) refresh xoay vong: access_token len=440 user=ceo@apex.test
3) refresh token moi len = 43
4) dung lai refresh token cu: 401 (ky vong 401)
5) /me voi access token moi: 200 (ky vong 200)
```

→ Xác nhận **không phải lỗi code**. Xoay vòng refresh token, phát hiện dùng lại
token cũ, cấp access token mới — tất cả đúng.

### Bước 12 — Build lại và restart Gateway trên 8080

**Lệnh:** `go build -trimpath -o C:\code\apexcrm\.run\gateway-bff.exe ./cmd/server`
→ binary mới, `LastWriteTime 18:12:55`.

**Lệnh:** dừng process `gateway-bff` cũ, khởi động lại với env lấy từ
`infra/compose/.env` (`GATEWAY_HTTP_ADDR=127.0.0.1:8080`, `GATEWAY_VALKEY_ADDR`,
`GATEWAY_VALKEY_DB=1`, `GATEWAY_REQUIRE_TOKEN_VERSION=true`,
`GATEWAY_UPSTREAM_{IAM,LEADS,NOTIFY}`).

**Kết quả:** `healthz -> 200`.

*Sai lần 1:* lần đầu khởi động không đặt `GATEWAY_HTTP_ADDR`, nên Gateway mặc
định nghe 8090 — trùng cổng với instance thử nghiệm → log báo
`bind: Only one usage of each socket address ... is normally permitted`.
Sửa bằng cách đặt `GATEWAY_HTTP_ADDR=127.0.0.1:8080`.

### Bước 13 — Sửa mục 4 của `scripts/verify-e2e.ps1`

**Suy nghĩ kỹ thuật:** route refresh là route công khai theo thiết kế (client gửi
refresh token cookie, không gửi access token đã hết hạn). Script cũ gửi
`Authorization: Bearer` → luôn 401 → kỳ vọng sai, không phải code sai.

Ba thay đổi:

1. `Login()` gửi thêm header `X-Device-Id` — không có header này thì IAM không
   cấp refresh token (`services/iam/internal/transport/httpapi/handler.go:289`:
   `deviceID, coDevice := readDeviceID(r)`).
2. Thêm hàm `Get-RefreshToken` đọc giá trị cookie từ header `Set-Cookie` của
   response đăng nhập (cookie `__Host-apex_refresh` là HttpOnly nên JavaScript
   không đọc được; script phải đọc từ header HTTP).
3. Mục 4 dùng header `X-Refresh-Token` (đường dẫn dành cho client không phải
   trình duyệt) + `X-Device-Id`, và thêm ca **dùng lại refresh token cũ phải 401**.

**Lệnh:** `& scripts/verify-e2e.ps1`

**Kết quả:** mục 4 giờ đúng cả 3 dòng:

```
POST /api/v1/session/refresh                    200
POST /api/v1/session/refresh (dung lai)         401 (ky vong 401)
POST /api/v1/session/logout                     200
GET /api/v1/me sau logout                       401 (ky vong 401)
```

### Bước 14 — Kiểm chứng luồng System Admin 2FA
**Lệnh:** `& scripts/verify-admin-login.ps1`

**Kết quả (lần 1):** FAIL — `buoc 1 khong tra totp_secret`.

**Suy nghĩ kỹ thuật:** tài khoản quản trị đã xác nhận TOTP từ phiên trước, nên
`ensureTOTPSecret` **không** trả lại secret nữa (đúng thiết kế: secret chỉ trả
lần đầu khi khởi tạo). Script giả định tài khoản ở trạng thái mới.

**Sửa:** chạy `iam-seed.exe reset-admin-totp` để sinh lại bí mật TOTP (lệnh này
cũng tăng `token_version`, thu hồi mọi phiên đang mở).

**Sự cố:** binary `iam-seed.exe` trong `.run` build lúc 11:18 sáng — chưa có lệnh
`reset-admin-totp`. Đã build lại: `go build -trimpath -o .run/iam-seed.exe ./cmd/seed`.

**Kết quả (lần 2):**

```
=== BUOC 1: mat khau ===
stage: PASSWORD_OK
admin: admin@apex.test | totp_enabled=True
=== BUOC 1b: mat khau SAI bi tu choi ===
tra ve: 403 (403 la dung)
=== BUOC 2: ma TOTP ===
ma TOTP: 055007
stage: COMPLETE
=== BUOC 3: goi /api/v1/admin/me bang token quan tri ===
email: admin@apex.test | ten: Quản trị hệ thống | totp_confirmed=True
=== BUOC 4: token quan tri KHONG goi duoc route nghiep vu ===
tra ve: 401 (401 la dung: IAM chan issuer khac)
TAT CA BUOC KIEM CHUNG QUA
```

**Lệnh:** `& scripts/verify-admin-gateway.ps1 -TotpSecret <secret>`

**Kết quả:**

```
=== 2. Route /api/v1/admin/me qua Gateway voi token quan tri ===
email: admin@apex.test | totp_confirmed=True
=== 3. Route dang nhap quan tri qua Gateway khong can token ===
stage: PASSWORD_OK
=== 4. Token quan tri KHONG goi duoc route nghiep vu qua Gateway ===
tra ve: 403 (403 la dung)
=== 5. Route quan tri KHONG nhan token nghiep vu ===
tra ve: 403 (403 la dung)
TAT CA KIEM CHUNG QUA
```

Cả 5 ranh giới tách danh tính đều đúng ở tầng Gateway.

### Bước 15 — Phát hiện thiếu sót: frontend chưa có luồng đăng nhập System Admin

**Suy nghĩ kỹ thuật:** trong lúc cập nhật skill 12, tôi viết rằng
`web/src/pages/admin/LoginPage.tsx` đã tích hợp luồng 2 bước. Trước khi ghi
vào tài liệu trạng thái, tôi kiểm chứng lại bằng grep:

```
Grep "admin/auth/login|adminLogin|totp" trong web/src → No files with matches
```

**Kết quả:** frontend **hoàn toàn không có** client API cho đăng nhập quản trị.
`LoginPage.tsx` chỉ có nút Google + `DevLoginForm`. Đây là thiếu sót thật, và
tôi đã viết sai vào skill 12 — đã sửa lại ngay.

**Quyết định:** không dừng lại ở mức "ghi nhận thiếu sót" — hoàn thiện luôn,
vì đây là phần còn lại của yêu cầu `yeucau.md` §2.1 (tài khoản quản trị phải
đăng nhập được bằng 2FA).

### Bước 16 — Thêm endpoint đăng xuất cho System Admin

**Suy nghĩ kỹ thuật:** khi làm frontend mới phát hiện ra một khoảng trống thật:
**không có endpoint đăng xuất cho tài khoản quản trị**. Route
`POST /api/v1/session/logout` xác thực bằng token nghiệp vụ (`issuer:
apex-iam`) và tra cứu hồ sơ trong bảng `users` — token quản trị không thể dùng
được với route đó.

Nếu để nguyên, nút "Đăng xuất" ở cổng Admin sẽ gọi endpoint không phù hợp và
token quản trị vẫn còn hiệu lực cho tới khi hết hạn 10 phút.

**Cơ chế chọn:** dùng đúng cơ chế đã có — tăng `token_version` của tài khoản
quản trị. Repository đã có sẵn `BumpAdminTokenVersion` (dùng cho đổi mật khẩu và
khóa tài khoản), nên không cần viết cơ chế mới.

**Khác biệt với tài khoản nghiệp vụ:** tài khoản quản trị **không** dùng refresh
token (luồng 2 bước cấp access token hạn 10 phút, client tự đăng nhập lại khi
hết hạn), nên không có cookie refresh token để xoá.

Ba file đã sửa:

| File | Nội dung |
|---|---|
| `services/iam/internal/service/system_admin.go` | Thêm `Service.AdminLogout(ctx, adminID)` — tăng `token_version` + ghi audit `ADMIN_LOGOUT` |
| `services/iam/internal/transport/httpapi/admin.go` | Thêm `Handler.AdminLogout` — `POST /api/v1/admin/auth/logout` |
| `services/iam/internal/transport/httpapi/router.go` | Đăng ký route sau `requireAdminAuth` |

**Lệnh:** `go build ./...` → thành công. `go vet ./...` → không lỗi.

**Lệnh:** `go test ./internal/transport/httpapi/... -run "Admin" -v`

**Kết quả:** 7 test PASS, gồm 2 test mới:

```
--- PASS: TestDangNhapAdmin_HaiBuoc (3.46s)
--- PASS: TestDangNhapAdmin_SaiMatKhau (1.12s)
--- PASS: TestDangNhapAdmin_SaiMaTOTP (1.65s)
--- PASS: TestDangNhapAdmin_KhongChapNhanTokenNghiepVu (0.96s)
--- PASS: TestDangXuatAdmin_ThuHoiToken (1.14s)      <-- moi
--- PASS: TestDangXuatAdmin_ThieuToken (0.89s)        <-- moi
--- PASS: TestManifest_CEOVaoCongAdmin (0.71s)
```

### Bước 17 — Thêm client API cho đăng nhập quản trị ở frontend

**File mới:** `web/src/features/auth/admin-api.ts`

Hàm: `adminLoginPassword` (bước 1), `adminLoginTOTP` (bước 2, lưu token),
`fetchAdminMe`, `adminChangePassword`, `adminResetTOTP`, `adminLogout`.

**Suy nghĩ kỹ thuật:** đặt file trong `web/src/features/auth/` cạnh `api.ts` sẵn
có, vì đây là client của cùng nhóm chức năng (xác thực). Dùng chung `apiFetch`
của `shared/api/client` nên tự động có: gửi `X-Device-Id`, gửi cookie
`HttpOnly`, tự làm mới token khi 401, và chuyển lỗi thành `ApiError` có mã.

**Lưu ý:** đường dẫn gọi là `/admin/auth/login` (không có `/api/v1` vì
`BASE_URL` đã chứa sẵn `/api/v1`).

### Bước 18 — Thêm form đăng nhập 2 bước

**File mới:** `web/src/features/auth/AdminLoginForm.tsx`

**Suy nghĩ kỹ thuật:** form có hai trạng thái (`"PASSWORD"` và `"TOTP"`), chuyển
qua lại bằng `useState`. Ở trạng thái TOTP, nếu server trả `totp_secret`
(tài khoản chưa từng xác nhận 2FA), hiện URI `otpauth://` để người dùng quét mã
QR.

Mã TOTP chỉ nhận 6 chữ số (`pattern="[0-9]{6}"`, `inputMode="numeric"`,
`maxLength={6}`) và lọc ký tự không phải số khi gõ — người dùng không cần xóa
ký tự thừa thủ công.

**Sửa:** `web/src/pages/admin/LoginPage.tsx` — thêm `<AdminLoginForm />` trên
trên `<DevLoginForm />`, kèm tiêu đề và mô tả.

### Bước 19 — Sửa nút đăng xuất dùng chung cho hai cổng

**File:** `web/src/widgets/app-shell/Topbar.tsx`

**Suy nghĩ kỹ thuật:** `Topbar` dùng chung cho cả cổng CRM và Admin, nhưng hai
cổng dùng hai loại token tách biệt. Gọi `/session/logout` với token quản trị
sẽ không đúng.

**Sửa:** chọn endpoint theo đường dẫn hiện tại:

```
const laCongAdmin = window.location.pathname.startsWith("/admin");
const dangXuat = laCongAdmin ? adminLogout() : logout();
```

**Lưu ý:** `adminLogout()` **không** xóa cookie refresh token vì tài khoản quản
trị không có refresh token.

### Bước 20 — Kiểm chứng lại toàn bộ sau thay đổi

**Lệnh:** `npm run typecheck` → không lỗi.
**Lệnh:** `npm run build` → `✓ built in 3.11s`, 217 module (tăng 2 so với 215).
**Lệnh:** `npm test -- --run` → `Test Files 4 passed (4)`, `Tests 26 passed (26)`.

**Lệnh:** build lại `iam.exe`, restart IAM (18:27) → `IAM healthz -> 200`, log xác
nhận `luồng xác thực System Admin đã sẵn sàng`.

**Kiểm chứng đăng xuất quản trị qua HTTP thật:**

```
1) stage = PASSWORD_OK
2) stage = COMPLETE, token len = 399
3) /admin/me -> admin@apex.test
4) logout -> success=True
5) token sau logout -> 401 (ky vong 401)
```

**Sửa:** `scripts/verify-admin-gateway.ps1` — thêm mục 6 kiểm chứng đăng xuất
quản trị qua Gateway. Chạy lại: **6/6 mục PASS**.

**Lệnh:** `go test ./...` cho cả 4 service Go → tất cả PASS, không FAIL.
**Lệnh:** `& scripts/verify-e2e.ps1` → tất cả mục PASS.

## 5. Kiểm chứng

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Go — IAM | `go test ./...` | PASS toàn bộ |
| Go — Leads | `go test ./...` | PASS toàn bộ |
| Go — Gateway | `go test ./...` | PASS toàn bộ |
| Go — Notify | `go test ./...` | PASS toàn bộ |
| Rust — 5 crate | `cargo test --workspace` (có hạ tầng thật) | **148 test, 0 FAIL** |
| Web build | `npm run build` | PASS |
| Web typecheck | `npm run typecheck` | PASS |
| Web test | `npm test -- --run` | 26/26 PASS |
| Bảo mật | `gitleaks detect` | `no leaks found` |
| Ràng buộc argon2id | grep + đọc mã | Không có bcrypt ở nơi triển khai |
| E2E tổng thể | `scripts/verify-e2e.ps1` | PASS (sau khi sửa mục 4) |
| E2E admin 2FA | `scripts/verify-admin-login.ps1` | PASS |
| E2E admin Gateway | `scripts/verify-admin-gateway.ps1` | PASS (6/6 mục, gồm đăng xuất quản trị) |
| Đăng xuất quản trị | HTTP thật qua IAM + Gateway | Token bị thu hồi ngay (401) |
| Test admin IAM (mới) | `go test ./internal/transport/httpapi/... -run Admin` | 7/7 PASS |

**Chưa kiểm chứng trong phiên này:**

- `docker compose build` cho các image app (Gateway/Lead/Notify/IAM) — Docker
  Desktop trên máy dev chỉ 2 GB RAM nên build trong container bị treo (ghi nhận
  ở phiên 23/24). Binary native đã chạy và kiểm chứng đầy đủ.
- `terraform apply` — máy dev không có cụm Kubernetes.
- Test browser thật (Playwright/Cypress) — chưa có trong repo.

## 6. Việc còn lại và rủi ro

### Việc còn lại

1. **Đóng gói Docker image cho 4 service Go** (`infra/docker/*/Dockerfile.rl` đã có
   sẵn) — cần máy build có đủ RAM.
2. **Test trình duyệt thật** cho luồng đăng nhập CRM và màn hình quản trị.
3. **`terraform apply`** lên cụm K8s thật.

> Phần "màn hình đăng nhập System Admin ở frontend" đã **xong trong phiên này**
> (bước 16–19): thêm endpoint đăng xuất quản trị, client API, form 2 bước, và
> sửa nút đăng xuất dùng chung cho hai cổng.

### Rủi ro đã biết

1. **Rủi ro quy trình:** binary đang chạy trong `.run/` có thể cũ hơn mã nguồn.
   Phiên này phát hiện đúng lỗi này (Gateway cũ làm `/api/v1/session/refresh`
   trả 401). **Cách phòng tránh:** luôn build lại và restart trước khi kiểm chứng
   E2E; đối chiếu `StartTime` của process với `LastWriteTime` của binary.
2. **Rủi ro thiếu biến môi trường:** `cargo test` cho crate Rust **panic** (chứ
   không fail) nếu thiếu biến trỏ tới hạ tầng. Giá trị cần dùng đã ghi ở mục 6.2
   của `.ai/skills/12-trang-thai-he-thong.md`.
3. **Rủi ro trạng thái 2FA:** sau khi tài khoản quản trị xác nhận TOTP, secret
   **không** còn được trả lại ở bước 1. Muốn kiểm chứng lại luồng từ đầu phải
   chạy `iam-seed.exe reset-admin-totp` (lệnh này đồng thời thu hồi phiên).

### Câu hỏi đang chờ người dùng

1. Có cần thêm bộ test trình duyệt thật (Playwright) cho luồng đăng nhập và các
   màn hình mới không? Hiện kiểm chứng frontend mới dừng ở build + typecheck +
   unit test.
2. Có cần chạy `docker compose build` cho 4 image app lần này không, hay để dành
   cho máy build riêng?

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Mục 6.2: bổ sung lệnh kiểm chứng Rust với **đầy đủ** biến môi trường
  (`AUDIT_TEST_CLICKHOUSE_USER/PASSWORD`, `AUDIT_TEST_CLICKHOUSE_WRITER_USER/PASSWORD`
  mà bản cũ thiếu), vì thiếu biến thì test panic chứ không fail. Thêm 2 lưu ý:
  test Rust panic khi thiếu biến, và phải build lại binary trước khi kiểm chứng E2E.
- Mục 7 #2: đánh dấu **đã xử lý** — cơ chế thu hồi phiên khi nhân sự nghỉ việc
  nay có test tự động (`services/gateway-bff/internal/transport/httpapi/session_revocation_test.go`)
  và đã kiểm chứng thật.
- Mục 7 #23: đánh dấu **đã xử lý** — frontend đã có luồng đăng nhập System Admin
  2 bước (client API + form + nút đăng xuất riêng cho cổng Admin).
- Mục 7: thêm 4 dòng mới — #24 (kỳ vọng sai của script về route refresh công khai),
  #25 (binary cũ gây lỗi kiểm chứng giả), #26 (chưa có test trình duyệt thật),
  #27 (chưa build được Docker image cho 3 service còn lại).
- Mục 8: bỏ 2 việc đã xong (Grafana dashboard, test deactivate/reactivate), thêm
  test trình duyệt thật vào danh sách việc còn lại.
- Mục 9 lịch sử thay đổi: thêm phiên 26.

### Cập nhật mục 2.2.3 (luồng xác thực System Admin) trong skill 12

- Thêm endpoint `POST /api/v1/admin/auth/logout` vào danh sách route quản trị.

### Bài học rút ra

1. **Đừng tin bảng việc còn lại của phiên trước.** Todo ghi t1–t4 là PENDING dù
   code đã xong. Phải đối chiếu file thật.
2. **Đừng viết vào tài liệu trạng thái điều chưa kiểm chứng.** Tôi đã viết
   "frontend đã tích hợp luồng 2 bước" vào skill 12 rồi mới kiểm chứng lại bằng
   grep — và phát hiện sai. Phải đọc code trước khi ghi trạng thái.
3. **Phân biệt lỗi code với lỗi môi trường trước khi sửa code.** 401 ở
   `/api/v1/session/refresh` là do binary cũ, không phải do logic.
4. **Khi làm frontend, kiểm tra luôn endpoint tương ứng.** Nếu không có
   `POST /admin/auth/logout`, nút đăng xuất ở cổng Admin sẽ không thu hồi được
   token quản trị.
