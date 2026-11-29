# NHẬT KÝ PHIÊN 12: CHUYỂN ĐỔI KHÁCH HÀNG, CÀI ĐẶT LUẬT SLA & SỬA LỖI KHO SỐ

- Ngày: 2026-11-30
- Trạng thái: Xong
- Phạm vi: `services/leads` (chuyển đổi Lead → Khách hàng, API luật SLA),
  `crates/apex-pool-rs` (sửa lỗi trả về kho), migration `0009`.

## 1. Yêu cầu của người dùng

- "đọc tất cả các file liên quan, kiểm tra, xác định trạng thái hiện tại và làm tiếp các phần trong pj" (00:22, 30/11/2026).

## 2. Cách hiểu và quyết định

### 2.1 Trạng thái đầu phiên

Đã đọc: `AGENTS.md`, `.ai/README.md`, `yeucau.md` (Phần 3, 4, 5, 11), toàn bộ `docs/`
(00, 01, 04, 05, 06, 07, PENDING-QUESTIONS), `.ai/skills/02,03,05,07,08`, nhật ký 01-11,
và toàn bộ mã nguồn `services/leads`, `services/iam`, `crates/*`.

Kết luận: Milestone 1 (IAM), 2 (Phân bổ), 3 (Kho số), 4 (Trạng thái động + SLA) đã xong,
commit `c636a87`, cây làm việc sạch. Go test `services/leads` xanh (chạy thật với
PostgreSQL thật).

### 2.2 Khoảng trống tìm thấy trong Giai đoạn 1

Đối chiếu `yeucau.md` §11.1 và `docs/00` §3.1, phần còn thiếu của Giai đoạn 1 là:

1. **Chuyển đổi Lead → Khách hàng** (`yeucau.md` §3.4.D): cần bảng `customers`,
   `customer_transactions`, mã khách hàng, sự kiện `CustomerRevenueRecorded`.
   Hiện chưa có bảng nào trong cơ sở dữ liệu.
2. **Luật SLA chưa có đường cấu hình**: bảng `status_sla_rules` đã có (migration 0007)
   và worker Rust đọc được, nhưng **không có API nào để quản trị viên tạo/sửa**. Vì vậy
   động cơ SLA không bao giờ chạy action trên môi trường mới. `SeedDefaultStatuses`
   có trong mã nhưng **không được gọi** từ `cmd/server/main.go`.
3. **Trả về kho không nhất quán giữa Go và Rust** (chi tiết ở mục 4).

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Ghi nhật ký, đánh giá trạng thái | Xong |
| 2 | Sửa lỗi trả về kho (Go + Rust) | Xong |
| 3 | API quản trị luật SLA + seed luật mặc định | Xong |
| 4 | Migration 0009: `customers` + `customer_transactions` | Xong |
| 5 | Use case chuyển đổi Lead → Khách hàng | Xong |
| 6 | HTTP endpoint + sự kiện `CustomerRevenueRecorded` | Xong |
| 7 | Test tích hợp | Xong |
| 8 | Kiểm chứng đầy đủ | Xong |
| 9 | Nhật ký, commit, đồng bộ remote | Xong |

## 4. Nhật ký thực hiện

### 4.1 Sửa lỗi trả về kho tạo lead mồ côi

**Go** (`services/leads/internal/service/ownership.go`): `TransferLead` với
`toUserID == ""` trước đây chỉ xoá `owner_user_id`, nên lead rơi vào trạng thái mồ
côi: không ai sở hữu mà cũng không nằm trong kho nào, biến mất khỏi cả danh sách
nhân viên lẫn danh sách kho. Nay đặt tường minh `is_in_pool = TRUE`,
`pool_org_path = actor.OrgPath`, `entered_pool_at = NOW()` và xoá `owner_user_id`,
`owner_org_node_id`, `owner_org_path`.

**Rust** (`crates/apex-pool-rs/src/tra_kho.rs`): `tra_lead_ve_kho` để lại
`owner_user_id`/`owner_org_node_id`/`owner_org_path` cũ. Nay xoá cả ba.

Migration 0008 (đã có từ phiên trước) là tiền đề: nó nới `NOT NULL` của ba cột
chủ sở hữu vì lead nằm kho thì chưa ai nhận.

### 4.2 API quản trị luật SLA + seed mặc định

- `internal/domain/sla_rule.go`: `SlaRule`, 4 loại hành động, 5 phạm vi kho,
  hàm kiểm tra tham số khớp với ràng buộc `chk_sla_action_params`.
- `internal/repository/sla_rule.go`: `ListSlaRules`, `GetSlaRule`, `InsertSlaRule`,
  `UpdateSlaRule`.
