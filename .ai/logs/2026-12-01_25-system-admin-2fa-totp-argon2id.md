# NHẬT KÝ PHIÊN 25: SYSTEM ADMIN + 2FA TOTP (ARGON2ID)

- Ngày: 2026-12-01
- Trạng thái: Hoàn tất (phần backend + Gateway)
- Phạm vi: `services/iam`, `services/gateway-bff`, `infra/compose`

## 1. Yêu cầu của người dùng

### Lượt 1 — `"tiếp"` (tiếp nối phiên 24, tiếp tục Task t3)

**Ý nghĩa đã hiểu:** tiếp tục các task còn dang dở trong danh sách việc của phiên trước. Task t3 là "System Admin + 2FA TOTP trong IAM (bảng `system_admins`, luồng đăng nhập)".

**Việc phát sinh:** các file domain/repository/service/transport cho System Admin đã được tạo ở phiên trước nhưng chưa được nối vào router, config, `main.go`, và Gateway chưa biết issuer `apex-admin-system`.

### Lượt 2 — `"tiếp"` (tiếp tục sau khi nối router/config/wiring)

**Ý nghĩa đã hiểu:** chạy build + test, phát hiện và sửa lỗi, viết test, kiểm chứng thật.

**Việc phát sinh:** phát hiện 2 lỗi logic trong luồng đăng nhập khi chạy test tích hợp với PostgreSQL thật (mục 4, bước 8 và bước 10).

### Lượt 3 — `"tiếp"` (tiếp tục sau khi Gateway xong)

**Ý nghĩa đã hiểu:** cấu hình môi trường, lệnh vận hành, kiểm chứng end-to-end, cập nhật skill 12 và nhật ký.

**Việc phát sinh:** thêm lệnh `seed-admin` / `reset-admin-totp`, 2 script kiểm chứng, cập nhật `.env` và `docker-compose.app.yml`.

## 2. Cách hiểu và quyết định

### Quyết định 1 — Gộp bước xác nhận TOTP vào luồng đăng nhập, không tách endpoint riêng

**Vấn đề:** phiên trước đã viết `POST /api/v1/admin/auth/totp/confirm` riêng, nhưng handler đó lại đọc `adminFrom(ctx)` — tức là cần token quản trị đã cấp. Mà token chỉ được cấp **sau** khi 2FA thành công. Vòng lặp: không có token thì không xác nhận được; không xác nhận thì không có token.

**Phương án bị loại:** (a) cấp token tạm ở bước 1 rồi đổi lấy token đầy đủ ở bước 2 — thêm một loại token nữa, thêm một đường dẫn nữa; (b) endpoint xác nhận dùng cookie phiên riêng — thêm cơ chế phiên thứ hai.

**Cách đã chọn:** một endpoint đăng nhập duy nhất nhận `email` + `password` + (tùy chọn) `totp_code`. Bước 1 trả `stage = PASSWORD_OK`; bước 2 gửi lại kèm mã TOTP và nhận `stage = COMPLETE` + access token. Xác nhận 2FA xảy ra trong **cùng transaction** với việc cấp phiên.

**Lý do gửi lại mật khẩu ở bước 2:** token hai bước chưa được cấp nên không có gì để giữ an toàn giữa hai request; gửi lại mật khẩu đảm bảo bước 2 không thể bị bỏ qua bằng cách giả lập request.

### Quyết định 2 — Bí mật TOTP chỉ sinh một lần

Đây là lỗi phát hiện khi chạy test tích hễp thật (mục 4, bước 8). Xem giải thích chi tiết ở mục 2.3.

### Quyết định 3 — Tách theo LOẠI TOKEN ở Gateway, không chỉ theo cổng

**Vấn đề:** Gateway hiện chỉ kiểm tra `route.CheckPortal(caller.Portal)`. Token System Admin có `Portal = ""` (nó nằm ngoài cây tổ chức nên không thuộc cổng nào), nên nó lọt qua **mọi route dùng chung cho hai cổng** — kể cả `/api/v1/leads`.

**Phương án bị loại:** (a) gán `PortalAdmin` cho token quản trị — sai về mô hình, vì token quản trị không thuộc cổng Admin nghiệp vụ (CEO/HR); nó sẽ được quyền gọi `/api/v1/users` dù nó không có quyền nghiệp vụ nào; (b) để service phía sau tự chặn — Gateway là tầng edge, phải chặn ở đó.

**Cách đã chọn:** thêm cờ `Route.RequireAdmin` và hàm `Route.CheckAdminToken(isAdmin bool)`. Quy tắc **đối xứng**:
- Route `RequireAdmin` ⇒ chỉ nhận token quản trị.
- Route không `RequireAdmin` ⇒ **không** nhận token quản trị.

Đối xứng là cần thiết vì System Admin nằm ngoài cây tổ chức, nên nó không có quyền nghiệp vụ nào cả.

