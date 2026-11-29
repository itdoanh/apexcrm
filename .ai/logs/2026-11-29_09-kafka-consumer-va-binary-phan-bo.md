# NHẬT KÝ PHIÊN 09: CONSUMER KAFKA VÀ BINARY PHÂN BỔ LEAD (MILESTONE 2 - BƯỚC 4)

- Ngày: 2026-11-29
- Trạng thái: Hoàn tất bước 4 (Kafka consumer + binary) và bước 5 (đồng bộ remote).
- Phạm vi: `crates/apex-routing-rs` (consumer, binary, phân bổ), test Kafka, `crates/.cargo/audit.toml`.

## 1. Yêu cầu của người dùng

- "đọc các file liên quan, phần trước đang làm dở và làm tiếp" (19:16, 29/11/2026).
- Tiếp tục bước 4 của nhật ký 08: Kafka consumer `crm.leads.lead_created` gọi `phan_bo_lead`, và binary chạy worker.

## 2. Cách hiểu và quyết định

### 2.1 Client Kafka: `samsa` (thuần Rust)
- Chọn `samsa` 0.1.8 vì CI Windows MSVC không có `librdkafka`. Client này không cần OpenSSL.
- Consumer dùng `ConsumerGroupBuilder::<TcpConnection>` + `TopicPartitionsBuilder`, đọc theo nhóm consumer.
- Topic vòng đời là `crm.leads.lifecycle` (3 phân vùng), khớp với `TopicLifecycle` của service Lead.

### 2.2 Chọn nguồn của sự kiện
- Sự kiện `crm.leads.lead_created` có mang `source_id` (đã thêm vào `events.go` của service Lead).
- `phan_bo_lead` nhận `source_id: Option<i64>`, ưu tiên giá trị của sự kiện. Nếu sự kiện không mang
  (sự kiện cũ, lead tạo tay), dùng `leads.source_id` trong DB Lead làm dự phòng.
- Không suy ra nguồn từ `source_code`, vì `source_code` là kênh nhập (WEBHOOK, FILE_IMPORT)
  còn chính sách phân bổ tham chiếu `lead_sources.id`.

### 2.3 Idempotent và xung đột phiên bản
Kiểm tra lại pipeline phát hiện hai vấn đề thật, đã sửa:

1. **Sự kiện giao lại (Kafka at-least-once)**: gọi lại `phan_bo_lead` trên lead đã phân bổ sẽ
   ghi đè chủ sở hữu và ghi thêm nhật ký. Đã thêm kiểm tra `da_phan_bo` (tồn tại nhật ký
   `PHAN_BO_TU_DONG`): tra `KetQuaPhanBo::DaPhanBo`, không ghi gì.
2. **Xung đột phiên bản**: tiến trình khác sửa lead giữa lúc đọc và lúc ghi thì `UPDATE` không khớp
   `version`, hiện tại ném lỗi và bỏ qua sự kiện, nên lead có thể không bao giờ được phân bổ.
   Đã thêm vòng thử lại tối đa 3 lần: đọc lại lead, ghi lại với phiên bản mới.

Quyết định quan trọng: **vòng thử lại chỉ ở tầng ghi, không chạy lại bước chọn đích.**
Nếu chạy lại `route()` thì con trỏ SWRR bị dẩy, làm lệch phân bổ giữa các lead.
Tiêu chí ghi đè an toàn: khi đọc lại lead, nếu chủ sở hữu đã đổi (nhân viên tự claim, hoặc
tiến trình khác đã giao), trả `Error::ChuSoHuuDaDoi` và không ghi đè.

### 2.4 Không ghi đè lời của người khác
- Khi không tìm thấy quản lý hợp lệ ở nút đích: lead giữ nguyên chủ sở hữu, ghi nhật ký `THIEU_QUAN_LY`.
- Khi chủ sở hữu đã đổi: trả `ChuSoHuuDaDoi`. Hai trường hợp đều không ghi đè kết quả của người khác.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Đọc lại file liên quan, nhật ký 07/08 | Xong |
| 2 | `consumer.rs`: giải mã sự kiện, chạy consumer nhóm | Xong |
| 3 | `bin/distribution.rs`: binary `apex-distribution` | Xong |
| 4 | Test tích hợp Kafka (`tests/kafka_consumer.rs`) | Xong |
| 5 | Idempotent + thử lại xung đột phiên bản | Xong |
| 6 | Kiểm chứng: fmt, clippy, cargo test, go test, gitleaks | Xong |
| 7 | Ghi nhật ký, commit, đồng bộ remote | Xong |

## 4. Nhật ký thực hiện

- Đọc `AGENTS.md`, `.ai/README.md`, `yeucau.md`, `docs/00` và `docs/PENDING-QUESTIONS.md`.
- Sửa `crates/Cargo.toml`: thêm `tracing-subscriber` vào `[workspace.dependencies]`.
  - Lỗi đầu: đặt `tracing-subscriber.workspace = true` trong workspace.toml, sai vòng tròn.
    Cargo báo "dependency specified without providing a local path, Git repository, version".
- `crates/apex-routing-rs/Cargo.toml`: thêm `tracing`, `tracing-subscriber`, và khai báo
  `[[bin]] apex-distribution`.
- `src/consumer.rs`: giải mã phong bì sự kiện, tách `CauHinh`, `xu_ly_su_kien`, `chay`, `xu_ly_tin`.
  - `samsa::Error` không implement `std::error::Error`, nên không dùng `#[from]` của `thiserror`;
    viết `From<samsa::prelude::Error>` bằng tay.
  - `BrokerAddress.port` kiểu `u16`, không phải `i32`.