- `internal/service/sla_rule.go`: `ListSlaRules`, `CreateSlaRule`, `UpdateSlaRule`.
  Quyền ghi: chỉ quản lý cấp 1–5 (nhân viên cấp 6 bị từ chối).
- `internal/transport/httpapi/sla_rule.go`: `GET/POST /api/v1/sla-rules`,
  `PATCH /api/v1/sla-rules/{id}`.
- `internal/service/status.go`: thêm `SeedDefaultSlaRules` với 4 luật mặc định lấy từ
  ví dụ thực tế trong `yeucau.md` §3.4.C (`Đang chăm sóc` > 7 ngày → cảnh báo Sales
  và Trưởng nhóm; `Không nghe máy` > 1 giờ → nhắc gọi lại; > 24 giờ → thu hồi kho).
- `internal/service/bootstrap.go`: `SystemActor()` + `Bootstrap(ctx)` chèn danh mục
  trạng thái và luật SLA mặc định lúc khởi động. `cmd/server/main.go` gọi
  `svc.Bootstrap(startCtx)`.

Hàm seed idempotent: không ghi đè cấu hình của Admin.

### 4.3 Migration 0009 — bảng khách hàng

`services/leads/migrations/0009_customer.sql`:

- `customers`: `id`, `tree_id`, `origin_lead_id`, `customer_code`, `full_name`,
  `phone_encrypted`, `phone_hash`, `phone_masked`, `mxv_account_code`,
  `cqg_account_code`, `primary_sales_user_id`, `marketing_owner_id`,
  `total_course_revenue NUMERIC(18,2)`, `total_margin_deposited NUMERIC(18,2)`,
  `total_lots_traded NUMERIC(14,4)`, `customer_tier`, `converted_at`.
- `customer_transactions`: `id`, `customer_id`, `lead_id`, `tx_type`, `amount
  NUMERIC(18,2)`, `currency`, `lot_volume NUMERIC(14,4)`, `evidence_s3_key`,
  `recorded_by_user_id`, `verified_by_user_id`, `verify_status`, `occurred_at`.
- `leads.customer_id UUID NULL REFERENCES customers(id)`.
- Sequence `customer_code_seq` + hàm `customer_code_next()` sinh mã `KH-YYYYMM-XXXXX`
  theo múi giờ `Asia/Ho_Chi_Minh`.

Số tiền dùng `NUMERIC` và giữ dạng chuỗi thập phân ở tầng Go — không đi qua float,
đúng yêu cầu "chính xác tuyệt đối" của `yeucau.md` §3.4.D.

### 4.4 Use case chuyển đổi Lead → Khách hàng

`services/leads/internal/service/customer.go` — `ConvertLead` chạy trong **một**
transaction ACID duy nhất:

1. Kiểm tra BOLA (`actor.CanAccess`).
2. Tìm khách hàng theo chỉ mục HMAC SĐT trong cùng cây. Có sẵn thì **liên kết**,
   không tạo trùng.
3. `InsertCustomer` (mã sinh trong DB).
4. `InsertCustomerTransaction` với `verify_status = 'PENDING'`.
5. `AddCustomerTotals` — phép cộng diễn ra trong PostgreSQL.
6. `MarkLeadConverted`: `is_converted_customer = TRUE`, `customer_id`, trạng thái
   `DA_CHUYEN_DOI_KHACH_HANG`, rời kho số, đặt lại bộ đếm "Không nghe máy".
7. Ghi `lead_ownership_history` (`CONVERTED_TO_CUSTOMER`) và `lead_activities`.
8. Bắn sự kiện `CustomerRevenueRecorded` vào outbox trên topic `crm.revenue.events`.

Sự kiện doanh thu nằm trong cùng transaction nên không thể xảy ra tình huống đã
ghi nhận doanh thu nhưng không phát tín hiệu.

### 4.5 HTTP endpoint + topic

- `POST /api/v1/leads/{id}/convert` (`internal/transport/httpapi/customer.go`).
- `internal/service/events.go`: thêm `TopicRevenue = "crm.revenue.events"` và
  `EventCustomerRevenueRecorded = "crm.customers.revenue_recorded"`, đăng ký topic
  vào `EventTopics()` để broker tạo sẵn (broker tắt `auto.create.topics`).
- `internal/service/bootstrap.go`: `SystemActor()` dùng cho thao tác tự động lúc
  khởi động.

### 4.6 Test tích hợp

- `customer_test.go`: `TestChuyenDoiLeadThanhKhachHang` — kiểm tra tạo khách hàng,
  mã `KH-YYYYMM-XXXXX`, số tiền giữ nguyên đến đồng, giao dịch `PENDING`, lead
  chuyển trạng thái, sự kiện doanh thu trong outbox.