### Quyết định 4 — Tách `AdminAuthenticator` khỏi `Service` thay vì nhét `secretbox` vào Service

`Service` ban đầu được thiết kế để dùng chung cho mọi thao tác. Nhưng khóa mã hóa TOTP chỉ có ý nghĩa khi luồng quản trị bật. Đặt `*secretbox.Box` trực tiếp vào `Service` sẽ buộc mọi bản khởi tạo (kể cả bản chỉ dùng cổng Business) phải có khóa.

Cách đã chọn: `Service.adminAuth *AdminAuthenticator` (nil = không bật luồng quản trị) + `Service.SetAdminAuthenticator(a)`. Handler gắn qua `Handler.EnableAdmin(adminTokens, clk)`.

### Quyết định 5 — Không dùng bcrypt ở bất kỳ đâu

Ràng buộc từ lượt yêu cầu trước: *"Trong toàn hệ thống của tôi k được dùng brcypt?? Phải dùng argon2id"*. Kiểm tra toàn repo trước khi viết:

**Lệnh:** `rg -i "bcrypt" --type go`
**Kết quả:** không có tham chiếu bcrypt trong mã Go hiện tại (sau khi đã sửa ở phiên trước). Bản mới dùng argon2id.

Ngoài ra thêm test `TestHashKhongDungBcrypt` và `TestVerifyHashBCryptBiTuChoi` để chặn hồi quy: nếu ai đó đổi `argon2id` thành `bcrypt`, test sẽ đỏ.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Gộp bước xác nhận TOTP vào `AdminLogin`, bỏ endpoint `totp/confirm` | ✅ |
| 2 | Nối route admin vào `router.go` của IAM | ✅ |
| 3 | Thêm `IAM_ADMIN_AUTH_ENABLED` + `IAM_ADMIN_TOTP_KEY` vào config | ✅ |
| 4 | Wiring `secretbox` → `AdminAuthenticator` → `Service` → `AdminTokenIssuer` → `Handler` trong `main.go` | ✅ |
| 5 | Unit test cho argon2id, TOTP, secretbox | ✅ |
| 6 | Integration test luồng đăng nhập System Admin (PostgreSQL thật) | ✅ |
| 7 | Gateway: chấp nhận 2 issuer, cờ `RequireAdmin`, chặn 2 chiều | ✅ |
| 8 | Test Gateway cho token separation | ✅ |
| 9 | Cấu hình `.env` + `docker-compose.app.yml` | ✅ |
| 10 | Lệnh vận hành `seed-admin` / `reset-admin-totp` | ✅ |
| 11 | Kiểm chứng thật qua HTTP (IAM trực tiếp + qua Gateway) | ✅ |
| 12 | Cập nhật skill 12 + nhật ký phiên | ✅ |

## 4. Nhật ký thực hiện

### Bước 1 — 17:12 — Đọc lại `admin.go` và `system_admin.go` để hiểu trạng thái

**Phát hiện ngay lập tức:** `AdminConfirmTOTP` và `AdminChangePassword` cùng đọc `adminFrom(r.Context())`, nhưng `AdminConfirmTOTP` được gọi ở **trước khi** có token. Đây là vòng lặp luồng đã mô tả ở quyết định 1.

### Bước 2 — 17:15 — Sửa `internal/service/system_admin.go`

**Suy nghĩ kỹ thuật:** thay vì thêm endpoint xác nhận, chuyển việc xác nhận vào trong `AdminLogin` — nơi đã có sẵn transaction, đã xác minh mật khẩu, và đã có `found` (hồ sơ admin).

Thêm vào sau khi `verifyTOTP` thành công:

```go
// Lần đầu xác nhận mã TOTP: lưu mốc xác nhận trong cùng transaction
// để hoàn tất thiết lập 2FA.
if found.TOTPConfirmedAt.IsZero() {
    if err := tx.ConfirmSystemAdminTOTP(ctx, found.ID, s.clock.Now().UTC()); err != nil {
        return err
    }
    ...
}
```

**Xoá** hàm `Service.AdminConfirmTOTP` và handler `Handler.AdminConfirmTOTP`.

### Bước 3 — 17:18 — Nối route vào `internal/transport/httpapi/router.go`

```go
if h.adminTokens != nil {
    mux.HandleFunc("POST /api/v1/admin/auth/login", h.AdminLogin)
    adminAuth := h.requireAdminAuth
    mux.Handle("GET /api/v1/admin/me", adminAuth(http.HandlerFunc(h.AdminMe)))
    mux.Handle("POST /api/v1/admin/auth/password", adminAuth(http.HandlerFunc(h.AdminChangePassword)))
    mux.Handle("GET /api/v1/admin/admins", adminAuth(http.HandlerFunc(h.AdminListAdmins)))
    mux.Handle("PUT /api/v1/admin/admins/{id}/active", adminAuth(http.HandlerFunc(h.AdminSetActive)))
} else {
    // Không bật luồng quản trị: trả 404 thay vì 500.
    mux.HandleFunc("POST /api/v1/admin/auth/login", func(w http.ResponseWriter, r *http.Request) {
        writeError(w, h.logger, r, domain.ErrNotFound)
    })
}
```

