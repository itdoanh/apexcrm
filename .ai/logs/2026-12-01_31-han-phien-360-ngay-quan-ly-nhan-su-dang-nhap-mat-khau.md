# NHẬT KÝ PHIÊN 31: HẠN PHIÊN 360 NGÀY, QUẢN LÝ NHÂN SỰ, ĐĂNG NHẬP MẬT KHẨU, THÔNG BÁO ĐẶT MẬT KHẨU

- Ngày: 2026-12-01 (tiếp nối phiên 30)
- Trạng thái: Hoàn tất
- Phạm vi: IAM (session settings, personnel, đăng nhập mật khẩu, đặt mật khẩu), Notify (thông báo đặt mật khẩu), Gateway (định tuyến route mới), Web (kiểm chứng)

## 1. Yêu cầu của người dùng

### Lượt 1 — "sửa ở admin có phần cài cho tất cả các tài khoản nhân viên (bao gồm giám đốc và ở phần riêng là admin) lưu trạng thái đăng nhập trong bao nhiêu ngày (Tối đa 360 ngày).
Admin có thể xem mọi thông tin về mọi nhân sự và có thể đổi thông tin, mật khẩu của mọi tài khoản nhân sự.
Ở phần đăng nhập ngoài admin cũng phải hiện cả nhập email hoặc mật khẩu khi đăng nhập. Đăng ký vẫn chỉ hiện đăng ký bằng google và sau khi đăng ký được phê duyệt thành công thì tự động có thông báo đặt mật khẩu mới bấm vào ra trang đặt mật khẩu để lần sau có thể lựa chọn đăng nhập bằng google hoặc tài khoản."

**Ý nghĩa đã hiểu — 4 trụ cột:**

1. **Cấu hình hạn phiên (tối đa 360 ngày)** — 2 nhóm tài khoản tách biệt:
   - Nhân sự (bao gồm CEO/giám đốc): `PUT /api/v1/session-settings`
   - System Admin (tài khoản quản trị, phần riêng): `PUT /api/v1/admin/session-settings`
2. **Quản lý nhân sự toàn diện**: Admin xem mọi thông tin mọi nhân sự (`GET /api/v1/personnel`, `GET /api/v1/users/{id}`), sửa thông tin (`PUT /api/v1/users/{id}/profile`), đặt lại mật khẩu (`PUT /api/v1/users/{id}/password`) — đổi mật khẩu phải thu hồi phiên đang mở.
3. **Đăng nhập 2 lựa chọn**: `/crm/login` và `/admin/login` hiện cả Google SSO lẫn email + mật khẩu. Đăng ký **vẫn chỉ** Google.
4. **Thông báo đặt mật khẩu tự động**: sau khi hồ sơ được phê duyệt, hệ thống phát thông báo có nút bấm → trang đặt mật khẩu → sau đó chọn được đăng nhập bằng Google hoặc email/mật khẩu.

**Việc phát sinh:** phải có đường kiểm chứng HTTP thật cho toàn bộ luồng, và phải chứng minh thông báo thực sự đi qua Kafka tới Trung tâm Thông báo (không chỉ ghi vào outbox).

### Lượt 2 — "tiếp bạn đang làm: ..." (lặp lại yêu cầu trên)

Yêu cầu tiếp nối, không có yêu cầu mới.

## 2. Cách hiểu và quyết định

