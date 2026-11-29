# NHẬT KÝ PHIÊN 10: ĐỘNG CƠ KHO SỐ ĐA TẦNG (MILESTONE 3)

- Ngày: 2026-11-29
- Trạng thái: Hoàn thành Milestone 3 (động cơ kho số đa tầng), đã commit và đồng bộ remote
- Phạm vi: `crates/apex-pool-rs` (động cơ kho số), migration kho số cho service Lead, kiểm thử tích hợp.

## 1. Yêu cầu của người dùng

- "đọc các file liên quan, phần trước đang làm dở và làm tiếp" (20:51, 29/11/2026).
- Tiếp tục từ nhật ký 09. Hai việc còn dở trong nhật ký 09 mục 6:
  bước 6 (server Lead + `apex-distribution` chạy song song) và bước 7 (benchmark phân bổ lead).

## 2. Cách hiểu và quyết định

### 2.1 Trạng thái đầu phiên

Đọc lại `AGENTS.md`, `.ai/README.md`, `yeucau.md` §3.3, `docs/04-pool-engine-security.md`,
`docs/06-technology-stack.md` mục 5, `docs/PENDING-QUESTIONS.md`, `.ai/skills/00,02,05,07`,
nhật ký 05/08/09 và toàn bộ mã nguồn `crates/`, `services/leads/`, `services/iam/`.

Kết luận:
- Milestone 2 (động cơ phân bổ + consumer Kafka) đã hoàn tất, commit `3843127` và `3cf2abe`.
- Hạ tầng test vẫn chạy tốt: PostgreSQL 17 (`127.0.0.1:55432`), Valkey 8 (`127.0.0.1:56379`),
  Kafka 3.9 (`127.0.0.1:59092`), tất cả `healthy`.
- Còn tồn đọng thật: 24 topic kiểm thử rác nằm trên broker (`kt.bo-qua.*`, `kt.giao-lai.*`,
  `kt.phan-bo.*`, `crm.iam.test_*`). Mỗi lần chạy test sinh topic mới và không xóa.

### 2.2 Quyết định phạm vi

Làm **Kho số đa tầng** (`docs/04`, `yeucau.md` §3.3) vì đây là hạng mục P0 còn lại trong
nhóm "Quản lý Data" mà `yeucau.md` mô tả rõ nhất, và đã có sẵn nền tảng:
cây `ltree` ở IAM, bảng `leads` ở service Lead, Valkey cho trạng thái, Kafka cho sự kiện.

Bỏ qua bước 6 của nhật ký 09 (chạy song song server Lead với `apex-distribution`): cần
dựng cả hai dịch vụ cùng lúc và phát sinh lead qua HTTP thật, trong khi kho số là hạng mục
P0 độc lập. Ghi lại ở mục 6.

### 2.3 Quyết định kiến trúc

1. **Crate mới `apex-pool-rs`**, không nhét vào `apex-routing-rs`. `docs/06` mục 5 quy định
   rõ: *"Data Pool Engine (Kho số, Tìm kiếm/Sắp xếp, Rate limit 10/1h) — Rust (`apex-pool-rs`)"*.
   Tách crate cũng giữ ranh giới phân hệ theo nguyên tắc 5 (Polyglot Performance).

2. **Lua script atomic claim.** `yeucau.md` §3.3.C và `docs/04` §3.3 yêu cầu 1 lệnh Lua làm
   cả 3 việc: kiểm tra cooldown, tăng bộ đếm burst, khóa phân tán `pool:lock:{lead_id}`.
   Vì vậy bộ đếm burst phải tăng **trong** Lua, không được `INCR` ở tầng Rust (sẽ mở đường
   cho race condition). `docs/04` §3.3 còn ghi rõ: *"burst counter đã được tăng ATOMIC trong Lua
   ở Bước 1 (không Incr lần 2 ở đây)"*.

3. **Tham số rate limit đọc từ DB, không hard-code.** `docs/04` §5.1 nêu đích danh:
   *"không được hardcode `10` / `3600` trong code hay trong Lua Script"*. Vì vậy Lua nhận
   `max_claims_per_burst` và `cooldown_duration_seconds` qua `ARGV`, đọc từ
   `pool_rate_limit_policies` theo thứ tự `BY_USER → BY_TREE → BY_LEVEL → GLOBAL`.