**Suy nghĩ kỹ thuật:** điều kiện `h.adminTokens != nil` thay vì đăng ký route rồi trả 404 bên trong handler — vì route đã mount vào `mux` thì `net/http` vẫn match; trả 404 từ trong handler cũng được nhưng phải thêm nhánh trong mọi handler. Ở đây chỉ cần một nhánh cho endpoint công khai.

**Lệnh:** `go build ./...`
**Kết quả:** lỗi `syntax error: non-declaration statement outside function body` tại `system_admin.go:406`.

**Nguyên nhân:** dấu `//` trong comment của phiên trước nuốt mất newline, biến `type AdminCreateInput struct {` thành một phần của dòng comment.

**Sửa:** tách comment và khai báo thành 2 dòng.

### Bước 4 — 17:20 — Thêm biến môi trường vào `internal/platform/config/config.go`

Thêm `AdminAuthEnabled bool` và `AdminTOTPKey []byte`. Kiểm tra khóa khi bật:

```go
if cfg.AdminAuthEnabled {
    raw := strings.TrimSpace(lookup("IAM_ADMIN_TOTP_KEY"))
    if raw == "" {
        return Config{}, errors.New("thiếu biến môi trường IAM_ADMIN_TOTP_KEY khi bật IAM_ADMIN_AUTH_ENABLED")
    }
    key, err := base64.StdEncoding.DecodeString(raw)
    ...
    if len(key) != secretbox.KeySize {
        return Config{}, fmt.Errorf("IAM_ADMIN_TOTP_KEY phải giải mã ra đúng %d byte", secretbox.KeySize)
    }
    cfg.AdminTOTPKey = key
}
```

**Suy nghĩ kỹ thuật:** kiểm tra ở lúc đọc config (không phải lúc dùng) để service **không khởi động được** với cấu hình sai. Một service không lên được thì lỗi hiện ra ngay lúc deploy, thay vì lúc người dùng đăng nhập.

Cũng thêm hàm `parseBool` vì biến cờ bật/tắt cần đọc từ env.

### Bước 5 — 17:25 — Wiring trong `cmd/server/main.go`

```go
var adminTokens *httpapi.AdminTokenIssuer
if cfg.AdminAuthEnabled {
    box, err := secretbox.New(cfg.AdminTOTPKey)
    ...
    authenticator, err := service.NewAdminAuthenticator(box, clk)
    ...
    svc.SetAdminAuthenticator(authenticator)
    adminTokens, err = httpapi.NewAdminTokenIssuer(cfg.JWTSecret, clk)
    ...
}
```

Thêm `Handler.EnableAdmin(adminTokens, clk)`.

**Lệnh:** `go build ./...`
**Kết quả:** lỗi `too many return values` tại `system_admin.go:394` — trong closure `WithTx`, `return domain.SystemAdmin{}, fmt.Errorf(...)` trong khi closure phải trả `error`.

**Sửa:** đổi thành `return fmt.Errorf(...)`.

**Lệnh:** `go build ./...` → lỗi ở `admin.go`: `h.svc.VerifyAdminPassword undefined` và `undefined: fmt` (thiếu import).

**Sửa:** đổi tên hàm thành `AdminVerifyPassword` (khớp với service), thêm import `fmt`.

**Lệnh:** `go build ./...` → **thành công**.

### Bước 6 — 17:30 — Viết unit test cho 3 package mới

**`internal/platform/password/argon2id_test.go`** (12 test):
- `TestHashDungDinhDangPHC` — kiểm tra chuỗi hash đúng chuẩn PHC (`$argon2id$v=19$m=…,t=…,p=…$salt$hash`).
- `TestHashKhongDungBcrypt` — chuỗi hash không được chứa `bcrypt`/`$2a$`/`scrypt`/`pbkdf2`/`sha1`/`md5`.
- `TestHashSinhSaltMoiMoiLan` — hai lần băm cùng mật khẩu cho hai chuỗi khác nhau.
- `TestVerifyChinhXac`, `TestVerifySaiMatKhau`, `TestVerifyChuoiHashHong` (6 trường hợp).
- `TestVerifyHashBCryptBiTuChoi` — hash bcrypt phải trả `ErrAlgorithmMismatch`.
- `TestHashTuChoiMatKhauNgan` / `TestHashTuChoiMatKhauDai` — chặn DoS qua mật khẩu cực dài/ngan.
- `TestNeedsRehash`, `TestHashDungThamSoHienTai`.

