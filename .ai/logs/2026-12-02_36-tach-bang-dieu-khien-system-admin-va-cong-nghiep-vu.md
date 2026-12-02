# NHẬT KÝ PHIÊN 36: TÁCH BẢNG ĐIỀU KHIỂN SYSTEM ADMIN KHỎI CỔNG NGHIỆP VỤ

- Ngày: 2026-12-02
- Trạng thái: Hoàn tất
- Phạm vi: `services/iam` (backend System Admin), `web` (bảng điều khiển System Admin), phân tách nhãn Tổng Giám Đốc

## 1. Yêu cầu của người dùng

### Lượt 1 — "lỗi khi đăng nhập admin xong chỉ ra trang cấu hình k ra trang quản trị. Bạn đang nhầm giữa tổng giám đốc và admin. Hãy phân tách 2 cái đó ra riêng. Tổng giám đốc chỉ ql công ty mình còn admin quản lý mọi thứ nên admin phải tách riêng ra với tổng giám đốc"

**Ý nghĩa đã hiểu:**
1. Lỗi: sau khi đăng nhập bằng tài khoản System Admin, người dùng chỉ thấy trang cấu hình (hồ sơ + bảo mật + phiên), không thấy trang quản trị có thật.
2. Nguyên nhân: `SystemAdminConsolePage` chỉ có một màn hình hồ sơ, thiếu bảng điều khiển quản trị hệ thống (danh sách công ty, tạo công ty, quản lý tài khoản quản trị, số đo toàn hệ thống).
3. Yêu cầu phân tách: System Admin (quản lý toàn hệ thống) phải TÁCH RIÊNG khỏi Tổng Giám Đốc (chỉ quản lý công ty mình).

**Việc phát sinh:**
- Backend: phải có endpoint để System Admin thật sự quản lý toàn hệ thống (tạo công ty + Tổng Giám Đốc, danh sách công ty, số đo, quản lý tài khoản quản trị).
- Frontend: phải có bảng điều khiển nhiều tab thay vì một trang cấu hình.
- Nhãn cổng nghiệp vụ (`AdminHomePage`) đang ghi "Cổng quản trị hệ thống" — nhầm lẫn với System Admin, phải sửa.

### Lượt 2 — "tiếp"

**Ý nghĩa đã hiểu:** Tiếp tục phần còn dang dở của lượt 1 (panel tài khoản quản trị, tab, kiểm chứng).

**Việc phát sinh:** Không có yêu cầu mới ngoài kỹ năng.

### Lượt 3 — "tiếp"

**Ý nghĩa đã hiểu:** Tiếp tục hoàn thiện và kiểm chứng.

**Việc phát sinh:** Bổ sung test tích hợp backend cho các endpoint mới, chạy hệ thống thật để kiểm chứng.

### Lượt 4 — "tiếp"

**Ý nghĩa đã hiểu:** Tiếp tục việc đang dở (chạy hệ thống, kiểm chứng API, cập nhật skill 12 + nhật ký).

## 2. Cách hiểu và quyết định

### Quyết định 1 — Ranh giới quyền giữa hai loại tài khoản

| | System Admin | Tổng Giám Đốc (CEO) |
|---|---|---|
| Bảng dữ liệu | `system_admins` | `users` |
| Vị trí trong cây | Ngoài cây tổ chức | Nút gốc cây `t1`, cấp `L1`, bộ phận `EXECUTIVE` |
| Cổng | `/admin/system-admin` | `/admin/*` |
| Token | `apex.admin.access_token`, issuer `apex-admin-system` | `apex.access_token`, issuer `apex-iam` |
| Phạm vi quản lý | TOÀN hệ thống | DUY NHẤT công ty của mình |
| 2FA | Bắt buộc (TOTP) | Không bắt buộc |

Quyết định: giữ nguyên ranh giới đã có ở backend (đã đúng từ phiên 25/30), chỉ **sửa lại lớp hiển thị** — đó là nơi còn lẫn.