| # | Quyết định | Lý do | Phương án bị loại |
|---|---|---|---|
| 1 | Biểu diễn ngày trong request transport bằng `*int` | Phân biệt "trường bị bỏ qua" với "giá trị 0 tường minh". `0` phải bị từ chối (400 `SO_NGAY_KHONG_HOP_LE`), không bị ép về mặc định | `int` thuần: `0` bị domain ép thành 30 ⇒ sai |
| 2 | System Admin audit ghi `actor_id = NULL`, lưu `admin_id` trong `detail` | `audit_events.actor_id` có FK tới `users(id)`; System Admin nằm ở bảng `system_admins` ⇒ vi phạm FK | Thêm System Admin vào bảng `users`: vi phạm Strict Identity Separation (`yeucau.md` §2.1) |
| 3 | IAM `requireAuth` kiểm tra `token_version` trực tiếp với PostgreSQL | Gateway là lớp phòng ngừa, có thể fail-open. Gọi thẳng IAM:8081 phải cũng thu hồi được phiên | Chỉ tin Valkey: lệch nguồn sự thật |
| 4 | Thông báo đặt mật khẩu là **sự kiện Kafka**, không phải ghi thẳng bảng thông báo | IAM không được truy cập bảng của Notify (ranh giới trong skill 03). Ngoài ra đúng mô hình sự kiện mà các nghiệp vụ khác dùng | IAM ghi thẳng `user_notifications`: vi phạm ranh giới sở hữu dữ liệu |
| 5 | `action_url` mang tiền tố cổng (`/crm/...` hoặc `/admin/...`) | Mỗi cổng là một bundle riêng với `basepath` riêng; link trang đặt mật khẩu phải mở đúng bundle | Đường dẫn không tiền tố: trình duyệt vào sai bundle |
| 6 | Hồ sơ **đã có mật khẩu** thì không phát lại thông báo | Nhân sự đã có cách đăng nhập bằng mật khẩu. Gửi lặp chỉ gây nhiễu + mở nhiều link đặt mật khẩu đang hiệu lực | Phát mỗi lần kích hoạt |
| 7 | Thêm route đăng ký phát triển `POST /api/v1/invitations/dev-accept` | Luồng đăng ký thật bắt buộc Google ID token; máy dev không có Google OAuth client thật ⇒ **không kiểm chứng được** vòng đời "duyệt → thông báo đặt mật khẩu". Endpoint này chạy **cùng use case thật** `SignupWithInvite` | Bỏ qua bước đăng ký trong script kiểm chứng: không chứng minh được yêu cầu người dùng |

## 3. Kế hoạch

| # | Bước | Nội dung | Trạng thái |
|---|---|---|---|
| 1 | Backend IAM | Hạn phiên (2 nhóm), personnel CRUD, đăng nhập mật khẩu, đặt mật khẩu, sự kiện thông báo | ✅ Đã có từ phiên trước, phiên này hoàn thiện + sửa lỗi |
| 2 | Test tích hợp IAM | `password_notification_integration_test.go` | ✅ Hoàn tất |
| 3 | Notify | Nhận sự kiện `crm.iam.password_setup_required` → tạo thông báo có `action_url` | ✅ Đã có, kiểm chứng thật |
| 4 | Gateway | Route công khai cho `/api/v1/invitations/dev-accept` | ✅ Thêm |
| 5 | Script kiểm chứng | `verify-password-setup-notification.ps1` (6 bước E2E) + `verify-password-login.ps1` (11 bước) | ✅ Cả 2 đạt |
| 6 | Kiểm chứng toàn hệ thống | `go test ./...` 4 service, web test + build, script E2E | ✅ Đạt |
| 7 | Tài liệu | Cập nhật skill 12 + nhật ký phiên 31 | ✅ |

## 4. Nhật ký thực hiện

### Bước 1 — Viết `services/iam/internal/transport/httpapi/password_notification_integration_test.go`

**Suy nghĩ kỹ thuật:** Test phải chứng minh trọn vẹn chuỗi: đăng ký → duyệt → kích hoạt → **sự kiện có `action_url` kèm token** → đặt mật khẩu → đăng nhập bằng email/mật khẩu. Token đặt mật khẩu chỉ tồn tại trong payload sự kiện (không có endpoint đọc lại), nên test đọc thẳng bảng `outbox_events` — đúng bằng chứng mà người dùng thực tế sẽ nhận trong thông báo.

**Lần viết đầu:** dùng `e.setupPasswordActionURL` và `e.setupPasswordSecret` — hai helper không tồn tại.

**Lệnh:** `Grep` trong `services/iam/internal/transport/httpapi` tìm helper có sẵn.
**Kết quả:** `password_integration_test.go` đã có `setupPasswordToken(t, userID)` đọc `action_url` từ outbox và tách token sau marker `token=`. Dùng lại helper này, chỉ thêm `passwordSetupActionURL` (đọc `action_url` nguyên vẹn) và `countPasswordSetupEvents`.

