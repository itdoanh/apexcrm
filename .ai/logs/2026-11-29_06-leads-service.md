# NHẬT KÝ PHIÊN 06: LEADS SERVICE

- Ngày: 2026-11-29
- Trạng thái: Hoàn tất
- Phạm vi: `services/leads` (domain, repository, service, transport/httpapi, platform, cmd/server, migrations, test tích hợp)

## 1. Yêu cầu của người dùng

- "tiếp tục làm, đọc các phần liên quan và làm tiếp k cần dừng hãy làm tất cả đi. những gì thiếu thông tin thì hãy hỏi lại tôi cho rõ"
- Yêu cầu nền: không mock, dữ liệu thật, cổng 55432 (PostgreSQL 17), 59092 (Kafka), tiếng Việt có dấu, Argon2id thay cho bcrypt, MinGW để chạy `-race`.

## 2. Cách hiểu và quyết định

- Đối chiếu với `yeucau.md`, `docs/01-business-analysis.md`, `docs/04-pool-engine-security.md`.
- Phân quyền BOLA: nhân viên chỉ thấy lead do mình sở hữu. Quản lý thấy lead trong nhánh `owner_org_path <@ actor.OrgPath`. Ngoài phạm vi trả 404 `KHONG_TIM_THAY` để tránh dò ID. HR trả 403 `KHONG_DU_QUYEN`.
- Số điện thoại: mã hóa AES-256-GCM, lưu kèm chỉ mục HMAC-SHA256 để chống trùng theo cây. Chỉ chủ lead nhận số thật ở endpoint đơn. Danh sách, outbox và log không chứa số thật.
- Token: JWT HS256 khớp claim của IAM, kiểm tra issuer, audience, hạn, iat.
- Sửa test BOLA: thay việc dò tên case bằng trường `path` riêng trong bảng test. Cách cũ dễ vỡ khi đổi tên case.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Domain, repository, service, transport, crypto | Xong |
| 2 | Test tích hợp PostgreSQL và Kafka thật | Xong |
| 3 | Sửa import và test BOLA trong `handler_integration_test.go` | Xong |
| 4 | gofmt, vet, go test -race trên hạ tầng thật | Xong |
| 5 | govulncheck | Xong |
| 6 | Ghi nhật ký | Xong |

## 4. Nhật ký thực hiện

- Sửa `services/leads/internal/transport/httpapi/handler_integration_test.go`: đưa `os` vào nhóm import chuẩn. Thêm trường `path` vào bảng `TestBOLAMatrix`.
- Chạy `gofmt -w` trên `token_test.go` và `handler_integration_test.go` (lỗi định dạng do CRLF/LF và căn lề).

## 5. Kiểm chứng

Các lệnh đã chạy trong `services/leads`, với `LEADS_TEST_ADMIN_URL=$IAM_TEST_ADMIN_URL` (PostgreSQL 17, cổng 55432) và `LEADS_TEST_KAFKA_BROKERS=127.0.0.1:59092`:

- `go vet ./...`: đạt, exit 0.
- `go test -race -count=1 ./...`: đạt. `crypto` ok, `transport/httpapi` ok.
- `go test -race -v -count=1 ./internal/transport/httpapi/`: toàn bộ test PASS, không có SKIP. Gồm `TestCreateLeadReturnsPhoneOnlyToOwner`, `TestGetLeadHidesPhoneFromNonOwner`, `TestListNeverContainsRawPhone`, `TestPhoneStoredOnlyEncrypted`, `TestBOLAMatrix` (9 case), `TestBOLAAppliesToPatch`, `TestDuplicatePhoneInTree`, `TestCreateRejectsBadInput`, `TestKeysetPaginationWalksAllLeads`, `TestInvalidCursorIsRejected`, `TestOptimisticLockConflict`, `TestUpdateWritesOutboxAndActivity`, `TestOutboxDeliveredToKafka`, `TestParseActorAcceptsIAMToken`, `TestParseActorRejectsInvalidTokens`, `TestNewTokenVerifierRequiresStrongSecret`.
- `gofmt -l .`: không còn file lệch.
- `govulncheck ./...`: No vulnerabilities found.

Bổ sung khi commit:

- `golangci-lint run ./...` trong `services/leads`: `0 issues` sau khi sửa lỗi `errcheck` ở `handler_integration_test.go` (đóng `resp.Body` có kiểm tra lỗi).
- `gitleaks git --staged`: lần đầu báo 1 finding là khóa giả `testSecret` trong `token_test.go`. Đã thêm chú thích `gitleaks:allow` cho đúng dòng đó. Lần quét sau: `no leaks found`.
- Chuyển 28 file staged từ CRLF sang LF theo skill `09`. Không còn file CRLF, không có BOM.
- `go test -race -count=1 ./...` trong `services/leads`: đạt. Shell mới chưa có gcc nên phải thêm thư mục `mingw64\bin` của WinLibs vào PATH phiên làm việc, `CGO_ENABLED=1`.
- Commit `55b3bf6` trên `main` (danh tính `itdoanh`), gồm `services/leads`, `services/iam` (claim cây tổ chức trong token) và nhật ký.
- Đẩy `main` lên remote `itdoanh`: `4329f3b..55b3bf6`.
- `python scripts/sync_remotes.py`: tạo commit `public` `19fea7f0e9` (danh tính `apexfintech`), đẩy lên remote `apexfintech` (nhánh `main`). Lần đồng bộ này loại `.ai/`, `.cursor/`, `AGENTS.md`, `docs/PENDING-QUESTIONS.md`.

Chưa kiểm chứng:

- Chưa kiểm thử relay gửi lại sau khi Kafka khôi phục từ lỗi toàn lô.

## 6. Việc còn lại và rủi ro

- Không có câu hỏi mới đang chờ người dùng. Các câu trong `docs/PENDING-QUESTIONS.md` đã được trả lời ở phiên trước.
- Relay chạy với một broker và replication 1. Chưa kiểm chứng với cụm nhiều broker.
- Chưa có tích hợp Gateway hay Frontend đọc `services/leads`. Phạm vi `yeucau.md` cho các phân hệ này cần người dùng xác nhận trước khi làm.
