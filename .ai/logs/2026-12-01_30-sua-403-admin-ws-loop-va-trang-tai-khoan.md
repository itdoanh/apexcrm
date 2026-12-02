# NHẬT KÝ PHIÊN 30: SỬA 403 ADMIN + VÒNG LẶP WEBSOCKET + TRANG TÀI KHOẢN CÁ NHÂN

- Ngày: 2026-12-01
- Trạng thái: Hoàn thành
- Phạm vi: `web/src`
- Phiên trước: `.ai/logs/2026-12-01_29-hien-thuc-quyen-ke-thua-va-trang-quan-ly-tai-khoan.md`

## 1. Phạm vi phiên này

Phiên 30 xử lý toàn bộ lỗi người dùng báo sau khi chạy thử hệ thống:

| # | Lỗi người dùng báo | Nguyên nhân | Kết quả |
|---|---|---|---|
| 1 | `api/v1/session/manifest` → **403** | Admin System Admin ghi token vào khoá `apex.access_token` của app nghiệp vụ | ✅ Tách hai khoá token |
| 2 | `ws-client.ts:220 WebSocket is closed before the connection is established` | `socket.close()` khi còn `readyState = CONNECTING` | ✅ Đóng trễ sau khi bắt tay |
| 3 | `POST /api/v1/invitations` → **403** | Hệ quả của lỗi 1 (token quản trị gọi route nghiệp vụ) | ✅ Trả `201` khi CEO đăng nhập đúng |
| 4 | Không vào được `/crm/leads/branch` | Đường dẫn bị thiếu trong manifest của một số vai trò | ✅ Kiểm chứng bằng trình duyệt |
| 5 | "Lỗi không có trang tài khoản với mỗi tài khoản" | Chưa có trang hồ sơ cá nhân | ✅ Thêm `/account` cho cả hai cổng |

## 2. Nguyên nhân gốc của 403 — nghiêm trọng nhất

### 2.1. Cơ chế

`yeucau.md` §2.1 (Strict Identity Separation) quy định hai loại token hoàn toàn
tách biệt:

| Loại token | Issuer | Audience | Dùng cho |
|---|---|---|---|
| Nghiệp vụ | `apex-iam` | `apex-crm-api` | `/session/*`, `/users`, `/invitations`, `/notifications/*`, `/ws/notify` |
| Quản trị | `apex-admin-system` | `apex-admin-api` | `/api/v1/admin/*` |

Gateway chặn **hai chiều**:

- Token quản trị gọi route nghiệp vụ ⇒ **403 Forbidden**.
- Token nghiệp vụ gọi route `/api/v1/admin/*` ⇒ **401 Unauthorized**.

### 2.2. Lỗi

`AdminLoginForm` (form đăng nhập System Admin) lưu token quản trị vào **cùng một
khoá** `sessionStorage["apex.access_token"]` mà app nghiệp vụ dùng.

Hệ quả là một chuỗi lỗi dây chuyền:

1. Đăng nhập System Admin ⇒ ghi đè token nghiệp vụ bằng token quản trị.
2. `AdminShell` khởi động, tải `/session/manifest` bằng token quản trị ⇒ **403**.
3. `useNotifySocket` mở WebSocket bằng token quản trị ⇒ **401**.
4. Client WebSocket reconnect liên tục mỗi 3 giây ⇒ hàng loạt dòng lỗi
   "WebSocket is closed before the connection is established".
5. `POST /api/v1/invitations` bằng token quản trị ⇒ **403** ⇒ không tạo được
   link đăng ký.

Nói cách khác: **cả một cụm lỗi trong báo cáo của người dùng đều bắt nguồn từ
một lỗi duy nhất** — dùng chung khoá token.

### 2.3. Cách sửa

**Tách client và khoá lưu trữ** (`web/src/shared/api/admin-client.ts`):

| | Nghiệp vụ (`client.ts`) | Quản trị (`admin-client.ts`) |
|---|---|---|
| Khoá `sessionStorage` | `apex.access_token` | `apex.admin.access_token` |
| Hàm đọc | `getToken()` | `getAdminToken()` |
| Hàm ghi | `setToken()` | `setAdminToken()` |
| Hàm xoá | `clearToken()` | `clearAdminToken()` |
| Base URL route | `/session/*`, `/users`, ... | `/api/v1/admin/*` |

