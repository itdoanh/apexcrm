# NHẬT KÝ PHIÊN 16: GỘP PHÂN HỆ 7-8 VỀ MỘT NGÔN NGỮ VÀ SỬA 4 LỖI KỸ THUẬT

- Ngày: 2026-11-30
- Trạng thái: Hoàn tất
- Phạm vi: `services/notify`, `services/leads`, `crates/apex-audit-rs`, `crates/apex-notify-rs`
  (đã gỡ), `infra/init/clickhouse`, `docs/06`, `docs/10`, `docs/11`, `yeucau.md`,
  `.ai/skills/03`, `.ai/skills/05`.

---

## 1. Yêu cầu của người dùng

> "lưu những gì đang làm dở lại trước khi làm tiếp thì bạn hãy sửa toàn hệ thống:
> Kiến trúc này đạt khoảng 85–90% độ tối ưu về mặt phân vai ngôn ngữ... Tuy nhiên,
> nếu xét dưới góc độ vận hành thực tế (chi phí CI/CD, bảo trì hai hệ sinh thái
> song song và hiệu năng thực tế của I/O), bản thiết kế hiện tại có 2 chỗ đang
> bị chia cắt thừa (over-engineering) và 4 điểm nghẽn/lỗi logic kỹ thuật cần
> chỉnh lại trước khi viết code... sau đó đồng bộ toàn hệ thống và làm tiếp theo
> kế hoạch vừa đồng bộ"

Người dùng nêu 6 điểm:

1. **Đánh giá phân bổ Go vs. Rust.** Phân hệ 7 (Notification Center) nên gộp về
   100% Go. Phân hệ 8 (Audit Log Pipeline) nên gộp về 100% Rust.
2. **Lỗi 1 — SLA Worker:** sai cú pháp `ZPOPMIN` (truyền timestamp làm tham số
   `count`).
3. **Lỗi 2 — Distribution Engine:** cam kết độ trễ `< 0.5ms` là ảo tưởng vì lệnh
   `UPDATE leads` tốn 2–8ms.
4. **Lỗi 3 — Chồng chéo quyền sở hữu bảng `leads`.**
5. **Lỗi 4 — ClickHouse `ip_address IPv4` không nhận IPv6** (người dùng di động
   Việt Nam được cấp IPv6 mặc định).

---

## 2. Cách hiểu và quyết định

### 2.1 Phân hệ 7 → 100% Go

Quyết định: gỡ `crates/apex-notify-rs`, port toàn bộ sang `services/notify`.

Lý do: một service nhỏ chỉ chạy cronjob gom tin mỗi 60 giây thì không đáng để
duy trì hai hệ sinh thái (chi phí CI/CD nhân đôi, độ phức tạp build tăng, hai
bản hiện thực cùng một logic phân giải chính sách dễ lệch nhau).

### 2.2 Phân hệ 8 → 100% Rust, bỏ chặng trung gian qua Kafka

Quyết định: crate Rust đọc thẳng bảng `outbox_audit_events` bằng
`FOR UPDATE SKIP LOCKED`, gom lô rồi ghi vào ClickHouse. Gỡ relay Go và
consumer Kafka.

Lý do: chặng trung gian "Go poll → Kafka → Rust đọc" làm đứt luồng dữ liệu ở
giữa, tốn thêm một bản sao trên broker, thêm độ trễ, và phải quản lý hai điểm
ghi để không mất sự kiện. Chi tiết: `docs/11-audit-pipeline.md`.

### 2.3 Lỗi 1 — ZPOPMIN: code thật đã đúng, chỉ tài liệu sai

Kiểm chứng trên `crates/apex-sla-rs/src/queue.rs`: code thật dùng
`ZPOPMIN key 1` (đúng, `1` là count) rồi kiểm tra `score <= now` trong Rust.
Pseudocode sai chỉ nằm trong `docs/06`. Đã sửa tài liệu, không sửa code.