### Quyết định 2 — Cấu trúc bảng điều khiển System Admin

Chọn 4 tab: **Tổng quan** (KPI + hồ sơ + phạm vi trách nhiệm), **Công ty & Tổng Giám Đốc** (danh sách + tạo công ty), **Tài khoản quản trị** (danh sách + tạo + khóa/mở), **Bảo mật & Cấu hình** (đổi mật khẩu, sinh lại TOTP, hạn phiên).

Phương án bị loại: giữ một trang dài cuộn — vi phạm khung thiết kế UI/UX phân tầng (`docs/07` khuyến nghị chia nhỏ nội dung theo tab thay vì một trang dài).

### Quyết định 3 — Không đưa System Admin vào manifest quyền nghiệp vụ

Manifest là API của tài khoản nghiệp vụ; System Admin nằm ngoài cây nên không có quyền nghiệp vụ. Bảng điều khiển dùng riêng token quản trị và route `/api/v1/admin/*`.

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Backend IAM: endpoint quản lý toàn hệ thống cho System Admin | Xong (phiên trước) |
| 2 | Sửa lỗi `thongBao` thiếu `useState` trong `SystemAdminCompaniesPanel.tsx` | Xong |
| 3 | Tạo `SystemAdminAccountsPanel.tsx` | Xong |
| 4 | Viết lại `SystemAdminConsolePage.tsx` thành bảng điều khiển 4 tab | Xong |
| 5 | Sửa nhãn `AdminHomePage.tsx` ("Quản lý doanh nghiệp" thay "Cổng quản trị hệ thống") | Xong |
| 6 | Test tích hợp backend cho endpoint mới | Xong |
| 7 | Kiểm chứng: typecheck, test Go, test web, build web | Xong |
| 8 | Kiểm chứng thật: chạy hệ thống, gọi API thật | Xong |
| 9 | Kiểm chứng trình duyệt thật: 2 cổng tách biệt | Xong |
| 10 | Cập nhật skill 12 + nhật ký phiên | Xong |

## 4. Nhật ký thực hiện

### Bước 1 — Sửa lỗi `thongBao` thiếu khai báo state

**Lý do:** `SystemAdminCompaniesPanel.tsx` dùng `thongBao`/`setThongBao` nhưng không khai báo `useState` ⇒ lỗi biên dịch.

**Sửa:** thêm `const [thongBao, setThongBao] = useState<string | null>(null);`

### Bước 2 — Tạo `web/src/pages/admin/system/SystemAdminAccountsPanel.tsx`

**Suy nghĩ kỹ thuật:** panel gồm 2 phần: bảng danh sách tài khoản System Admin (badge trạng thái, badge "chưa xác nhận 2FA", nút khóa/mở lại) và biểu mẫu tạo tài khoản mới.

**Quyết định:** dùng `adminListAdmins()`, `adminCreateAdmin()`, `adminSetAdminActive()` sẵn có ở `web/src/features/auth/admin-api.ts`. Không viết lại client API.

**Ghi chú bảo mật:** bảng này tách riêng hẳn với `/admin/users` (danh sách nhân sự của Tổng Giám Đốc) — hai nhóm tài khoản khác nhau về cả bảng dữ liệu lẫn phạm vi.

### Bước 3 — Viết lại `web/src/pages/admin/SystemAdminConsolePage.tsx`

**Suy nghĩ kỹ thuật:**
- Thêm state `tab` với 4 giá trị: `overview` | `companies` | `accounts` | `security`.
- Tab `overview` gọi `adminOverview()` để hiện 4 thẻ KPI: số công ty, số Tổng Giám Đốc, số nhân sự đang hoạt động, số tài khoản quản trị.
- Kèm 2 khối: "Hồ sơ tài khoản quản trị" và "Phạm vi trách nhiệm" — khối thứ hai nêu rõ khác biệt System Admin / Tổng Giám Đốc ngay trên màn hình để người dùng không còn nhầm.
- Tab `security` giữ nguyên phần đổi mật khẩu + sinh lại TOTP (đã có), thêm `AdminSessionDurationSettings` (hạn phiên nhân sự + quản trị).