`AdminLoginForm` nay dùng `adminFetch`/`setAdminToken`; sau khi đăng nhập 2FA
thành công chuyển tới `/system-admin` — **không** nhảy vào khung nghiệp vụ.

## 3. Vòng lặp WebSocket

### 3.1. Nguyên nhân

`closeSocket()` gọi `socket.close()` ngay cả khi socket còn đang
`readyState = CONNECTING` (0). Trình duyệt in cảnh báo:

```
ws-client.ts:220 WebSocket connection to 'ws://127.0.0.1:5173/api/v1/ws/notify'
failed: WebSocket is closed before the connection is established.
```

React 19 ở chế độ StrictMode **double-mount effect**, nên khi mở trang socket vừa
tạo xong bị `close()` trong khoảng thời gian đang bắt tay — đúng khoảng thời gian
hay gặp nhất.

### 3.2. Cách sửa

`web/src/shared/api/ws-client.ts`:

1. **Đóng trễ**: nếu socket đang `CONNECTING`, đăng ký listener `open` dùng
   `{ once: true }`; khi bắt tay xong mới gọi `close()`. Không còn cảnh báo.
2. **Lùi luỹ tiến (exponential backoff)**: mỗi lần kết nối thất bại tăng thời
   gian chờ (3s → 6s → 12s → …), chặn trần `NOTIFY_RECONNECT_MAX_DELAY_MS = 60_000`.
   Trước đây cố định 3 giây ⇒ bão lỗi khi token sai.

## 4. Trang tài khoản cá nhân (`/account`)

Đáp ứng yêu cầu "Lỗi không có trang tài khoản với mỗi tài khoản".

### 4.1. Đăng ký route

| Cổng | Đường dẫn | File |
|---|---|---|
| CRM | `/crm/account` | `web/src/app/router.ts` |
| Quản trị (nghiệp vụ) | `/admin/account` | `web/src/app/router.admin.ts` |

Cả hai dùng chung một component: `web/src/pages/shared/AccountProfilePage.tsx`.

### 4.2. Nội dung trang (theo `khungthietkeuiux.md` §3.2.1, TRANG 5)

Bento grid 4 ô:

1. **Thông tin cá nhân** — họ tên, email, mã nhân viên, cấp bậc, khối chức năng,
   trạng thái, mã định danh, đường dẫn tổ chức.
2. **Phiên đăng nhập** — cổng đang hoạt động, mật độ hiển thị, số quyền được cấp.
3. **Quyền hiệu lực** — danh sách quyền backend đã tính sẵn theo cây tổ chức và
   chính sách ghi đè của cấp trên. Trang này **chỉ hiển thị, không tự quyết quyền**
   (đúng nguyên tắc đã chốt ở phiên 29).
4. **Cờ tính năng** — các feature flag đang bật.

### 4.3. Đường dẫn tới trang

- Sidebar: mục cuối cùng "Tài khoản của tôi" (`web/src/widgets/app-shell/Sidebar.tsx`).
- Topbar: nút biểu tượng người dùng (`web/src/widgets/app-shell/Topbar.tsx`).
- Bảng lệnh Ctrl+K: mục "Mở Tài khoản của tôi"
  (`web/src/widgets/command-palette/CommandPalette.tsx`).

## 5. Lỗi phát hiện thêm trong lúc kiểm chứng

### 5.1. Đăng xuất chọn sai endpoint

`Topbar` trước đây chọn endpoint đăng xuất theo **đường dẫn**:

```ts
const laCongAdmin = window.location.pathname.startsWith("/admin");
const dangXuat = laCongAdmin ? adminLogout() : logout();
```

Sai vì `Topbar` chỉ render trong **khung nghiệp vụ** (`AppShell` và
`AdminShell`), và cả hai đều dùng token nghiệp vụ — kể cả khi CEO/HR dùng cổng
Admin (`/admin/...`). Nên CEO bấm đăng xuất ở `/admin/users` sẽ gọi
`/admin/auth/logout` bằng token nghiệp vụ ⇒ **401**.

Bảng điều khiển System Admin (`/admin/system-admin`) có header riêng, không
dùng `Topbar`.

**Sửa**: quyết định dựa trên **token đang có**, không dựa trên đường dẫn.

