# NHẬT KÝ PHIÊN 13: ĐƯỜNG ỐNG NHẬT KÝ BẤT BIẾN HAI TẦNG SANG CLICKHOUSE

- Ngày: 2026-11-30
- Trạng thái: Xong
- Phạm vi: `services/leads` (tầng 1 telemetry + tầng 2 trong transaction),
  `crates/apex-audit-rs` (consumer Rust gom lô ghi ClickHouse), hạ tầng ClickHouse,
  `docs/PENDING-QUESTIONS.md`.

## 1. Yêu cầu của người dùng

- "đọc tất cả các file liên quan, kiểm tra, xác định trạng thái hiện tại và làm, code
  tiếp các phần trong pj. docs/PENDING-QUESTIONS.md tôi đã tích hết rồi mà?? còn câu
  nào hãy hỏi trực tiếp tôi" (01:09, 30/11/2026).

## 2. Cách hiểu và quyết định

### 2.1 Trạng thái đầu phiên

Đã đọc: `AGENTS.md`, `.ai/README.md`, `.ai/skills/00,02,03,06,07,08,10,11`,
`yeucau.md` §4, §8, §11.1, `docs/05`, `docs/06`, `docs/PENDING-QUESTIONS.md`,
`docs/PENDING-QUESTIONS-DE-XUAT.md`, nhật ký 01-12, và toàn bộ mã nguồn
`services/leads`, `services/iam`, `crates/*`.

Kết luận: Giai đoạn 1 (`yeucau.md` §11.1) đã xong 5/6 hạng mục backend
(IAM, Phân bổ, Kho số, Trạng thái động + SLA, Chuyển đổi Khách hàng). Hạng mục
còn thiếu là **Audit Log 100% sang ClickHouse** (`docs/06` phân hệ 8), và
**Web App** (chưa có thư mục `web/`).

### 2.2 Quyết định thiết kế

- **Tầng 1 (Telemetry)** dùng middleware HTTP, ghi sau khi request xử lý xong
  nên không nằm trong transaction nghiệp vụ. Dùng cổng `AuditSink` riêng, timeout
  2 giây, lỗi ghi không làm hỏng request (chỉ ghi log).
- **Tầng 2 (State Mutation)** ghi vào outbox `outbox_audit_events` TRONG CÙNG
  transaction nghiệp vụ. Đây là điểm cốt lõi của nguyên tắc Zero-Omission.
- **Hai tầng dùng chung một topic Kafka** `crm.audit.events` và phân biệt bằng
  trường `event_type`, đúng `docs/06` phân hệ 8 ("1 topic duy nhất").
- **Tài khoản ClickHouse `apex_audit_writer`** chỉ có `INSERT` + `SELECT`.
  Bất biến được bảo đảm bằng cả thiết kế (không có lệnh `ALTER`/`UPDATE`/
  `DELETE`/`DROP` trong mã) lẫn phân quyền (tài khoản không được cấp quyền đó).
- **Không dùng `request_id`** cho khóa phân vùng vì phong bì đã có `event_id`
  UUIDv7; khóa phân vùng dùng `actor_id` để giữ thứ tự sự kiện theo người gọi.

### 2.3 Về `docs/PENDING-QUESTIONS.md`

Người dùng xác nhận đã tích hết. Kiểm tra lại toàn bộ 23 câu: mọi câu đều đã ở
mục "✅ ĐÃ QUYẾT" và có ô đã tích. Chỉ có bảng tổng kết và action items còn
ghi "còn 9 câu chờ trả lời" — sai với thực tế. Đã cập nhật. **Không còn câu hỏi
mở nào cần hỏi lại PO/Tech Lead**, nên phiên này không hỏi gì.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Ghi nhật ký, đánh giá trạng thái | Xong |
| 2 | Migration 0010: bảng `outbox_audit_events` | Xong |
| 3 | Tầng 1: middleware telemetry + middleware xác thực | Xong |
| 4 | Tầng 2: `emitAudit` trong từng use case nghiệp vụ | Xong |
| 5 | Relay outbox kiểm toán → Kafka | Xong |
| 6 | Hạ tầng ClickHouse: bảng `audit.audit_logs` + tài khoản INSERT-only | Xong |
| 7 | Crate `apex-audit-rs`: mô hình sự kiện, gom lô, consumer, binary | Xong |
| 8 | Test tích hợp Go (2 tầng) + Rust (pipeline + bất biến) | Xong |
| 9 | Fixture hợp đồng dữ liệu dùng chung Go ↔ Rust | Xong |
| 10 | Cập nhật `docs/PENDING-QUESTIONS.md` | Xong |
| 11 | Kiểm chứng đầy đủ (test, lint, audit, gitleaks) | Xong |
| 12 | Nhật ký, commit, đồng bộ remote | Xong |

