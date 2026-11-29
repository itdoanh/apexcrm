# SKILL 07: KIỂM THỬ

## Nguyên tắc

1. **Kiểm thử phải chứng minh tính năng thật.** Test chỉ kiểm tra hàm trả đúng giá trị cố định là không đủ. Test phải chạy với database, Kafka, Valkey thật (container trong Docker Compose), trừ khi là unit test thuần logic.
2. **Không mock hành vi nghiệp vụ.** Được phép mock đồng hồ, mạng ra ngoài không thuộc hệ thống. Không mock repository khi đang test chính repository đó. Không mock chính sách phân quyền khi đang test phân quyền.
3. **Không tắt, không xóa test để qua CI.** Test thất bại là dấu hiệu lỗi, phải sửa code hoặc sửa test có lý do rõ trong nhật ký.
4. **Test trước, code sau khi có thể.** Với logic phức tạp (SWRR, claim đồng thời, state machine), viết test trước để định nghĩa hành vi.
5. **Mỗi lỗi đã sửa có test hồi quy.**

## Các tầng kiểm thử

| Tầng | Công cụ | Chạy bằng gì | Phạm vi |
|---|---|---|---|
| Unit | `go test`, `cargo test`, Vitest | Không cần hạ tầng | Logic thuần: SWRR, chuẩn hóa E.164, state machine, tính hoa hồng |
| Integration | `go test` với `testcontainers-go` hoặc Compose, `cargo test` với `sqlx` | PostgreSQL 17, Valkey 8 thật | Repository, transaction, outbox, rate limit Lua |
| Contract | `buf breaking`, `buf lint` | Protobuf | Không phá vỡ hợp đồng gRPC đã có |
| E2E | Playwright | Stack đầy đủ trong Compose | Luồng người dùng thật: đăng nhập, claim lead, nhận thông báo |
| Đồng thời | Go race detector, test 500 goroutine hoặc task | PostgreSQL thật | Atomic claim: 0 va chạm |
| Hiệu năng | `criterion`, `k6` hoặc `vegeta` | Stack thật, dữ liệu sinh đủ lớn | Các chỉ tiêu trong `docs/06` |
| Bảo mật | `gosec`, `cargo audit`, `npm audit`, `gitleaks` | Tĩnh | Xem `08` |

## Chỉ tiêu cần kiểm chứng bằng đo

Lấy từ `docs/06`. Mỗi chỉ tiêu phải có một test hoặc benchmark tương ứng trước khi nhận là đạt:

- Phân bổ một lead dưới 0.5 ms (benchmark, không phải integration).
- Claim lead P99 dưới 60 ms và 500 claim đồng thời cho 0 va chạm.
- Keyset pagination danh sách kho P95 dưới 30 ms.
- SLA: 100.000 hẹn giờ dưới 100 MB RAM.
- Import Excel 50.000 lead dưới 2 phút.

Khi chưa đo được, ghi là "chưa kiểm chứng" trong nhật ký. Không ghi "đạt".

## Cách viết test tốt

- Tên test mô tả hành vi bằng tiếng Việt hoặc tiếng Anh: `TestClaimLead_KhongTrungLapKhiDongThoi`, `claim_lead_rejects_when_cooldown_active`.
- Một test kiểm một hành vi. Có setup, hành động, kiểm chứng rõ.
- Dữ liệu test dùng số điện thoại giả định dạng hợp lệ nhưng không phải số thật, ví dụ `+8490000xxxx`.
- Test không phụ thuộc thứ tự, không dùng thời gian thực (inject clock).
- Test có thể chạy song song, dùng database riêng hoặc schema riêng.

## Quy trình chạy

1. Chạy unit test nhanh trước.
2. Khởi động hạ tầng test: `docker compose -f infra/compose/docker-compose.yml --profile test up -d` (chi tiết xem `11`).
3. Chạy integration.
4. Chạy E2E khi có giao diện.
5. Ghi kết quả thật vào nhật ký mục "Kiểm chứng".

## Tiêu chí hoàn thành

Một việc chỉ được báo hoàn thành khi:
- Mọi test liên quan đều xanh, và đã chạy thật (có output).
- Lint và type check sạch.
- Có ít nhất một kiểm chứng end-to-end cho tính năng người dùng nhìn thấy.
- Nhật ký ghi rõ những gì đã kiểm chứng và những gì chưa.
