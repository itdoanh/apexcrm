# NHẬT KÝ PHIÊN 43: SỬA LỖI 403 KHI ĐĂNG NHẬP SYSTEM ADMIN

- Ngày: 2026-12-02
- Trạng thái: Hoàn tất
- Phạm vi: `web/src/shared/api/client.ts`, `web/src/shared/api/admin-client.ts`, `web/src/features/auth/AdminLoginForm.tsx`, `services/iam/internal/service/system_admin.go`

---

## 1. Yêu cầu của người dùng

### Lượt 1 — "server lỗi 403 ở đăng nhập admin"

**Ý nghĩa đã hiểu:**

1. Người dùng thấy HTTP 403 khi đăng nhập tài khoản System Admin trên giao diện.
2. Cần xác định 403 đến từ đâu: tầng backend (IAM) hay tầng frontend (hiển thị lỗi).
3. Sửa để thông báo lỗi hiển thị đúng nguyên nhân, không phải câu chung chung.
4. Bảo đảm lần đăng nhập thất bại **vẫn được ghi vào nhật ký kiểm toán** — đây là yêu cầu nghiệp vụ phát hiện dò mật khẩu.

### Lượt 2 — "tiếp"

Tiếp tục kiểm chứng end-to-end trên trình duyệt thật, rồi commit + đồng bộ remote.

## 2. Cách hiểu và quyết định

| Quyết định | Lý do |
|---|---|
| Tách lỗi thành 2 tầng: (a) frontend không đọc được `problem+json`; (b) nhật ký audit bị rollback | Triệu chứng "403" của người dùng gồm 2 vấn đề độc lập, sửa một cái không đủ |
| Dùng `docJson()` để đọc cả `application/json` lẫn `application/problem+json` | RFC 9457 quy định lỗi trả về `application/problem+json` — kiểm tra `includes("application/json")` **trượt** vì chuỗi không chứa "application/json" (chỉ chứa "problem+json") |
| Ghi nhật ký đăng nhập thất bại bằng **transaction riêng** | Transaction đăng nhập luôn rollback khi trả lỗi ⇒ ghi log trong đó = không bao giờ ghi được. Đây là lỗi thiết kế, không phải lỗi cấu hình |
| Lỗi ghi log không làm hỏng luồng đăng nhập | Người dùng vẫn phải nhận thông báo lỗi đúng; log hỏng chỉ ghi cảnh báo |

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Tái hiện 403, xác định 403 thật sự là gì | ✅ |
| 2 | Sửa frontend đọc `problem+json` + đúng lớp lỗi `AdminApiError` | ✅ |
| 3 | Sửa ghi nhật ký đăng nhập thất bại (transaction riêng) | ✅ |
| 4 | Build lại, restart IAM | ✅ |
| 5 | Kiểm chứng trình duyệt: sai mật khẩu, sai TOTP, đúng cả hai | ✅ |
| 6 | Kiểm chứng truy vấn SQL bảng `system_admin_login_logs` | ✅ |
| 7 | Cập nhật nhật ký + trạng thái hệ thống, commit, đồng bộ remote | ✅ |

## 4. Nhật ký thực hiện

### Bước 1 — Tái hiện và chẩn đoán

**Kiểm chứng backend trực tiếp** (`POST /api/v1/admin/auth/login`):

| Input | HTTP | Body |
|---|---|---|
| Sai mật khẩu | **403** | `application/problem+json` — `detail: "thông tin đăng nhập không đúng: không có quyền thực hiện thao tác này"` |
| Sai TOTP | **403** | `detail: "mã xác thực hai yếu tố không đúng: ..."` |
| Đúng cả hai | 200 | `stage: COMPLETE`, có `access_token` |

⇒ **403 là hành vi ĐÚNG** của backend (sai thông tin đăng nhập = không cấp quyền). Vấn đề
nằm ở chỗ frontend **không hiển thị được** lý do cụ thể.

**Ba nguyên nhân frontend tìm được:**

1. `web/src/shared/api/client.ts` — `apiFetch` kiểm tra
   `response.headers.get("Content-Type")?.includes("application/json")`.
   Với `application/problem+json; charset=utf-8` ⇒ `false` ⇒ **payload bị ném đi**,
   chỉ còn lại mã 403 ⇒ frontend hiện câu chung `"Yêu cầu thất bại với mã 403."`.
2. `web/src/shared/api/admin-client.ts` — `adminFetch` có lỗi tương tự.
3. `web/src/features/auth/AdminLoginForm.tsx` — kiểm tra `err instanceof ApiError`
   (class của `client.ts`), trong khi luồng admin ném `AdminApiError`
   (class của `admin-client.ts`) ⇒ `instanceof` **luôn false** ⇒ rơi vào nhánh
   dự phòng `"Đăng nhập thất bại. Vui lòng thử lại."`.