## 4. Nhật ký thực hiện

### 4.1 Migration 0010 — `outbox_audit_events`

`services/leads/migrations/0010_outbox_audit_events.sql`. Khác `outbox_events`
(migration 0001) ở chỗ: có `event_id UUID UNIQUE` riêng, lưu `before_state` /
`after_state` dạng `JSONB` và `changed_fields TEXT[]` để dựng được So sánh
Trước/Sau (Visual JSON Diff) mà `yeucau.md` §4 tầng 2 yêu cầu.

Cột rỗng với sự kiện tầng 2 dùng `NULL` (không phải `{}`) để phân biệt "không có
trạng thái" với "trạng thái rỗng".

### 4.2 Tầng 1 — telemetry

- `internal/domain/audit.go`: `AuditEvent` + `AuditPayload` (phong bì JSON gửi
  Kafka) + `ActorTypeFor` + `RiskFlagForStatus` (401/403/429 → bitmask cờ rủi ro).
- `internal/transport/httpapi/telemetry.go`: middleware `withTelemetry` ghi mọi
  request (method, path, status, IP, user agent, device id, latency, cờ rủi ro).
- `internal/transport/httpapi/middleware.go`: `requireAuth` điền `actorHolder`
  vào context để telemetry đọc lại được người gọi, vì telemetry nằm ngoài
  `requireAuth` nên không thấy giá trị trong context con.
- `internal/transport/httpapi/router.go`: thứ tự lớp bọc
  telemetry → request id → access log → recovery, để telemetry thấy mã trạng
  thái cuối cùng kể cả khi handler panic.

### 4.3 Tầng 2 — trạng thái trước/sau trong transaction

- `internal/audit/audit.go`: cổng `Writer`, hàm `Emit` (kiểm tra `event_type`,
  `occurred_at`, tự sinh `event_id` UUIDv7), hàm `StateDiff` so sánh hai trạng
  thái và trả về danh sách trường đổi, sắp xếp ổn định.
- `internal/service/audit.go`: `emitAudit` + các hàm chụp trạng thái
  (`leadAuditState`, `statusAuditState`, `slaRuleAuditState`).
- Gắn vào 9 use case: tạo lead, sửa lead, đổi trạng thái, chuyển chủ sở hữu,
  chuyển đổi khách hàng, tạo/sửa trạng thái, tạo/sửa luật SLA.
- Trạng thái chụp **không** chứa SĐT mã hóa hay chỉ mục HMAC: nhật ký là kho
  lưu trữ dài hạn, chỉ giữ SĐT ở dạng đã che.

### 4.4 Relay outbox kiểm toán

`services/leads/internal/repository/audit.go`:
- `txStore.InsertAuditEvent` — tầng 2, trong transaction.
- `Store.InsertAuditEvent` — tầng 1, ngoài transaction.
- `AuditSource.ProcessBatch` — relay: đọc dòng chưa publish (`FOR UPDATE SKIP
  LOCKED`), mã hóa phong bì, đẩy lên topic `crm.audit.events`, đánh dấu
  `published_at`. Lỗi publish thì tăng `attempts` và ghi `last_error`.
- `cmd/server/main.go`: chạy relay thứ hai với `BatchSize: 500`.

### 4.5 Hạ tầng ClickHouse

- `infra/init/clickhouse/01-audit-logs.sql`: database `audit`, bảng `audit_logs`
  kiểu `MergeTree`, `PARTITION BY toYYYYMM(occurred_at)`,
  `ORDER BY (actor_type, actor_id, occurred_at)`, TTL 7 năm, cột thời gian
  `DateTime64(3, 'Asia/Ho_Chi_Minh')`.
- `infra/init/clickhouse/02-user-insert-only.sh`: tạo tài khoản `apex_audit_writer`
  chỉ có `INSERT` + `SELECT`. Mật khẩu đọc từ biến môi trường
  `CLICKHOUSE_AUDIT_WRITER_PASSWORD`, không nằm trong repo.
- `infra/compose/docker-compose.yml`: mount thư mục init vào
  `/docker-entrypoint-initdb.d`, thêm biến mật khẩu.