Ghi chú: người dùng đề xuất dùng Lua `ZRANGEBYSCORE` + `ZREM`. Cách đó **không
nguyên tử** (hai worker có thể cùng đọc một phần tử rồi cùng `ZREM`), nên giữ
nguyên `ZPOPMIN` của code thật. Tài liệu ghi rõ lý do này.

### 2.4 Lỗi 2 — Độ trễ: cam kết thay đổi, code thật đã đúng

Kiểm chứng: `crates/apex-routing-rs` tính SWRR rồi `UPDATE leads` (có WAL
fsync). Đã sửa cam kết trong `docs/06` từ `< 0.5ms` thành `< 10ms` end-to-end
(SWRR < 0.1ms + UPDATE 2–8ms).

### 2.5 Lỗi 3 — Chủ sở hữu bảng `leads`

Quyết định: `services/leads` là **Single Owner** duy nhất của DDL bảng `leads`.
Các crate Rust chỉ được `UPDATE` đúng các cột được phân quyền
(`owner_org_node_id`, `is_in_pool`, `status_version`, `pool_org_path`,
`pool_priority_rank`, `entered_pool_at`, `hidden_score`).

Đặc biệt: **không dùng `sqlx::query!`** (kiểm tra lúc biên dịch) trong crate
Rust đọc bảng `leads`, vì khiến mỗi lần Go đổi cấu trúc bảng phải biên dịch lại
cả 3 crate Rust. Dùng `sqlx::query_as` + tuple/struct runtime.

Tài liệu: `docs/10-lead-schema-ownership.md`.

### 2.6 Lỗi 4 — Kiểu dữ liệu IP trong ClickHouse

Người dùng đề xuất đổi thẳng sang `IPv6`. Đã **kiểm chứng trên ClickHouse
24.8 thật** và phát hiện vấn đề: kiểu `IPv6` không nhận chuỗi rỗng, mà hệ thống
ghi chuỗi rỗng khi không xác định được IP. Crate `clickhouse` ghi cột typed theo
RowBinary nhị phân nên chuỗi rỗng cũng làm hỏng **cả lô ghi**.

Giải pháp hai lớp (đã áp dụng live):

- `ip_address String` — cột lưu trữ chính, nhận được IPv4/IPv6/chuỗi rỗng.
- `ip_address_v6 Nullable(IPv6) MATERIALIZED toIPv6OrNull(ip_address)` — cột tính
  tự động, cho phép lọc theo địa chỉ nhị phân, tự chuyển IPv4 thành
  IPv4-mapped, chuỗi rỗng cho ra `NULL`.

---

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
| --- | --- | --- |
| t1 | Lưu WIP IAM (commit `9383298`) | Xong |
| t2 | Kiểm chứng 6 điểm trên code thật | Xong |
| t3 | Lỗi 1 SLA: sửa pseudocode ZPOPMIN trong `docs/06` | Xong |
| t4 | Lỗi 2 Routing: sửa cam kết độ trễ trong `docs/06` | Xong |
| t5 | Lỗi 3: `docs/10-lead-schema-ownership.md` | Xong |
| t6 | Lỗi 4: `infra/init/clickhouse/01` + `03`, áp dụng live | Xong |
| t7 | Phân hệ 7: gộp 100% Go | Xong |
| t8 | Phân hệ 8: gộp 100% Rust, bỏ Kafka hop | Xong |
| t9 | Đồng bộ `docs/06`, `docs/11`, `yeucau.md`, `.ai/skills/03`, `05` | Xong |
| t10 | Kiểm chứng toàn diện | Xong |
| t11 | Nhật ký, commit, đồng bộ remote | Xong |

---

## 4. Nhật ký thực hiện

### 4.1 Lưu WIP (t1)

Commit `9383298 feat(iam): them UI Capability Manifest, directory lookup va coa tat
nang` — gom phần IAM Phase 1 readiness hooks (manifest API, directory lookup,
feature flag migrations, user transfer event) trước khi refactor.

### 4.2 Phân hệ 7 → 100% Go (t7)