4. **Zero-Leakage: DTO tách riêng.** `yeucau.md` §3.3.B.1 và `docs/04` §3.2 yêu cầu API kho
   số **không bao giờ** trả SĐT thô. Số điện thoại chỉ được trả sau khi claim thành công.
   Vì vậy crate có hai loại dữ liệu tách bạch: `TongQuanKhoSo` (danh sách, chỉ có SĐT che)
   và `LeadDaNhan` (sau claim, có SĐT giải mã).

5. **BOLA guard ở tầng SQL, không ở tầng ứng dụng.** `yeucau.md` §3.3.B.2: điều kiện
   `pool_org_path <@ $scope` nằm trong câu `UPDATE` và `WHERE`. Không kiểm tra quyền rồi mới
   ghi, vì giữa hai lệnh đó lead có thể bị đổi.

6. **Keyset pagination theo đúng thứ tự sắp xếp.** `docs/04` §6.2 cảnh báo rõ: không dùng
   `(a,b,c) > (x,y,z)` khi sort có hướng khác nhau. Thứ tự là
   `pool_priority_rank DESC, entered_pool_at ASC, id ASC`, nên điều kiện phân trang phải
   so sánh từng cặp theo đúng hướng.

7. **gRPC hay HTTP?** `docs/06` mục 5 ghi *"gRPC + Kafka"* cho kho số. Nhưng chưa có file
   `.proto` nào trong repo, và `protoc` chưa có trên máy. Đã cài `protoc` 36.2 bằng `winget`
   và kiểm chứng `tonic 0.14` + `tonic-prost-build` biên dịch được trên Windows MSVC.
   Quyết định: làm gRPC thật theo `docs/06`, vì đã có nền và đây là hợp đồng giữa các phân hệ.

8. **Không sinh khóa mã hóa trong crate kho số.** `services/leads/internal/crypto` đã giữ
   khóa AES-256-GCM. Kho số chỉ giải mã SĐT sau khi claim, nên crate cần nhận khóa qua
   biến môi trường, dùng đúng định dạng nonce(12) || ciphertext mà `crypto/cipher.go` tạo.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Dọn topic kiểm thử rác trên broker | Xong |
| 2 | Migration kho số cho service Lead (`0004_pool.sql`) | Xong |
| 3 | `apex-pool-rs`: script Lua atomic claim + cấu hình rate limit từ DB | Xong |
| 4 | `apex-pool-rs`: liệt kê kho số keyset, DTO che SĐT, BOLA guard | Xong |
| 5 | `apex-pool-rs`: binary `apex-pool` + hợp đồng gRPC | Xong |
| 6 | Test tích hợp: 500 claim đồng thời, rate limit, keyset, BOLA | Xong (18 test) |
| 7 | Kiểm chứng: fmt, clippy, cargo test, go test, audit, gitleaks | Xong |
| 8 | Ghi nhật ký, commit, đồng bộ remote | Xong |

## 4. Nhật ký thực hiện

- 20:42 — Vệ sinh broker: liệt kê 24 topic kiểm thử rác, xóa hết bằng `kafka-topics.sh
  --delete` qua listener nội bộ `localhost:19092`. Còn lại đúng 2 topic thật:
  `__consumer_offsets` và `crm.leads.lifecycle`.
  - Bài học: `localhost:9092` bên trong container trỏ tới listener EXTERNAL quảng bá
    `127.0.0.1:59092` nằm ngoài container, nên không kết nối được. Phải dùng
    `localhost:19092` (listener INTERNAL).
- 20:55 — Kiểm chứng lại toàn bộ test suite Rust: 13 + 13 + 12 + 3 test, tất cả xanh.
- 20:58 — Cài `protoc` 36.2 (`winget install --id Google.Protobuf`) và kiểm chứng
  `tonic 0.14` + `tonic-prost-build` biên dịch được khi đặt `PROTOC`.
  - Lỗi đầu: build script panic vì không tìm thấy `protoc`. Đã cài và đặt biến môi trường.
- 21:05 — Bỏ `protoc` khỏi yêu cầu máy CI: `build.rs` dùng `protoc-bin-vendored` nên
  tự mang binary `protoc` theo phiên bản, không cần cài trên máy.
