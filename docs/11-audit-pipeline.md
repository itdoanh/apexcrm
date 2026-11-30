# 11. ĐƯỜNG ỐNG NHẬT KÝ BẤT BIẾN (AUDIT PIPELINE)

> Phạm vi: Phân hệ 8 của `docs/06-technology-stack.md`, thực hiện `yeucau.md` §4
> "HỆ THỐNG AUDIT LOG TOÀN DIỆN (ZERO-OMISSION AUDIT ARCHITECTURE)".
>
> Cập nhật lần cuối: 2026-11-30.

---

## 1. Vì sao bỏ chặng trung gian qua Kafka

Kiến trúc ban đầu của Phân hệ 8 có ba bước:

```text
Go API → outbox_audit_events → [relay Go] → Kafka crm.audit.events → [consumer Rust] → ClickHouse
```

Đánh giá lại trên góc độ vận hành thực tế, chặng trung gian này tốn kém mà
không đem lại lợi ích nào:

| Vấn đề | Chi tiết |
| --- | --- |
| Mã hóa/giải mã thừa | Sự kiện nằm ở cột kiểu rõ ràng (`text`, `jsonb`, `text[]`), nhưng lại được đóng gói thành JSON ở phía Go rồi giải mã lại ở phía Rust. Hai bên phải giữ đồng bộ một "hợp đồng phong bì" dù đã có thể đọc thẳng cột. |
| Broker chỉ để chuyển tiếp một loại sự kiện | Phải vận hành topic, phân vùng, retention, consumer group cho đúng một luồng dữ liệu đơn lẻ. |
| Độ trễ thêm một chặng | Ghi Kafka (fsync) rồi đọc lại Kafka. |
| Rủi ro cấu hình lệch | Broker tắt tự tạo topic, thiếu topic là sự kiện nằm lại trong outbox mà không bao giờ tới đích. |

Với nguyên tắc "Rust nuốt luồng dữ liệu" của kiến trúc, crate Rust đọc thẳng
outbox là hợp lý hơn: **một dịch vụ Rust duy nhất** vừa poll outbox vừa nén batch
bắn thẳng vào ClickHouse.

---

## 2. Kiến trúc sau khi gộp

```text
┌───────────────────────────────────────────────────────────────────────┐
│ services/leads (Go)                                                  │
│                                                                       │
│  Tầng 1: middleware telemetry  ──┐                                   │
│  Tầng 2: emit trong transaction ─┴─> INSERT outbox_audit_events      │
│                                      (cùng transaction nghiệp vụ)    │
└───────────────────────────────────┬───────────────────────────────────┘
                                    │  FOR UPDATE SKIP LOCKED
                                    ▼
┌───────────────────────────────────────────────────────────────────────┐
│ crates/apex-audit-rs (Rust, 100% Rust)                               │
│                                                                       │
│  BoDocOutbox.chay()                                                  │
│    ├─ đọc lô 500 dòng chưa ghi, khoá tới hết transaction            │
│    ├─ chuyển sang DongAuditLog (RowBinary)                            │
│    ├─ batch insert 1 lần vào ClickHouse                              │
│    └─ UPDATE published_at = NOW()  (chỉ sau khi ghi thành công)      │
└───────────────────────────────────┬───────────────────────────────────┘
                                    │ INSERT (RowBinary)
                                    ▼
┌───────────────────────────────────────────────────────────────────────┐
│ ClickHouse audit.audit_logs (MergeTree, APPEND-ONLY)                 │
│   PARTITION BY toYYYYMM(occurred_at) · TTL 7 năm                     │
│   Tài khoản apex_audit_writer: chỉ INSERT + SELECT                   │
└───────────────────────────────────────────────────────────────────────┘
```

**Không còn topic Kafka `crm.audit.events`.** Topic đã bị gỡ khỏi
`services/leads/internal/service/events.go` (không khai báo, không tạo).

---

## 3. Ba nguyên tắc bất biến được giữ nguyên

Gộp ngôn ngữ không được làm mất bất kỳ tính chất bất biến nào của `yeucau.md` §4.

### 3.1 Chỉ ghi, không sửa

- Crate `apex-audit-rs` **không chứa** lệnh `ALTER`, `UPDATE`, `DELETE` hay
  `DROP` nào với ClickHouse.
- Tài khoản ClickHouse `apex_audit_writer` chỉ có `INSERT` + `SELECT`
  (`infra/init/clickhouse/02-user-insert-only.sh`).
