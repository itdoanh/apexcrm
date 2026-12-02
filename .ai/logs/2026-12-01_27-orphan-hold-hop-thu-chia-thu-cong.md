# NHẬT KÝ PHIÊN 27: ORPHAN_HOLD, HỘP THƯ CHIA THỦ CÔNG VÀ KIỂM CHỨNG LẠI TOÀN HỆ THỐNG

- Ngày: 2026-12-01
- Trạng thái: Hoàn tất
- Phạm vi: Triển khai ORPHAN_HOLD (t1), hộp thư chia thủ công (t2), kiểm chứng lại toàn hệ thống (t6), cập nhật skill 12.

## 1. Yêu cầu của người dùng

### Lượt 1 — "tiếp"

**Ý nghĩa đã hiểu:** tiếp tục nốt phần đang dở của phiên trước (phiên 26). Theo bảng
việc còn lại, t1–t5 đã hoàn thành, chỉ còn **t6 — kiểm chứng toàn hệ thống + cập nhật
skill 12 + nhật ký phiên**.

**Việc phát sinh:** khi khởi động lại service Lead để kiểm chứng, migration
`0014_lead_holds.sql` báo lỗi `SQLSTATE 42P07 — relation "lead_holds" already exists`
⇒ Lead không khởi động được. Phải xử lý trước khi kiểm chứng được.

## 2. Cách hiểu và quyết định

### Quyết định 1 — migration phải idempotent, không phải sửa database thủ công

Lỗi `42P07` nghĩa là bảng `lead_holds` đã tồn tại. Có hai cách xử lý:

**Quyết định:** sửa file migration thành idempotent (`CREATE TABLE IF NOT EXISTS`,
`CREATE INDEX IF NOT EXISTS`) thay vì `DROP TABLE` thủ công trên database.

**Lý do:** migration trong repo phải chạy được trên **bất kỳ** database nào — kể cả
database đã bị một lần chạy dở. Nếu chỉ sửa database thì người khác clone repo và
chạy lại vẫn gặp lỗi. Lệnh `DROP TABLE` cũng là hành động khó đảo ngược (mất dữ liệu),
theo `AGENTS.md` thì phải hỏi trước — và ở đây **không cần** mất dữ liệu.

**Phương án bị loại:** xoá bảng thủ công rồi chạy lại → che giấu vấn đề thật, và người
khác vẫn gặp lỗi.

**Ghi chú:** các migration khác của Lead dùng `ALTER TABLE … ADD COLUMN` không kèm
`IF NOT EXISTS`. Đây là mẫu đã được thiết lập, và tracker migration bảo đảm mỗi file
chạy **đúng một lần** nên không cần đổi. Riêng `0014` cần idempotent vì bảng `lead_holds`
có thể đã được tạo bởi lần chạy trước đã dở dang.

### Quyết định 2 — nhầm lẫn `$Env` trong PowerShell làm hỏng biến môi trường

Khi khởi động lại Lead, script tự viết báo lỗi kết nối PostgreSQL với `user=doanh`
và port `5432` — trong khi `infra/compose/.env` có `POSTGRES_USER=apex`, `POSTGRES_PORT=55432`.

**Nguyên nhân:** `$Env` là **biến tự động (automatic variable)** của PowerShell, trỏ
tới *drive* biến môi trường. Gán `$Env = @{}` không xoá drive mà làm hỏng nó, nên
`$Env["POSTGRES_USER"]` trả về **giá trị của biến môi trường cùng tên trong máy**
(`doanh` — tên user Windows) thay vì giá trị trong file `.env`.

**Quyết định:** đổi tên biến cục bộ thành `$Cfg`. Đây là lỗi trong **script kiểm chứng
viết tay của phiên này**, không phải lỗi sản phẩm — `scripts/run-native.ps1` (script
chính của repo) dùng đúng cách và không bị ảnh hưởng.

**Phương án bị loại:** sửa `infra/compose/.env` — sai, file đó đúng; lỗi ở chỗ đọc nó.

### Quyết định 3 — sự kiện Kafka cũ thiếu `tree_id` là dữ liệu lịch sử, không phải lỗi code

Log Leads hiện `bỏ qua sự kiện không đọc được … topic=crm.iam.user_deactivated error=sự kiện
nghỉ việc thiếu tree_id`.