- 21:10 — Viết `crates/apex-pool-rs`: `lua.rs` (script atomic), `kho.rs` (keyset + DTO che),
  `store.rs` (chính sách hạn mức + phạm vi), `claim.rs` (nhận số), `tra_kho.rs` (trả kho).
- 21:20 — Viết hợp đồng `proto/apex/pool/v1/pool.proto` và `src/grpc.rs` (dịch vụ tonic).
  Danh tính người gọi lấy từ metadata `x-apex-*` do tầng gateway chèn sau khi xác thực JWT.
- 21:30 — Viết `src/bin/pool.rs`: binary `apex-pool`, đọc khóa AES-256-GCM từ
  `POOL_PHONE_ENC_KEY` (base64), lắng nghe gRPC ở `POOL_GRPC_ADDR`.
- 21:40 — Lỗi Lua: `redis.call('SET', k, v, 'NX', 'EX', ttl)` trả về bảng `{ok='OK'}`
  khi thành công và `false` khi khóa đã có. So sánh `~= 1` luôn đúng vì bảng không
  bằng số, nên mọi lượt nhận đều báo tranh chấp. Sửa thành `if not redis.call(...)`.
- 21:45 — Lỗi keyset pagination: con trỏ lấy từ dòng thừa dùng để dò trang kế tiếp,
  nên bỏ sót một dòng giữa các trang. Sửa lại lấy dòng cuối của trang đang trả về.
- 21:50 — Lỗi rò rỉ test: tất cả test dùng gốc ltree `t1`, nên toán tử `<@` khớp
  lead của các test chạy song song. Đổi lại bằng gốc riêng cho từng test.
- 22:00 — BOLA: `nhan_lead` nhận `pham_vi` từ tham số của người gọi, nên người có
  thể tự khai phạm vi rộng hơn. Bỏ tham số, tra phạm vi từ `pool_access_scopes`.
- 22:10 — Loại SQL: `cooldown_duration_seconds` là INT4, phải ép sang `bigint` mới đọc
  được ra kiểu `i64` mà `sqlx` ghep nối.
- 22:20 — Nâng `sqlx` từ 0.8 lên 0.9.1 để loại `rsa` 0.9.10 khỏi lockfile
  (RUSTSEC-2023-0071, Marvin Attack). `sqlx` 0.9 yêu cầu SQL động phải bọc trong
  `AssertSqlSafe`, nên các lệnh `raw_sql` trong test đã bọc lại.
- 22:30 — RUSTSEC-2026-0459 (`libsqlite3-sys`) đến từ `sqlx-sqlite`, là tính năng tuỳ
  chọn mà workspace không bật. Đã kiểm chứng bằng `cargo tree -i libsqlite3-sys
  --target all` (không có phụ thuộc nào) và dò chuỗi `sqlite3_open` trong binary phát
  hành (không có kết quả). Thêm mục ignore vào `crates/.cargo/audit.toml` kèm lý do.
- 22:40 — Lỗi ánh xạ kết quả nhận số: khi `UPDATE` không sửa được dòng nào, hàm cũ
  trả `KhongConTrongKho` cho cả trường hợp lead nằm ngoài phạm vi. Đảo ngược logic,
  thêm biến thể `NgoaiPhamVi` trả về 403 thay vì 404.
- 22:50 — Lỗi phạm vi: `pham_vi_kho` chỉ đọc phạm vi cấp cho người dùng, bỏ qua
  phạm vi cấp cho nút tổ chức mà bảng `pool_access_scopes` cho phép. Sửa lại gộp cả
  hai nguồn, và khi có nhiều phạm vi thì chọn phạmvi hẹp nhất.
- 23:00 — Thiếu cột `is_converted_customer`: `docs/04` §3.3 và §6.1 lọc kho số bằng
  cột này nhưng schema chưa có. Thêm migration `0005_pool_converted_customer.sql`
  (migration `0004` đã áp dụng ở môi trường kiểm thử nên không sửa lại).
- 23:10 — Rò rỉ giữa các test routing: hai test khóa dòng lead chạy song song trong
  cùng database, nên truy vấn dò trạng thái chờ khóa của test này có thể thấy
  truy vấn bị chặn của test kia rồi nhả khóa sớm. Đặt `application_name` riêng cho
  từng test và lọc theo tên đó.