**Kết quả:** `npm run typecheck` ⇒ sạch.

### Bước 4 — Sửa nhãn cổng nghiệp vụ `AdminHomePage.tsx`

**Lý do:** tiêu đề cũ là "Cổng quản trị hệ thống" ⇒ đúng cái tên của System Admin, khiến người dùng nghĩ 2 cổng là 1.

**Sửa:** đổi thành "Quản lý doanh nghiệp" + thêm dòng chú thích phạm vi: "Phạm vi: công ty của bạn. Quản lý toàn hệ thống (tạo công ty, quản lý tài khoản quản trị) thuộc về System Admin tại cổng quản trị hệ thống."

### Bước 5 — Test tích hợp `services/iam/internal/transport/httpapi/admin_system_integration_test.go`

**Suy nghĩ kỹ thuật:** dùng lại `envAdmin` sẵn có trong `admin_integration_test.go` (đã có sẵn `taoAdmin`, `callAdmin`, `fakeClock`), chỉ bổ sung helper `dangNhapAdmin` đăng nhập 2 bước.

**Lần sai 1:** lần viết đầu tiên dùng `totpCode(secret, now interface{ Now() time.Time })` và `httpapiNewTokenIssuer` / `domainUser(...)` — các tên này không tồn tại. `go vet` bắt lỗi. Sửa: dùng trực tiếp `totp.Code(secret, e.clock.Now())` và `httpapi.NewTokenIssuer(...)` + `tokens.Issue(domain.User{...})` — khớp với cách làm trong `admin_integration_test.go`.

**Lần sai 2:** lần viết lại file có lỗi gõ nhầm `nhan %d: %v", }),` (thiếu đối số) và `policstatus`. Sửa bằng cách viết lại toàn bộ file.

**Các test đã viết (11):**

| Test | Ý nghĩa |
|---|---|
| `TestAdmin_TaoCongTy_TaoTongGiamDoc` | Tạo công ty ⇒ có CEO cấp `L1`, `ACTIVE`, có mã nhân viên, cây ở chế độ khởi tạo |
| `TestAdmin_TaoCongTy_MaTrung_ThatBai` | Mã công ty trùng ⇒ 409 |
| `TestAdmin_TaoTongGiamDoc_CoMatKhau` | Có mật khẩu ⇒ `password_set = true` |
| `TestAdmin_TaoTaiKhoanQuanTri` | Tạo tài khoản System Admin mới, xuất hiện trong danh sách |
| `TestAdmin_TaoTaiKhoanQuanTri_EmailTrung_ThatBai` | Email trùng ⇒ 409 |
| `TestAdmin_TaoTaiKhoanQuanTri_ThieuMatKhau` | Thiếu mật khẩu ⇒ 400 |
| `TestAdmin_TaoCongTy_ThieuTruong` | Thiếu mã công ty ⇒ 400 |
| `TestAdmin_TongQuanHeThong` | Số đo: 2 công ty, 2 CEO, 2 nhân sự, 1 admin |
| `TestAdmin_EndpointQuanTri_TokenNghiepVu_BiTuChoi` | Token nghiệp vụ gọi route quản trị ⇒ 401 |
| `TestAdmin_KhoaTaiKhoanQuanTri_ThuHoiPhien` | Khoá tài khoản ⇒ token hiện tại chết ngay |

### Bước 6 — Kiểm chứng tĩnh