- Kiểm chứng bằng hành vi thật: `crates/apex-audit-rs/tests/audit_pipeline.rs`
  — `tai_khoan_ghi_khong_sua_duoc_du_lieu_nhat_ky` thử `ALTER TABLE ... DELETE`
  và `ALTER TABLE ... UPDATE` bằng đúng tài khoản ghi và khẳng định cả hai đều
  bị từ chối.

### 3.2 Không mất dòng (Zero-Omission)

- Tầng 2 ghi vào `outbox_audit_events` **trong cùng transaction** với nghiệp vụ
  (`services/leads/internal/audit/audit.go`), nên nghiệp vụ thành công là chắc
  chắn có dòng nhật ký.
- Rust chỉ đánh dấu `published_at = NOW()` **sau khi** lô đã ghi thành công
  vào ClickHouse. Ghi lỗi → transaction rollback → dòng được đọc lại ở vòng kế
  tiếp. Không mất dòng nào.
- Dòng không chuyển đổi được (ví dụ `actor_id` không phải UUID) bị ghi log
  rõ ràng thay vì bị bỏ qua trong im lặng.

### 3.3 Gom lô

- Lô mặc định 500 dòng (`AUDIT_BATCH_SIZE`), ghi bằng `RowBinary` trong **một**
  lệnh `INSERT`.
- `MergeTree` chỉ hiệu quả khi dữ liệu đến theo lô vì nó hợp nhất các phần
  (part) nhỏ thành phần lớn.

---

## 4. Cơ chế khoá nhiều bản sao chạy song song

Câu truy vấn đọc lô dùng `FOR UPDATE SKIP LOCKED`:

```sql
SELECT ... FROM outbox_audit_events
WHERE published_at IS NULL
ORDER BY id
LIMIT $1
FOR UPDATE SKIP LOCKED
```

- Mỗi bản sao giữ khoá dòng của riêng mình suốt thời gian ghi xuống
  ClickHouse.
- Bản sao khác `SKIP` sang dòng kế tiếp, nên không bao giờ ghi trùng.
- Sau khi ghi thành công, `UPDATE ... WHERE id = ANY($1)` đánh dấu đã ghi và
  transaction commit nhả khoá.

Transaction giữ khoá trong thời gian ghi ClickHouse là đánh đổi có chủ ý: lô
500 dòng ghi trong khoảng 10–50 ms, nên thời gian giữ khoá rất ngắn.

---

## 5. Hợp đồng dữ liệu

### 5.1 Nguồn: bảng `outbox_audit_events`

Do `services/leads/migrations/0010_outbox_audit_events.sql` định nghĩa.
`services/leads` là **chủ sở hữu duy nhất** của bảng này (xem
`docs/10-lead-schema-ownership.md`).

### 5.2 Ánh xạ cột → dòng ClickHouse

| Cột outbox | Kiểu | Cột ClickHouse | Ghi chú |
| --- | --- | --- | --- |
| `occurred_at` | `timestamptz` | `occurred_at DateTime64(3)` | Thời điểm hành động, không phải thời điểm ghi. |
| `event_id` | `uuid` | `event_id UUID` | Duy nhất, chống ghi trùng. |
| `event_type` | `varchar(64)` | `event_type LowCardinality(String)` | |
| `tree_id` | `bigint` | `tree_id Int64` | |
| `actor_type` | `varchar(20)` | `actor_type LowCardinality(String)` | `ADMIN` / `BUSINESS_USER` / `SYSTEM`. |
| `actor_id` | `uuid` (nullable) | `actor_id UUID` | Rỗng → UUID toàn số 0 (`UUID_HE_THONG`). |
| `actor_email` | `varchar(255)` | `actor_email String` | |
| `actor_org_path` | `ltree` (nullable) | `actor_org_path String` | |
| `action` | `varchar(64)` | `action LowCardinality(String)` | |
| `resource_type` | `varchar(40)` | `resource_type LowCardinality(String)` | |
| `resource_id` | `varchar(64)` | `resource_id String` | |
| `http_method` | `varchar(10)` | `http_method LowCardinality(String)` | Tầng 1. |
| `http_path` | `varchar(512)` | `http_path String` | Tầng 1. |
| `http_status` | `int` | `http_status UInt16` | Âm → `65535`. |
| `ip_address` | `varchar(45)` | `ip_address String` | Xem mục 5.4. |
| `user_agent` | `varchar(512)` | `user_agent String` | Tầng 1. |
| `device_id` | `varchar(128)` | `device_id String` | Tầng 1. |
| `before_state` | `jsonb` (nullable) | `before_json String` | Chuẩn hoá JSON. |
| `after_state` | `jsonb` (nullable) | `after_json String` | Chuẩn hoá JSON. |
| `changed_fields` | `text[]` | `changed_fields Array(String)` | |
| `risk_flag` | `smallint` | `risk_flag UInt8` | Âm → 0. |
| `latency_ms` | `int` | `latency_ms UInt32` | Âm → 0. |