**`internal/platform/totp/totp_test.go`** (9 test):
- `TestRFC6238Vector` — dùng **vector chuẩn RFC 6238 Appendix B** (bí mật `12345678901234567890`, các mốc thời gian và mã kỳ vọng). Test này bảo đảm cài đặt đúng thuật toán chứ không phải tự tính rồi tự so sánh.
- `TestVerifyChapNhanMaDung`, `TestVerifyChapNhanMaCacBuocLanCan` (±1 bước), `TestVerifyTuChoiMaQuaCu`, `TestVerifyTuChoiMaSai`, `TestVerifyTuChoiMaKhongCo6ChuSo`.
- `TestGenerateSecret`, `TestProvisioningURI`.

**`internal/platform/secretbox/secretbox_test.go`** (6 test):
- Round-trip, nonce mới mỗi lần, sai khoá, dữ liệu hỏng, dữ liệu quá ngắn, khoá sai độ dài.

**Lệnh:** `go test ./internal/platform/password/... ./internal/platform/totp/... ./internal/platform/secretbox/...`
**Kết quả:**
```
--- FAIL: TestVerifyHashBCryptBiTuChoi (0.00s)
    argon2id_test.go:146: loi phai la ErrAlgorithmMismatch, nhan chuỗi hash mật khẩu không hợp lệ
```

**Nguyên nhân:** `decodeHash` kiểm tra `len(parts) != 6` **trước** khi kiểm tra thuật toán. Hash bcrypt có 4 phần (`$2a$10$…`) nên bị coi là chuỗi hỏng chung, không phải "sai thuật toán".

**Sửa:** kiểm tra thuật toán trước, rồi mới kiểm tra cấu trúc PHC:

```go
parts := strings.Split(encoded, "$")
// Truoc tien xac dinh thuat toan: hash cu dung bcrypt co it phan hon PHC.
// Phai bao ErrAlgorithmMismatch de nguoi van hanh biet day la du lieu cu
// can chuyen doi, chong khong phai chuoi hash hong ngau nhien.
if len(parts) >= 2 && parts[1] != "argon2id" {
    return params, nil, nil, fmt.Errorf("%w: %s", ErrAlgorithmMismatch, parts[1])
}
```

**Lệnh:** `go test ./internal/platform/password/... ./internal/platform/totp/... ./internal/platform/secretbox/...` → **cả 3 package ok**.

### Bước 7 — 17:35 — Viết integration test `internal/transport/httpapi/admin_integration_test.go`

4 test, dùng PostgreSQL thật qua `testdb.New(t)`:
- `TestDangNhapAdmin_HaiBuoc` — mật khẩu đúng → `PASSWORD_OK` + secret; mã TOTP đúng → `COMPLETE` + token; token đó gọi được `/api/v1/admin/me`.
- `TestDangNhapAdmin_SaiMatKhau` — 403, không có access token.
- `TestDangNhapAdmin_SaiMaTOTP` — 403, không có access token.
- `TestDangNhapAdmin_KhongChapNhanTokenNghiepVu` — token nghiệp vụ gọi route quản trị → 401.

**Lệnh:** `go test -v -run "TestDangNhapAdmin" ./internal/transport/httpapi/...`
**Kết quả:** tất cả **SKIP** — `bỏ qua test tích hợp: chưa đặt IAM_TEST_ADMIN_URL`.

**Suy nghĩ kỹ thuật:** test bị skip là trạng thái nguy hiểm — trông như xanh nhưng không kiểm chứng gì. Phải đặt biến và chạy lại.

**Lệnh:** đọc `infra/compose/.env` để lấy `POSTGRES_PASSWORD` và port `55432`.

**Lệnh:**
```powershell
$env:IAM_TEST_ADMIN_URL="postgres://apex:<pwd>@127.0.0.1:55432/apexcrm"
go test -v -run "TestDangNhapAdmin" ./internal/transport/httpapi/...
```

**Kết quả:**
```
--- FAIL: TestDangNhapAdmin_HaiBuoc (14.22s)
    admin_integration_test.go:162: buoc 2 phai tra stage COMPLETE, nhan PASSWORD_OK
--- FAIL: TestDangNhapAdmin_SaiMaTOTP (2.43s)
    admin_integration_test.go:224: sai ma TOTP phai tra 403, nhan 200
```

### Bước 8 — 17:40 — Sửa lỗi "sinh secret TOTP mới ở mỗi lần đăng nhập"

**Suy nghĩ kỹ thuật (đây là lỗi quan trọng nhất của phiên):**

Nhánh `if found.NeedsTOTPSetup()` gọi `setupTOTP` **mỗi lần đăng nhập**. `NeedsTOTPSetup()` trả đúng khi `!TOTPEnabled || TOTPConfirmedAt.IsZero()`. Sau lần đăng nhập đầu, 2FA đã bật nhưng chưa xác nhận ⇒ `NeedsTOTPSetup()` vẫn đúng ⇒ lần đăng nhập thứ hai sinh **một bí mật khác**, ghi đè bí mật cũ.