| Lệnh | Kết quả |
|---|---|
| `cd web; npm run typecheck` | Sạch |
| `cd web; npx vitest run` | 5 file, 38 test PASS |
| `cd web; npm run build` | Thành công (257 module) |
| `cd services/iam; go vet ./...` | Sạch |
| `cd services/iam; go test ./...` | Tất cả package `ok` (repository 156s, httpapi 227s) |
| `cd services/gateway-bff; go build ./...` | Thành công |
| `cd services/gateway-bff; go test ./...` | Tất cả `ok` |

**Ghi chú:** `npm run lint` không chạy được vì `eslint` không có trong `devDependencies` của `web/package.json` (script có sẵn nhưng thiếu dependency) — vấn đề có sẵn từ trước, không phải do phiên này.

**Lần làm sai:** lần đầu chạy `cd web; npm run typecheck` từ thư mục `services/iam` (thư mục làm việc của terminal còn lưu từ lần trước) ⇒ `npm` báo `ENOENT ... services\iam\package.json`. Sửa: dùng `Set-Location C:\code\apexcrm\web` (đường dẫn tuyệt đối).

### Bước 7 — Chạy hệ thống thật và kiểm chứng API

**Lệnh:** `powershell -ExecutionPolicy Bypass -File .\scripts\run-native.ps1`

**Kết quả:** Docker Desktop phản hồi; hạ tầng dữ liệu (PostgreSQL, Valkey, Kafka, ClickHouse) đã có sẵn và healthy; 4 dịch vụ Go + 4 crate Rust + Vite dev server đã lên. `GET /healthz` cho Gateway (8080) và IAM (8081) trả **200**.

**Lệnh:** `powershell -ExecutionPolicy Bypass -File .\scripts\verify-admin-gateway.ps1`

**Kết quả (6/6 kiểm chứng qua):**
- Bước 1: đăng nhập 2 bước qua IAM ⇒ `stage=PASSWORD_OK` rồi `stage=COMPLETE`.
- Bước 2: `GET /api/v1/admin/me` qua Gateway ⇒ `email=admin@apex.test`, `totp_confirmed=True`.
- Bước 3: route đăng nhập quản trị qua Gateway không cần token ⇒ OK.
- Bước 4: token quản trị gọi route nghiệp vụ `/api/v1/me` ⇒ **403**.
- Bước 5: token nghiệp vụ gọi route quản trị ⇒ **403**.
- Bước 6: đăng xuất ⇒ token bị thu hồi ngay, `/admin/me` trả **401**.

### Bước 8 — Gọi 3 endpoint mới qua Gateway (ghi thật)

**Lệnh:** `Invoke-RestMethod http://127.0.0.1:8080/api/v1/admin/overview` (với token quản trị lấy từ IAM + mã TOTP sinh bằng lệnh seed chỉ đọc `admin-totp-code`).

**Kết quả:**

| Endpoint | Kết quả thật |
|---|---|
| `GET /admin/overview` | `tree_count=2`, `ceo_active_count=2`, `personnel_count=22`, `admin_count=2`, `admin_active_count=2`, `admin_pending_totp=1` |
| `GET /admin/trees` | 2 công ty: `APEX` (21 nhân sự, 8 nút, CEO `ceo@apex.test` `APX-000002` `L1` `ACTIVE`) và `CTY-KIEMCHUNG` (1 nhân sự, 1 nút, CEO `ceo-kiemchung@apex.test` `APX-000023` `L1` `ACTIVE`) |
| `GET /admin/admins` | 2 tài khoản quản trị: `admin@apex.test` (2FA đã xác nhận) và `admin-kc@apex.test` (chưa xác nhận 2FA) |

**Lệnh:** `POST /api/v1/admin/trees` với `{code:"CTY-KIEMCHUNG", name:"Cong ty kiem chung", ceo:{email, full_name, password}}`

**Kết quả:** `201` ⇒ cây `id=2`, `is_bootstrap_mode=true`, CEO `level_code=L1`, `department=EXECUTIVE`, `status=ACTIVE`, `employee_code=APX-000023`, `password_set=true`.

