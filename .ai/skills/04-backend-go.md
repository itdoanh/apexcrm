# SKILL 04: BACKEND GO

Áp dụng cho: Gateway BFF, IAM, Lead, HR-Ops, Notification Hub, Audit Outbox Relay.
Đọc cùng: `03-kien-truc-he-thong.md`, `07-kiem-thu.md`, `08-soat-loi-va-bao-mat.md`, `09-ngon-ngu-va-ma-hoa-tieng-viet.md`.

## Phiên bản và công cụ

- Go 1.24 trở lên (máy hiện có Go 1.26.3). Đặt `go` trong `go.mod` đúng phiên bản đã kiểm chứng.
- Định dạng: `gofmt` và `goimports` (bắt buộc).
- Lint: `golangci-lint` với các linter `errcheck`, `govet`, `staticcheck`, `gosec`, `errorlint`, `contextcheck`, `sqlclosecheck`, `bodyclose`, `noctx`, `gocritic`.
- Kiểm tra race: `go test -race`.
- Truy vấn DB: `sqlc` (sinh code từ SQL thật, không viết ORM ẩn). Migration bằng `goose` hoặc `golang-migrate`, chọn một và ghi vào nhật ký.

## Cấu trúc thư mục một service

```
services/iam/
├── cmd/server/main.go        # chỉ khởi tạo và nối dependency
├── internal/
│   ├── domain/               # thực thể, quy tắc nghiệp vụ, không import hạ tầng
│   ├── service/              # use case
│   ├── repository/           # truy cập DB, dùng sqlc
│   ├── transport/grpc/       # handler gRPC
│   └── platform/             # config, logging, tracing, kafka
├── migrations/
├── queries/                  # SQL cho sqlc
└── go.mod
```

Chỉ đưa vào `internal/` những gì không dùng ngoài service. Không tạo thư mục `pkg/` nếu không có lý do.

## Quy tắc viết code

1. **Không có hàm giả.** Hàm trả về `nil, nil` hoặc dữ liệu cố định để "cho qua" bị cấm. Chưa làm được thì trả lỗi `ErrNotImplemented` và báo rõ trong nhật ký, không giả vờ thành công.
2. **Context.** Mọi hàm I/O nhận `ctx context.Context` làm tham số đầu tiên. Đặt timeout cho mọi lời gọi ra ngoài.
3. **Lỗi.**
   - Không bỏ qua lỗi (`_ = f()` bị cấm trừ khi có chú thích lý do).
   - Bọc lỗi bằng `fmt.Errorf("tạo người dùng: %w", err)` để giữ chuỗi.
   - Dùng `errors.Is` và `errors.As`, không so sánh chuỗi.
   - Lỗi trả ra client dùng mã có cấu trúc, thông báo tiếng Việt có dấu. Lỗi nội bộ (SQL, stack) không lộ ra ngoài.
4. **Panic.** Không dùng `panic` trong đường xử lý request. Dùng recovery middleware để chuyển panic thành lỗi 500 và ghi log.
5. **Goroutine.** Mọi goroutine có điểm thoát rõ ràng và có `context`. Dùng `errgroup` cho nhóm việc con. Không để goroutine rò rỉ.
6. **Concurrency.** Dữ liệu dùng chung phải có mutex hoặc channel. Chạy `go test -race` trước khi báo xong.
7. **Transaction.** Ghi nghiệp vụ và ghi outbox audit trong cùng một transaction. Dùng hàm bọc `WithTx`, không quản lý `Begin/Commit` rải rác.
8. **Số tiền.** Dùng kiểu decimal, không dùng `float64`.
9. **Thời gian.** Lưu `time.Time` ở UTC. Không dùng `time.Now()` trực tiếp trong domain. Inject `Clock` để kiểm thử.
10. **Cấu hình.** Đọc từ biến môi trường, kiểm tra đầy đủ khi khởi động. Thiếu biến bắt buộc thì thoát ngay với thông báo tiếng Việt.
11. **Mật khẩu.** Băm bằng argon2id (`golang.org/x/crypto/argon2`). Không dùng bcrypt.
11. **Log.** Dùng `log/slog` dạng JSON. Mỗi log có `request_id`, `service`. Không log PII, token.
12. **Health.** Mọi service có `/healthz` (còn sống) và `/readyz` (đã kết nối DB, Kafka, Valkey).
13. **Chú thích.** Chỉ chú thích phần có lý do không hiển nhiên. Tiếng Anh hoặc tiếng Việt đều được. Không ghi lại những gì code đã nói rõ.

## Gọi gRPC và Kafka

- Client gRPC có deadline và retry có giới hạn, chỉ retry với lỗi tạm thời (`Unavailable`, `DeadlineExceeded`) và chỉ với thao tác idempotent.
- Producer Kafka dùng idempotent producer và `acks=all`. Consumer xử lý idempotent theo `event_id`.
- Outbox relay: poll mỗi 5 giây theo `yeucau`/`docs/06`, đánh dấu `published_at` sau khi Kafka xác nhận.

## Kiểm tra trước khi báo xong

```
gofmt -l .            # phải rỗng
go vet ./...
golangci-lint run
go test -race ./...
```

Chi tiết kiểm thử xem `07`.
