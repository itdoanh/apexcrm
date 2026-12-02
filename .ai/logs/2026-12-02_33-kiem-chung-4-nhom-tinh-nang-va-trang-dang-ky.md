# NHẬT KÝ PHIÊN 33: KIỂM CHỨNG LẠI TOÀN BỘ 4 NHÓM TÍNH NĂNG + TRANG ĐĂNG KÝ `/signup`

- Ngày: 2026-12-02 (tiếp nối phiên 32)
- Trạng thái: Hoàn tất
- Phạm vi: Kiểm chứng toàn hệ thống (frontend + 4 service Go + scripts), bổ sung trang đăng ký `/signup`

## 1. Yêu cầu của người dùng

### Lượt 1 — "tiếp bạn đang làm: sửa ở admin có phần cài cho tất cả các tài khoản nhân viên (bao gồm giám đốc và ở phần riêng là admin) lưu trạng thái đăng nhập trong bao nhiêu ngày (Tối đa 360 ngày). Admin có thể xem mọi thông tin về mọi nhân sự và có thể đổi thông tin, mật khẩu của mọi tài khoản nhân sự. Ở phần đăng nhập ngoài admin cũng phải hiện cả nhập email hoặc mật khẩu khi đăng nhập. Đăng ký vẫn chỉ hiện đăng ký bằng google và sau khi đăng ký được phê duyệt thành công thì tự động có thông báo đặt mật khẩu mới bấm vào ra trang đặt mật khẩu để lần sau có thể lựa chọn đăng nhập bằng google hoặc tài khoản."

**Ý nghĩa đã hiểu:** đây là lượt lặp lại (lần thứ 4) của cùng một yêu cầu đã triển khai ở phiên 31. Không có yêu cầu tính năng mới.

**Việc phát sinh:**
1. Kiểm chứng lại **toàn bộ** 4 nhóm tính năng trên hệ thống đang chạy thật (không chỉ qua unit test).
2. Kiểm chứng lại trên **trình duyệt thật** — phiên 32 mới chỉ kiểm chứng qua HTTP.
3. Bổ sung những gì còn thiếu: phiên 32 phát hiện link đăng ký trỏ `/signup` nhưng **không có route này** ⇒ đã tạo `SignupPage.tsx` trong phiên 32b (xem mục 4.5).

## 2. Cách hiểu và quyết định

| # | Quyết định | Lý do | Phương án bị loại |
|---|---|---|---|
| 1 | Chạy lại 4 script kiểm chứng HTTP trước, rồi mới kiểm tra trình duyệt | Script HTTP kiểm được **luồng nghiệp vụ đầy đủ** (duyệt 2 bước → phát thông báo → đặt mật khẩu → đăng nhập). Kiểm tra trình duyệt mà không có script HTTP sẽ bỏ sót lỗi nghiệp vụ | Chỉ test giao diện: bỏ sót lỗi nghiệp vụ |
| 2 | Kiểm tra route SPA bằng header `Accept: text/html` | Plugin `dualEntryPlugin` trong `vite.config.ts` chỉ ghi đè khi trình duyệt yêu cầu **trang HTML**. `Invoke-WebRequest` mặc định gửi `Accept: */*` ⇒ server trả 404 **giả**, dễ kết luận sai là route hỏng | Sửa plugin để trả 404 giả ⇒ không sửa, vì hành vi hiện tại **đúng** (khớp Nginx production) |
| 3 | Đăng nhập System Admin trên trình duyệt bằng mã TOTP sinh từ `iam-seed admin-totp-code` | Lệnh này **chỉ đọc**, không đổi bí mật, không thu hồi phiên — dùng được khi 2FA đã xác nhận | `reset-admin-totp`: đổi bí mật ⇒ huỷ mọi phiên đang mở, là thao tác khó đảo ngược |
| 4 | Không thêm nút "tạo tài khoản" mới cho System Admin | Yêu cầu là "xem / đổi thông tin / đổi mật khẩu" — **không** phải "tạo mới". Tạo tài khoản đã có đường `POST /api/v1/invitations` (link đăng ký) | Tạo form tạo tài khoản: ngoài phạm vi, dễ tạo hồ sơ không hợp lệ |
| 5 | Ghi mục lịch sử `32b` thay vì gộp vào `32` | Phiên 32 đã đóng (có dòng lịch sử riêng). Gộp vào sẽ sửa bản ghi đã có | Sửa bản ghi cũ: vi phạm nguyên tắc "nhật ký là dòng thời gian" |

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Cập nhật skill 12: mục 2.2.5.E2, mục 5.1 (2 bảng định tuyến), mục 7 (dòng 44), mục 9 (dòng 32b) | ✅ |
| 2 | Kiểm tra health 4 service + route SPA | ✅ |
| 3 | Chạy lại 4 script kiểm chứng HTTP | ✅ |
| 4 | Chạy lại test Go (iam, notify) + test web | ✅ |
| 5 | Kiểm tra trình duyệt thật: `/crm/login`, `/admin/login`, `/admin/system-admin`, `/admin/users`, `/crm/signup`, `/crm/setup-password` | ✅ |
| 6 | Tổng hợp danh sách tài khoản + cách đăng nhập | ✅ |

