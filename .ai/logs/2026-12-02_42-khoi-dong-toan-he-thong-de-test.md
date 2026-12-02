# NHẬT KÝ PHIÊN 42: KHỞI ĐỘNG TOÀN HỆ THỐNG ĐỂ TEST

- Ngày: 2026-12-02
- Trạng thái: Hoàn tất
- Phạm vi: `scripts/run-native.ps1`, hạ tầng Docker, 4 service Go + 4 crate Rust + web Vite

---

## 1. Yêu cầu của người dùng

### Lượt 1 — "khởi động toàn hệ thống để tôi vào test"

**Ý nghĩa đã hiểu:**

1. Dựng toàn bộ hệ thống đang chạy thật trên máy dev để người dùng mở trình duyệt test.
2. Dùng `scripts/run-native.ps1` — cách chạy đã chốt ở phiên 20 (vì Docker Desktop máy dev chỉ có 2GB RAM, build Go trong container bị treo).
3. Phải bảo đảm chạy **code mới nhất**, không phải binary cũ.

**Việc phát sinh:** release binary của crate Rust được build lần cuối **12/01/2026**, còn phiên 39 đã sửa `crates/apex-routing-rs/src/phan_bo.rs`, `crates/apex-domain-rs/src/routing.rs` (engine phân bổ nhiều tầng) ⇒ **phải build lại release** trước khi chạy, nếu không sẽ test nhầm code cũ.

## 2. Cách hiểu và quyết định

| Quyết định | Lý do |
|---|---|
| Build lại `cargo build --release --workspace` **trước** khi chạy script | Binary release cũ từ 12/01, không chứa fix cascade đa cấp của phiên 39. Chạy luôn sẽ test sai hành vi. |
| Dùng `run-native.ps1` thay vì `docker compose up` | Máy dev chỉ 2GB RAM → build Go trong container bị treo. Script đã xử lý sẵn (comment đầu file giải thích lý do). |
| Xoá nhóm consumer Kafka cũ | Script làm tự động (`Clear-KafkaConsumerGroups`). Cần vì member cũ còn trên broker gây rebalance liên tục → lỗi `AssignmentStrategyNotSupported("")` cho client `samsa`. |
| **Không** tự tạo dữ liệu kiểm chứng phân bổ | Yêu cầu chỉ là "khởi động để test". Tự tạo lead/sẵn策略 sẽ làm bẩn dữ liệu mà người dùng muốn tự thử. Đã **báo cáo** tình trạng thay vì hành động. |

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Kiểm tra môi trường: container Docker, cổng, `.env`, release binary, `node_modules` | ✅ |
| 2 | Build lại release Rust crates (code mới nhất) | ✅ |
| 3 | Chạy `scripts/run-native.ps1` | ✅ |
| 4 | Kiểm chứng: health 4 service + web 2 cổng + dev login + engine | ✅ |
| 5 | Báo cáo trạng thái cấu hình phân bổ cho người dùng | ✅ |

## 4. Nhật ký thực hiện

### Bước 1 — Kiểm tra môi trường

**Lệnh:** `docker ps`, `Get-NetTCPConnection`, đọc `infra/compose/.env`, kiểm tra `crates/target/release/*.exe` và `web/node_modules`.

**Kết quả:**

- 9 container đang chạy (PostgreSQL, Valkey, Kafka, ClickHouse, Prometheus, Grafana, exporters) — tất cả `healthy`.
- ⚠️ **Có hai bộ PostgreSQL/Valkey**: `apexcrm-fintech-dev-*` (55432/56379/59092/58123) và `apexcrm-dev-*` (5432/6379). Script đọc `.env` nên **tự động dùng đúng bộ** của `fintech-dev` — không có xung đột.
- `.env` đầy đủ: `POSTGRES_PORT=55432`, `VALKEY_PORT=56379`, `KAFKA_PORT=59092`, `CLICKHOUSE_HTTP_PORT=58123`, 3 database name, `IAM_ADMIN_AUTH_ENABLED=true`, `GATEWAY_REQUIRE_TOKEN_VERSION=true`.
- `web/node_modules` đã có.
- ⚠️ **Release binary cũ**: `apex-audit.exe` (11/30), `apex-pool.exe`/`apex-sla.exe`/`apex-distribution.exe` (12/01) — **trước** fix cascade của phiên 39.