**Điều tra:** đọc thẳng topic bằng `kafka-console-consumer.sh` ⇒ tìm thấy **đúng một**
sự kiện, `occurred_at: 2026-11-30T13:47:52Z`, **không có** trường `tree_id`. Đối chiếu
với producer hiện tại (`services/iam/internal/service/service.go`, `s.emit(ctx, tx,
TopicUserDeactivated, …)`) ⇒ payload **có** `tree_id`.

**Kết luận:** đây là sự kiện **cũ** phát ra trước khi `tree_id` được thêm vào payload.
Không phải lỗi ở consumer.

**Quyết định:** **không sửa code consumer** để "chấp nhận" sự kiện thiếu `tree_id` —
vì không có `tree_id` thì consumer **không biết cây tổ chức nào sở hữu nhân sự**, mà
phạm vi dữ liệu là thứ **quyết định** lead nào bị đánh dấu treo. Bỏ qua sự kiện đó là
hành vi **an toàn** (không đánh dấu treo nhầm lead của cây khác).

Đã kiểm chứng consumer **không bị kẹt partition**: `kafka-consumer-groups.sh --describe
--group apex-leads-orphan` cho `CURRENT-OFFSET = 1`, `LOG-END-OFFSET = 1`, `LAG = 0` ⇒
offset đã commit qua sự kiện lỗi và sự kiện mới vẫn được đọc.

**Phương án bị loại:** cho phép `tree_id = 0` và đánh dấu treo toàn bộ ⇒ treo nhầm dữ liệu
của mọi cây. Hoặc xoá topic ⇒ mất lịch sử sự kiện, hành động khó đảo ngược.

## 3. Những gì đã làm trong phiên này

### 3.1 Sửa migration idempotent

`services/leads/migrations/0014_lead_holds.sql`:
- `CREATE TABLE IF NOT EXISTS lead_holds`
- `CREATE INDEX IF NOT EXISTS idx_lead_holds_queue / _source / _assigned`

### 3.2 Khởi động lại Lead và kiểm chứng 4 service

| Cổng | Service | `/healthz` |
|---|---|---|
| 8080 | gateway-bff | 200 |
| 8081 | iam | 200 |
| 8082 | leads | 200 |
| 8083 | notify | 200 |

### 3.3 Chạy lại toàn bộ bộ kiểm chứng

| Bộ kiểm thử | Kết quả |
|---|---|
| `go test ./...` (gateway-bff) | ok |
| `go test ./...` (iam, với `IAM_TEST_ADMIN_URL`) | ok — repository 77.0s, httpapi 81.2s |
| `go test ./...` (leads, với `LEADS_TEST_ADMIN_URL` + `LEADS_TEST_KAFKA_BROKERS`) | ok — httpapi 84.9s |
| `go test ./...` (notify) | ok |
| `cargo test --workspace` (`crates/`) | **146 test xanh**, 0 failed |
| `npm run typecheck` (web) | ok |
| `npm run build` (web) | ok — 2 bundle `crm` + `admin` |
| `npm test` (web) | **26 test xanh** |
| `gitleaks detect --no-banner --redact -s .` | **no leaks found** |

> Ghi chú: `go test` bỏ qua test tích hợp nếu thiếu biến môi trường (`t.Skip`). Để
> kiểm chứng thật phải đặt `LEADS_TEST_ADMIN_URL` / `IAM_TEST_ADMIN_URL` trỏ tới
> PostgreSQL, và `LEADS_TEST_KAFKA_BROKERS` cho test outbox→Kafka.

### 3.4 Chạy lại 3 script kiểm chứng HTTP thật

| Script | Kết quả |
|---|---|
| `scripts/verify-e2e.ps1` | **Tất cả đạt** — 6 nhóm: đăng nhập 6 tài khoản; mức độ quyền theo công (CEO/HR 200, Sale 403); tách công theo HTTP method; mở cửa 18 endpoint với token CEO; xoay vòng refresh token (200) + phát hiện dùng lại token (401) + đăng xuất (401 sau logout); WebSocket (101 hợp lệ / 401 cho 3 trường hợp sai) |
| `scripts/verify-admin-login.ps1` | **Tất cả đạt** — bước 1 trả `PASSWORD_OK`; mật khẩu sai → 403; bước 2 với mã TOTP → `COMPLETE`; `/admin/me` trả hồ sơ; token quản trị gọi route nghiệp vụ → 401 (IAM chặn issuer khác) |
| `scripts/verify-admin-gateway.ps1` | **Tất cả đạt** — token quản trị gọi `/admin/me` qua Gateway; token quản trị gọi route nghiệp vụ → 403; token nghiệp vụ gọi route quản trị → 403; **đăng xuất quản trị ⇒ token bị thu hồi ngay (401)** |