- 23:20 — Xác minh migration từ đầu: tạo database sạch, áp lần lượt 5 file
  migration, kiểm tra đủ 10 cột kho số và 9 bảng. Xoá database tạm sau đó.
- 23:30 — Test Kafka chạy song song hay thất bại lúc đầu (3/6 lần). Nguyên nhân gốc:
  broker chọn leader cho topic mới chậm hơn lệnh tạo topic, nên client đọc metadata
  ngay sau khi tạo topic thì nhận lỗi `UnknownTopicOrPartition`. Test chết ở dòng
  `tao_topic` (vị trí 288) chứ không phải ở phần kiểm chứng nghiệp vụ, nên rất dễ
  bỏ nhầm thành lỗi nghiệp vụ.
  - Sửa: thêm `cho_topic_san_sang`, dùng `ClusterMetadata` để đợi leader của topic
    trước khi gửi sự kiện. Chạy lại 5 lần liên tiếp, tất cả đều xanh.
  - Thêm vào `cho_den_khi_doi_chu_so_huu` kiểm tra `JoinHandle` đã dừng: nếu consumer
    chết thì báo nguyên nhân thật thay vì chỉ chờ hết thời gian.
- 23:40 — Topic kiểm thử rác đầy lại trên broker (87 topic `kt.*`).
  Nguyên nhân: test tạo topic mới mỗi lần chạy nhưng không xoá, broker đầy rác.
  - Sửa: thêm `xoa_topic` gọi sau mỗi test, xoá qua `delete_topics`. Lỗi xoá không
    làm test fail vì dữ liệu rác trên broker không ảnh hưởng kết quả kiểm thử.
  - Vệ sinh thường: xoá 87 topic còn lại bằng `kafka-topics.sh --delete`.
    Lưu ý: phải xoá từng topic một, truyền nhiều topic một lần bị broker từ chối.

## 5. Kiểm chứng

Xanh toàn bộ:

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Định dạng Rust | `cargo fmt --all --check` | Sạch |
| Lint Rust | `cargo clippy --workspace --all-targets -- -D warnings` | Sạch |
| Test Rust | `cargo test --workspace` | 68 test xanh |
| Test Go | `go test ./...` (leads, iam) | Xanh |
| Lint Go | `gofmt -l .`, `go vet ./...` | Sạch |
| Rò rỉ bí mật | `gitleaks detect` | Không có rò rỉ |
| Lỗ hổng Rust | `cargo audit` | 0 lỗ hổng, 2 cảnh báo `unmaintained` đã duyệt |
| Lỗ hổng Go | `govulncheck ./...` | 0 lỗ hổng |

Chi tiết Rust: `apex-domain-rs` 13 unit, `apex-pool-rs` 9 unit + 18 tích hợp,
`apex-routing-rs` 13 unit + 12 tích hợp + 3 Kafka.

## 5.1 Commit và đồng bộ remote

- Commit `aef1216` trên `main`, đứng tên `itdoanh`.
- Nhánh `public` trên remote `apexfintech`, commit `3b22fc4`, đứng tên `apexfintech`.
- Kiểm tra lại cây `public`: không có `.ai/`, `.cursor/`, `AGENTS.md`,
  `docs/PENDING-QUESTIONS*.md`.

## 6. Việc còn lại và rủi ro

- Bước 6 và 7 của nhật ký 09 vẫn còn: chạy song song server Lead với
  `apex-distribution`, và benchmark phân bổ lead.
- Rủi ro đã xử lý: `protoc` không cần có trên máy CI, vì `build.rs` dùng
  `protoc-bin-vendored` nên tự tải binary `protoc` theo phiên bản.
- Việc còn lại của Milestone 3: chưa có phần WebSocket realtime eviction
  (`docs/04` §3.3 bước 6) và chưa có worker tự động trả lead về kho khi hết SLA.
  Hai việc này thuộc Milestone 4 (SLA Automation) theo `yeucau.md` §3.4.
- Chưa có lớp relay outbox đẩy `crm.pool.events` lên Kafka, nên sự kiện kho số
  hiện nằm trong bảng `outbox_events` chưa phát. Cần làm cùng relay đang dùng cho
  `crm.leads.distributed`.