### 5.3 Chuẩn hoá JSON (quan trọng cho Visual JSON Diff)

PostgreSQL ép `jsonb::text` ra chuỗi **có khoảng trắng** (`{"a": 1}`), còn Go
ghi ra **không có** (`{"a":1}`). Cùng một dữ liệu nhưng hai cách biểu diễn khác
nhau sẽ làm So sánh Trước/Sau hiển thị sai.

Vì vậy crate Rust chuẩn hoá trước khi ghi (`src/outbox.rs`, hàm
`chuan_hoa_json`): giải mã rồi mã hóa lại, cho ra **một** dạng duy nhất. Chuỗi
không phải JSON hợp lệ được giữ nguyên để không mất dữ liệu.

### 5.4 Cột IP: vì sao `String` chứ không phải `IPv6`

Người dùng di động Việt Nam (4G/5G Viettel, VNPT, MobiFone) được cấp IPv6
mặc định. Nếu cột có kiểu `IPv4`, một lô `INSERT` gặp IPv6 sẽ lỗi
`CANNOT_PARSE_IPV6` và **kẹt cả lô nhật ký**.

Kiểu `IPv6` (kể cả `Nullable(IPv6)`) cũng không dùng được vì không nhận chuỗi
rỗng, mà hệ thống ghi chuỗi rỗng khi không xác định được IP (request qua proxy
không có `X-Forwarded-For`, hay sự kiện tầng 2 không có ngữ cảnh truy cập).
Crate `clickhouse` ghi cột typed theo định dạng RowBinary dạng nhị phân nên
chuỗi rỗng cũng làm hỏng lô ghi.

Giải pháp là hai lớp:

```sql
ip_address     String,                                    -- cột lưu trữ chính
ip_address_v6  Nullable(IPv6) MATERIALIZED toIPv6OrNull(ip_address),  -- cột tính tự động
```

- `ip_address String`: nhận được cả IPv4 lẫn IPv6, kể cả chuỗi rỗng. Không bao
  giờ làm hỏng lô ghi.
- `ip_address_v6`: cho phép truy vấn và lọc theo địa chỉ dạng nhị phân, tự
  chuyển IPv4 thành dạng IPv4-mapped (`::ffff:a.b.c.d`). Chuỗi rỗng cho ra
  `NULL`.

Cột vật lý chỉ có `ip_address`; `ip_address_v6` do ClickHouse tự tính nên crate
Rust không ghi vào.

---

## 6. Cấu hình vận hành

### 6.1 Biến môi trường của crate `apex-audit-rs`

| Biến | Bắt buộc | Mặc định | Ý nghĩa |
| --- | --- | --- | --- |
| `AUDIT_DATABASE_URL` | Có | — | Chuỗi kết nối PostgreSQL chứa bảng `outbox_audit_events`. |
| `AUDIT_CLICKHOUSE_URL` | Có | — | Ví dụ `http://127.0.0.1:58123`. |
| `AUDIT_CLICKHOUSE_USER` | Không | `apex_audit_writer` | Tài khoản ghi. |
| `AUDIT_CLICKHOUSE_PASSWORD` | Có | — | Mật khẩu tài khoản ghi. |
| `AUDIT_CLICKHOUSE_DATABASE` | Không | `audit` | Database chứa bảng `audit_logs`. |
| `AUDIT_BATCH_SIZE` | Không | `500` | Số dòng tối đa trong một lô. |
| `AUDIT_POLL_INTERVAL_MS` | Không | `1000` | Chu kỳ quét outbox. |

> **Đã bỏ:** `AUDIT_KAFKA_BROKERS`, `AUDIT_KAFKA_GROUP`, `AUDIT_TOPIC`,
> `AUDIT_FLUSH_INTERVAL_MS` — không còn chặng trung gian qua Kafka.