### 3.5 Kiểm tra lại quy tắc "không dùng bcrypt"

Grep toàn repo (trừ `node_modules`) cho "bcrypt": **16 kết quả, không kết quả nào là
mã triển khai**. Cụ thể:

| Nơi | Bản chất |
|---|---|
| `services/iam/internal/platform/password/argon2id.go` | Comment quy tắc + nhánh **từ chối** thuật toán khác (`ErrAlgorithmMismatch`) |
| `services/iam/internal/platform/password/argon2id_test.go` | Test `TestHashKhongDungBcrypt` + `TestVerifyHashBCryptBiTuChoi` — **chủ động từ chối** hash bcrypt |
| `services/iam/migrations/0010_system_admins.sql` | Comment trong DDL nêu định dạng PHC argon2id |
| `.ai/skills/*`, `.ai/logs/*` | Tài liệu |

Hàm băm duy nhất là **argon2id** với tham số OWASP `time=3, memory=65536 KiB, threads=4,
keyLen=32`, định dạng PHC `$argon2id$v=19$m=65536,t=3,p=4$…`.

### 3.6 Cập nhật tài liệu

- `.ai/skills/12-trang-thai-he-thong.md`:
  - Thêm mục **2.3.1 ORPHAN_HOLD** (data treo khi nhân sự nghỉ việc).
  - Thêm mục **2.3.2 Hộp thư chia thủ công** (hộp thư chờ quản lý bàn giao).
  - Cập nhật migration + endpoint của `services/leads`; bảng crate Rust.
  - Mục 7: thêm vấn đề **28** (data treo) và **29** (lead bị loại khỏi hệ thống) — đã xử lý.
  - Mục 8: cập nhật danh sách đã xong.
  - Mục 9: thêm dòng lịch sử phiên 27.

## 4. Trạng thái trước / sau

| Hạng mục | Trước | Sau |
|---|---|---|
| `0014_lead_holds.sql` | Migration chết với `42P07` khi chạy lại | Idempotent, chạy lại được |
| Lead khởi động | Không lên (lỗi migration) | `/healthz` 200 |
| Skill 12 | Không có mục nào về ORPHAN_HOLD / hộp thư | Có mục 2.3.1 + 2.3.2, mục 7 cập nhật |
| Nhật ký phiên | Chưa có cho phiên 27 | File này |

## 5. Việc còn lại (không thuộc phạm vi phiên này)

1. `terraform apply` trên cụm K8s thật — manifest đã có, chưa chạy (máy dev không có cụm).
2. Test trình duyệt thật (Playwright) cho luồng đăng nhập CRM/Admin.
3. Build Docker image cho 4 service Go còn lại — Docker Desktop trên máy dev chỉ có 2 GB RAM.
4. Test lưu lượng — đã tạm dừng theo yêu cầu.

## 6. Ghi chú kỹ thuật cho phiên sau

- **Luôn build lại binary trước khi kiểm chứng.** Binary trong `.run/` có thể cũ hơn mã
  nguồn. Đối chiếu `StartTime` của process với `LastWriteTime` của file `.exe`.
- **Trong PowerShell, đừng dùng `$Env` làm biến cục bộ** — nó là automatic variable
  trỏ tới drive biến môi trường. Dùng tên khác (`$Cfg`).
- **Bí mật TOTP chỉ sinh một lần.** Sau khi xác nhận 2FA, server **không** trả lại
  `totp_secret`. Để kiểm chứng lại luồng đăng nhập 2 bước phải chạy
  `iam-seed.exe reset-admin-totp` trước (và các script kiểm chứng phải chạy **một**
  script mỗi lần, vì script trước đã xác nhận 2FA sẽ chặn script sau).