Hậu quả: mã TOTP mà người dùng vừa quét từ QR (ứng với bí mật lần 1) không còn khớp với bí mật đang lưu (lần 2) ⇒ **không bao giờ xác nhận được 2FA**. Người dùng quét QR vô ích.

**Sửa 1 — tách 2 trường hợp** trong `AdminLogin`:

```go
if !found.TOTPEnabled {
    // Chưa bật 2FA: sinh bí mật và bật 2FA (chỉ 1 lần, vì sau đó TOTPEnabled = true).
    ...
}
if found.TOTPConfirmedAt.IsZero() && in.TOTPCode == "" {
    // 2FA đã bật nhưng chưa xác nhận: trả bí mật HIỆN CÓ để quét lại.
    secret, uri, err := s.ensureTOTPSecret(ctx, tx, found)
    ...
}
```

**Sửa 2 — thêm hàm `ensureTOTPSecret`** giải mã bí mật đang lưu thay vì sinh mới:

```go
func (s *Service) ensureTOTPSecret(ctx context.Context, tx Tx, admin domain.SystemAdmin) (string, string, error) {
    if admin.TOTPEnabled && admin.TOTPSecret != "" {
        secret, err := s.decryptTOTPSecret(admin)
        if err != nil {
            return "", "", err
        }
        return secret, totp.ProvisioningURI(totpIssuerName, admin.Email, secret), nil
    }
    return s.setupTOTP(ctx, tx, admin)
}
```

**Lệnh:** `go test -v -run "TestDangNhapAdmin" ./internal/transport/httpapi/...`
**Kết quả:** vẫn FAIL — `buoc 2 phai tra stage COMPLETE, nhan PASSWORD_OK`, và response có `totp_enabled: false`.

### Bước 9 — 17:45 — Tìm ra nguyên nhân thật: nhánh `NeedsTOTPSetup()` bỏ qua `in.TOTPCode`

**Suy nghĩ kỹ thuật:** đọc lại `domain.SystemAdmin.NeedsTOTPSetup()`:

```go
func (a SystemAdmin) NeedsTOTPSetup() bool {
    return !a.TOTPEnabled || a.TOTPConfirmedAt.IsZero()
}
```

Nhánh này **luôn** trả về `stage = PASSWORD_OK` và `return nil` — không bao giờ kiểm tra `in.TOTPCode`. Nên dù bí mật đã khớp, bước 2 vẫn rơi vào nhánh này và trả `PASSWORD_OK`.

Vấn đề là **thứ tự nhánh**: nhánh "chưa xác nhận" phải nằm **sau** nhánh "có mã TOTP rồi".

**Sửa:** sử dụng điều kiện `found.TOTPConfirmedAt.IsZero() && in.TOTPCode == ""` (xem Sửa 1 ở bước 8) — nhánh này chỉ chạy khi **chưa** nhập mã. Khi đã nhập mã, điều kiện sai ⇒ rơi xuống nhánh kiểm tra TOTP chung.

**Lệnh:** `go test -v -run "TestDangNhapAdmin" ./internal/transport/httpapi/...`
**Kết quả:**
```
--- PASS: TestDangNhapAdmin_HaiBuoc (1.37s)
--- PASS: TestDangNhapAdmin_SaiMatKhau (0.78s)
--- PASS: TestDangNhapAdmin_SaiMaTOTP (1.15s)
--- PASS: TestDangNhapAdmin_KhongChapNhanTokenNghiepVu (0.78s)
```

### Bước 10 — 17:50 — Gateway: xác minh 2 issuer

**Suy nghĩ kỹ thuật:** `ParseCaller` dùng `jwt.WithIssuer(tokenIssuer)` + `jwt.WithAudience(tokenAudience)` — chỉ nhận 1 loại token. Cần nhận cả 2 nhưng vẫn kiểm tra audience đúng theo từng loại.

**Sửa** (`services/gateway-bff/internal/transport/httpapi/token.go`): bỏ `jwt.WithIssuer`/`jwt.WithAudience` khỏi `jwt.ParseWithClaims`, kiểm tra thủ công trong `switch claims.Issuer`:

```go
switch claims.Issuer {
case tokenIssuer:
    if !containsAudience(claims.Audience, tokenAudience) { ... }
    return Caller{...}, nil
case adminTokenIssuer:
    if !containsAudience(claims.Audience, adminTokenAudience) { ... }
    if !claims.IsSystemAdmin { ... }
    return Caller{UserID: claims.Subject, Admin: true, TokenVersion: claims.TokenVersion}, nil
default:
    return Caller{}, fmt.Errorf("token sai issuer: %w", ErrSessionInvalid)
}
```

