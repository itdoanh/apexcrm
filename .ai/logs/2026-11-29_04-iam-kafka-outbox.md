# NHẬT KÝ PHIÊN 04: IAM KAFKA OUTBOX

- Ngày: 2026-11-29
- Trạng thái: Hoàn tất
- Phạm vi: `services/iam` (platform/kafka, platform/relay, repository, cmd/server, config), `infra/compose`

## 1. Yêu cầu của người dùng

- "đọc các phần liên quan, đang dở và làm tiếp"
- Yêu cầu nền từ các phiên trước: không mock, dữ liệu thật, cổng 55432 (PostgreSQL 17), 59092 (Kafka), 56379 (Valkey). Tiếng Việt có dấu. Argon2id thay cho bcrypt.

## 2. Cách hiểu và quyết định

- `EnsureTopics` là hàm trả lỗi "chưa hiện thực" từ phiên trước. Đã thay bằng `kadm.Client.CreateTopics`. Topic đã tồn tại (`kerr.TopicAlreadyExists`) không coi là lỗi.
- Broker tắt tự tạo topic nên khởi động phải tạo sẵn 3 topic IAM với 3 phân vùng, replication 1 (môi trường dev chỉ có một broker).
- `IAM_KAFKA_BROKERS` là biến bắt buộc, cùng cấp với `IAM_JWT_SECRET`. Không có giá trị mặc định để tránh chạy âm thầm mà không phát sự kiện.
- Relay chạy trong `ProcessBatch` với một transaction: `SELECT ... FOR UPDATE SKIP LOCKED`, gửi Kafka đồng bộ, rồi cập nhật `published_at` hoặc `attempts`/`last_error`. Lỗi gửi từng bản ghi không làm hỏng cả lô. Bản ghi lỗi được thử lại ở lô sau.
- Readiness `/readyz` kiểm tra cả PostgreSQL và Kafka.
- Gói `kadm` và `kerr` đã có sẵn trong module `franz-go`, không cần thêm dependency mới.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Hiện thực `EnsureTopics` bằng `kadm` | Xong |
| 2 | `InsertOutbox` trên `txStore`, `ProcessBatch` trên `Store` | Xong |
| 3 | Thêm `IAM_KAFKA_BROKERS`, nối publisher và relay vào `main.go` | Xong |
| 4 | Test tích hợp outbox với Postgres và Kafka thật | Xong |
| 5 | gofmt, vet, go test trên hạ tầng thật | Xong |
| 6 | golangci-lint, go test -race, gitleaks | Xong (xem mục 5) |
| 7 | Commit và đồng bộ remote | Xong |
| 8 | Cài MinGW để chạy -race | Xong |

## 4. Nhật ký thực hiện

- Sửa `services/iam/internal/platform/kafka/publisher.go`: hiện thực `EnsureTopics`.
- Sửa `services/iam/internal/repository/store.go`: thêm `InsertOutbox` và `ProcessBatch`.
- Sửa `services/iam/internal/platform/config/config.go`: thêm `KafkaBrokers`.
- Sửa `services/iam/cmd/server/main.go`: khởi tạo publisher, tạo topic, chạy relay goroutine, `/readyz` kiểm tra Kafka.
- Sửa `services/iam/internal/service/events.go`: thêm `EventTopics()`.
- Sửa `services/iam/cmd/server/main_test.go`: đổi sang chữ ký `readyHandler(pool, kpub)`, test readiness với Kafka thật.
- Tạo `services/iam/internal/repository/outbox_integration_test.go`: 2 test tích hợp.
- gofmt đã sửa định dạng 3 file. Không còn file lệch định dạng.

## 5. Kiểm chứng

Các lệnh đã chạy trong `services/iam`, với `IAM_TEST_ADMIN_URL` trỏ tới PostgreSQL 17 cổng 55432 và `IAM_TEST_KAFKA_BROKERS=127.0.0.1:59092`:

- `gofmt -l .`: không còn file lệch.
- `go vet ./...`: đạt.
- `go test -count=1 ./...`: đạt toàn bộ, gồm `cmd/server`, `domain`, `repository` (có `TestOutbox_GhiVaGuiLenKafkaThat` và `TestOutbox_LoiGuiGhiNhanVaThuLaiSau`), `transport/httpapi`.
- `TestOutbox_GhiVaGuiLenKafkaThat` ghi outbox, relay gửi lên Kafka thật, rồi đọc lại bản ghi từ broker để kiểm tra topic, khóa phân vùng và nội dung.

Bổ sung sau khi cài công cụ:

- Cài MinGW-w64 (`BrechtSanders.WinLibs.POSIX.UCRT`, gcc 16.2.0) qua winget, đã thêm vào PATH người dùng. `CGO_ENABLED=1`.
- `go test -race -count=1 ./...` trên PostgreSQL 17 (55432) và Kafka (59092): đạt toàn bộ, không có race.
- `golangci-lint` v2.15.0 (build bằng go1.27.4): `0 issues`.
- `gitleaks` trên cây làm việc: 2 finding, đều trong `infra/compose/.env`. File này bị `.gitignore` chặn, không có trong bất kỳ commit nào và không có trên `apexfintech`. Đây là file cấu hình cục bộ có mật khẩu, không phải lỗi rò rỉ.
- `gitleaks` trên lịch sử git (17 commit, `--all`): không có leak.

## 6. Việc còn lại và rủi ro

- Relay chạy với một broker và replication 1. Chưa kiểm chứng với cụm nhiều broker.
- `ProcessBatch` giữ transaction trong lúc gửi Kafka. Nếu Kafka chậm, transaction giữ khóa dòng lâu hơn. Cần theo dõi khi tải cao.
- Chưa có kiểm thử nào cho việc relay gửi lại sau khi Kafka khôi phục từ lỗi toàn lô.