**Lần viết thứ hai:** dùng token `token-hr` giả cho thao tác cho nghỉ việc.
**Lỗi:** hồ sơ HR không tồn tại ⇒ `Dev-Login`/token không hợp lệ. Sửa: **tạo nút HR thật** (`CreateNode` + link mời + duyệt bước 1 `activate_directly`), rồi dùng token của HR đó. Cũng sửa `approve-step1` của nhân sự mới thành 2 bước (`activate_directly: false` rồi `POST /activate` của HR) vì cây đã kết thúc chế độ khởi tạo.

**Lần viết thứ ba:** gửi `{"reason": "..."}` cho `POST /api/v1/users/{id}/deactivate`.
**Lỗi:** `decodeJSON` dùng `DisallowUnknownFields()` ⇒ trường lạ bị từ chối. Sửa: gửi `nil`.

**Lệnh:** `go test ./internal/transport/httpapi/ -run "ThongBaoDatMatKhau" -count=1 -v`
**Kết quả:**
```
=== RUN   TestThongBaoDatMatKhau_LuuDongDauYen
--- PASS: TestThongBaoDatMatKhau_LuuDongDauYen (2.43s)
=== RUN   TestThongBaoDatMatKhau_KhongPhatKhiDaCoMatKhau
--- PASS: TestThongBaoDatMatKhau_KhongPhatKhiDaCoMatKhau (1.47s)
ok  github.com/apexfintech/crm/services/iam/internal/transport/httpapi  4.375s
```

### Bước 2 — Chạy toàn bộ test 4 service Go + web

**Lệnh:** `cd services/iam; go test ./... -count=1`
**Kết quả:** tất cả xanh — `cmd/server`, `domain`, `platform/config`, `platform/password`, `platform/secretbox`, `platform/totp`, `repository` (83.9s), `transport/httpapi` (120.2s).

**Lệnh:** `cd services/notify; go test ./... -count=1` → xanh (`platform/kafka`, `service`, `transport/httpapi`).
**Lệnh:** `cd services/leads; go test ./... -count=1` → xanh (`audit`, `crypto`, `transport/httpapi`).
**Lệnh:** `cd services/gateway-bff; go test ./... -count=1` → xanh (`domain`, `platform/config`, `transport/httpapi`).

**Lệnh:** `cd web; npm test`
**Kết quả:** `Test Files 5 passed (5)`, `Tests 38 passed (38)`. Có dòng cảnh báo jsdom "Not implemented: navigation" — đây là log từ `client.ts` xử lý 401, **không** phải lỗi test.

**Lệnh:** `cd web; npm run build`
**Kết quả:** `✓ 250 modules transformed`, build xanh, ra `index.crm.html` + `index.admin.html`.

### Bước 3 — Chạy script kiểm chứng `verify-password-setup-notification.ps1` (lần 1)

**Lệnh:** `powershell -ExecutionPolicy Bypass -File scripts/verify-password-setup-notification.ps1`
**Kết quả:** dừng ở BƯỚC 2 — `HTTP 401 "token Google không hợp lệ"`.

**Nguyên nhân:** `POST /api/v1/invitations/accept` gọi `h.verifier.Verify(...)` với `NewGoogleVerifier(clientID)` — kiểm chữ ký Google ID token thật. Máy dev không có Google OAuth client thật ⇒ **không kiểm chứng được** luồng đăng ký.

**Suy nghĩ kỹ thuật:** cần một đường đăng ký không cần Google, nhưng phải chạy **cùng use case thật** để không tạo "mock" trong hệ thống. `devauth.ProfileFor(email)` đã tồn tại và được dùng cho `DevLogin`. `SignupWithInvite` là use case thật (kiểm tra link mời, trạng thái cây, tạo hồ sơ chờ duyệt).

**Sửa:**
- Thêm `POST /api/v1/invitations/dev-accept` ở `services/iam/internal/transport/httpapi/devlogin.go` — handler `DevAcceptInvite`, chỉ mở khi `IAM_DEV_LOGIN_ENABLED=true`, còn lại trả 404.
- Đăng ký route ở `services/iam/internal/transport/httpapi/router.go`.
- Thêm route công khai ở `services/gateway-bff/internal/domain/routing.go`.

### Bước 4 — `gofmt` toàn bộ IAM