### 6.2 Tài khoản ClickHouse

```sql
CREATE USER IF NOT EXISTS apex_audit_writer IDENTIFIED BY '<mật khẩu>';
GRANT INSERT ON audit.audit_logs TO apex_audit_writer;
GRANT SELECT ON audit.audit_logs TO apex_audit_writer;
```

Mật khẩu lấy từ biến môi trường `CLICKHOUSE_AUDIT_WRITER_PASSWORD`
(`infra/compose/docker-compose.yml`, `infra/compose/.env.example`), không nằm
trong repo.

---

## 7. Kiểm thử

### 7.1 Kiểm thử tích hợp (`crates/apex-audit-rs/tests/audit_pipeline.rs`)

Cần các biến môi trường:

| Biến | Ý nghĩa |
| --- | --- |
| `AUDIT_TEST_DATABASE_URL` | PostgreSQL có bảng `outbox_audit_events`. |
| `AUDIT_TEST_CLICKHOUSE_URL` | Địa chỉ ClickHouse. |
| `AUDIT_TEST_CLICKHOUSE_USER` / `..._PASSWORD` | Tài khoản quản trị, dùng đọc lại kết quả. |
| `AUDIT_TEST_CLICKHOUSE_WRITER_USER` / `..._PASSWORD` | Tài khoản chỉ có `INSERT` + `SELECT`. |

Hai kịch bản:

1. `dong_outbox_duoc_ghi_vao_clickhouse` — chèn dòng outbox thật, chạy bộ đọc
   một lô, kiểm chứng dòng xuất hiện trong ClickHouse **và** dòng outbox được
   đánh dấu `published_at`. Kiểm tra đầy đủ nội dung tầng 1 và tầng 2.
2. `tai_khoan_ghi_khong_sua_duoc_du_lieu_nhat_ky` — tài khoản ghi không được xoá
   hay sửa dữ liệu đã ghi.

### 7.2 Kiểm thử hợp đồng dữ liệu (`crates/apex-audit-rs/tests/hop_dong_du_lieu.rs`)

Fixture dùng chung `services/leads/internal/audit/testdata/event_contract.json`
được cả Go (`audit_test.go`) và Rust đọc. Một thay đổi định dạng ở một bên mà
quên bên kia sẽ làm hỏng **cả hai** bộ kiểm thử, thay vì làm hỏng im lặng đường
ống nhật ký.

### 7.3 Kiểm thử Go (`services/leads/internal/transport/httpapi/audit_test.go`)

Kiểm chứng tầng 1 (mọi yêu cầu HTTP đều có dòng nhật ký, kể cả 401/403) và
tầng 2 (`before_state` / `after_state` / `changed_fields` nằm trong cùng
transaction với nghiệp vụ; nghiệp vụ rollback thì không có dòng tầng 2).

---

## 8. Ảnh hưởng tới các phần khác

| Phần | Thay đổi |
| --- | --- |
| `services/leads/internal/service/events.go` | Gỡ hằng `TopicAudit` và khỏi `EventTopics()`. |
| `services/leads/internal/repository/audit.go` | Gỡ `AuditSource` (nguồn outbox cho relay Kafka) và `ProcessBatch`. |
| `services/leads/cmd/server/main.go` | Gỡ goroutine relay nhật ký kiểm toán. |
| `services/leads/internal/audit/audit.go` | Gỡ hằng `Topic`. |
| `crates/apex-audit-rs/Cargo.toml` | Gỡ `samsa` (Kafka client), thêm `sqlx`. |
| `crates/apex-audit-rs/src/consumer.rs` | **Đã xoá** — thay bằng `src/outbox.rs`. |
| `crates/Cargo.toml` | Không đổi (crate `apex-audit-rs` vẫn còn, chỉ đổi nội bộ). |

Bảng `outbox_audit_events` và bảng ClickHouse `audit.audit_logs` **không đổi**
cấu trúc, nên dữ liệu đã ghi vẫn đọc được bình thường.

---

## 9. Câu hỏi còn mở

Không có. `docs/PENDING-QUESTIONS.md` đã chốt đủ 23/23 câu hỏi, và việc gộp
Phân hệ 8 là đề xuất kỹ thuật do người dùng nêu, không mở câu hỏi nghiệp vụ
mới.