### Bước 2 — Build lại release

**Lệnh:** `cargo build --release --workspace` (thư mục `crates/`).

**Kết quả:** `Finished release profile [optimized] target(s) in 1m 50s`, `exit_code: 0`. Compile lại `apex-domain-rs`, `apex-pool-rs`, `apex-sla-rs`, `apex-routing-rs`.

**Lưu ý:** output có dòng `NativeCommandError` — đó là PowerShell coi stderr của cargo (dòng tiến trình `Compiling ...`) là lỗi. `exit_code: 0` và không có dòng `error` nào ⇒ build sạch.

### Bước 3 — Chạy hệ thống

**Lệnh:** `powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\run-native.ps1`.

**Kết quả theo thứ tự:**

1. `==> Da dung` — dọn tiến trình cũ.
2. `==> Kiem tra ha tang du lieu (Docker)` — 4 container infra `Running`.
3. `==> Da xoa nhom consumer Kafka cu`.
4. `==> Bien dich dich vu Go` — build `iam`, `leads`, `notify`, `gateway-bff`, `iam-seed`.
5. `==> Tao du lieu mau` — seed: *"cây đã tồn tại, bỏ qua" tree_id=1*, liệt kê 9 tài khoản mẫu.
6. Khởi động 4 service Go + 4 crate Rust.
7. `==> Khoi dong web (Vite dev server)`.
8. `==> Kiem chung cac dich vu` — **6/6 xanh**.

**Cảnh báo orphan container** (`apexcrm-fintech-dev-prometheus-1`, `-web-1`, `-iam-1`, `-leads-1`, `-notify-1`, `-audit-1`, `-pool-1`, `-distribution-1`, `-sla-1`, `-grafana-1`, `-valkey-exporter-1`): đây là container của **compose file cũ** đã bị đổi tên service. Chúng **không chạy** (chỉ 9 container infra là `Up`). Vô hại nhưng gây nhiễu — có thể dọn bằng `docker compose --remove-orphans` sau.

### Bước 4 — Kiểm chứng

| Hạng mục | Kết quả |
|---|---|
| `/healthz` IAM (8081), Lead (8082), Notify (8083), Gateway (8080) | **200 / 200 / 200 / 200** ✓ |
| Web CRM `http://127.0.0.1:5173/` | **200** ✓ |
| Web Admin `http://127.0.0.1:5173/admin/` | **200** ✓ |
| Dev login `POST /api/v1/auth/dev` (ceo@apex.test) qua Gateway | **200**, access_token phát hành, `expires_in: 900` ✓ |
| 8 tiến trình service | đều đang chạy ✓ |
| Engine `apex-distribution` | đang consume `crm.leads.lifecycle`, commit offset `{2: 46, 0: 35, 1: 33}` ✓ |
| `GET /api/v1/distribution/policies` (qua Gateway, token CEO) | **200**, `{"data":[]}` ⚠️ |

**Quan sát quan trọng — bảng `distribution_policies` rỗng (0 dòng).** Đã xác nhận bằng cả:
- Truy vấn SQL trực tiếp: `SELECT ... FROM distribution_policies` → `(0 rows)`.
- API qua Gateway: `{"data":[]}`.

⇒ **Hiện chưa có chính sách phân bổ nào.** Với kiến trúc phiên 39, lead mới sẽ đi xuống tới **nút cao nhất có chính sách** — không có chính sách nào thì dừng ở nút gốc (`t1`) và chờ phân bổ thủ công.

**Cấu trúc cây mẫu (tree_id=1), 8 nút, đủ 6 cấp:**