**Suy nghĩ kỹ thuật:** token quản trị **không** mang `tree_id`, `org_path`, `level`, `department_function` ⇒ `Portal` = rỗng. Cần gắn cờ `Admin bool` riêng để Gateway biết đây là token quản trị, không dựa vào `Portal` rỗng (vì `Portal` rỗng cũng là trạng thái hợp lệ của route dùng chung).

### Bước 11 — 17:55 — Gateway: cờ `RequireAdmin` + chặn 2 chiều

Thêm vào `internal/domain/route.go`:

```go
// RequireAdmin yêu cầu token của tài khoản System Admin.
RequireAdmin bool

func (r Route) CheckAdminToken(isAdmin bool) error {
    if r.RequireAdmin {
        if !isAdmin { return ErrAdminForbidden }
        return nil
    }
    if isAdmin { return ErrAdminForbidden }
    return nil
}
```

Thêm vào `internal/domain/routing.go`:

```go
{Prefix: "/api/v1/admin/auth/login", Service: "iam", Public: true},
{Prefix: "/api/v1/admin", Service: "iam", RequireAdmin: true},
```

**Suy nghĩ kỹ thuật:** tiền tố `/api/v1/admin` (không có hậu tố) khớp cả `/api/v1/admin/me`, `/api/v1/admin/admins`, `/api/v1/admin/auth/password`. Nhưng nó cũng khớp `/api/v1/admin/auth/login`! Vì `Router.Match` duyệt theo thứ tự và trả về route khớp **đầu tiên**, route `Public` (đăng nhập) phải đứng **trước** route `RequireAdmin`. Đã đặt đúng thứ tự.

Gọi `CheckAdminToken` trong `proxy.go` ngay sau `CheckPortal`.

**Lệnh:** `go test ./internal/domain/... ./internal/transport/httpapi/...`
**Kết quả:**
```
--- FAIL: TestRouteNghiepVuTokenQuanTriBiTuChoi (0.00s)
    token_admin_test.go:174: token quan tri goi route nghiep vu phai tra 403, nhan 200
```

Đây chính là lý do cần chặn **2 chiều** — chỉ kiểm tra `RequireAdmin` thì token quản trị vẫn lọt qua route nghiệp vụ dùng chung. Sửa bằng `CheckAdminToken` đối xứng như quyết định 3.

### Bước 12 — 18:00 — Xoá hàm `CheckAdmin` cũ

`CheckAdmin` (chỉ kiểm tra 1 chiều) bị thay bằng `CheckAdminToken`. Xoá bằng PowerShell vì `StrReplace` không khớp do ký tự em-dash trong comment:

```powershell
$p="internal\domain\route.go"; $lines=[System.Collections.ArrayList]@(Get-Content $p -Encoding UTF8); $lines.RemoveRange(209,13); [System.IO.File]::WriteAllLines((Resolve-Path $p), $lines, (New-Object System.Text.UTF8Encoding($false)))
```

**Lệnh:** `go test ./...` trong `services/gateway-bff` → **tất cả ok**.

### Bước 13 — 18:05 — Cấu hình môi trường

- `infra/compose/docker-compose.app.yml`: thêm `IAM_ADMIN_AUTH_ENABLED` (mặc định `false`) và `IAM_ADMIN_TOTP_KEY` cho service `iam`.
- `infra/compose/.env.example`: thêm mục `--- Luong xac thuc System Admin ---` với hướng dẫn `openssl rand -base64 32` và cảnh báo không dùng chung khóa.
- `infra/compose/.env`: đặt `IAM_ADMIN_AUTH_ENABLED=true` + khóa sinh ngẫu nhiên 32 byte cho dev.

### Bước 14 — 18:10 — Lệnh vận hành `seed-admin` / `reset-admin-totp`

**Suy nghĩ kỹ thuật:** mật khẩu admin phải nhập qua **biến môi trường**, không phải tham số dòng lệnh — tham số dòng lệnh nằm trong lịch sử shell và trong danh sách tiến trình (`ps`).

Tạo `cmd/seed/admin.go` + `cmd/seed/admin_reset.go`, nối vào `cmd/seed/main.go` bằng `switch` trên `os.Args[1]`.

**Lệnh:** `go build ./...` → lỗi `undefined: base64` và import thừa.
**Sửa:** dọn import của `admin.go` (bỏ `base64`, `os`, `strings` không dùng), thêm `base64` vào `admin_reset.go`.

**Lệnh:** `go build ./...` → thành công.

**Chạy thật:**
```powershell
$env:IAM_DATABASE_URL="postgres://apex:<pwd>@127.0.0.1:55432/apexcrm_iam"
$env:IAM_ADMIN_TOTP_KEY="<key>"
$env:IAM_ADMIN_EMAIL="admin@apex.test"
$env:IAM_ADMIN_PASSWORD="..."
go run ./cmd/seed seed-admin
```
**Kết quả:**
```
level=INFO msg="đã tạo tài khoản quản trị" admin_id=6eef2ac6-8b9f-4e22-bf88-a1387e4a2be0 email=admin@apex.test
```
Migration `0010_system_admins` đã được áp dụng tự động (lệnh gọi `db.Migrate`).

