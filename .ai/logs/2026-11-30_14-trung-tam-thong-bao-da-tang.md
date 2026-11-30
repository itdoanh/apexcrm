# NHẬT KÝ PHIÊN 14: TRUNG TÂM THÔNG BÁO ĐA TẦNG (BACKEND)

- Ngày: 2026-11-30
- Trạng thái: Hoàn tất
- Phạm vi: `crates/apex-notify-rs` (Rust: phân giải chính sách 3 tầng + bộ gom tin
  chống bão), `services/notify` (Go: API Trung tâm Thông báo, badge Valkey, hub
  WebSocket), `services/notify/migrations/0001_notification.sql`.

## 1. Yêu cầu của người dùng

- "Continue with the questionnaire results." (tiếp nối phiên trước).

Phiên này tiếp tục hạng mục **Trung tâm Thông báo Đa tầng** (`yeucau.md` §8,
`docs/05`) — hạng mục backend cuối cùng còn nợ trong Giai đoạn 1, theo ghi chú
mục 6 của nhật ký phiên 13.

## 2. Cách hiểu và quyết định

### 2.1 Phạm vi đã chốt

Theo `docs/05` checklist và `yeucau.md` §8:

- Rust `apex-notify-rs`: bộ phân giải chính sách 3 tầng, consumer Kafka, bộ gom
  tin (Digest) theo cửa sổ trượt, giao tức thời.
- Migration `0001_notification.sql`: 7 bảng của Trung tâm Thông báo.
- Go `services/notify`: REST API, badge đếm chưa đọc (Valkey), hub WebSocket,
  relay outbox → Kafka.

### 2.2 Quyết định thiết kế

- **DB riêng cho service Notify.** Bảng `notification_policies` tham chiếu
  `target_org_path` (ltree) và `target_user_id` (UUID thuộc) mà không có khoá
  ngoại tới IAM, vì mỗi service một DB riêng. Điều này ghi rõ trong phần đầu
  file migration.
- **Hai mô hình fan-out** (đúng `docs/05` §2.2):
  - `notification_broadcasts`: lưu 1 bản ghi, đánh dấu đã đọc ghi khi người
    dùng bấm đọc (`notification_broadcast_reads`) — fan-out **on read**.
  - `user_notifications`: ghi ngay khi sự kiện xảy ra — fan-out **on write**.
- **Ràng buộc UNIQUE NULL-safe** dùng `NULLS NOT DISTINCT` (PostgreSQL 15+)
  thay vì biểu thức `COALESCE` như `docs/05` gợi ý. Lý do: `COALESCE` trong
  ràng buộc UNIQUE không tạo được index (chỉ expression index mới dùng được),
  còn `NULLS NOT DISTINCT` có index B-tree thật. Hành vi tương đương.
- **REALTIME không ghi vào `notification_events`.** Nếu ghi, bộ gom sẽ tạo thêm
  một thông báo trùng. `giao_ngay.rs` ghi thẳng vào `user_notifications` và
  phát outbox `crm.notifications.created`.
- **Sự kiện bắt buộc** (`LEAD_ASSIGNED_TO_ME`, `PAYROLL_LOCKED`,
  `SLA_COMPLIANCE_ALERT`, `LEAD_RECLAIMED_TO_POOL`) không được tắt; riêng
  `LEAD_ASSIGNED_TO_ME` luôn `REALTIME` và bật âm thanh ("5 phút vàng").
- **Badge trên topbar** đọc từ Valkey (hash `notif:unread:{user_id}`), đồng bộ
  với PostgreSQL `user_notification_unread_counts`. Nguồn sự thật vẫn là
  PostgreSQL: `UnreadCounts` **đếm lại** từ `user_notifications` để bảng đếm
  không bao giờ lệch.
- **WebSocket** dùng namespace `notify` (`docs/07` §5), xác thực bằng Bearer
  token ở query string vì trình duyệt không cho gửi header tùy biện trong
  WebSocket.

### 2.3 Xử lý sự kiện "mồ côi" (orphan)