- `infra/compose/.env.example`: thêm `CLICKHOUSE_AUDIT_WRITER_PASSWORD=CHANGE_ME`.

### 4.6 Crate `apex-audit-rs`

- `src/event.rs`: `SuKienKiemToan` giải mã phong bì, kiểm tra `event_id` phải là
  UUID hợp lệ (cột ClickHouse kiểu `UUID`).
- `src/batch.rs`: `DongAuditLog` ánh xạ sang dòng bảng ClickHouse, `Batch` gom lô,
  `BatchWriter` (trait dùng future đã đóng gói, `dyn compatible`, ràng buộc
  `Sync` để dùng được trong tác vụ nền của Tokio), `ClickHouseWriter` chỉ dùng
  `INSERT`.
- `src/consumer.rs`: vào nhóm consumer, gom lô theo số dòng hoặc thời gian chờ.
  Sự kiện đọc lỗi chỉ ghi log rồi bỏ qua; lỗi ghi thì giữ lô và thử lại.
- `src/bin/audit.rs`: lệnh chạy, cấu hình qua biến môi trường.

### 4.7 Kiểm thử

- Go `internal/transport/httpapi/audit_test.go`: tầng 1 ghi mỗi request kể cả
  request thiếu token; tầng 2 ghi trước/sau và `changed_fields`; cờ rủi ro
  401/403/429; `actor_type` phân biệt Admin và nhân viên nghiệp vụ.
- Rust `tests/audit_pipeline.rs`: sự kiện đi qua Kafka thật và được ghi vào
  ClickHouse thật (kiểm tra cả tầng 1 và tầng 2); tài khoản ghi **không** xoá
  được dữ liệu đã ghi.
- Rust `tests/hop_dong_du_lieu.rs` + Go `internal/audit/audit_test.go`: fixture
  hợp đồng dữ liệu dùng chung `services/leads/internal/audit/testdata/event_contract.json`,
  đọc bởi cả hai ngôn ngữ.

### 4.8 Sửa lỗi phát hiện khi kiểm chứng

1. **Kiểu dữ liệu lệch Go ↔ Rust**: Go gửi `before_state`/`after_state` dạng
   JSON **object**, Rust khai báo `String` nên giải mã thất bại và âm thầm bỏ qua
   toàn bộ dòng tầng 2. Sửa: Rust dùng `serde_json::Value`, hàm `chuoi_json()`
   chuyển thành chuỗi cho cột `String` của ClickHouse. Đã thêm test hồi quy.
2. **`BatchWriter` không `Sync`**: `tokio::spawn` yêu cầu `Send + Sync`, nên
   `dyn BatchWriter` không dùng được. Sửa: thêm ràng buộc `Sync` vào trait.
3. **Healthcheck ClickHouse báo sai**: `wget http://localhost:8123/ping` bị
   "Connection refused" vì `localhost` phân giải sang IPv6 `::1` trong container
   còn ClickHouse chỉ lắng nghe IPv4. Sửa: dùng `127.0.0.1`. Phải recreate
   container thì mới áp dụng (`docker compose up -d --force-recreate clickhouse`).
4. **Test bất biến dùng nhầm tài khoản admin**: test dùng tài khoản quản trị nên
   lệnh `ALTER TABLE ... DELETE` thành công, tức là test pass nhưng kiểm chứng
   sai điều cần kiểm chứng. Sửa: tách rõ `client_ghi()` (tài khoản
   `apex_audit_writer`) và `client_doc()` (tài khoản quản trị); lệnh `DELETE` và
   `UPDATE` đều phải bị tài khoản ghi từ chối.
5. **UUID không hợp lệ trong test**: `event_id()` sinh chuỗi không đúng định
   dạng 8-4-4-4-12, ClickHouse từ chối kiểu `UUID`. Sửa: sinh UUID đúng định
   dạng.
6. **Đọc UUID kiểu RowBinary**: cần `#[serde(with = "clickhouse::serde::uuid")]`
   trên trường `event_id` của struct đọc test.

## 5. Kiểm chứng