- `src/bin/distribution.rs`: đọc biến môi trường, kết nối 2 pool PG + Valkey, chạy consumer.
- `src/phan_bo.rs`: thêm `source_id` vào `doc_lead`, đổi chữ ký `phan_bo_lead`,
  thêm `da_phan_bo`, tách `giao_lead` (vòng thử lại) và `giao_lead_mot_lan` (một transaction).
- `src/lib.rs`: thêm `ChuSoHuuDaDoi` vào `Error`.
- `tests/integration.rs`: đổi test `phan_bo_tu_choi_ghi_de_khi_lead_doi_phien_ban` thành
  `phan_bo_thu_lai_khi_lead_doi_phien_ban_nhung_chu_so_huu_giu_nguyen` (kỳ vọng ghi thành công),
  thêm `phan_bo_tu_choi_ghi_de_khi_nguoi_khac_da_doi_chu_so_huu` và
  `phan_bo_lai_tren_lead_da_phan_bo_khong_ghi_de`.
- `tests/kafka_consumer.rs`: thêm `su_kien_giao_lai_khong_ghi_de_lead`.
- `crates/.cargo/audit.toml`: ignore `RUSTSEC-2026-0344` (ruzstd 0.8.3).
  - Lý do: `samsa` 0.1.8 pin `ruzstd = "^0.8.1"`, bản mới nhất chưa nâng lên 0.9.1.
    `cargo update -p ruzstd --precise 0.9.1` thất bại ("candidate versions found which didn't match: 0.9.1").
  - Rủi ro thực tế: ruzstd chỉ dùng khi broker gửi bản ghi nén zstd. Hệ thống dùng PLAINTEXT,
    không bật nén zstd trên topic. Đã ghi rõ trong file và nhắc khi samsa nâng ruzstd.
- `services/leads/internal/domain/lead.go`: `gofmt` lại do thêm trường `SourceID`.

## 5. Kiểm chứng

Đã chạy thật trên PostgreSQL 17 (127.0.0.1:55432), Valkey 8 (127.0.0.1:56379), Kafka 3.9 (127.0.0.1:59092).

| Lệnh | Kết quả |
|---|---|
| `cargo fmt --all -- --check` | exit 0 |
| `cargo clippy --workspace --all-targets -- -D warnings` | exit 0, không cảnh báo |
| `cargo test --workspace` | apex-domain-rs 13/13, apex-routing-rs 13/13 unit, 12/12 integration, 3/3 Kafka |
| `cargo audit` | 0 lỗi (1 cảnh báo unmaintained `rustls-pemfile`) |
| `go test ./...` (services/leads) | crypto ok, httpapi ok |
| `go test ./...` (services/iam) | cmd/server ok, domain ok, repository ok, httpapi ok |
| `gofmt -l . ; go vet ./...` (cả hai service) | sạch |
| `golangci-lint run` (cả hai service) | 0 issues |
| `gitleaks detect --source . --no-banner --redact` | 26 commits, không phát hiện rò rỉ |

Kiểm chứng thủ công với binary thật:
- Chạy `apex-distribution.exe` không có biến môi trường: lỗi tiếng Việt đúng
  (`thieu bien moi truong DISTRIBUTION_IAM_DATABASE_URL`).
- Chạy với biến môi trường trỏ đến PostgreSQL/Valkey/Kafka thật: consumer vào nhóm consumer
  (`consumer phân bổ đã vào nhóm nhom=apex-distribution-probe`), đọc được offset của
  `crm.leads.lifecycle` (3 phân vùng).

Chưa kiểm chứng:
- Benchmark phân bổ lead dưới 0.5 ms (điều kiện đo trong `docs/06`). Chưa đo.
- E2E trên giao diện người dùng. Chưa có giao diện.
- Race detector cho phần Go. Không liên quan thay đổi của phiên này.
- Chạy `apex-distribution` với topic `crm.leads.lifecycle` thật, có dữ liệu thuộc service Lead
  (chưa có server Lead chạy song song).

## 6. Việc còn lại và rủi ro

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 5 | Commit và đồng bộ remote bằng `scripts/sync_remotes.py` | Xong |
| 6 | Server Lead + `apex-distribution` chạy song song, kiểm chứng E2E trên topic thật | Chưa làm |
| 7 | Benchmark phân bổ lead (điều kiện đo `docs/06`) | Chưa làm |

Đã commit và đồng bộ:
- Commit `3843127` trên `main`, đứng tên `itdoanh`.
- Nhánh `public` trên remote `apexfintech`, commit `5b4ce34f`, đứng tên `apexfintech`.
- Kiểm tra lại cây `public`: không còn `.ai/`, `.cursor/`, `AGENTS.md`, `docs/PENDING-QUESTIONS*.md`.

Rủi ro:
- `samsa` 0.1.8 chưa dùng được sẵn cho production: consumer group commit offset theo chu kỳ,
  chưa xử lý lỗi giữa chúng. Cần theo dõi khi lên phiên bản mới.
- `samsa` dùng `ruzstd` 0.8.3, đang bị bỏ qua trên advisory. Xem `crates/.cargo/audit.toml`.
- Test dùng chung DB `apexcrm_routing_test` và `apexcrm_leads`, dữ liệu test tích lũy theo thời gian.
  Các test tạo cây tổ chức riêng nên không ảnh hưởng nhau.