`docs/05` §3.2 yêu cầu: Aggregator phải quét theo cửa sổ tối thiểu 2 giờ, và
nếu thấy sự kiện đã quá hạn cửa sổ gom thì tạo thông báo ngay với số lượng
thực tế. Đã hiện thực trong `gom_nhom()`: quét theo cửa sổ gom trước; nếu rỗng
thì quét lại theo cửa sổ tối thiểu 2 giờ.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Đọc lại `yeucau.md` §8, `docs/05`, đánh giá trạng thái | Xong |
| 2 | Migration `0001_notification.sql` | Xong |
| 3 | Crate `apex-notify-rs`: chính sách 3 tầng, gom tin, giao tức thời, consumer | Xong |
| 4 | Go `services/notify`: domain, service, repository, HTTP API, WebSocket | Xong |
| 5 | Test tích hợp Go (HTTP API + PostgreSQL thật) | Xong |
| 6 | Test tích hợp Rust (PostgreSQL thật) | Xong |
| 7 | Kiểm chứng: fmt, vet, clippy, race test, cargo test, gitleaks | Xong |
| 8 | Nhật ký, commit, đồng bộ remote | Xong |

## 4. Nhật ký thực hiện

### 4.1 Migration `0001_notification.sql`

Bảy bảng: `notification_policies`, `notification_broadcasts`,
`notification_broadcast_reads`, `user_notifications`, `notification_events`,
`user_notification_unread_counts`, `outbox_events`.

Chưa partition `user_notifications` (ước tính < 5 triệu dòng/năm), đã ghi
rõ điều kiện chuyển sang `PARTITION BY RANGE (created_at)` theo tháng khi vượt
~20 triệu dòng, cùng hệ quả phải bỏ khoá ngoại và thêm cột partition vào
khoá chính.

### 4.2 Crate `apex-notify-rs`

- `src/chinh_sach.rs`: bảng chính sách 3 tầng, `CheDoGiao`, `Kenh`,
  `phan_giai()` (thứ tự tầng 1 → 2 → 3, có xử lý khoá cấp dưới và sự kiện bắt
  buộc), `doc_su_kien_cho_gom()`.
- `src/gom_tin.rs`: `quet_nhom_can_gom()`, `gom_nhom()`, `tao_thong_bao()`,
  `tang_dem_chua_doc()`, `tom_tat_thong_bao()` (cách diễn đạt riêng cho từng
  loại mã sự kiện), `danh_muc_thong_bao()`, `uu_tien_thong_bao()`,
  `duong_dan_hanh_dong()`.
- `src/giao_ngay.rs`: giao REALTIME — ghi `user_notifications` + outbox
  `crm.notifications.created` trong cùng một transaction.
- `src/consumer.rs`: giải mã 5 loại sự kiện nguồn
  (`crm.leads.distributed`, `crm.leads.lead_created`, `crm.sla.notify_owner`,
  `crm.sla.notify_manager`, `crm.sla.lead_reclaimed`), `xu_ly_su_kien()` định
  tuyến REALTIME / gom tin / OFF.
- `src/bin/notify.rs`: lệnh chạy, vòng quét gom tin chạy song song consumer.

### 4.3 Go `services/notify`

- `internal/domain`: `notification.go` (kiểu nghiệp vụ), `catalog.go` (7 danh
  mục, mã sự kiện, `CategoryForEvent` / `PriorityForEvent` là nguồn sự thật
  duy nhất dùng chung với Rust), `policy.go` (`ResolvePolicy` thuần tuý, phân
  giải 3 tầng), `actor.go` (quyền theo cấp bậc và nhánh).
- `internal/service`: `notification.go` (danh sách/chi tiết/đã đọc/ghim/xoá,
  badge, broadcast), `policy.go` (CRUD chính sách + tổng hợp hiệu lực),
  `ports.go` (cổng `Repository`/`Tx`/`BadgeCache`/`PushSender`), `cursor.go`
  (keyset pagination).
- `internal/repository/store.go`: hiện thực cổng trên PostgreSQL bằng pgx.
- `internal/transport/httpapi`: xác minh JWT, middleware, lỗi theo RFC 9457,
  DTO, handler, router, WebSocket.
- `internal/platform`: `config`, `clock`, `ids` (UUIDv7), `db/migrate`,
  `relay` (outbox → Kafka), `kafka`, `valkeycache` (badge), `wshub` (hub
  WebSocket), `testdb`.
- `cmd/server/main.go`: kết nối PostgreSQL/Valkey/Kafka, migration, relay,
  HTTP + WebSocket.

### 4.4 Sửa lỗi phát hiện khi kiểm chứng

1. **`read_at` kiểu text**: `CASE WHEN $2 THEN $3 ELSE NULL END` khiến PostgreSQL
   không suy ra được kiểu, báo `column "read_at" is of type timestamp with time
   zone but expression is of type text`. Sửa: ép `$3::timestamptz`.