## 4. Nhật ký thực hiện

### Bước 1 — Cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Thêm 2 dòng vào bảng định tuyến mục 5.1: `/crm/signup?invite=<token>` và `/admin/signup?invite=<token>` → `pages/shared/SignupPage.tsx` (phiên 32).
- Thêm mục **2.2.5.E2** mô tả trang đăng ký: lỗi "Not Found", nguyên nhân, 3 trạng thái trang, nguyên tắc "chỉ nút Google", lý do route nằm ngoài vòng bảo vệ token.
- Thêm mục 7 dòng **44** (lệch so với thiết kế).
- Thêm mục 9 dòng lịch sử **32b**.
- **Sửa lỗi format**: dòng lịch sử 31 và 32 bị nối vào nhau bằng `||` (một dòng vật lý duy nhất). Đã tách thành 2 dòng Markdown riêng.

### Bước 2 — Kiểm tra health và route

**Lệnh:**
```powershell
foreach ($p in 8080,8090,8081,8082,5173) { Invoke-WebRequest "http://127.0.0.1:$p/healthz" }
```

**Kết quả:** `8080` (Gateway) `8090` (Leads) `8081` (IAM) `8082` (Notify) đều **200**. Cổng `5173` (Vite dev) trả 404 cho `/healthz` — **đúng**, Vite không có route đó.

**Lần thử sai:** kiểm tra `/crm/login` bằng `Invoke-WebRequest` không có header ⇒ **404**. Đây là **404 giả**, không phải route hỏng.

**Nguyên nhân:** `web/vite.config.ts` → `dualEntryPlugin` chỉ ghi đè URL khi `req.headers.accept` có `text/html` và không có `application/json`. `Invoke-WebRequest` mặc định gửi `Accept: */*` ⇒ không khớp ⇒ Vite trả 404 (dev server không có `index.html` ở gốc, chỉ có `index.crm.html` / `index.admin.html`).

**Sửa cách kiểm tra (không sửa code):** thêm header `Accept: text/html,application/xhtml+xml`.

**Lệnh:**
```powershell
$h = @{ Accept = "text/html,application/xhtml+xml" }
foreach ($p in "/crm/login","/admin/login","/crm/signup?invite=abc","/admin/signup?invite=abc","/crm/setup-password?token=abc") { ... }
```

**Kết quả:** cả 5 route trả **200**.

### Bước 3 — Chạy lại 4 script kiểm chứng HTTP

| Script | Kết quả | Ghi chú |
|---|---|---|
| `verify-password-login.ps1` | ✅ **11/11 bước** | Đổi hạn 360; cấp quản lý chỉ đổi được hạn nhân sự; `0`/`361` bị từ chối 400; xem danh sách + chi tiết; sửa hồ sơ; đặt lại mật khẩu; đăng nhập email/mật khẩu; mật khẩu sai bị 403; **đổi mật khẩu ⇒ phiên cũ 401** |
| `verify-password-setup-notification.ps1` | ✅ **6/6 bước** | Đăng ký → duyệt 2 bước → **thông báo `PASSWORD_SETUP_REQUIRED` với `action_url = /crm/setup-password?token=…`** → đặt mật khẩu → đăng nhập email/mật khẩu |
| `verify-admin-login.ps1` | ✅ **4/4 bước** | Mật khẩu sai bị 403; TOTP qua lệnh seed; `/admin/me` đúng; token quản trị **không** gọi được route nghiệp vụ (401) |
| `verify-admin-gateway.ps1` | ✅ **6/6 bước** | Route quản trị qua Gateway không cần token; token quản trị bị 403 trên route nghiệp vụ; đăng xuất ⇒ token bị thu hồi ngay (401) |

**Ghi nhận:** trong lần chạy này, `verify-password-setup-notification.ps1` tạo hồ sơ `nhanvu.thongbao.1796154048@apex.test` — thông báo **đã tới thật**, `action_url` đúng định dạng `/crm/setup-password?token=q_onGFsAcL83xW20Ckrcq7YGbKWQj75pUAISQL-xemE`.

### Bước 4 — Chạy lại test tự động

**Lệnh:** `go test ./...` trong `services/iam` và `services/notify`.

**Kết quả:** IAM — 8 package xanh (`cmd/server`, `domain`, `config`, `password`, `secretbox`, `totp`, `repository`, `httpapi`); Notify — 3 package xanh (`kafka`, `service`, `httpapi`).

