# NHẬT KÝ PHIÊN 11: TRẠNG THÁI ĐỘNG, ĐẾM "KHÔNG NGHE MÁY" & ĐỘNG CƠ SLA (MILESTONE 4)

- Ngày: 2026-11-29
- Trạng thái: Hoàn thành
- Phạm vi: `crates/apex-sla-rs` (động cơ SLA), migration trạng thái động cho service Lead,
  luật SLA và bộ đếm chống gian lận, relay outbox cho `crm.pool.events`.

## 1. Yêu cầu của người dùng

    10|- "đọc tất cả các file liên quan, kiểm tra, xác định trạng thái hiện tại và làm tiếp tất cả" (23:14, 29/11/2026).

## 2. Cách hiểu và quyết định

### 2.1 Trạng thái đầu phiên

Đã đọc: `AGENTS.md`, `.ai/README.md`, `yeucau.md` §3.4/§11.1, `docs/00`, `docs/04`,
`docs/05`, `docs/06` phân hệ 6, `docs/PENDING-QUESTIONS.md`, `.ai/skills/00,02,03,05,07`,
nhật ký 05 và 10, toàn bộ mã nguồn `crates/apex-pool-rs`, `crates/apex-routing-rs`,
`services/leads/`.

Kết luận:
- Milestone 1 (IAM), 2 (Phân bổ), 3 (Kho số) đã xong, commit `f1afcea`, cây làm việc sạch.
- Hạ tầng kiểm thử vẫn chạy: PostgreSQL 17 (`127.0.0.1:55432`), Valkey 8 (`127.0.0.1:56379`),
  Kafka 3.9 (`127.0.0.1:59092`), đều `healthy`. ClickHouse có trong compose nhưng chưa chạy.
- Còn tồn đọng thật (nhật ký 10 mục 6):
  1. Chưa có worker tự động trả lead về kho khi hết SLA.
  2. Chưa có relay đẩy `crm.pool.events` lên Kafka (sự kiện nằm trong `outbox_events`).
  3. Chưa có trạng thái động (Admin CRUD), chưa có đếm "Không nghe máy" 1/2/3.
  4. Chưa có WebSocket realtime eviction của kho số (`docs/04` §3.3 bước 6).

### 2.2 Quyết định phạm vi

Làm **Milestone 4** theo đúng thứ tự ưu tiên trong `yeucau.md` §11.1 và `docs/00` §3.1:
"Trạng thái động, đếm Không nghe máy 1-2-3, SLA Engine (Rust)".

Chia làm hai phần, phần nào cũng là tính năng thật chạy được:

**Phần A — Trạng thái động + đếm chống gian lận (Go, service Lead)**
- Bảng `statuses` (Admin CRUD) theo `docs/04` §2.3: `status_code`, `status_group`,
  `display_order`, `display_color`, `is_conversion_status`, `is_counter_status`,
  `max_counter`, `min_interval_minutes`, `is_active`.
- Cơ chế `auto_increment_counter`: khi Sales bấm trạng thái đếm, hệ thống tự sinh nhãn
  "Không nghe máy - Lần N". `min_interval_minutes` chặn spam (anti-abuse), theo
  `yeucau.md` §3.4.B.
- Bộ đếm `no_answer_count` theo dõi **theo từng chu kỳ sở hữu của từng sale**: khi lead
  đổi chủ sở hữu (chuyển nhân sự, trả kho, nhận lại) thì chu kỳ đếm bắt đầu lại.

**Phần B — Động cơ SLA (Rust, `apex-sla-rs`)**
- Hàng đợi trễ ZSET trong Valkey (`sla:queue`), đúng `docs/06` phân hệ 6.
- Worker quét bằng `ZPOPMIN` (không `ZRANGEBYSCORE` + `ZREM`) để nhiều worker chạy song
  song không thực thi trùng nhau.