**Nguyên nhân thứ 4 (audit log):** trong `services/iam/internal/service/system_admin.go`,
các nhánh ghi `tx.RecordAdminLogin(...)` cho `INVALID_PASSWORD` / `INVALID_TOTP` /
`ACCOUNT_DISABLED` nằm **bên trong** transaction đăng nhập, mà transaction đó
rollback khi trả `domain.ErrForbidden` ⇒ bảng `system_admin_login_logs` **không bao giờ
ghi được lần thử sai**. Đã xác nhận bằng SQL trước khi sửa: `INVALID_PASSWORD` và
`INVALID_TOTP` đều 0 dòng.

### Bước 2 — Sửa frontend

**`web/src/shared/api/client.ts`**

- Thêm `docJson(response: Response): Promise<unknown>` — đọc được cả
  `application/json` lẫn `application/problem+json`; nếu body không phải JSON
  thì trả `null` thay vì ném lỗi.
- Thêm `catChamNgoi(detail: string): string` — cắt phần hậu tố kỹ thuật do Go
  bọc lỗi domain (`": không có quyền thực hiện thao tác này"`), giữ lại thông
  điệp dành cho người dùng.
- `apiFetch` và `readMessage` dùng hai hàm trên.

**`web/src/shared/api/admin-client.ts`**

- `adminFetch` dùng `docJson` thay cho kiểm tra Content-Type thủ công.
- `readMessage` dùng `catChamNgoi`.
- Import `docJson`, `catChamNgoi` từ `@/shared/api/client`.

**`web/src/features/auth/AdminLoginForm.tsx`**

- Đổi `err instanceof ApiError` ⇒ `err instanceof AdminApiError`, đổi import cho
  đúng.

### Bước 3 — Sửa ghi nhật ký audit

**`services/iam/internal/service/system_admin.go`**

Thêm hàm `ghiNhatKyDangNhapThatBai(ctx, adminID, email, outcome, in)`:

- Mở transaction **riêng** qua `s.repo.WithTx`, gọi `tx.RecordAdminLogin`.
- Transaction đăng nhập rollback hay không không ảnh hưởng tới bản ghi này.
- Lỗi ghi log chỉ ghi `WarnContext` — không làm hỏng luồng đăng nhập.

Thay 5 chỗ ghi log trong `AdminLogin` (sai email, tài khoản khóa, hash hỏng, sai
mật khẩu, sai TOTP) bằng lời gọi hàm mới.

**Vấn đề phát hiện trong lúc sửa:** lần ghi đầu tiên đặt hàm mới *giữa* khối
chú thích doc của `AdminLogin`, làm chú thích bị cắt đôi. Đã sửa lại: giữ nguyên
khối chú thích của `AdminLogin` liền mạch, đặt hàm phụ **sau** `AdminLogin`.

### Bước 4 — Build và restart

- `gofmt -l services/iam` → không output ⇒ chuẩn định dạng đúng.
- `go vet ./...` → exit 0. `go build ./...` → exit 0.
- `go test ./...` trong `services/iam` → **tất cả ok** (`cmd/server`, `internal/domain`,
  `internal/repository`, `internal/transport/httpapi`, `platform/*`).
- `npx tsc --noEmit` trong `web` → exit 0.
- `npm run build` trong `web` → exit 0 (260 module, build 3.35s).
- Restart IAM bằng `.run/restart-iam.ps1`.

**Sửa lỗi line ending phát hiện trong lúc commit:** `web/src/shared/api/admin-client.ts`
bị ghi bằng CRLF (178 dòng) trong khi `.gitattributes` quy định
`* text=auto eol=lf` và bản trong HEAD là LF. Đã chuyển về LF, không BOM.

### Bước 5 — Kiểm chứng trình duyệt

**Trước hết phải khởi động lại hệ thống:** khi bắt đầu phiên này, **cả 8 tiến trình
service đã bị dừng** (khoảng 1.5 giờ không ai chạy ⇒ tiến trình bị hệ thống kết
thúc). Hạ tầng Docker vẫn còn (9 container `healthy`). Đã chạy lại
`scripts/run-native.ps1` ⇒ 8/8 tiến trình hoạt động.

**Kết quả trên trình duyệt thật (`http://127.0.0.1:5173`):**

| Tình huống | Trước sửa | Sau sửa |
|---|---|---|
| Admin — sai mật khẩu | "Yêu cầu thất bại với mã 403." | ✅ **"thông tin đăng nhập không đúng"** |
| Admin — đúng mật khẩu, sai TOTP | "Đăng nhập thất bại. Vui lòng thử lại." | ✅ "mã xác thực hai yếu tố không đúng" |
| Admin — đúng cả hai | 403 | ✅ **vào `/admin/system-admin`**, có token trong `sessionStorage` |
| Nghiệp vụ — sai mật khẩu | "Yêu cầu thất bại với mã 403." | ✅ **"thông tin đăng nhập không đúng"** |

### Bước 6 — Kiểm chứng nhật ký kiểm toán

Truy vấn `system_admin_login_logs` **sau** khi thực hiện các lần thử ở Bước 5:

```
     outcome      | so_lan |           lan_cuoi
------------------+--------+-------------------------------
 INVALID_PASSWORD |      2 | 2026-12-02 13:22:57.910383+00
 INVALID_TOTP     |      1 | 2026-12-02 11:57:43.644774+00
 SUCCESS          |     63 | 2026-12-02 13:23:30.886015+00
 TOTP_REQUIRED    |     68 | 2026-12-02 13:23:19.249189+00
```

⇒ `INVALID_PASSWORD` và `INVALID_TOTP` **giờ đã có dòng** (trước sửa là 0).
Đúng như thiết kế mới.

## 5. Kiểm chứng

| Hạng mục | Lệnh / cách | Kết quả |
|---|---|---|
| `gofmt` | `gofmt -l .` trong `services/iam` | không output ✓ |
| `go vet` | `go vet ./...` | exit 0 ✓ |
| `go build` | `go build ./...` | exit 0 ✓ |
| Test Go | `go test ./...` trong `services/iam` | tất cả ok ✓ |
| TypeScript | `npx tsc --noEmit` trong `web` | exit 0 ✓ |
| Build web | `npm run build` trong `web` | exit 0 ✓ |
| Login sai mật khẩu (UI admin) | trình duyệt thật | "thông tin đăng nhập không đúng" ✓ |
| Login sai TOTP (UI admin) | trình duyệt thật | "mã xác thực hai yếu tố không đúng" ✓ |
| Login thành công (UI admin) | trình duyệt thật | `/admin/system-admin`, có token ✓ |
| Login sai mật khẩu (UI nghiệp vụ) | trình duyệt thật | "thông tin đăng nhập không đúng" ✓ |
| Nhật ký audit | SQL `system_admin_login_logs` | có `INVALID_PASSWORD` + `INVALID_TOTP` ✓ |
| Line ending / BOM | đọc byte 4 file sửa | LF, không BOM ✓ |

**Chưa kiểm chứng:** `npm run lint` — ESLint không cài trong `web/node_modules`
(`'eslint' is not recognized`). Đây là thiếu dependency, **không** phải lỗi do
thay đổi lần này; `tsc --noEmit` và `vite build` đều sạch.

## 6. Việc còn lại và rủi ro

### Việc còn lại

1. `npm run lint` chưa chạy được ở máy dev ⇒ cần `npm ci` trong `web/`.
2. Thông báo lỗi hiện dùng **chữ thường** theo thông điệp gốc của backend
   ("thông tin đăng nhập không đúng"). Có thể chuẩn hoá về câu hoa chữ hoa đầu
   câu cho đồng nhất UX — cần chốt với người dùng.
3. `catChamNgoi` cắt theo hậu tố `: không có quyền thực hiện thao tác này` — nếu
   backend đổi câu chuẩn thì cần cập nhật lại.

### Rủi ro

| Rủi ro | Mức | Ghi chú |
|---|---|---|
| Tiến trình service bị dừng khi không hoạt động | Trung bình | Đã xảy ra trong phiên này. Khi vào test lại, chạy `scripts/run-native.ps1` trước. |
| Transaction riêng cho ghi log ⇒ thêm 1 round-trip DB mỗi lần thử sai | Thấp | Chỉ xảy ra ở đường lỗi, không ảnh hưởng đường thành công. |
| `catChamNgoi` phụ thuộc câu chuẩn của backend | Thấp | Nếu không khớp thì thông điệp dài hơn bình thường, không mất chức năng. |
| Tiến trình IAM còn chạy binary build từ trước khi sửa lại vị trí hàm | Thấp | Đã `go build` lại và restart sau khi sửa; build exit 0, test pass. |

### Câu hỏi đang chờ người dùng

1. Có chuẩn hoá thông báo lỗi đăng nhập về **chữ hoa đầu câu** không (ví dụ "Thông tin đăng nhập không đúng")?

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- **Mục 2.5 (chạy hệ thống bằng tiến trình native):** ghi nhận trạng thái **đang chạy**
  sau khi khởi động lại (8/8 tiến trình), kèm lưu ý tiến trình bị dừng nếu máy
  ngủ/không hoạt động.
- **Mục xử lý lỗi đăng nhập / RFC 9457:** ghi nhận frontend đã đọc được
  `application/problem+json` và hiển thị đúng thông điệp thật của server.
- **Mục kiểm toán đăng nhập quản trị:** ghi nhận lần thử thất bại được ghi bằng
  transaction riêng, không bị rollback.

### Thay đổi mã nguồn

| File | Nội dung |
|---|---|
| `web/src/shared/api/client.ts` | thêm `docJson`, `catChamNgoi`; `apiFetch`/`readMessage` dùng chúng |
| `web/src/shared/api/admin-client.ts` | `adminFetch` dùng `docJson`; `readMessage` dùng `catChamNgoi` |
| `web/src/features/auth/AdminLoginForm.tsx` | kiểm tra `AdminApiError` thay vì `ApiError` |
| `services/iam/internal/service/system_admin.go` | thêm `ghiNhatKyDangNhapThatBai`; 5 chỗ ghi log chuyển sang transaction riêng |