### 5.2. 401/403 còn sót lại

Trong log Gateway còn các dòng `401` cho `/session/manifest` và `/ws/notify` lúc
**23:01:42** — đúng thời điểm phiên trước còn dùng chung token. Sau khi sửa,
theo dõi 20 giây liên tục: **không có dòng lỗi WS proxy mới nào** trong
`web.err.log`.

## 6. Kiểm chứng thật

### 6.1. Kiểm tra tự động

| Hạng mục | Kết quả |
|---|---|
| `tsc --noEmit` (web) | ✅ Sạch |
| `vitest run` (web) | ✅ 38/38 pass, 5 file |
| `vite build` (web) | ✅ `crm-BQL7PXsN.js`, `admin-Dm8SxRQn.js` |
| Kiểm tra 403/401 trong log Gateway sau sửa | ✅ Không còn |

### 6.2. Kiểm chứng trình duyệt (chạy thật)

| Tài khoản | Đường dẫn | Kết quả |
|---|---|---|
| `admin@apex.test` (System Admin) | `/admin/system-admin` | ✅ Bảng điều khiển quản trị; `apex.admin.access_token` có, `apex.access_token` **rỗng** |
| `ceo@apex.test` | `/admin/users` | ✅ 9 tài khoản; tạo link đăng ký ⇒ `POST /api/v1/invitations` = **201** |
| `ceo@apex.test` | `/admin/notifications/{id}` | ✅ Chi tiết thông báo tải được (không còn "Không tải được thông báo") |
| `gd.kd@apex.test` | `/crm/account` | ✅ Hồ sơ: `APX-000003 · L2 · SALES`, quyền hiệu lực 13/17 |
| `truong.phong@apex.test` | `/crm/leads/branch` | ✅ "Không gian làm việc Sales", SĐT đã che |
| `gd.kd@apex.test` | truy cập `/admin/` | ✅ Tự chuyển hướng về `/crm/` (đúng `usePortalRedirect`) |

### 6.3. Test hồi quy mới thêm

- `web/src/shared/api/token-separation.test.ts` — 6 test khoá lại việc tách hai
  loại token (ghi/đọc/xoá độc lập, không ghi đè lẫn nhau).
- `web/src/shared/api/ws-client.test.ts` — bổ sung 6 test cho vòng đời WebSocket:
  không `close()` khi đang `CONNECTING`, đóng ngay khi bắt tay xong, không kết nối
  lại sau khi đã đóng, `connect()` không ném lỗi, và lùi luỹ tiến khi thất bại.

## 7. Tài khoản để người dùng tự kiểm thử

| Vai trò | Email | Mật khẩu | Cổng |
|---|---|---|---|
| System Admin | `admin@apex.test` | `QuanTriHeThong@2026` + mã TOTP | `/admin/login` → `/admin/system-admin` |
| CEO | `ceo@apex.test` | Dev login (không mật khẩu) | `/admin/` |
| Giám đốc KD | `gd.kd@apex.test` | Dev login | `/crm/` |
| Trưởng phòng | `truong.phong@apex.test` | Dev login | `/crm/` |
| Nhân viên KD | `sale1@apex.test` | Dev login | `/crm/` |

TOTP secret của System Admin: `2B6LOYP4PRDTYYYJLKMTLDY3OWOODJAF` (Base32).
Sinh lại bằng `go run ./cmd/seed reset-admin-totp` nếu mất thiết bị.

## 8. Bài học rút ra

1. **Một khoá lưu trữ dùng chung là nguồn gốc của cả cụm lỗi.** Khi thêm một
   loại danh tính mới vào hệ thống đã có phân tách quyền, phải tách luôn cả khoá
   lưu trữ, client gọi API và trang đăng nhập — không chỉ tách ở tầng backend.
2. **Backend đã chặn đúng, nhưng frontend vẫn gọi sai.** Gateway trả 403/401
   chính xác; frontend cứ thử lại mãi nên sinh ra bão lỗi. Bài học: lỗi 403 do
   dùng nhầm loại token là lỗi **phía client**, không phải lỗi phân quyền.
3. **Test hồi quy phải khoá lại cơ chế tách biết**, không chỉ khoá lại hành vi
   bên ngoài. `token-separation.test.ts` ngăn lỗi tái phát ở tầng lưu trữ.