2. **`created_at`/`updated_at` của chính sách khai báo `string`**: pgx không quét
   được `timestamptz` vào `*string`. Sửa: đổi `domain.Policy.CreatedAt`/
   `UpdatedAt` và `policyDTO` sang `time.Time`.
3. **`nlevel(target_org_path)` NULL**: chính sách toàn hệ thống và cá nhân có
   `target_org_path` NULL nên `nlevel` trả NULL, không quét được vào `*int`.
   Sửa: `COALESCE(nlevel(target_org_path), 0)`.
4. **`conn busy` khi đọc danh sách broadcast**: truy vấn cờ "đã đọc" chạy
   trong lúc con trỏ kết quả của truy vấn danh sách còn mở. Sửa: đóng con trỏ
   kết quả trước, rồi mới chạy vòng lặp truy vấn cờ "đã đọc".
5. **Test Rust "bắt sự kiện mồ côi qua hạn cửa sổ" trượt**: `quet_mot_vong`
   quét **tất cả** mã sự kiện nên các test chạy song song tranh nhau cùng
   bảng đếm. Sửa: thêm `quet_mot_vong_theo_ma_su_kien()` để mỗi test chỉ quét
   mã sự kiện riêng, đồng thời mã sự kiện của test phải là mã **thật** trong
   danh mục khi kiểm tra cột đếm theo danh mục (`MANUAL_DATA_ARRIVED`).
6. **Clippy chặn `expect()` trong test**: crate sản xuất có
   `#![deny(clippy::unwrap_used, clippy::expect_used)]`. Sửa: thêm
   `#[allow(clippy::expect_used)]` cho module `#[cfg(test)]` của `consumer.rs`
   (làm đúng như `apex-sla-rs/src/rule.rs`), và `#[allow(clippy::too_many_arguments)]`
   cho hàm `dat_chinh_sach` trong test tích hợp.
7. **Lỗ hổng `gorilla/websocket` (GO-2026-6278)**: `govulncheck` phát hiện
   `v1.5.3` dùng PRNG yếu sinh mask key WebSocket. Sửa: nâng cấp lên
   `v1.5.4-0.20240701034025-d67f41855da4`, chạy `go mod tidy`, xác nhận
   `govulncheck` sạch. Chi tiết ở mục 6.1.
8. **`golangci-lint` chặn 2 lỗi**: `errcheck` bỏ qua lỗi của `defer cache.Close()`
   trong `cmd/server/main.go`; `staticcheck` QF1001 đề xuất De Morgan trong
   `ValidateEventCode`. Sửa cả hai, hành vi không đổi. Chi tiết ở mục 6.2.

## 5. Kiểm chứng

Tất cả lệnh chạy tại `C:\code\apexcrm`, ngày 2026-11-30, dùng PostgreSQL thật cho
test tích hợp.

### 5.1 Rust (`crates/`)

| Lệnh | Kết quả |
|---|---|
| `cargo fmt --all -- --check` | Sạch (exit 0) |
| `cargo clippy --workspace --all-targets -- -D warnings` | Sạch (exit 0) |
| `cargo test --workspace -- --test-threads=1` | exit 0 — toàn bộ 20 test target đều `ok`, **0 failed**. Riêng `apex-notify-rs` (integration) **12 passed; 0 failed** |
| `cargo audit` | exit 0 — **không có lỗ hổng**. Chỉ 3 cảnh báo `unmaintained` (`chrono` 0.4.45, `chrono-tz` 0.10.4, `rustls-pemfile` 2.2.0) |

Ghi chú về `cargo audit`: `chrono` là phụ thuộc trực tiếp của `apex-notify-rs` (dùng
`DateTime`/`Duration`/`Utc`) và cũng đã dùng sẵn ở `apex-audit-rs`, `apex-pool-rs`,
`apex-sla-rs` — cảnh báo là có sẵn từ trước, không phải do phiên này thêm vào.
`chrono-tz` không nằm trong cây phụ thuộc của `apex-notify-rs` (chỉ thuộc
`apex-sla-rs`). `rustls-pemfile` đi qua `samsa` 0.1.8 (client Kafka dùng chung của cả
workspace). Cả ba là cảnh báo "không còn bảo trì", không phải lỗ hổng bảo mật, và
`cargo audit` trả exit 0.

### 5.2 Go (`services/notify/`)