- `sla_rule_test.go`: 4 test — quản lý tạo được luật, nhân viên cấp 6 bị từ chối,
  tham số `AUTO_RETURN_TO_POOL`/`ADJUST_HIDDEN_SCORE` thiếu bị từ chối, sửa luật
  cũng phải qua ràng buộc tham số.
- `status_ownership_test.go`: `TestTraLeadVeKhoKhongTaoLeadMoCoi` — lead trả về kho
  phải có `is_in_pool = TRUE`, `pool_org_path`, `entered_pool_at` và không còn chủ
  sở hữu.
- `crates/apex-pool-rs/tests/integration.rs`: `tra_lead_ve_kho_thi_lead_quay_lai_kho`
  nay kiểm tra thêm ba cột chủ sở hữu là `NULL`. Bộ test áp thêm migration 0007
  (nền cho 0008) và 0008, kèm kiểm tra **nullability** chứ không kiểm tra sự tồn tại
  của cột.

### 4.7 Sửa lỗi phát hiện khi kiểm chứng

- `golangci-lint` báo hằng `customerCodeTimezone` không dùng trong
  `internal/domain/customer.go` → đã xoá (múi giờ nằm trong hàm DB
  `customer_code_next`).
- Hai file test mới (`customer_test.go`, `sla_rule_test.go`) ban đầu viết không dấu
  → đã viết lại đầy đủ tiếng Việt có dấu theo quy luật dự án.
- `gitleaks detect --no-git` quét toàn cây quá chậm (>2 phút) vì quét cả thư mục
  build của Rust → chuyển sang `gitleaks git` (lịch sử commit) và `gitleaks dir` cho
  từng thư mục mã nguồn.

## 5. Kiểm chứng

Hạ tầng thật: PostgreSQL 17 (`127.0.0.1:55432`), Valkey 8 (`127.0.0.1:56379`),
Kafka 3.9 (`127.0.0.1:59092`).

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Go build | `go build ./...` | Đạt |
| Go test | `go test -race -count=1 ./...` (leads) | Xanh, `httpapi` 24,7 giây |
| Go lint | `gofmt -l .`, `go vet ./...`, `golangci-lint run ./...` | Sạch, `0 issues` |
| Lỗ hổng Go | `govulncheck ./...` (leads) | 0 lỗ hổng mã dự án bị ảnh hưởng |
| Rust fmt | `cargo fmt --all -- --check` | Sạch |
| Rust lint | `cargo clippy --workspace --all-targets -- -D warnings` | Đạt |
| Rust test | `cargo test --workspace` | 109 test xanh (pool 18, sla 19, routing 12 + 3 Kafka, unit 55) |
| Lỗ hổng Rust | `cargo audit` | 0 lỗ hổng; 3 cảnh báo `unmaintained` đã allowlist |
| Bí mật | `gitleaks git --log-opts=--all`, `gitleaks dir services/leads` | Không phát hiện |

Các test mới đã chạy và PASS:
`TestChuyenDoiLeadThanhKhachHang`, `TestTraLeadVeKhoKhongTaoLeadMoCoi`,
`TestTaoLuatSLATChoQuanLy`, `TestLuatSLAChoNhanVienCap6BiTuChoi`,
`TestLuatSLAThamSoKhongHopLeBiTuChoi`, `TestLuatSLATraThamSoKhongHopLeBiTuChoi`.

## 6. Việc còn lại và rủi ro

- **Giai đoạn 1 vẫn còn** (theo `yeucau.md` §11.1): Web App (React 19 + TypeScript),
  Trung tâm Thông báo Đa tầng, Audit Log 100% sang ClickHouse, OCR biên lai WebGPU,
  Kế hoạch Hooks Phase 3. Đây là các phần chưa có lệnh bắt đầu code trong phiên này.
- Giai đoạn 2 (sổ cái hoa hồng 3 nguồn) chưa bắt đầu: sự kiện
  `CustomerRevenueRecorded` trên topic `crm.revenue.events` đã sẵn sàng làm đầu vào.
- `docs/PENDING-QUESTIONS.md` còn 9 câu chờ PO/Tech Lead trả lời trong tuần review
  (Dec 1-5). Phiên này không tự quyết câu nào.

## 7. Commit và đồng bộ remote

- Commit `4487f8d` trên `main`, đứng tên `itdoanh <157219955+itdoanh@users.noreply.github.com>`.
  25 file, +2442 / -16 dòng.
- `git push itdoanh main`: thành công (`c636a87..4487f8d`).
- `python scripts/sync_remotes.py`: cây lọc 165 file, tạo commit `public` `d18c836`
  đứng tên `apexfintech <apexfintech@users.noreply.github.com>`, đẩy thành công:
  - `main:main` lên remote `itdoanh` → `4487f8d`.
  - `public:main` lên remote `apexfintech` → `d18c836`.
- `gitleaks git --staged` trước khi commit: không phát hiện rò rỉ.