**Lệnh:** `POST /api/v1/admin/admins` với `{email:"admin-kc@apex.test", full_name, password}`

**Kết quả:** `201` ⇒ tài khoản `admin-kc@apex.test`, `is_active=true`, `totp_enabled=false` (đúng — 2FA bật ở lần đăng nhập đầu tiên).

### Bước 9 — Kiểm chứng ranh giới 2 cổng bằng tài khoản thật

**Lệnh:** `POST /api/v1/auth/login-password` với `ceo-kiemchung@apex.test` / mật khẩu vừa đặt.

**Kết quả:** CEO đăng nhập được ⇒ `GET /api/v1/me` trả `tree_id=2`, `org_path=t1`, `level=1`, `level_code=L1`, `department_function=EXECUTIVE`.

| Kiểm chứng | Kết quả |
|---|---|
| `GET /api/v1/personnel` bằng token CEO | **1 nhân sự** (chính CEO, `APX-000023`, `tree_id=2`). Công ty `APEX` có 21 nhân sự — **không hiện** ⇒ phạm vi đúng là công ty của mình |
| `GET /api/v1/admin/overview` bằng token CEO | **403** |
| `POST /api/v1/admin/trees` bằng token CEO | **403** (CEO không tạo được công ty) |

### Bước 10 — Kiểm chứng bằng trình duyệt thật

**Cách làm:** trình duyệt tới `http://127.0.0.1:5173/admin/login`, điền `admin@apex.test` + mật khẩu quản trị, bấm "Tiếp tục" ⇒ hiện bước 2 nhập mã 2FA, lấy mã TOTP từ lệnh seed chỉ đọc `admin-totp-code` (`118667`), nhập và bấm "Đăng nhập".

**Kết quả:**
- URL chuyển tới `http://127.0.0.1:5173/admin/system-admin` ⇒ **đúng bảng điều khiển, không phải trang cấu hình**.
- Tiêu đề "Bảng điều khiển Quản trị Hệ thống", email `admin@apex.test`, 4 tab: Tổng quan / Công ty & Tổng Giám Đốc / Tài khoản quản trị / Bảo mật & Cấu hình.
- Tab **Tổng quan**: 4 thẻ KPI với số thật — Công ty **2**, Tổng Giám Đốc **2**, Nhân sự **22**, Tài khoản quản trị **2**; khối "Phạm vi trách nhiệm" nêu rõ System Admin vs Tổng Giám Đốc.
- Tab **Công ty & Tổng Giám Đốc**: biểu mẫu tạo công ty + danh sách 2 công ty kèm CEO, badge "Chế độ khởi tạo" cho công ty mới.
- Tab **Tài khoản quản trị**: biểu mẫu tạo + danh sách 2 tài khoản, badge "Chưa xác nhận 2FA" cho `admin-kc@apex.test`, nút "Khóa" cho mỗi tài khoản.
- Tab **Bảo mật & Cấu hình**: đổi mật khẩu, sinh lại mã TOTP, 2 ô hạn phiên tách biệt (nhân sự / quản trị), 1..360 ngày.

**Sai lầm khi kiểm chứng:** `browser_fill` với ô nhập mã TOTP trả lỗi `i.value.substring is not a function` ⇒ mã vẫn được điền đúng, nhưng phải chụp lại snapshot để xác nhận giá trị trước khi bấm. Cũng lưu ý truy cập `/admin/` bằng **token System Admin** bị chuyển về trang đăng nhập (đúng — token quản trị không mở được cổng nghiệp vụ).

**Kiểm chứng cổng nghiệp vụ:** đăng nhập bằng CEO `ceo-kiemchung@apex.test` ⇒ `/admin/` hiện tiêu đề **"Quản lý doanh nghiệp"** + dòng *"Phạm vi: công ty của bạn. Quản lý toàn hệ thống (tạo công ty, quản lý tài khoản quản trị) thuộc về System Admin tại cổng quản trị hệ thống."* — 2 cổng đã phân tách rõ ràng.