| id | org_path | node_name | function |
|---|---|---|---|
| 1 | `t1` | Tổng Giám đốc | EXECUTIVE |
| 2 | `t1.d2` | Ban Kinh doanh | SALES |
| 3 | `t1.d2.d3` | Phòng Kinh doanh 1 | SALES |
| 4 | `t1.d2.d3.d4` | Nhóm Kinh doanh 1 | SALES |
| 5 | `t1.d2.d3.d4.d5` | Nhóm Kinh doanh 2 | SALES |
| 7 | `t1.m4` | Phòng Marketing | MARKETING |
| 6 | `t1.n4` | Phòng Nhân sự | HR |
| 8 | `t1.v4` | Khối Vận hành | OPERATIONS |

**Tài khoản mẫu (9):** `ceo@apex.test` (L1), `gd.kd@apex.test` (L2), `truong.phong@apex.test` (L3), `truong.nhom@apex.test` (L4), `sale1@apex.test` (L5), `sale2@apex.test` (L6), `marketing@apex.test` (L3), `vanhanh@apex.test` (L3), `hr@apex.test` (L3).

### Bước 5 — Báo cáo cho người dùng

Đã báo: URL đăng nhập, danh sách tài khoản, cảnh báo **chưa có chính sách phân bổ** nên muốn test cascade đa cấp thì phải tạo chính sách trước (qua giao diện *Quản trị cây → Phân bổ data*, hoặc trang `/crm/leads/distribution`).

## 5. Kiểm chứng

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Build release mới | `cargo build --release --workspace` | exit 0, 1m50s ✓ |
| Health 4 service | `Invoke-WebRequest .../healthz` | 200 ×4 ✓ |
| Web 2 cổng | `Invoke-WebRequest .../ (Accept: text/html)` | 200 ×2 ✓ |
| Dev login | `POST /api/v1/auth/dev` | 200 + token ✓ |
| Tiến trình | `Get-Process` | 8/8 ✓ |
| Engine | đọc `.run/logs/apex-distribution.out.log` | đang consume + commit offset ✓ |
| Cấu trúc cây | SQL `org_nodes` | 8 nút, 6 cấp ✓ |

**Chưa kiểm chứng:** luồng phân bổ thực tế (tạo lead → cascade) — **vì chưa có chính sách phân bổ**. Cần người dùng tạo chính sách trước, hoặc tôi tạo theo yêu cầu.

## 6. Việc còn lại và rủi ro

### Việc còn lại

1. **Tạo chính sách phân bổ** để test được cascade đa cấp (bảng `distribution_policies` đang rỗng). Cần người dùng chốt: chính sách ở nút nào, chế độ nào, đích đến đâu.
2. Dọn 11 container orphan của compose file cũ (vô hại, nhưng gây nhiễu log).

### Rủi ro

| Rủi ro | Mức | Ghi chú |
|---|---|---|
| Chạy 2 bộ PostgreSQL/Valkee | Thấp | `apexcrm-dev-*` (5432/6379) là bộ cũ không dùng; script đọc `.env` nên dùng `fintech-dev` (55432/56379). Đã xác nhận cả hai đều healthy nhưng không xung đột cổng. |
| Container orphan từ compose file cũ | Thấp | Không chạy, chỉ chiếm RAM/Docker Desktop. Dọn: `docker compose --remove-orphans` trong `infra/compose`. |
| Dev login còn bật (`IAM_DEV_LOGIN_ENABLED=true`) | Trung bình | **Chỉ dùng cho máy dev.** Không được bật ở môi trường thật — ai cũng đăng nhập được bằng email bất kỳ. |
| Offset Kafka còn dữ liệu cũ (46/35/33) | Thấp | Là dữ liệu test các phiên trước. Consumer xử lý idempotent nên không sinh lead trùng. |

### Câu hỏi đang chờ người dùng

1. Có tạo sẵn bộ **chính sách phân bổ mẫu** để test cascade không, hay bạn tự cấu hình qua giao diện?

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- **Mục 2.5 (chạy hệ thống bằng tiến trình native):** ghi nhận trạng thái **đang chạy** — 4 service Go + 4 crate Rust + Vite, tất cả health 200; build release Rust phải chạy lại trước khi start sau khi sửa crate.
- **Mục 8 (việc còn lại):** thêm ghi chú bảng `distribution_policies` **đang rỗng** ⇒ chưa test được cascade đa cấp trên máy dev.

### Không có thay đổi nào về mã nguồn