### Bước 15 — 18:15 — Chạy IAM native và kiểm chứng luồng 2 bước

**Lệnh:** `go build -o .run/iam.exe ./cmd/server` rồi chạy với `IAM_ADMIN_AUTH_ENABLED=true`.
**Kết quả:** log `luồng xác thực System Admin đã sẵn sàng`.

**Lệnh:** `Invoke-RestMethod POST /api/v1/admin/auth/login` với email + mật khẩu.
**Kết quả:**
```json
{ "stage": "PASSWORD_OK",
  "admin": { "id": "", "email": "", "full_name": "", "is_active": false,
              "totp_enabled": false, "totp_confirmed": false },
  "totp_secret": "GTAQWUPIW5FSPOUYKFRCP37JPUOBUBA2",
  "totp_provisioning_uri": "otpauth://totp/Apex%20Fintech:admin@apex.test?..." }
```

**Phát hiện:** trường `admin` rỗng, `totp_enabled: false` — dù 2FA vừa được bật. Nguyên nhân: ở nhánh `PASSWORD_OK`, `result.Admin` không được set ⇒ handler trả DTO rỗng.

**Sửa:** set `Admin: found` trong mọi nhánh trả `stage = PASSWORD_OK` (3 nhánh).

### Bước 16 — 18:20 — Viết `scripts/verify-admin-login.ps1`

Script PowerShell tự tính mã TOTP theo RFC 6238 (HMAC-SHA1, base32 decode, counter 30s) để kiểm chứng bước 2 — không mock, không dựa vào thư viện ngoài.

**Lệnh:** `& scripts/verify-admin-login.ps1`
**Kết quả:**
```
=== BUOC 1: mat khau ===
stage: PASSWORD_OK
admin: admin@apex.test | totp_enabled=True
=== BUOC 1b: mat khau SAI bi tu choi ===
tra ve: 403 (403 la dung)
=== BUOC 2: ma TOTP ===
ma TOTP: 203737
stage: COMPLETE
access token: eyJhbGciOiJIUzI1NiIsInR5cCI6Ik...
=== BUOC 3: goi /api/v1/admin/me bang token quan tri ===
email: admin@apex.test | ten: Quản trị hệ thống | totp_confirmed=True
=== BUOC 4: token quan tri KHONG goi duoc route nghiep vu ===
tra ve: 401 (401 la dung: IAM chan issuer khac)
TAT CA BUOC KIEM CHUNG QUA
```

### Bước 17 — 18:25 — Chạy Gateway native và kiểm chứng qua Gateway

Chạy Gateway ở port 8090 (8080 đã bị process khác chiếm).

**Viết `scripts/verify-admin-gateway.ps1`** — 5 kiểm chứng:
1. Đăng nhập lấy token quản trị.
2. Token quản trị gọi được `/api/v1/admin/me` qua Gateway.
3. Route `/api/v1/admin/auth/login` qua Gateway không cần token.
4. Token quản trị gọi route nghiệp vụ ⇒ 403.
5. Token nghiệp vụ gọi route quản trị ⇒ 403.

**Lần chạy đầu:** FAIL — "2FA đã xác nhận, server không trả lại secret". Đây là hành vi **đúng** (sau khi xác nhận thì không trả lại bí mật), nhưng làm script không chạy lại được.

**Sửa:** thêm tham số `-TotpSecret` để truyền bí mật đã biết; và thêm lệnh `reset-admin-totp` vào seed tool cho tình huống mất thiết bị.

**Thêm endpoint `POST /api/v1/admin/auth/totp/reset`** (chỉ admin đã đăng nhập gọi được) — sinh lại bí mật, thu hồi mọi phiên (`BumpAdminTokenVersion`).

**Lệnh:** `go run ./cmd/seed reset-admin-totp`
**Kết quả:**
```
level=INFO msg="đã reset 2FA cho tài khoản quản trị" admin_id=6eef2ac6-... email=admin@apex.test
=== 2FA DA RESET ===
Bí mật TOTP mới: XLFDNVJ3E2CKBX2UHE42TEOTNDI4FNID
```