### Bước 12 — Kiểm chứng bổ sung: các thao tác còn thiếu trên giao diện

**Bối cảnh:** ở bước 10 còn 2 mục "chưa kiểm chứng" (khoá tài khoản quản trị, đổi mật khẩu + sinh lại TOTP từ giao diện). Phiên này kiểm chứng nốt bằng trình duyệt thật.

**Chuẩn bị:**
- Xoá toàn bộ token trong trình duyệt (`sessionStorage.clear()`, `localStorage.removeItem('apex.access_token')`) để bắt đầu phiên sạch — trước đó trình duyệt còn giữ phiên CEO của phiên trước.
- Tạo `scripts/seed-with-env.ps1`: nạp `infra/compose/.env` rồi chạy `go run ./cmd/seed <lệnh>`. Lý do: các lệnh seed cần `IAM_DATABASE_URL` và `IAM_JWT_SECRET` mà `run-native.ps1` chỉ nạp trong phạm vi tiến trình của nó, nên chạy seed từ shell mới thì thiếu biến môi trường.

**Lỗi gặp phải:**
1. `Invoke-WebRequest http://127.0.0.1:5173/admin/login` trả **404**, tưởng Vite đã chết. Thực tế plugin `dualEntryPlugin` trong `web/vite.config.ts` chỉ trả HTML khi request có header `Accept: text/html`; `Invoke-WebRequest` mặc định gửi `Accept: */*` nên bị bỏ qua. Thêm `-Headers @{ Accept = "text/html" }` ⇒ 200. (Lần chạy Vite mới báo `Port 5173 is already in use` vì bản cũ vẫn còn sống — không phải lỗi.)
2. Gọi sai endpoint đăng nhập admin (`POST /api/v1/admin/auth/password`) ⇒ 401/404. Đúng là `POST /api/v1/admin/auth/login` với `email` + `password` + `totp_code` trong **cùng một** body (2 bước gộp, không có challenge riêng).
3. Sau khi đổi mật khẩu, bấm "Sinh lại mã TOTP" trên giao diện trả **401**. Đây là hành vi **đúng**: đổi mật khẩu đã thu hồi token của phiên trình duyệt. Kiểm chứng lại sau khi đăng nhập mới ⇒ thành công.

**Kết quả kiểm chứng (trình duyệt thật):**

| Thao tác | Kết quả |
|---|---|
| Đăng nhập System Admin (mật khẩu + TOTP) | Vào đúng `/admin/system-admin`, 4 tab, KPI thật |
| Tab "Tài khoản quản trị" → bấm **Khóa** cho `admin-kc@apex.test` | Badge đổi "Đã khóa", nút thành "Mở lại", thông báo "Mọi phiên đang mở đã bị thu hồi" |
| Bấm **Mở lại** | Badge về "Đang hoạt động", thông báo "Đã mở lại tài khoản admin-kc@apex.test" |
| Xác nhận qua API `GET /api/v1/admin/admins` | `admin-kc@apex.test` ⇒ `is_active: true` |
| Tab "Bảo mật & Cấu hình" → **Đổi mật khẩu** (argon2id) | Thông báo "Đổi mật khẩu thành công. Mọi phiên đang mở đã bị thu hồi" |
| Token cũ dùng lại sau khi đổi mật khẩu | **401** (đã thu hồi) |
| Đăng nhập bằng mật khẩu **mới** | Thành công |
| Đăng nhập bằng mật khẩu **cũ** | **403** (`KHONG_DU_QUYEN`) |
| **Sinh lại mã TOTP** | Trả `totp_secret` + `totp_provisioning_uri` mới; `totp_confirmed` chuyển về `false` |
| Đăng nhập lại sau khi sinh lại TOTP | Thành công ⇒ 2FA vẫn hoạt động với secret mới |
| Ô hạn phiên | Nhân sự **30** ngày, quản trị **7** ngày — 2 nhóm tách biệt đúng thiết kế |