**Gỡ crate:** `git rm -r crates/apex-notify-rs` (9 file). Cập nhật
`crates/Cargo.toml` (bỏ khỏi `members`) và `crates/Cargo.lock`
(`cargo update --workspace`).

**Tạo mới trong `services/notify`:**

| File | Nội dung |
| --- | --- |
| `internal/platform/kafka/consumer.go` | Consumer franz-go, group `apex-notify`, subscribe `TopicLeadLifecycle` + `TopicSLATriggers` + `TopicPoolEvents`. Map `crm.leads.distributed` → `AUTO_DATA_DISTRIBUTED`, `crm.leads.lead_created` → `MANUAL_DATA_ARRIVED`, `crm.sla.notify_owner`/`notify_manager` → `SLA_COMPLIANCE_ALERT`, `crm.sla.lead_reclaimed` → `LEAD_RECLAIMED_TO_POOL`. |
| `internal/domain/content.go` | `ActionURLForEvent`, `DigestContent`, `RealtimeContent` — sinh tiêu đề/tóm tắt/nút điều hướng. |
| `internal/service/event.go` | `HandleSourceEvent` — tách nhánh `REALTIME` (ghi thẳng `user_notifications` + đẩy WebSocket) và nhánh gom tin (đệm vào `notification_events`). |
| `internal/service/digest.go` | `RunDigestAggregator` (mỗi 60s) + `RunDigestOnce`: quét cửa sổ 2 giờ, gom theo `(event_code, recipient_user_id, org_path)`, phân giải chính sách 3 tầng, gom lô theo `DIGEST_5M`/`DIGEST_15M`/`DIGEST_HOURLY`, tạo 1 notification, cập nhật bộ đếm chưa đọc, đánh dấu `aggregated_into_notification_id`. |

**Sửa:** `internal/repository/store.go` (cổng repository mới), `internal/service/ports.go`,
`cmd/server/main.go` (chạy consumer + digest aggregator).

**Kiểm thử:** `internal/service/digest_test.go` — 8 kịch bản tích hợp với
PostgreSQL thật:
realtime không vào bảng đệm, gom tin không tạo thông báo, chế độ tắt bị bỏ qua
hoàn toàn, gom nhiều sự kiện thành một thông báo, bỏ qua nhóm tắt, sự kiện mồ
côi vẫn được gom, lỗi một nhóm không chặn nhóm khác, bộ đếm chưa đọc tăng theo
danh mục.

### 4.3 Phân hệ 8 → 100% Rust (t8)

**Tạo `crates/apex-audit-rs/src/outbox.rs`:**

- `CauHinh { kich_thuoc_lo, chu_ky_quet }` — mặc định 500 dòng / 1 giây.
- `DongOutbox` — cấu trúc dòng đọc thẳng từ cột, **không qua JSON**.
- `BoDocOutbox::chay()` — vòng lặp: đọc lô → ghi ClickHouse → đánh dấu
  `published_at`.
- `BoDocOutbox::xu_ly_mot_lot()` — mỗi lô một transaction; `FOR UPDATE SKIP
  LOCKED` giữ khoá dòng suốt thời gian ghi.
- `chuan_hoa_json()` — chuẩn hoá JSON về một dạng duy nhất (PostgreSQL ép
  `jsonb::text` ra `{"a": 1}` có khoảng trắng, Go ghi `{"a":1}`; không chuẩn hoá
  thì Visual JSON Diff hiển thị sai).
- `ket_noi_pool()` — dùng chung cho binary và kiểm thử.

**Sửa:**