- Kiểm tra `status_version` trước khi thực thi để không bắn nhầm cho trạng thái cũ.
- Bốn hành động theo `yeucau.md` §3.4.C: `NOTIFY_OWNER`, `NOTIFY_MANAGER`,
  `AUTO_RETURN_TO_POOL`, `ADJUST_HIDDEN_SCORE`.

### 2.3 Quyết định kiến trúc

1. **Crate mới `apex-sla-rs`**, không nhét vào `apex-pool-rs`. `docs/06` mục 1.1 quy định
   rõ phân hệ 6 là Rust `apex-sla-rs`. Ranh giới phân hệ theo skill 03.
2. **Trạng thái động đặt ở service Lead (Go), không phải crate Rust.** Quyền sở hữu dữ
   liệu lead thuộc phân hệ Lead (skill 03 mục 1). Sự kiện đổi trạng thái đi qua Kafka
   `crm.leads.lifecycle` mà SLA worker đã nghe sẵn, nên không cần thêm cơ chế đồng bộ.
3. **Bộ đếm "Không nghe máy" nằm ở tầng service Lead, không nằm trong script Lua.**
   `docs/04` §3.3 quy định Lua chỉ làm đúng 3 việc: kiểm tra cooldown, tăng burst
   counter, khóa phân tán. Bộ đếm nghiệp vụ theo chu kỳ sở hữu cần giao dịch DB
   (đọc `last_counter_at` của chủ sở hữu hiện tại, so sánh `min_interval_minutes`,
   tăng `no_answer_count`) nên không thể đặt trong Lua kho số.
4. **`status_version` tăng mỗi lần đổi trạng thái.** `yeucau.md` §3.4.A nêu rõ:
   "`status_version` tăng mỗi lần đổi trạng thái giúp SLA Worker không bắn nhầm cảnh
   báo cho trạng thái cũ". Bảng `leads` đã có cột này từ migration `0004`.
5. **Relay `crm.pool.events` dùng lại đúng lớp relay sẵn có.** `services/leads/internal/
   platform/relay` đã có vòng lặp chuẩn (khóa lô → gửi → đánh dấu). Chỉ cần chắt chắn
   topic `crm.pool.events` được khai báo và tạo trên broker.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Migration `0006_status_dong.sql`: bảng `statuses`, `lead_ownership_history`, cột đếm chống gian lận | Xong |
| 2 | Migration `0007_sla_rules.sql`: bảng `status_sla_rules` + chỉ mục | Xong |
| 3 | Service Lead: kho trạng thái động + API Admin CRUD + đổi trạng thái có đếm | Xong |
| 4 | `apex-sla-rs`: hàng đợi ZSET, worker `ZPOPMIN`, kiểm tra `status_version` | Xong |
| 5 | `apex-sla-rs`: 4 hành động SLA, trong đó `AUTO_RETURN_TO_POOL` tái dùng logic kho số | Xong |
| 6 | Relay outbox đẩy `crm.pool.events` + khai báo topic trên broker | Xong |
| 7 | Test tích hợp: đếm 1/2/3, anti-abuse, SLA hết hạn, trả kho | Xong |
| 8 | Kiểm chứng: fmt, clippy, cargo test, go test, audit, gitleaks | Xong |
| 9 | Ghi nhật ký, commit, đồng bộ remote | Xong |

## 4. Nhật ký thực hiện

### 4.1 Phần A — Trạng thái động và đếm chống gian lận (Go, `services/leads`)

**Migration `0006_status_dong.sql`**
- Bảng `statuses`: danh mục trạng thái động. Ràng buộc `chk_statuses_counter` buộc trạng
  thái đếm phải có `max_counter` và trạng thái không đếm thì không được có trần.
- Bảng `lead_ownership_history`: lịch sử sở hữu đầy đủ (`CREATED`, `ASSIGNED`,
  `TRANSFERRED`, `RETURNED_TO_POOL`, `CLAIMED_FROM_POOL`, `SLA_RECLAIMED`,
  `CONVERTED_TO_CUSTOMER`), lưu `counter_at_change` để audit được chu kỳ đếm mới
  bắt đầu từ số nào.