**Hoàn nguyên môi trường:** sau khi kiểm chứng đã đổi mật khẩu `admin@apex.test` về giá trị gốc (`QuanTriHeThong@2026`) và xác nhận đăng nhập lại được. Trạng thái cuối: `admin@apex.test` ⇒ active + `totp_confirmed: true`; `admin-kc@apex.test` ⇒ active + `totp_confirmed: false` (đúng — tài khoản tạo trong phiên trước, chưa xác nhận 2FA).

### Bước 13 — Chuẩn hoá mã nguồn

- `gofmt -l ./services/iam` phát hiện `internal/transport/httpapi/admin_system.go` chưa format (căn cột struct literal lệch). Chạy `gofmt -w` ⇒ cả repo IAM sạch (`0` file).
- `go build ./...` + `go vet ./internal/transport/httpapi/` ⇒ sạch.
- `go test ./internal/transport/httpapi/ -run "TestAdmin_" -count=1` ⇒ `ok ... 25.610s`.
- Kiểm tra chuẩn file văn bản (`.ai/skills/09`): file nhật ký phiên bị script PowerShell ghi với **CRLF** ⇒ chuyển lại **LF**. Kiểm tra đủ 9 file đã sửa (Go + TSX + 2 file `.ai`): đều **UTF-8 không BOM, LF, 0 CRLF**.

### Bước 14 — Cập nhật skill 12

**Sửa:** thêm mục **2.2.8** (bảng điều khiển quản trị hệ thống — bảng phân tách 2 loại tài khoản, 3 endpoint mới, mã nguồn, 4 tab, nhãn đã sửa, danh sách kiểm chứng). Thêm 2 dòng vào mục 7 (lệch so với thiết kế): #52 trang cấu hình, #53 nhãn trùng tên. Thêm dòng lịch sử ở mục 9.

**Lỗi khi làm:**
1. Lần đầu chèn mục mới ở vị trí 2.2.5 ⇒ **trùng số** với mục "Hạn phiên 360 ngày" (phiên 31) đã tồn tại. Sửa bằng script PowerShell: cắt khối 57 dòng, đánh số lại `2.2.8`, chèn sau mục 2.2.7 (trước `## 3. Crate Rust`), ghi lại file UTF-8 không BOM + LF.
2. Script PowerShell ghi file nhật ký bị lỗi: `$lines` bị gán `null` sau khi `RemoveRange` trên biến đã mất scope ⇒ file bị ghi đè **rỗng**. Sửa: viết lại toàn bộ file bằng công cụ `Write` (an toàn hơn script).

## 5. Kiểm chứng

### Đã kiểm chứng

- `go test ./internal/transport/httpapi/ -run "TestAdmin_" -v` ⇒ 11/11 PASS, `ok ... 37.553s`.
- `go test ./...` (toàn IAM) ⇒ tất cả package `ok`. `go test ./...` gateway ⇒ tất cả `ok`.
- TypeScript typecheck + Vite build web ⇒ sạch. Vitest web ⇒ 38/38 PASS.
- `scripts/verify-admin-gateway.ps1` ⇒ 6/6 kiểm chứng qua.
- Gọi thật qua Gateway: 3 endpoint mới trả đúng dữ liệu; `POST /admin/trees` và `POST /admin/admins` ghi thật vào PostgreSQL.
- Ranh giới 2 cổng bằng token thật: CEO thấy 1 nhân sự của công ty mình, bị 403 ở mọi route quản trị.
- Trình duyệt thật: đăng nhập System Admin ⇒ bảng điều khiển 4 tab với số đo thật; đăng nhập CEO ⇒ cổng nghiệp vụ hiện "Quản lý doanh nghiệp" + dòng phạm vi.
- Trình duyệt thật (bước 12): **khoá** và **mở lại** tài khoản quản trị từ giao diện — cả hai đều đổi badge + nút + phát thông báo; xác nhận thêm bằng API (`is_active: true`).
- Trình duyệt thật (bước 12): **đổi mật khẩu** từ giao diện — token cũ bị thu hồi (401), mật khẩu mới đăng nhập được, mật khẩu cũ bị từ chối (403).
- Trình duyệt thật (bước 12): **sinh lại mã TOTP** — trả secret mới, `totp_confirmed` về `false`, đăng nhập lại vẫn được.
- Chuẩn hoá mã nguồn (bước 13): `gofmt` sạch toàn IAM, `go build`/`go vet` sạch, test `TestAdmin_*` pass lại sau khi format. File văn bản đúng chuẩn UTF-8 không BOM + LF (file nhật ký đã chuyển từ CRLF sang LF).