| File | Thay đổi |
| --- | --- |
| `src/lib.rs` | Thêm `pub mod outbox`, gỡ `pub mod consumer`, gỡ biến thể `Error::Kafka`. |
| `src/bin/audit.rs` | Đọc `AUDIT_DATABASE_URL`, bỏ `AUDIT_KAFKA_BROKERS`/`AUDIT_TOPIC`/`AUDIT_KAFKA_GROUP`/`AUDIT_FLUSH_INTERVAL_MS`, thêm `AUDIT_POLL_INTERVAL_MS`. |
| `Cargo.toml` | Gỡ `samsa`, `tokio-stream`; thêm `sqlx`. |
| `src/consumer.rs` | **Đã xoá** (dùng `git rm`). |
| `services/leads/cmd/server/main.go` | Gỡ goroutine relay nhật ký kiểm toán. |
| `services/leads/internal/repository/audit.go` | Gỡ `AuditSource` + `ProcessBatch` (nguồn outbox cho relay Kafka). |
| `services/leads/internal/audit/audit.go` | Gỡ hằng `Topic`. |
| `services/leads/internal/service/events.go` | Gỡ `TopicAudit` và khỏi `EventTopics()`. |
| `services/leads/internal/domain/audit.go` | Cập nhật chú thích (payload dùng cho trích xuất, không truyền qua broker). |
| `services/leads/migrations/0010_outbox_audit_events.sql` | Cập nhật chú thích. |

**Viết lại kiểm thử tích hợp** `crates/apex-audit-rs/tests/audit_pipeline.rs`:
bỏ toàn bộ phần Kafka (tạo topic, producer), chuyển sang chèn dòng outbox thật
rồi gọi bộ đọc.

### 4.4 Đồng bộ toàn hệ thống (t9)

| File | Thay đổi |
| --- | --- |
| `docs/11-audit-pipeline.md` (mới) | 9 mục: lý do bỏ Kafka, kiến trúc, 3 nguyên tắc bất biến, cơ chế khoá, hợp đồng dữ liệu, cấu hình, kiểm thử, ảnh hưởng, câu hỏi mở. |
| `docs/06-technology-stack.md` | Bảng 1.1 (Phân hệ 7 = 100% Go, Phân hệ 8 = 100% Rust), chi tiết Phân hệ 7 & 8, schema outbox thật, schema ClickHouse có `ip_address_v6`, tên container. |
| `docs/10-lead-schema-ownership.md` (mới) | Hợp đồng sở hữu bảng `leads`. |
| `yeucau.md` §4 | Đường ống nhật ký: Kafka → ClickHouse đổi thành PostgreSQL Outbox → ClickHouse. Sơ đồ §5.1 bỏ topic `crm.audit.events`. |
| `.ai/skills/03-kien-truc-he-thong.md` | Bảng ngôn ngữ theo phân hệ (Phân hệ 7 = Go, Phân hệ 8 = Rust); quy tắc audit. |
| `.ai/skills/05-core-rust.md` | Gỡ `apex-notify-rs` khỏi danh sách. |
| `infra/init/clickhouse/01-audit-logs.sql` | `ip_address String` + `ip_address_v6 Nullable(IPv6) MATERIALIZED`. |
| `infra/init/clickhouse/03-alter-ip-address.sql` (mới) | Migration idempotent cho cơ sở dữ liệu đã tồn tại. |

---

## 5. Kiểm chứng

Tất cả lệnh chạy thật, không mock.

### 5.1 Rust

| Lệnh | Kết quả |
| --- | --- |
| `cargo build --workspace` | exit 0, `Finished dev profile` |
| `cargo fmt --all -- --check` | exit 0 (sạch) |
| `cargo clippy --workspace --all-targets -- -D warnings` | exit 0 (sạch, 0 cảnh báo) |
| `cargo test --workspace -- --test-threads=1` | **exit 0, 0 failed** — audit unit 22, audit integration 2, hợp đồng 2, domain 13, pool unit 9 + integration 18, routing unit 13 + integration 12 + Kafka 3, sla unit 22 + integration 19 |
| `cargo audit` | 0 lỗ hổng; 3 cảnh báo `unmaintained` đã allowlist |

### 5.2 Go