**Lệnh:** `cd services/iam; gofmt -l .`
**Kết quả:** in ra 11 file bị lệch định dạng (từ các phiên trước — `node_capability.go`, `config.go`, `password.go`, `handler.go`…). Lệnh kiểm chứng trong skill 12 yêu cầu `gofmt -l .` **không in ra gì**, nên phải sửa.

**Lệnh:** `gofmt -w .` → `gofmt -l .` không in ra gì. `go vet ./...` sạch. `go build ./...` thành công.

### Bước 5 — Chạy script kiểm chứng (lần 2, 3, 4)

**Lần 2:** BƯỚC 2 OK (201), nhưng BƯỚC 3 lỗi `HTTP 403 "cây đã kết thúc chế độ khởi tạo, phải qua HR"`.
**Nguyên nhân:** `approve-step1` với `activate_directly: true` chỉ dùng được trong chế độ bootstrap. Cây đã có HR ⇒ phải đi đủ 2 bước.
**Sửa script:** `approve-step1` (`activate_directly: false`) → `POST /api/v1/users/{id}/activate` bằng token HR.

**Lần 3:** BƯỚC 2 lỗi `HTTP 409 XUNG_DOT_DU_LIEU — users_google_sub_key`.
**Nguyên nhân:** `google_sub` của luồng phát triển suy ra từ email (`dev:<email>`), nên chạy lại script với cùng email là đụng ràng buộc duy nhất.
**Sửa:** sinh email có dấu thời gian — `nhanvu.thongbao.<unix>@apex.test`.

**Lần 4:** BƯỚC 1–3 OK, BƯỚC 4 lỗi "không tìm thấy thông báo đặt mật khẩu trong 40 giây".
**Điều tra:**
- `docker exec … kafka-consumer-groups.sh --describe --group apex-notify` → topic `crm.iam.password_setup_required` partition 0 có `CURRENT-OFFSET 1` ⇒ **consumer ĐÃ đọc** sự kiện.
- Truy vấn `user_notifications` → có đúng 1 dòng `PASSWORD_SETUP_REQUIRED`, tiêu đề "Hồ sơ của bạn đã được phê duyệt", `payload_json->>'action_url' = /crm/setup-password?token=8F_hPRmUYoaUwu5lhFouexjYrM3ny2xb0PEcROW50c0`.

⇒ **Thông báo ĐÃ được tạo đúng**. Lỗi nằm ở **script**: đọc sai cấu trúc phản hồi.
- Phản hồi `GET /api/v1/notifications` trả `{"items": [...], "next_cursor": ...}` — không phải `{"notifications": [...]}`.
- `action_url` nằm trong `payload` của thông báo, không ở top-level.

**Sửa script:** đọc `.items` và `$_.payload.action_url`.

**Lần 5 — ĐẠT:**
```
=== BUOC 1: cap quan ly tao link moi ===
HTTP 201: {"token":"lnzmJNMXgTcir31e", ...}
=== BUOC 2: nhan su mo link moi va dang ky bang Google ===
HTTP 201: {"message":"Da ghi nhan dang ky, ...","user":{...,"status":"PENDING_DEPT_APPROVAL"}}
=== BUOC 3: cap quan ly duyet va kich hoat ho so ===
HTTP 200: {...,"status":"PENDING_HR_APPROVAL"}
HTTP 200: {...,"employee_code":"APX-000012","status":"ACTIVE"}
=== BUOC 4: su kien dat mat khau duoc phat ===
thong bao: id=01a23303-04ea-7cb3-944e-df837b57fd20
tieu de: Hồ sơ của bạn đã được phê duyệt
link: /crm/setup-password?token=8F_hPRmUYoaUwu5lhFouexjYrM3ny2xb0PEcROW50c0
=== BUOC 5: bam nut -> trang dat mat khau -> dat mat khau ===
HTTP 200: {"message":"Đã đặt mật khẩu. Từ nay bạn có thể đăng nhập bằng email và mật khẩu, hoặc bằng Google.","success":true,...}
=== BUOC 6: dang nhap bang email + mat khau ===
HTTP 200
OK: dang nhap thanh cong voi nhanvu.thongbao.1796152163@apex.test
TAT CA BUOC KIEM CHUNG QUA
```

### Bước 6 — Chạy script `verify-password-login.ps1` (11 bước)

