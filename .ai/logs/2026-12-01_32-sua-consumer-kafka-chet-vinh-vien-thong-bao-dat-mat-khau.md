# NHẬT KÝ PHIÊN 32: SỬA CONSUMER KAFKA CHẾT VĨNH VIỄN — THÔNG BÁO ĐẶT MẬT KHẨU KHÔNG TỚI

- Ngày: 2026-12-01 (tiếp nối phiên 31)
- Trạng thái: Hoàn tất
- Phạm vi: Notify (consumer Kafka), scripts kiểm chứng

## 1. Yêu cầu của người dùng

> "tiếp bạn đang làm: sửa ở admin có phần cài cho tất cả các tài khoản nhân viên (bao gồm giám đốc và ở phần riêng là admin) lưu trạng thái đăng nhập trong bao nhiêu ngày (Tối đa 360 ngày). Admin có thể xem mọi thông tin về mọi nhân sự và có thể đổi thông tin, mật khẩu của mọi tài khoản nhân sự. Ở phần đăng nhập ngoài admin cũng phải hiện cả nhập email hoặc mật khẩu khi đăng nhập. Đăng ký vẫn chỉ hiện đăng ký bằng google và sau khi đăng ký được phê duyệt thành công thì tự động có thông báo đặt mật khẩu mới bấm vào ra trang đặt mật khẩu để lần sau có thể lựa chọn đăng nhập bằng google hoặc tài khoản."

Yêu cầu tiếp nối phiên 31 — không có yêu cầu mới. Phiên này **kiểm chứng lại toàn bộ** và phát hiện một lỗi nghiêm trọng chặn đúng yêu cầu số 4 (thông báo đặt mật khẩu tự động).

## 2. Lỗi phát hiện: consumer Kafka chết vĩnh viễn

**Triệu chứng:** script `verify-password-setup-notification.ps1` dừng ở bước 4 ("sự kiện đặt mật khẩu được phát") với thông báo `khong tim thay thong bao dat mat khau trong 40 giay`.

**Điều tra:**

1. Bảng `outbox_events` của IAM: sự kiện `crm.iam.password_setup_required` **đã được ghi** và `published_at` đã điền ⇒ IAM relay đã publish lên Kafka thành công.
2. Log Notify: `consumer thông báo dừng lỗi` với `error: đọc sự kiện Kafka: unable to join group session: read tcp ...: i/o timeout` — lúc **02:12:19**, tức là **trước** thời điểm sự kiện phát ra (02:13:51).
3. Bảng `user_notifications` của Notify: có 2 thông báo `PASSWORD_SETUP_REQUIRED` (lúc 02:07 và 02:09) nhưng **không có** thông báo cho sự kiện lúc 02:13.

⇒ Kết luận: consumer đã chết trước khi sự kiện phát ra. Sự kiện nằm im trong topic Kafka, không ai đọc, không có thông báo nào được tạo, **và không có lỗi nào hiện ra ngoài giao diện người dùng**.

**Nguyên nhân gốc:** `kgo.ErrGroupSession` bọc lỗi socket timeout bên trong. Hàm `laiLoiTamThoi` chỉ kiểm tra `kerr.IsRetriable` (mã lỗi protocol Kafka) — mà timeout socket **không** nằm trong danh sách đó. Nên `Run` trả về lỗi, `main.go` chỉ ghi log rồi kết thúc goroutine ⇒ consumer chết vĩnh viễn, không tự phục hồi.

## 3. Cách hiểu và quyết định

| # | Quyết định | Lý do | Phương án bị loại |
|---|---|---|---|
| 1 | Thêm `kgo.ErrGroupSession` vào `laiLoiTamThoi` | Đây là lỗi "không vào được nhóm consumer" — mọi nguyên nhân đều tạm thời (broker bận, kết nối đứt, thành viên bị đuổi) | Không sửa: consumer chết lần nữa ở lần broker chậm kế tiếp |
| 2 | Thêm `os.ErrDeadlineExceeded` và `net.Error.Timeout()` | Timeout mạng là tình trạng tạm thời điển hình khi broker đang đọc lại nhiều shard `__consumer_offsets` cùng lúc (đã thấy trong log Kafka: 21 giây để load 7 shard) | Chỉ dựa vào `kerr.IsRetriable`: bỏ sót toàn bộ lỗi socket |
| 3 | Bọc consumer trong vòng lặp giám sát ở `main.go` | Lỗi **không lường trước được** (broker đổi cấu hình, client hỏng) vẫn có thể xảy ra. Vòng lặp dựng lại client mới sau 3 giây | Chỉ dựa vào phân loại lỗi: một lỗi lạ ⇒ im lặng vĩnh viễn |
| 4 | Dùng `errors.As` thay vì kiểm tra kiểu trực tiếp | `ErrGroupSession` bọc lỗi gốc, phải bóc lớp | Kiểm tra `*kgo.ErrGroupSession` trực tiếp: bỏ sót lỗi timeout bọc bên trong |

