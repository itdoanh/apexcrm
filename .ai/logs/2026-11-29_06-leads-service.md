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

## 5b. Yêu cầu bổ sung (14:19)

- "làm hết đi". Qua hỏi đáp, người dùng chọn: code tất cả phân hệ Phase 1 theo `yeucau.md` §11.1.
- Phạm vi Phase 1 quá lớn cho một lượt: IAM hoàn thiện (Admin 2FA, link mời, bootstrap), Lead (import Excel, Sheets, webhook), Distribution (Rust, SWRR, khóa/xuyên tầng), Pool (Rust, Redis Lua, rate limit), SLA (Rust), Notification (WebTransport, 3 tầng cấu hình), Audit (ClickHouse), Web UI (React), hạ tầng (Envoy HTTP/3, ClickHouse, MinIO).
- Trạng thái: chờ người dùng chọn mốc đầu tiên. Chưa viết code mới.

## 6. Việc còn lại và rủi ro

- Không có câu hỏi mới đang chờ người dùng. Các câu trong `docs/PENDING-QUESTIONS.md` đã được trả lời ở phiên trước.
- Relay chạy với một broker và replication 1. Chưa kiểm chứng với cụm nhiều broker.
- Chưa có tích hợp Gateway hay Frontend đọc `services/leads`. Phạm vi `yeucau.md` cho các phân hệ này cần người dùng xác nhận trước khi làm.

## 7. Milestone 1: Nhập lead và webhook (14:49)

Yêu cầu: "làm lần lượt tất cả đi". Thực hiện theo kế hoạch Milestone 1 trong yeucau.md.

Cách hiểu và quyết định:

- Cấp quản lý 1 đến 5 mới tạo nguồn webhook riêng. Nhân viên cấp 6 bị từ chối 403. Đã giữ CHECK owner_level BETWEEN 1 AND 5 trong migration 0002.
- MERGE_EXISTING chỉ gộp khi người nhập có quyền trên lead đã có (ctor.CanAccess). Dòng ngoài phạm vi bị đánh dấu SKIPPED, tránh BOLA qua import.
- Mọi lô nhập (file và webhook) khóa tư vấn theo cây bằng pg_advisory_xact_lock, nên hai lô cùng cây chạy tuần tự, không va chạm unique constraint.
- Webhook xác thực bằng token trong đường dẫn và HMAC-SHA256 của body thô (X-Apex-Signature). Sai chữ ký trả 401. Secret lưu đã mã hóa AES-256-GCM.
- Idempotency-Key trùng trong cùng nguồn trả lại báo cáo của lô cũ (
eplayed: true), không xử lý lại.
- Gitleaks chưa cài trên máy. Đã quét bằng regex thủ công, không thấy bí mật. Cần cài gitleaks rồi quét lại.

Kế hoạch:

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Migration 0002, port Tx, domain import | Xong |
| 2 | Repository import trên pgx | Xong |
| 3 | Parser CSV và Excel (internal/tabular) | Xong |
| 4 | Service: tạo nguồn, nhập file, webhook, replay | Xong |
| 5 | HTTP: POST /api/v1/leads/sources, /import, /webhooks/leads/{token} | Xong |
| 6 | Test tích hợp trên PostgreSQL 17 và Kafka thật | Xong |
| 7 | go test -race, golangci-lint, LF | Xong |

Nhật ký thực hiện:

- Sửa migrations/0002_import_webhook.sql: chuyển sang LF.
- Viết lại internal/service/ports.go, internal/service/import.go, internal/repository/import.go. Bản nháp cũ không khớp migration và domain nên không build được.
- Thêm internal/tabular/parser.go: bỏ BOM, tự chọn dấu phân cách (, ; tab), dò cột SĐT và tên (có và không dấu), đưa cột còn lại vào info, khôi phục số 0 đầu cho SĐT 9 số từ Excel.
- Thêm internal/transport/httpapi/import.go và import_integration_test.go. Đăng ký route trong 
outer.go. Ánh xạ ErrSignature sang 401 trong problem.go.

Kiểm chứng:

- go build ./..., go vet ./...: đạt.
- go test -race -count=1 ./... trên PostgreSQL 17 (cổng 55432) và Kafka (59092): đạt, gồm 11 test mới: CSV có BOM và dấu ;, XLSX giữ số 0, SKIP_EXISTING, MERGE_EXISTING tăng version, BOLA khi merge, nhân viên không tạo được nguồn, sai chữ ký trả 401, token lạ trả 404, replay idempotency không tạo lại, thiếu Idempotency-Key trả 400, lỗi từng dòng được đếm đúng, file rác trả 400.
- golangci-lint run ./...: 0 issues.
- Quét bí mật bằng regex: 0 kết quả. Gitleaks chưa chạy.

Chưa kiểm chứng:

- Bộ test không chạy được trên Windows PowerShell mặc định vì thiếu IAM_TEST_ADMIN_URL. Đã dựng URL từ infra/compose/.env trong phiên.
- Chưa test file Excel có nhiều sheet, ô công thức, hoặc file trên 20 MB.
- Chưa test SĐT cho Excel có định dạng số khoa học.

Việc còn lại:

- Chưa có endpoint đọc nguồn và lịch sử lô. Milestone 2 bắt đầu bằng services/distribution.