**Lệnh:** `powershell -ExecutionPolicy Bypass -File scripts/verify-password-login.ps1`
**Kết quả: 11/11 đạt.**
- Bước 2: System Admin đổi cả hai hạn thành 360 ngày → HTTP 200
- Bước 3: cấp quản lý trong cây chỉ đổi được hạn **nhân sự** (120), hạn quản trị giữ 360
- Bước 4: `361` → **400 `SO_NGAY_KHONG_HOP_LE`**; `0` → **400 `SO_NGAY_KHONG_HOP_LE`**
- Bước 5: xem toàn bộ danh sách nhân sự (13 hồ sơ) — có `has_password` và `google_bound`
- Bước 6: chi tiết 1 nhân sự → có `password_set_at`
- Bước 7: đổi thông tin hồ sơ → HTTP 200
- Bước 8: quản lý đặt lại mật khẩu cho nhân sự → HTTP 200
- Bước 9: đăng nhập bằng email + mật khẩu → HTTP 200, có access token
- Bước 10: mật khẩu sai → **403 `KHONG_DU_QUYEN`**
- Bước 11: đổi mật khẩu ⇒ **phiên cũ 401** (đã thu hồi)

### Bước 7 — Khởi động lại toàn hệ thống

**Lệnh:** `powershell -ExecutionPolicy Bypass -File scripts/run-native.ps1`
**Kết quả:** chạy nền; sau đó `GET /healthz` trên 8080/8081/8082/8083 đều **200**.

## 5. Kiểm chứng

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Test IAM | `go test ./... -count=1` | ✅ tất cả xanh |
| Test Notify | `go test ./... -count=1` | ✅ xanh |
| Test Leads | `go test ./... -count=1` | ✅ xanh |
| Test Gateway | `go test ./... -count=1` | ✅ xanh |
| Test web | `npm test` | ✅ 38/38 |
| Build web | `npm run build` | ✅ xanh |
| Định dạng Go | `gofmt -l .` (IAM + Gateway) | ✅ không in ra gì |
| Vet | `go vet ./...` | ✅ sạch |
| Luồng thông báo đặt mật khẩu E2E | `scripts/verify-password-setup-notification.ps1` | ✅ 6/6 bước |
| Hạn phiên + personnel E2E | `scripts/verify-password-login.ps1` | ✅ 11/11 bước |
| Health | `/healthz` × 4 | ✅ 200 |

**Chưa kiểm chứng:**
- Luồng đăng ký/đặt mật khẩu **trên trình duyệt thật** (chỉ kiểm chứng qua HTTP).
- `terraform apply` trên cụm K8s thật.
- Test end-to-end tự động trên trình duyệt (Playwright) — vẫn là mục #26 ở skill 12.

## 6. Việc còn lại và rủi ro

**Việc còn lại:**
1. Chạy `scripts/verify-e2e.ps1` để đảm bảo không hồi quy luồng cũ (chưa chạy lại trong phiên này).
2. Thêm test trình duyệt thật cho luồng "duyệt → thông báo → bấm → đặt mật khẩu → đăng nhập email/mật khẩu".

**Rủi ro:**
- Route `POST /api/v1/invitations/dev-accept` chỉ mở khi `IAM_DEV_LOGIN_ENABLED=true`. Môi trường thật **phải** đảm bảo biến này không tồn tại (giống `IAM_DEV_AUTH_ENABLED`).
- `action_url` chứa token đặt mật khẩu (secret). Token chỉ nằm trong payload sự kiện Kafka và trong thông báo của chính người nhận — **không được** ghi vào log.

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Thêm mục **2.2.5** — Hạn phiên, quản lý nhân sự, đăng nhập mật khẩu, thông báo đặt mật khẩu (phiên 31).
- Thêm route `/api/v1/invitations/dev-accept` vào bảng định tuyến Gateway (mục 2.1).
- Thêm endpoint mới vào bảng endpoint IAM (mục 2.2).
- Mục 7: thêm mục 40 (route đăng ký phát triển) và 41 (chưa có test trình duyệt cho luồng đặt mật khẩu).
- Mục 8.1: bổ sung cách dùng mật khẩu cho tài khoản mẫu.
- Mục 9: thêm dòng lịch sử phiên 31.