| Lệnh | Kết quả |
| --- | --- |
| `gofmt -l .` (leads, notify) | Không output (sạch) |
| `go vet ./...` (leads, notify) | Không output (sạch) |
| `go build ./...` (leads, notify) | exit 0 |
| `go test -race -count=1 ./...` (leads) | exit 0 — `audit` ok, `crypto` ok, `httpapi` ok (30.1s) |
| `go test -race -count=1 ./...` (notify) | exit 0 — `domain` ok, `kafka` ok, `service` ok, `httpapi` ok |
| `govulncheck ./...` (leads) | "Your code is affected by 0 vulnerabilities" |
| `govulncheck ./...` (notify) | "Your code is affected by 0 vulnerabilities" |

### 5.3 Bảo mật

| Lệnh | Kết quả |
| --- | --- |
| `gitleaks git --log-opts=--all` | `no leaks found` |
| `gitleaks dir services` | `no leaks found` |
| `gitleaks dir crates/apex-audit-rs` | `no leaks found` |
| `gitleaks dir crates/apex-domain-rs` | `no leaks found` |
| `gitleaks dir crates/apex-pool-rs` | `no leaks found` |
| `gitleaks dir crates/apex-routing-rs` | `no leaks found` |
| `gitleaks dir crates/apex-sla-rs` | `no leaks found` |

> Lưu ý: quét `gitleaks dir crates` sẽ quét cả thư mục `crates/target/` (hàng chục
> GB artefact build) nên rất chậm. Cách dùng đúng là quét từng crate nguồn.

### 5.4 Hạ tầng thật

| Kiểm chứng | Kết quả |
| --- | --- |
| ClickHouse `01` + `03` áp dụng live | `SHOW CREATE TABLE audit.audit_logs` có `ip_address_v6 Nullable(IPv6) MATERIALIZED toIPv6OrNull(ip_address)` |
| ClickHouse `SHOW GRANTS FOR apex_audit_writer` | `GRANT SELECT, INSERT ON audit.audit_logs` |
| Đường ống outbox → ClickHouse | Dòng outbox thật được ghi vào `audit.audit_logs` **và** được đánh dấu `published_at` (kiểm thử `dong_outbox_duoc_ghi_vao_clickhouse`) |
| Tài khoản ghi không sửa được dữ liệu | `ALTER TABLE ... DELETE` và `ALTER TABLE ... UPDATE` bị từ chối (kiểm thử `tai_khoan_ghi_khong_sua_duoc_du_lieu_nhat_ky`) |
| **Chạy binary thật** `apex-audit` với PostgreSQL + ClickHouse thật | Log `đã ghi lô nhật ký kiểm toán vào ClickHouse so_dong=1`. Đọc lại: IPv6 `2400:3200::1` → `ip_address_v6 = 2400:3200::1`; IPv4 `10.0.0.9` → `ip_address_v6 = ::ffff:10.0.0.9`; JSON đã chuẩn hoá `{"status_code":"MOI_TIEP_NHAN"}`; `changed_fields = ['status_code']`. Outbox: `published_at` đã set, `attempts = 1`, `last_error` rỗng. |

### 5.5 Lỗi gặp phải và cách sửa

| Lỗi | Nguyên nhân | Cách sửa |
| --- | --- | --- |
| `sqlx::FromRow` không tìm thấy | Feature `derive` chưa bật trong `sqlx` của workspace | Bỏ derive, dùng `sqlx::Row::try_get` thủ công cho từng cột |
| `cannot move out of *tx` khi gọi `commit()` | `commit()` tiêu thụ `self` | Mỗi lô dùng một transaction riêng, `commit()` trên biến `tx` sở hữu |
| `ColumnNotFound("actor_id")` | `sqlx` tra tên cột theo tên cột thật của PostgreSQL (`coalesce`), không theo tên biểu thức | Thêm `AS actor_id` (và `AS before_json`, `AS after_json`) cho các cột dùng `COALESCE` |
| `left: "{\"status_code\": \"MOI_TIEP_NHAN\"}"` ≠ `right: "{\"status_code\":\"MOI_TIEP_NHAN\"}"` | PostgreSQL ép `jsonb::text` có khoảng trắng | Thêm `chuan_hoa_json()` giải mã rồi mã hóa lại |
| Clippy: `unwrap()` trong test | `#![deny(clippy::unwrap_used, clippy::expect_used)]` | Dùng `expect()` kèm thông điệp |
| `gofmt`/`cargo fmt` lỗi 2 chỗ | Định dạng chưa chuẩn | `cargo fmt --all` — exit 0 sau đó |