**Lệnh:** `npm test` trong `web`.

**Kết quả:** **5 file / 38 test xanh**. (Có stack trace `jsdom navigation` trong log nhưng là log cảnh báo của test xử lý 401, không phải lỗi — `Test Files 5 passed (5)`.)

### Bước 5 — Kiểm tra trình duyệt thật

Dùng công cụ trình duyệt (MCP `cursor-ide-browser`).

| Trang | Kết quả |
|---|---|
| `/crm/login` | ✅ Nút **Google SSO** + ô **Email** + ô **Mật khẩu** + nút Đăng nhập + Dev Login. Đúng yêu cầu "đăng nhập ngoài admin cũng phải hiện cả nhập email hoặc mật khẩu" |
| `/admin/login` | ✅ 3 khối: **Quản trị (email + mật khẩu + 2FA)**, **Google SSO**, **Nhân sự (email + mật khẩu)**, **Dev Login** |
| `/admin/system-admin` | ✅ Đăng nhập 2FA thành công (mật khẩu → mã TOTP → chuyển tới `/admin/system-admin`). Trang hiện **2 ô riêng biệt**: "Tài khoản nhân sự (bao gồm giám đốc) — Từ 1 đến 360 ngày" (giá trị 30) và "Tài khoản quản trị hệ thống" (giá trị 7). Có nút Lưu cấu hình, đổi mật khẩu, sinh lại TOTP |
| `/admin/users` | ✅ Bảng **17 tài khoản** (đúng bằng `SELECT count(*) FROM users` = 17). Cột: Họ tên / Mã NV / Cấp / Khối / Trạng thái. Bấm 1 dòng ⇒ mở **panel hồ sơ chi tiết**: mã NV, cấp bậc, khối chức năng, vị trí `t1`, trạng thái mật khẩu ("Chưa đặt mật khẩu"), liên kết Google, thời điểm kích hoạt + 5 nút: **Sửa thông tin hồ sơ / Đặt mật khẩu / Chia sẻ link đăng ký / Vô hiệu hóa tài khoản / Chuyển đơn vị** |
| `/crm/signup?invite=…` | ✅ **Chỉ có nút Google**, không có ô email/mật khẩu. 3 trạng thái đúng thiết kế |
| `/crm/setup-password?token=…` | ✅ 2 ô: "Mật khẩu mới" + "Nhập lại mật khẩu", nút Đặt mật khẩu. Ghi rõ "Tối thiểu 12 ký tự" |

**Lưu ý về trình duyệt:** `browser_navigate` không có `viewId` luôn nhảy về tab cũ; phải truyền `viewId` hoặc `newTab: true`. `browser_fill` lỗi `i.value.substring is not a function` với ô `input` có `type="text"` do giá trị được set bằng React ⇒ dùng `browser_type` hoặc gán trực tiếp qua CDP `Runtime.evaluate` làm thay thế.

### Bước 6 — Tổng hợp tài khoản để người dùng tự thử

Đọc trực tiếp từ PostgreSQL:

```sql
SELECT email, status, level_code, department_function, (password_hash IS NOT NULL) AS has_password FROM users;
```

Kết quả: **17 tài khoản** — 14 tài khoản mẫu (`ceo@apex.test`, `gd.kd@`, `hr@`, `marketing@`, `truong.phong@`, `truong.nhom@`, `vanhanh@`, `sale1@`, `sale2@`) + 7 hồ sơ `nhanvu.thongbao.*` do script kiểm chứng tạo ra + 1 hồ sơ `nhanvu.thongbao@apex.test` (chờ duyệt).

Kiểm tra `system_admins`: `admin@apex.test`, `totp_enabled = true`, `totp_confirmed_at = 2026-12-01 14:42:31`.

Kiểm tra `session_settings`: `staff_session_days = 30`, `admin_session_days = 7`.

### Bước 7 — Thêm script `scripts/seed-staff-passwords.ps1` (để người dùng tự thử được ngay)

**Vấn đề phát hiện:** 9 tài khoản mẫu (`ceo@`, `gd.kd@`, `hr@`, `marketing@`, `truong.phong@`, `truong.nhom@`, `vanhanh@`, `sale1@`, `sale2@`) **chưa có mật khẩu** ⇒ người dùng chỉ đăng nhập được bằng Google (trên máy dev không có Google OAuth client thật) hoặc Dev Login. Không kiểm chứng được luồng "đăng nhập bằng email + mật khẩu" mà người dùng yêu cầu.

**Cách hiệu:** đặt mật khẩu qua **API thật** (`PUT /api/v1/users/{id}/password`), không ghi thẳng SQL — cùng đường mà UI `/admin/users` dùng.