| Lệnh | Kết quả |
|---|---|
| `gofmt -l .` | Không có file nào cần format (sạch) |
| `go build ./...` | exit 0 |
| `go vet ./...` | Sạch (exit 0) |
| `golangci-lint run ./...` | `0 issues` (exit 0) |
| `go test -race ./...` | exit 0 — `internal/domain` ok, `internal/transport/httpapi` **ok 6.586s**, 0 failed |
| `govulncheck ./...` | exit 0 — `No vulnerabilities found`, 0 symbol bị ảnh hưởng |

### 5.3 Quét bí mật và mã hóa

| Lệnh | Kết quả |
|---|---|
| `gitleaks dir services/notify` | `no leaks found` |
| `gitleaks dir crates/apex-notify-rs` | `no leaks found` |
| `gitleaks git --log-opts="--all"` (cả lịch sử 41 commit) | `no leaks found` |
| Kiểm tra BOM UTF-8 trên toàn bộ file mới | Không có file nào có BOM |
| Kiểm tra xuống dòng CRLF | Không có file nào dùng CRLF |
| Kiểm tra mojibake (regex `\u00C3\u00C4`, `\uFFFD`, ...) | Không có kết quả khớp |

Đã đọc lại nội dung tiếng Việt có dấu trong file đã sửa để chắc chắn hiển thị
đúng ("Người dùng", "đóng kết nối Valkey không thành công", "mã sự kiện chỉ chứa
chữ in hoa, số và gạch dưới").

### 5.4 Kiểm tra bổ sung theo skill 08

- Không còn `TODO` / `FIXME` / `XXX` / `dbg!` / `println!` trong code sản xuất của
  `services/notify` và `crates/apex-notify-rs`. `eprintln!` duy nhất nằm trong
  `bin/notify.rs` để báo lỗi khởi động, là đường xử lý lỗi có chủ đích.
- Không có `fmt.Println` trong Go.
- SQL đều dùng tham số hóa (`$1`, `$2`, ...) qua pgx, không nối chuỗi.

## 6. Việc còn lại và rủi ro

### 6.1 Lỗ hổng đã phát hiện và khắc phục trong phiên này

**GO-2026-6278 — `gorilla/websocket` dùng PRNG yếu cho mask key WebSocket.**
Phát hiện bởi `govulncheck ./...` trong `services/notify`. Phiên bản `v1.5.3` bị
ảnh hưởng; bản vá là `v1.5.4-0.20240701034025-d67f41855da4` (pseudo-version, vì
chưa có bản phát hành tag). Đã nâng cấp:

```
go get github.com/gorilla/websocket@v1.5.4-0.20240701034025-d67f41855da4
go mod tidy
```

Sau khi nâng cấp, `govulncheck ./...` trả `No vulnerabilities found`. `samsa` là
client Kafka thuần Rust nên không dùng `gorilla/websocket` — không có xung đột
phiên bản với các crate khác trong workspace. Đây là service đầu tiên dùng
`gorilla/websocket` trong dự án nên không có ảnh hưởng lan toả.

### 6.2 Lỗi lint đã sửa

1. `cmd/server/main.go`: `defer cache.Close()` bỏ qua giá trị lỗi (`errcheck`).
   Sửa: bọc trong closure, ghi log khi đóng kết nối Valkey thất bại.
2. `internal/domain/notification.go`: `ValidateEventCode` dùng điều kiện phủ định
   kép, `staticcheck` (QF1001) đề xuất dùng De Morgan. Sửa: đảo thành so sánh
   trực tiếp `(r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_'`. Hành vi
   không đổi.

### 6.3 Rủi ro còn lại

- **`notification_broadcasts` chưa có phân vùng theo thời gian.** Bảng này chỉ
  lưu một bản ghi cho mỗi lần phát thông báo hàng loạt (fan-out khi đọc) nên
  tăng trưởng chậm hơn nhiều so với `user_notifications`. Chưa partition.
- **`user_notifications` chưa partition.** Điều kiện chuyển sang
  `PARTITION BY RANGE (created_at)` theo tháng khi vượt ~20 triệu dòng, kèm hệ quả
  phải bỏ khoá ngoại và thêm cột partition vào khoá chính. Đã ghi trong phần đầu
  file migration.
- **Chưa có đường cấu hình chính sách từ hệ thống tổ chức.** `target_org_path`
  dùng kiểu `ltree` và `target_user_id` là UUID thuộc, nhưng service Notify có
  database riêng nên không có khoá ngoại tới IAM. Hiện tại chính sách được tạo
  qua API bằng UUID thuộc do người dùng gõ; chưa có bước ánh xạ từ cây tổ chức
  của IAM sang `ltree`. Việc này cần trao đổi với đội IAM, xem mục 6.4.
- **Bộ gom tin chưa có bộ hẹn giờ phân tán.** Vòng quét `DIGEST_5M` / `DIGEST_15M`
  / `DIGEST_HOURLY` chạy trong một tiến trình `apex-notify-rs`. Khi chạy nhiều bản
  sao, mỗi bản sao đều quét và có thể tạo thông báo trùng. Cần khoá phân tán
  (advisory lock theo mức gom, hoặc chuyển sang lịch bật Kafka) trước khi
  chạy nhiều bản sao. Hiện trạng phù hợp với môi trường một broker Kafka.
- **Chưa có test cho hub WebSocket.** `wshub` chưa có file test riêng; hiện mới
  kiểm chứng gián tiếp qua test HTTP API của service. Nên bổ sung test kết nối
  thật khi tách `wshub` ra khỏi `services/notify` hoặc khi bổ sung tính năng
  gửi hàng loạt.
- **`chrono` và `chrono-tz` không còn được bảo trì.** Cảnh báo `RUSTSEC-2026-0543`
  và `RUSTSEC-2026-0555`. Chưa có bản thay thế ổn định để chuyển sang; cần theo
  dõi và lên kế hoạch thay thế khi có sản phẩm thay thế chính thức.
- **`samsa` 0.1.8 kéo theo `ruzstd` 0.8.3** (`RUSTSEC-2026-0344`) đã được ignore
  có chủ đích trong `crates/.cargo/audit.toml`. Lý do và điều kiện bỏ ignore đã
  ghi trong file cấu hình đó.

### 6.4 Câu hỏi cần người dùng quyết

1. **Ánh xạ cây tổ chức:** service Notify có database riêng, không có khoá ngoại
   tới IAM. Có hai lựa chọn: (a) IAM phát event `crm.iam.org_path_changed` và
   service Notify tự đồng bộ cây `ltree` qua consumer Kafka; (b) Notify gọi IAM
   qua HTTP để tra cây đường dẫn khi cần. Cần người dùng chọn hướng.
2. **Chống gom trùng khi chạy nhiều bản sao:** dùng PostgreSQL advisory lock theo
   mức gom hay chuyển sang lịch bật Kafka (`crm.notify.digest.5m`, `.15m`, `.hourly`)?
   Đề xuất: advisory lock, ít thay đổi hơn và giữ được ngữ nghĩa "gom đúng mốc
   thời gian".
3. **Ngưỡng partition `user_notifications`:** hiện ghi 20 triệu dòng, có muốn đặt
   thấp hơn để chia nhỏ sớm không?

### 6.5 Phần chưa làm trong phiên này

- **Chưa có frontend.** `docs/05` mô tả badge trên topbar và hộp thông báo, nhưng
  phiên này chỉ làm backend theo `yeucau.md` §8 và §11.1. Frontend React chưa
  được động tới.
- **Chưa có seed chính sách mặc định.** Chưa có lệnh tạo sẵn chính sách tầng 1
  (mặc định toàn hệ thống). Cần quyết định nội dung mặc định trước khi seed.

## 7. Commit và đồng bộ remote

| Mục | Kết quả |
|---|---|
| Commit trên `main` | `3a2b8af` — `feat(notify): triển khai Trung tâm Thông báo Đa tầng` (44 file, 8243 dòng thêm) |
| Danh tính commit | `itdoanh <157219955+itdoanh@users.noreply.github.com>` — khớp yêu cầu remote `itdoanh` |
| Commit `public` | `fd2392e` — `Đồng bộ từ main (3a2b8af): ...`, đứng tên `apexfintech` |
| Đẩy `itdoanh` | `main:main` → thành công (`git ls-remote itdoanh main` = `3a2b8af`) |
| Đẩy `apexfintech` | `public:main` → thành công (`git ls-remote apexfintech main` = `fd2392e`) |
| Working tree | Sạch sau khi đồng bộ |

Trước khi đẩy đã chạy `python scripts/sync_remotes.py --dry-run` để xác nhận cây
lọc gồm 225 file, có đủ toàn bộ `services/notify` và `crates/apex-notify-rs`, và
không chứa `.ai/`, `.cursor/`, `AGENTS.md`, `docs/PENDING-QUESTIONS.md`,
`docs/PENDING-QUESTIONS-DE-XUAT.md`.

Ngoài ra đã chuẩn hoá `crates/Cargo.toml` từ CRLF về LF trước khi commit để khớp
`.gitattributes`.