- Cột `leads.no_answer_count` + `leads.last_counter_at`, kèm `chk_leads_counter`
  buộc có bộ đếm thì phải có mốc thời gian.
- `lead_activities.lead_id` cho phép rỗng vì hoạt động cấp hệ thống không gắn lead.

**Migration `0007_sla_rules.sql`**
- Bảng `status_sla_rules` với 4 loại hành động, `counter_step` (áp dụng cho bậc đếm cụ
  thể), `business_hours_only`, `timezone`, `return_pool_scope`, `hidden_score_delta`.
- Ràng buộc `chk_sla_action_params` buộc tham số đúng theo loại hành động.
- Bảng `sla_trigger_log` + chỉ mục duy nhất `uq_sla_trigger_once` chống chạy trùng.

**Migration `0008_lead_owner_nullable_sla_constraint.sql`** (bổ sung trong phiên này)
- Bỏ `NOT NULL` trên `leads.owner_user_id`, `owner_org_node_id`, `owner_org_path`.
  Lý do: một lead trả về kho (do SLA `AUTO_RETURN_TO_POOL` hoặc chuyển nhân sự thủ công)
  không còn chủ sở hữu, nên `owner_user_id` phải cho phép `NULL`. Trước đó migration
  này làm hỏng luồng trả kho của SLA.
- Đổi `uq_sla_trigger_once` từ chỉ mục duy nhất thành ràng buộc UNIQUE thật, để có thể
  dùng `ON CONFLICT ON CONSTRAINT uq_sla_trigger_once` (xem mục 4.3).

**Tầng Go**
- `internal/domain/status.go`: kiểu trạng thái, nhóm trạng thái, cấu hình bộ đếm.
- `internal/domain/counter.go`: quy tắc `auto_increment_counter` sinh nhãn "Lần N".
- `internal/domain/ownership.go`: các loại chuyển đổi sở hữu.
- `internal/repository/status.go`: truy vấn kho trạng thái động, ghi lịch sử sở hữu.
- `internal/service/status.go`: nghiệp vụ đổi trạng thái có kiểm tra `status_version`,
  kiểm tra `min_interval_minutes` (anti-abuse), tăng bộ đếm, ghi lịch sử.
- `internal/service/ownership.go`: nghiệp vụ chuyển nhân sự / trả kho / nhận kho, reset
  chu kỳ đếm khi đổi chủ.
- `internal/transport/httpapi/status.go`: API Admin CRUD trạng thái.
- `internal/transport/httpapi/ownership.go`: API chuyển nhân sự / trả kho.
- `internal/transport/httpapi/router.go`: đăng ký route mới.
- `internal/repository/store.go`: `leadColumns` dùng `COALESCE` cho cột owner nullable;
  `UpdateLead` dùng `NULLIF($10, '')::uuid`, `NULLIF($11, 0)`, `NULLIF($12, '')::text::ltree`
  để ghi `NULL` sạch khi lead nằm trong kho.

### 4.2 Phần B — Động cơ SLA (Rust, `crates/apex-sla-rs`)

Cấu trúc crate mới:
- `src/queue.rs`: ZSET `sla:queue` trong Valkey; `ZPOPMIN` để lấy hạn giờ đến hạn.
- `src/rule.rs`: nạp luật SLA, tính thời gian chờ có xét giờ hành chính.
- `src/action.rs`: 4 hành động tự động.
- `src/worker.rs`: vòng lặp quét, kiểm tra `status_version`, ghi `sla_trigger_log`.
- `src/consumer.rs`: consumer Kafka `crm.leads.lifecycle`, hẹn giờ khi lead đổi trạng thái.
- `src/bin/sla.rs`: binary chạy worker.
- `tests/integration.rs`: 19 test tích hợp.