---

## 6. Việc còn lại và rủi ro

### 6.1 Đã xong trong phiên này

- Tất cả 11 bước trong kế hoạch.
- Kiểm chứng đầy đủ theo `.ai/skills/07-kiem-thu.md` và
  `.ai/skills/08-soat-loi-va-bao-mat.md`.

### 6.2 Việc còn lại (không thuộc phạm vi phiên này)

- Chưa có `Dockerfile` cho `apex-audit-rs` và `services/notify` — `docs/06` §3.1
  liệt kê tên container nhưng hạ tầng chưa có file build.
- Chưa có Prometheus/Grafana (chờ Q6.1 — đã chốt Prometheus + Grafana nhưng
  chưa triển khai).
- Chưa triển khai K8s manifests, Terraform.
- `services/hr-ops` và `services/gateway-bff` chưa có trong repo.

### 6.3 Rủi ro

| Rủi ro | Mức | Giảm thiểu |
| --- | --- | --- |
| Bảng `outbox_audit_events` phình nếu Rust worker dừng lâu | Thấp | Index partial `idx_outbox_audit_chua_gui`; worker chạy lỗi thì chỉ retry, không xoá dòng |
| Ghi trùng nếu worker chết giữa lúc ghi ClickHouse và lúc commit | Thấp | `FOR UPDATE SKIP LOCKED` + `published_at` chỉ set sau ghi thành công. Cột `event_id` là UUID UNIQUE ở PostgreSQL nhưng ClickHouse không có ràng buộc UNIQUE, nên lý thuyết có thể trùng nếu commit lỗi sau khi ghi — đã ghi log rõ ràng, cần cân nhắc dedupe theo `event_id` khi truy vấn |
| Đọc `outbox_audit_events` từ crate Rust là "đọc bảng của service khác" | Trung bình | Đã quy định rõ trong `docs/10-lead-schema-ownership.md`: đây là ngoại lệ có chủ đích của mô hình outbox (ghi ở một bên, đọc ở bên kia), và Rust chỉ `UPDATE published_at` — không `INSERT`/`UPDATE` cột nghiệp vụ |

### 6.4 Câu hỏi đang chờ người dùng trả lời

Không có. `docs/PENDING-QUESTIONS.md` đã chốt đủ 23/23 câu hỏi.

---

## 7. Bảng theo dõi quyết định kiến trúc

| Quyết định | Lý do | Nguồn |
| --- | --- | --- |
| Phân hệ 7 = 100% Go | Một service nhỏ không đáng duy trì hai hệ sinh thái | Người dùng + phiên này |
| Phân hệ 8 = 100% Rust, bỏ Kafka hop | Chặng trung gian làm đứt luồng dữ liệu, tốn broker | Người dùng + phiên này |
| Giữ `ZPOPMIN` thay vì đổi sang Lua | `ZRANGEBYSCORE` + `ZREM` không nguyên tử | Kiểm chứng code thật `crates/apex-sla-rs/src/queue.rs` |
| Cam kết độ trễ `< 10ms` end-to-end | `UPDATE leads` + WAL fsync tốn 2–8ms | Kiểm chứng code thật `crates/apex-routing-rs` |
| `services/leads` là Single Owner DDL của `leads` | Tránh phải biên dịch lại 3 crate Rust mỗi lần đổi schema | Người dùng + `docs/10` |
| `ip_address String` + `ip_address_v6 Nullable(IPv6) MATERIALIZED` | Kiểu `IPv6` từ chối chuỗi rỗng → hỏng cả lô ghi | Kiểm chứng live trên ClickHouse 24.8 |
| `chuan_hoa_json()` trước khi ghi ClickHouse | PostgreSQL `jsonb::text` khác Go về khoảng trắng | Phát hiện qua kiểm thử tích hợp |