Phiên này **không sửa một dòng code nào** — chỉ build lại, chạy và kiểm chứng.

---

## Phụ lục — Lượt bổ sung: ghi tài khoản test vào README

### Yêu cầu của người dùng

> "ghi cả các tài khoản để test bao gồm admin vào @README.md"

**Ý nghĩa đã hiểu:** bổ sung vào `README.md` danh sách tài khoản dùng để test, **bao gồm cả
System Admin** (loại tài khoản hai bước có 2FA TOTP, trước đây không có mô tả chi tiết).

### Nhật ký thực hiện

**Lệnh:** truy vấn DB `system_admins` và `users` + đọc `services/iam/cmd/seed/demoplan.go`
(lệnh seed là nguồn sự thật cho dữ liệu mẫu) + đọc `scripts/verify-*.ps1` (mật khẩu admin).

**Kết quả truy vấn:**

- `system_admins`: 2 dòng — `admin@apex.test` (TOTP đã xác nhận, `totp_confirmed_at` = 2026-12-02) và `admin-kc@apex.test` (tài khoản kiểm chứng, **không** TOTP) ⇒ chỉ ghi `admin@apex.test` vào README.
- Mật khẩu admin lấy từ `scripts/verify-admin-login.ps1`: `QuanTriHeThong@2026`.
- Mật khẩu nhân sự lấy từ `scripts/seed-staff-passwords.ps1`: `NhanVien@Apex2026`.
- Bảng `users` có 23 dòng, trong đó **14 dòng là rác** từ các lần kiểm chứng trước (`kiemchung.hr.2026…@apex.test`, `nhanvu.thongbao.1796…@apex.test`) ⇒ chỉ ghi **9 tài khoản seed ổn định**.

**Kiểm chứng thật trước khi ghi vào README** (không ghi thông tin chưa kiểm chứng):

| Kiểm chứng | Kết quả |
|---|---|
| `POST /api/v1/auth/dev` cho cả 9 tài khoản | 200 ×9 ✓ |
| `POST /api/v1/auth/login-password` (ceo / sale1 / hr) | 200 ×3 ✓ |
| `POST /api/v1/admin/auth/login` bước 1 (mật khẩu) | 200, `stage = PASSWORD_OK`, `totp_enabled: true` ✓ |
| Lấy mã TOTP: `iam-seed.exe admin-totp-code` | 246037 ✓ |
| `POST /api/v1/admin/auth/login` bước 2 (kèm TOTP) | 200, `stage = COMPLETE`, có `access_token` ✓ |

**Sửa 2 lỗi tự phát hiện trong lúc soạn:**

1. **Câu cảnh báo an toàn tự mâu thuẫn.** Bản đầu viết *"không đưa các thông tin này lên
   remote công khai"* — nhưng chính thay đổi này sẽ đẩy lên `apexfintech`. Đã sửa thành:
   *"Các thông tin đăng nhập trong mục này là **dữ liệu demo công khai** — chúng nằm
   trong repo và không phải bí mật."*
2. **Tên `sale2@apex.test` trong DB lệch với seed.** DB hiện là *"Nguyen Van Sale Cap
   Nhat"* do một lần kiểm chứng đã đổi tên; seed (`demoplan.go`) là *"Bui Thi Sale Hai"*.
   ⇒ Ghi theo **giá trị seed** (môi trường mới sẽ có giá trị này), không ghi theo DB
   đang bị pollute.

**Đối chiếu sau khi sửa:** 9 email + họ tên + cấp bậc trong README **khớp 100%** với
`services/iam/cmd/seed/demoplan.go`; cột "Nút tổ chức" khớp với `OrgPath` của seed;
sơ đồ cây 8 nút khớp với `org_nodes` trong DB.

**Thay đổi:** `README.md` mục 7.1 — thêm mục con **"Tài khoản test có sẵn"** gồm bảng
System Admin (kèm lệnh lấy TOTP), bảng 9 nhân sự nghiệp vụ, sơ đồ cây 6 cấp, và ghi chú
an toàn. `git diff --stat`: **49 dòng thêm, 0 dòng xoá**.