**Lệnh:** `& scripts/verify-admin-gateway.ps1 -TotpSecret "XLFDNVJ3E2CKBX2UHE42TEOTNDI4FNID"`
**Kết quả:**
```
=== 1. Dang nhap qua IAM (lay token quan tri) ===
buoc 1 stage=PASSWORD_OK
token quan tri da lay (stage=COMPLETE)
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

### Bước 18 — 18:30 — Chạy lại toàn bộ test

**Lệnh:** `$env:IAM_TEST_ADMIN_URL="postgres://apex:<pwd>@127.0.0.1:55432/apexcrm"; go test ./...` trong `services/iam`
**Kết quả:** tất cả ok, gồm `internal/repository` (50s) và `internal/transport/httpapi` (38s) — đây là các test tích hợp với PostgreSQL thật.

**Lệnh:** `go test ./...` trong `services/gateway-bff` → tất cả ok.

## 5. Kiểm chứng

| Lệnh | Kết quả |
|---|---|
| `cd services/iam && go build ./...` | thành công |
| `cd services/gateway-bff && go build ./...` | thành công |
| `cd services/iam && go test ./internal/platform/password/... ./internal/platform/totp/... ./internal/platform/secretbox/...` | ok (3 package) |
| `cd services/iam && go test -v -run "TestDangNhapAdmin" ./internal/transport/httpapi/...` | 4/4 PASS (với `IAM_TEST_ADMIN_URL` trỏ PostgreSQL thật) |
| `cd services/iam && go test ./...` | tất cả ok |
| `cd services/gateway-bff && go test ./...` | tất cả ok |
| `scripts/verify-admin-login.ps1` | 4/4 bước đạt (HTTP thật, TOTP tính theo RFC 6238) |
| `scripts/verify-admin-gateway.ps1 -TotpSecret <secret>` | 5/5 bước đạt (HTTP thật qua Gateway) |
| `go run ./cmd/seed seed-admin` | tạo tài khoản thành công |
| `go run ./cmd/seed reset-admin-totp` | sinh lại bí mật thành công |

**Chưa kiểm chứng:**

- Màn hình đăng nhập System Admin ở frontend (`web/src/pages/admin/LoginPage.tsx`) — chưa tích hợp luồng 2 bước.
- Tài khoản admin qua **reverse proxy Nginx** thật (chỉ kiểm chứng trực tiếp IAM và qua Gateway).
- `terraform apply` (không có cụm K8s thật trên máy dev).

## 6. Việc còn lại và rủi ro

| # | Việc | Mức độ | Ghi chú |
|---|---|---|---|
| 1 | Màn hình đă nhập System Admin ở frontend | Trung bình | Backend sẵn sàng. Cần trang 2 bước: nhập mật khẩu → hiển thị QR + nhập mã TOTP. Cũng cần ô nhập mã TOTP ở form đăng nhập |
| 2 | Token quản trị chưa có cơ chế thu hồi ở Gateway | Thấp | `token_version` của admin nằm trong bảng `system_admins`, Gateway đọc `gw:tv:<user_id>` — nhưng IAM **chưa** ghi bản sao token_version của admin lên Valkey. Hiện tại việc thu hồi do IAM tự kiểm tra mỗi request (`AuthenticateAdmin` + so khớp `token_version`) nên vẫn an toàn, nhưng chậm hơn |
| 3 | Chưa có rate limit riêng cho route đăng nhập quản trị | Trung bình | Gateway có rate limit theo IP cho route công khai, nhưng `/api/v1/admin/auth/login` trong bảng định tuyến của Gateway là `Public` — cần xác nhận nó được tính vào nhóm rate limit công khai (theo mã hiện tại thì có) |
| 4 | `docs/PENDING-QUESTIONS.md` chưa cập nhật về System Admin | Thấp | Kiểm tra lại các câu hỏi đang mở liên quan tới luồng quản trị |
| 5 | Task t4 (git track Grafana + Terraform) | Thấp | Chưa làm trong phiên này |
| 6 | Task t5 (test E2E deactivate/reactivate) | Trung bình | Chưa làm trong phiên này |

**Rủi ro đã biết:**

- `IAM_ADMIN_TOTP_KEY` đổi ⇒ toàn bộ bí mật TOTP đã lưu không giải mã được ⇒ mọi tài khoản quản trị phải thiết lập lại 2FA. Phải ghi chú lịch sử thay khóa vào nhật ký vận hành.
- Khóa TOTP trong `infra/compose/.env` là khóa dev, đã sinh ngẫu nhiên 32 byte — nhưng file `.env` không được commit (đã nằm trong `.gitignore`).

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- **Mục 2.1** (Gateway): thêm 2 dòng vào bảng định tuyến (`/api/v1/admin/auth/login` công khai, `/api/v1/admin/*` chỉ token System Admin); thêm quyết định thiết kế về tách theo loại token.
- **Mục 2.2** (IAM): cập nhật danh sách migration (thêm `0007`–`0010`); thêm 2 biến môi trường `IAM_ADMIN_AUTH_ENABLED`, `IAM_ADMIN_TOTP_KEY`.
- **Mục 2.2.3 mới**: System Admin + 2FA TOTP — bảng mã nguồn, quy tắc argon2id, luồng đăng nhập 2 bước, bảng endpoint, biến môi trường, lệnh vận hành, danh sách kiểm chứng.
- **Mục 7**: thêm 3 mục lệch so với thiết kế (21, 22, 23).
- **Mục 9**: thêm dòng lịch sử phiên 25.