Hạ tầng thật: PostgreSQL 17 (`127.0.0.1:55432`), Valkey 8 (`127.0.0.1:56379`),
Kafka 3.9 (`127.0.0.1:59092`), ClickHouse (`127.0.0.1:58123`).

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Go build | `go build ./...` | Đạt |
| Go test | `go test -race -count=1 ./...` (leads) | Xanh: `audit` 1,2s, `httpapi` 28,8s |
| Go lint | `gofmt -l .`, `go vet ./...`, `golangci-lint run ./...` | Sạch, `0 issues` |
| Lỗ hổng Go | `govulncheck ./...` (leads) | 0 lỗ hổng mã dự án bị ảnh hưởng |
| Rust fmt | `cargo fmt --all -- --check` | Sạch |
| Rust lint | `cargo clippy --workspace --all-targets -- -D warnings` | Đạt |
| Rust test | `cargo test --workspace -- --test-threads=1` | Xanh: audit unit 16, pipeline 2, hợp đồng 2, pool 18, routing 12 + 3 Kafka, sla 19, domain 13+22+9+13 |
| Lỗ hổng Rust | `cargo audit` | 0 lỗ hổng; 3 cảnh báo `unmaintained` đã allowlist |
| Bí mật | `gitleaks git --log-opts=--all`, `gitleaks dir services/leads`, `gitleaks dir crates/apex-audit-rs` | Không phát hiện |
| ClickHouse | `SHOW GRANTS FOR apex_audit_writer` | `GRANT SELECT, INSERT ON audit.audit_logs` |
| ClickHouse | `SHOW CREATE TABLE audit.audit_logs` | Đúng `MergeTree`, phân vùng tháng, TTL 7 năm |

Ghi chú: `gitleaks dir infra` báo 3 "leak" — đó là `infra/compose/.env` (file
bí mật cục bộ), đã được `.gitignore` loại trừ và không được commit.

Các test mới đã chạy và PASS:
`TestPhongBiKiemToanKhopFixture`, `TestPhongBiBoTruongRong`,
`su_kien_kiem_toan_duoc_ghi_vao_clickhouse`,
`tai_khoan_ghi_khong_sua_duoc_du_lieu_nhat_ky`,
`fixture_dung_chung_duoc_giai_ma_thanh_cong`,
`trang_thai_fixture_gi_a_nguyen_khi_chuyen_dong`.

## 6. Việc còn lại và rủi ro

- **Giai đoạn 1 còn thiếu**: Web App (React 19 + TypeScript) — chưa có thư mục
  `web/`, theo `.ai/skills/06` và `docs/07`. Đây là phần lớn khối lượng còn lại
  của Giai đoạn 1 và chưa có lệnh bắt đầu code trong phiên này.
- **Trung tâm Thông báo Đa tầng** (`yeucau.md` §8, `docs/05`): chưa có bảng
  `notification_policies`, `user_notifications`, `notification_broadcasts`, chưa
  có Rust Digest Aggregator. Hiện chỉ có các topic `crm.pool.events`,
  `crm.sla.triggers`, `crm.revenue.events` đã sẵn sàng làm đầu vào.
- **OCR biên lai WebGPU** (`yeucau.md` §3.4.D): chưa có. Cần chọn thư viện
  OCR chạy trong trình duyệt (onnxruntime-web hoặc tesseract.js) — cần quyết
  định riêng.
- **Giai đoạn 2**: sổ cái hoa hồng 3 nguồn. Sự kiện `CustomerRevenueRecorded`
  trên topic `crm.revenue.events` đã sẵn sàng làm đầu vào.
- **Rủi ro đã biết**: ClickHouse đang chạy 1 node, TTL 7 năm chưa được kiểm
  chứng trên dữ liệu lớn; chỉ đã kiểm chứng trên vài chục dòng.
- Chưa có chỉ số hiệu năng đo được cho truy vấn Audit 30 ngày `< 300ms`
  (`yeucau.md` §11.2) — cần dữ liệu lớn hơn mới đo được.

## 7. Commit và đồng bộ remote

- Commit `18c9910` — `feat(audit): hoàn thiện đường ống nhật ký bất biến hai tầng sang ClickHouse`
  trên `main`, đứng tên `itdoanh <157219955+itdoanh@users.noreply.github.com>`.
  41 file, +2457 / -39 dòng.
- `git push itdoanh main`: thành công (`b3e3813..18c9910`).
- `python scripts/sync_remotes.py`: cây lọc 184 file, tạo commit `public`
  `482de89` đứng tên `apexfintech <apexfintech@users.noreply.github.com>`, đẩy
  thành công:
  - `main:main` lên remote `itdoanh` → `18c9910`.
  - `public:main` lên remote `apexfintech` → `482de89`.
- `gitleaks git --staged` trước khi commit: không phát hiện rò rỉ.