### Chưa kiểm chứng

- Chưa có test hồi quy frontend (React) cho `SystemAdminConsolePage` và 2 panel mới — hiện mới kiểm chứng bằng trình duyệt thật và test backend.
- Chưa kiểm chứng hành vi **khoá tài khoản System Admin khi đang có phiên của chính tài khoản đó** từ giao diện (đã có test backend `TestAdmin_KhoaTaiKhoanQuanTri_ThuHoiPhien`).

## 6. Việc còn lại và rủi ro

- Cập nhật skill 12 + nhật ký phiên — **đã xong** trong phiên này.
- Có thể thêm test hồi quy frontend cho tab mới (hiện chưa có test React cho `SystemAdminConsolePage`).
- Đã tạo `scripts/seed-with-env.ps1` để chạy lệnh seed ngoài `run-native.ps1` (nạp env từ `infra/compose/.env`).

**Câu hỏi đang chờ:** không có.

**Rủi ro:**
- `POST /api/v1/admin/trees` tạo CEO **đã kích hoạt ngay** với `status = ACTIVE`. Nếu CEO không đặt mật khẩu, họ đăng nhập bằng Google. Nếu muốn bắt buộc đặt mật khẩu qua link mời thì cần đổi hành vi — hiện chưa là yêu cầu đã chốt.
- `npm run lint` trong `web/` không chạy được vì thiếu `eslint` trong `devDependencies` — có sẵn, nhưng cần sửa để có thể lint.
- **Thông báo lỗi của `web/src/shared/api/client.ts` khi token hết hạn chỉ hiện "Yêu cầu thất bại với mã 401"** — không nói rõ "phiên đã hết hạn, vui lòng đăng nhập lại". Gặp khi đổi mật khẩu (token bị thu hồi) nhưng người dùng vẫn ở trang bảng điều khiển. Chưa sửa trong phiên này (ngoài phạm vi yêu cầu tách 2 cổng).
- `web/vite.config.ts` dùng plugin `dualEntryPlugin` chỉ trả HTML khi request có `Accept: text/html`. Các script kiểm chứng gọi bằng `Invoke-WebRequest` (mặc định `Accept: */*`) sẽ nhận **404** dù Vite vẫn chạy bình thường — dễ gây chẩn đoán nhầm.

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Thêm mục **2.2.8** "Bảng điều khiển quản trị hệ thống — tách khỏi cổng nghiệp vụ (phiên 36)": bảng phân tách System Admin / Tổng Giám Đốc (bảng dữ liệu, vị trí, cổng, token, phạm vi, 2FA, manifest), 3 endpoint quản lý toàn hệ thống, bảng mã nguồn, bảng 4 tab, ghi chép nhãn cổng nghiệp vụ đã sửa, danh sách kiểm chứng thật.
- Mục 7 (lệch so với thiết kế): thêm #52 (đăng nhập System Admin chỉ ra trang cấu hình) và #53 (nhãn cổng nghiệp vụ trùng tên System Admin).
- Mục 9 (lịch sử thay đổi): thêm dòng phiên 36.