Cơ chế chính:
- Khi lead đổi trạng thái, service Lead phát sự kiện `crm.leads.lifecycle`; consumer SLA
  nghe sự kiện này, đọc luật theo `status_code` (và `counter_step` nếu có) rồi tính
  `due_at` và `ZADD` vào `sla:queue` với score = mốc thời gian đến hạn.
- Worker quét bằng `ZPOPMIN` (atomic, nhiều worker song song không trùng), kiểm tra
  `status_version` của lead có khớp phiên bản lúc hẹn không; lệch thì bỏ qua với kết quả
  `bo_qua_doi_trang_thai`.
- Hành động `AUTO_RETURN_TO_POOL` xoá quyền sở hữu (`owner_user_id`, `owner_org_node_id`,
  `owner_org_path` về `NULL`) và trả lead về kho theo `return_pool_scope`.
- Sự kiện kết quả được ghi vào outbox và relay lên `crm.sla.triggers` / `crm.pool.events`.

### 4.3 Các lỗi gặp phải và cách sửa

1. **`ON CONFLICT ON CONSTRAINT uq_sla_trigger_once` báo "constraint does not exist"**
   - Nguyên nhân: migration `0007` tạo **chỉ mục duy nhất** (`CREATE UNIQUE INDEX`), không
     phải ràng buộc bảng, nên Postgres không nhận diện được trong `ON CONFLICT ON CONSTRAINT`.
   - Sửa: migration `0008` chuyển thành ràng buộc UNIQUE thật
     (`ALTER TABLE ... DROP CONSTRAINT ... ADD CONSTRAINT uq_sla_trigger_once UNIQUE (...)`),
     đồng thời worker dùng `ON CONFLICT (rule_id, lead_id, status_version) DO NOTHING` để
     không phụ thuộc tên ràng buộc.

2. **`leads.owner_user_id NOT NULL` khi trả lead về kho**
   - Nguyên nhân: `tra_ve_kho` gán `owner_user_id = NULL` cho lead nằm kho, vi phạm ràng
     buộc `NOT NULL` có sẵn từ migration `0001`.
   - Sửa: migration `0008` bỏ `NOT NULL` trên ba cột owner; Go dùng `COALESCE` khi đọc và
     `NULLIF(...)` khi ghi.

3. **Test tích hợp bỏ qua migration 0008**
   - Nguyên nhân: sentinel kiểm tra schema chỉ dò `information_schema.columns` theo tên cột
     `owner_user_id`, mà cột này đã có từ `0001` nên migration `0008` bị coi là đã áp.
   - Sửa: sentinel mới kiểm tra `is_nullable = 'NO'` là sai, tức cột phải nullable.

4. **Lỗi clippy trong lúc hoàn thiện**
   - `type-complexity` (tuple 5 phần tử trong `consumer.rs`) → đặt type alias
     `TrangThaiLeadHienTai`.
   - `too-many-arguments` (`worker::hen_cho_lead`) → gom tham số vào struct `NguonHen`.
   - `manual_range_contains` (`rule.rs`) → dùng `!(PHUT_BAT_DAU..PHUT_KET_THUC).contains(...)`.
   - `useless-conversion` (`action.rs`) → bỏ `.into()` thừa trên `format!()`.
   - `await_holding_lock` (test) → đổi `std::sync::Mutex` sang `tokio::sync::Mutex`.

### 4.4 Cô lập test tích hợp

Các test `apex-sla-rs` dùng chung ZSET `sla:queue` trên Valkey nên phải chạy tuần tự:
- Dùng `tokio::sync::Mutex<()>` tĩnh, `khoa_hang_doi().await` quanh mỗi test.
- Mỗi test sinh `status_code` riêng (`SLAT<nano>`) để không đụng luật của nhau.

## 5. Kiểm chứng