## 4. Nhật ký thực hiện

### Bước 1 — `services/notify/internal/platform/kafka/consumer.go`

Sửa hàm `laiLoiTamThoi`: thêm nhận diện `kgo.ErrGroupSession`, `os.ErrDeadlineExceeded` và `net.Error` có `Timeout() == true`.

### Bước 2 — `services/notify/cmd/server/main.go`

Thay khối `consumer.Run(ctx)` một lần bằng vòng lặp giám sát: tạo client → ping → chạy → nếu chết thì đóng, chờ 3 giây, dựng lại. Thêm helper `sleepCtx` cục bộ.

### Bước 3 — `services/notify/internal/platform/kafka/consumer_test.go`

Thêm test hồi quy `TestKhôngVàoĐượcNhómConsumerĐượcCoiLàTạmThời` với hai trường hợp:
- `&kgo.ErrGroupSession{Err: os.ErrDeadlineExceeded}` — đúng lỗi đã xảy ra thật.
- `&loiTimeoutMang{}` — lỗi có kiểu `net.Error` (mô phỏng `i/o timeout`).

### Bước 4 — Sửa hai script kiểm chứng bị hỏng theo nguyên nhân khác

Hai script `verify-admin-login.ps1` và `verify-admin-gateway.ps1` giả định tài khoản System Admin **chưa** bật 2FA, nên lấy `totp_secret` từ bước một. Khi 2FA đã xác nhận, server **không** trả lại bí mật (đúng nguyên tắc bảo mật) ⇒ script vỡ.

Sửa: khi không có `totp_secret`, lấy mã TOTP hiện tại từ lệnh seed `admin-totp-code` (chỉ đọc, không đổi bí mật, không thu hồi phiên). Thêm đoạn nạp biến môi trường từ `infra/compose/.env` cho lệnh seed.

Sửa thêm: `verify-admin-gateway.ps1` mặc định trỏ `http://127.0.0.1:8090` (cổng không tồn tại) → đổi thành `8080` cho khớp Gateway thật.

## 5. Kiểm chứng

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Test Notify | `go test ./... -count=1` | ✅ tất cả xanh |
| Test IAM | `go test ./... -count=1` | ✅ tất cả xanh (8 package) |
| Test Leads | `go test ./... -count=1` | ✅ xanh |
| Test Gateway | `go test ./... -count=1` | ✅ xanh |
| Test web | `npm test` | ✅ 38/38 |
| Định dạng Go | `gofmt -l .` | ✅ không in ra gì |
| Vet | `go vet ./...` (notify) | ✅ sạch |
| **Thông báo đặt mật khẩu E2E** | `scripts/verify-password-setup-notification.ps1` | ✅ **6/6 bước** (trước đây vướng bước 4) |
| **Hạn phiên + personnel E2E** | `scripts/verify-password-login.ps1` | ✅ **11/11 bước** |
| **Đăng nhập System Admin 2FA** | `scripts/verify-admin-login.ps1` | ✅ **4/4 bước** (trước đây vỡ ở bước 1) |
| **Phân tách danh tính qua Gateway** | `scripts/verify-admin-gateway.ps1` | ✅ **6/6 bước** (trước đây vỡ ở bước 1) |
| **E2E tổng thể** | `scripts/verify-e2e.ps1` | ✅ xanh (route, refresh, logout, WebSocket) |
| Health | `/healthz` × 4 + web | ✅ 200 |

## 6. Việc còn lại và rủi ro

**Việc còn lại:**
1. Kiểm chứng luồng "duyệt → thông báo → bấm → đặt mật khẩu → đăng nhập email/mật khẩu" trên **trình duyệt thật** (hiện mới kiểm chứng qua HTTP).
2. Test end-to-end tự động trên trình duyệt (Playwright) — mục #26 ở skill 12.

**Rủi ro:**
- Vòng lặp giám sát sẽ log `consumer thông báo dừng lỗi, sẽ khởi động lại` mỗi khi consumer chết. Đây là hành vi **đúng** (không còn im lặng), nhưng nếu broker hỏng lâu thì log sẽ dày lên. Cần theo dõi nếu xảy ra.
- `action_url` chứa token đặt mật khẩu (secret) — token chỉ nằm trong payload sự kiện Kafka và trong thông báo của chính người nhận, **không được** ghi vào log.

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Mục 2.2.5: bổ sung mô tả cơ chế tự phục hồi của consumer Kafka.
- Mục 9: thêm dòng lịch sử phiên 32.