**Lần thử sai 1:** script đọc response của `GET /api/v1/personnel` bằng khoá `items` ⇒ ra 0 nhân sự. Response thật dùng khoá **`personnel`**.

**Lần thử sai 2:** đặt mật khẩu cho `ceo@apex.test` (chính tài khoản script đang dùng) ⇒ `PUT` tăng `token_version` ⇒ **thu hồi phiên của chính script** ⇒ các bước sau nhận 401 `PHIEN_KHONG_HOP_LE`. Đây chính là cơ chế thu hồi phiên hoạt động đúng, không phải lỗi.

**Sửa:** đăng nhập lại (`POST /api/v1/auth/dev`) trước **mỗi** lần gọi API trong vòng lặp.

**Kết quả:** đặt mật khẩu cho **11 tài khoản** (bỏ qua 6 tài khoản đã có mật khẩu). Xác nhận `POST /api/v1/auth/login-password` trả **200** cho `ceo@apex.test`, `sale1@apex.test`, `hr@apex.test`, `gd.kd@apex.test`.

**Kiểm chứng trình duyệt:** đăng nhập `sale1@apex.test` / `NhanVien@Apex2026` tại `/crm/login` ⇒ thành công, chuyển thẳng `/crm/`, hiện "Ngo Van Sale Mot · APX-000008 · L5 SALES".

## 5. Kiểm chứng

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Health 4 service | `GET /healthz` × 4 | ✅ 8080/8090/8081/8082 = 200 |
| Route SPA (5 route) | `Invoke-WebRequest` + `Accept: text/html` | ✅ 200 |
| Hạn phiên + personnel E2E | `scripts/verify-password-login.ps1` | ✅ **11/11** |
| Thông báo đặt mật khẩu E2E | `scripts/verify-password-setup-notification.ps1` | ✅ **6/6** |
| Đăng nhập System Admin 2FA | `scripts/verify-admin-login.ps1` | ✅ **4/4** |
| Phân tách danh tính qua Gateway | `scripts/verify-admin-gateway.ps1` | ✅ **6/6** |
| Test Go IAM | `go test ./...` | ✅ 8 package xanh |
| Test Go Notify | `go test ./...` | ✅ 3 package xanh |
| Test web | `npm test` | ✅ **38/38** |
| Trình duyệt thật (6 trang) | MCP browser | ✅ tất cả render đúng |
| Đặt mật khẩu tài khoản mẫu | `scripts/seed-staff-passwords.ps1` | ✅ 11 tài khoản |
| Đăng nhập email/mật khẩu (4 tài khoản) | `POST /api/v1/auth/login-password` | ✅ 200 |
| Đăng nhập email/mật khẩu trên trình duyệt | `/crm/login` → `sale1@apex.test` | ✅ vào thẳng `/crm/` |

## 6. Việc còn lại và rủi ro

**Việc còn lại:**
1. Test end-to-end tự động trên trình duyệt (Playwright) — mục #26 ở skill 12.
2. Google OAuth **thật** chưa kiểm chứng được trên máy dev (thiếu client ID/secret thật). Luồng đăng ký Google đã có route phát triển `POST /api/v1/invitations/dev-accept` chạy **cùng use case thật**, nhưng bước xác minh chữ ký ID token của Google thì chưa chạy trên máy này.

**Rủi ro:**
- `session_settings` hiện đang là `staff = 30` ngày, `admin = 7` ngày (giá trị mặc định) — chưa phải 360. Người dùng có thể đổi trên `/admin/system-admin`.
- 7 hồ sơ `nhanvu.thongbao.*` còn sót lại trong DB từ các lần chạy script kiểm chứng — là dữ liệu thật do use case thật tạo ra, không phải dữ liệu giả. Xóa cần hỏi trước (hành động khó đảo ngược).
- Trang `/admin/users` hiện yêu cầu đăng nhập **System Admin**; nếu đăng nhập bằng tài khoản nghiệp vụ (CEO) thì vào cổng CRM, không vào được cổng Admin — đúng nguyên tắc "tách 2 khoá token".

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Mục 2.2.5.E2 mới: trang đăng ký `/signup` (lỗi, nguyên nhân, cách sửa, 3 trạng thái).
- Mục 5.1: thêm 2 dòng vào bảng định tuyến CRM và Admin.
- Mục 7: thêm dòng **44** (lệch so với thiết kế).
- Mục 9: thêm dòng lịch sử **32b**; sửa lỗi 2 dòng lịch sử 31/32 bị nối chuỗi.
- Thêm mục 2.2.5.F2: bảng kiểm chứng lại (script HTTP + test + trình duyệt thật) + ghi nhớ sai lầm kiểm tra route SPA.
- Mục 5.1: thêm script `scripts/seed-staff-passwords.ps1` vào danh sách scripts kiểm chứng.