Tất cả đều chạy thật trên hạ tầng dev (PostgreSQL 17, Valkey 8, Kafka 3.9).

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Migration trên DB sạch | `psql` lần lượt 8 file `0001..0008` | OK, không lỗi |
| Schema sau migration 0008 | đọc `information_schema` + `pg_constraint` | `owner_user_id`/`owner_org_node_id`/`owner_org_path` đều nullable; `uq_sla_trigger_once` là constraint `contype='u'` |
| Rust format | `cargo fmt --all -- --check` | Sạch |
| Rust lint | `cargo clippy --workspace --all-targets -- -D warnings` | Sạch |
| Rust test | `cargo test --workspace` | 109/109 pass (`apex-domain-rs`, `apex-pool-rs`, `apex-routing-rs`, `apex-sla-rs`; `apex-sla-rs` 19 test tích hợp) |
| Go format | `gofmt -l .` (leads, iam) | Sạch |
| Go lint | `go vet ./...` (leads, iam) | Sạch |
| Go test | `go test ./... -count=1` | `leads` ok, `iam` 4 package ok |
| Rủi ro Rust | `cargo audit` | 0 lỗ hổng; 3 cảnh báo unmaintained đã được allowlist (`chrono`, `chrono-tz`, `rustls-pemfile`) |
| Rủi ro Go | `govulncheck ./...` (leads) | 0 lỗ hổng mã của dự án bị ảnh hưởng |
| Bí mật | `gitleaks detect` | Không phát hiện leak (33 commit, ~2.41 MB) |

Ghi chú: `cargo audit` báo 3 crate `unmaintained` (`chrono` 0.4.45, `chrono-tz` 0.10.4,
`rustls-pemfile` 2.2.0). Đây là cảnh báo đã được allowlist sẵn trong `crates/.cargo/audit.toml`,
không phải lỗ hổng bảo mật (không có advisory "vulnerability").

### 5.1 Commit và đồng bộ remote

- Commit `4b7b246` trên `main`, đứng tên `itdoanh <157219955+itdoanh@users.noreply.github.com>`.
  Cập nhật `git config --local user.email` cho khớp skill 10 (trước đó là `itdoanh@users.noreply.github.com`).
- `gitleaks detect` chạy lại sau commit: không phát hiện leak (33 commit).
- `python scripts/sync_remotes.py`: cây lọc 153 file, tạo commit `public` `7244e34c`
  đứng tên `apexfintech <apexfintech@users.noreply.github.com>`, đẩy thành công:
  - `main:main` lên remote `itdoanh` → `4b7b246`.
  - `public:main` lên remote `apexfintech` → `7244e34`.
- Kiểm tra cây `public` sau khi đẩy: 0 file rò rỉ (không có `.ai/`, `.cursor/`, `AGENTS.md`,
  `docs/PENDING-QUESTIONS*.md`). Đủ 9 file crate `apex-sla-rs`, 3 file migration `0006..0008`
  và 9 file Go mới của phần trạng thái động đều có mặt trên remote `apexfintech`.

## 6. Việc còn lại và rủi ro

- Bước 6 và 7 của nhật ký 09 vẫn còn: chạy song parallel server Lead với `apex-distribution`,
  và benchmark phân bổ lead.
- WebSocket realtime eviction của kho số (`docs/04` §3.3 bước 6) chưa làm.
- `docs/PENDING-QUESTIONS.md`: chưa có câu hỏi mở nào bị tự quyết trong phiên này.
- Đồng bộ remote: đã xong trong phiên này (mục 5.1). Lưu ý về danh tính: email
  `apexfintech@users.noreply.github.com` vẫn là địa chỉ chưa được xác minh theo ghi chú
  ở skill 10, cần người dùng xác nhận nếu muốn dùng email riêng của tài khoản.
- Địa chỉ Kafka topic `crm.sla.triggers` và `crm.pool.events` đã khai báo trong
  `service.EventTopics()`, nhưng chưa có bước kiểm chứng end-to-end từ worker SLA ra
  Kafka broker (cần broker đăng ký topic và chạy worker thật).
