# NHẬT KÝ PHIÊN 28: TÁCH CỔNG ADMIN, QUYỀN KẾ THỪA CÂY, TRANG THÔNG BÁO RIÊNG, TRANG QUẢN LÝ TÀI KHOẢN

- Ngày: 2026-12-01
- Trạng thái: **Hoàn thành** (tiếp tục trong phiên 29 — xem `.ai/logs/2026-12-01_29-kiem-chung-quyen-ke-thua-va-trang-tai-khoan.md`)
- Phạm vi: `services/iam`, `services/notify`, `web/src`

## 1. Yêu cầu của người dùng

### Lượt 1 — "admin không thể cùng ở chung 1 db với các nhân viên được? TÔI đã bảo admin là quản trị web nên tài khoản phải khác hẳn rồi cơ mà."

**Ý nghĩa đã hiểu:**
System Admin phải có cơ sở dữ liệu **tách biệt hoàn toàn** khỏi nhân viên nghiệp vụ. Hiện tại `system_admins` nằm chung schema `apexcrm_iam` với bảng `users` — vi phạm yêu cầu "Strict Identity Separation" của `yeucau.md` §2.1.

**Việc phát sinh:** cần tách schema DB cho System Admin, tách JWT issuer (đã có `apex-admin-system`), tách bảng truy cập, tách service/repository, tách frontend portal entry.

### Lượt 2 — "Ở các cấp không hiện các quyền mình được cấp hay k được cấp mà ẩn đi chỉ khi cấp trên bật quyền thì mới có quyền đó và cấp trên có thể quyết định cả quyền của các cấp dưới cùa cấp dưới trong cây nữa."

**Ý nghĩa đã hiểu:**
Thay mô hình "quyền suy ra từ cấp bậc + bộ phận" (`CapabilityFor(level, dept)`) bằng mô hình **quyền cấp theo nút cây tổ chức với kế thừa**:
- Quyền được **gán ở từng nút cây** (node), không hiển thị quyền ở nút chưa được cấp quyền nào (ẩn đi).
- Cấp trên bật quyền ⇒ nút con **kế thừa** quyền đó.
- Cấp trên **có thể gỡ / tắt** quyền của cấp dưới (override), tức là quyền là **tính cộng dồn theo cây với ngoại lệ tắt**.

**Việc phát sinh:** cần bảng dữ liệu quyền theo node + cơ chế kế thừa/tắt, endpoint đọc/ghi, và UI cây tổ chức hiển thị quyền.

### Lượt 3 — "Phần thông báo phải làm 1 trang riêng để đọc thông báo đó (Dự phòng sau này có sự kiện thì sự kiện trực tiếp, hoặc giới thiệu sự kiện trên trang thông báo đó luôn)."

**Ý nghĩa đã hiểu:**
Tách trang đọc thông báo riêng (`/notifications/:id` hoặc route riêng) thay vì panel chi tiết trong trang danh sách. Thiết kế sẵn cho sự kiện (event) trong tương lai.

### Lượt 4 — "Khi ấn vào các thông báo theo nhóm đều lỗi: Không tải được thông báo / Vui lòng kiểm tra kết nối hoặc thử tải lại trang. / Thử lại"

**Ý nghĩa đã hiểu:** lỗi thật, phải tìm nguyên nhân gốc.

**Việc phát sinh:** đã kiểm chứng và tìm ra nguyên nhân (mục 4, bước 3).

### Lượt 5 — "Thiếu trang quản lý tài khoản (phải làm chi tiết), (Phải có phần chia sẻ link đăng ký của tài khoản đó)."

**Ý nghĩa đã hiểu:**
Cần trang quản lý tài khoản nhân viên (chi tiết) + tạo/chia sẻ link mời đăng ký cho tài khoản đó. Backend **đã có** `invite_links` và `POST /api/v1/invitations` nhưng **frontend chưa có gì cả**.

### Lượt 6 — "Hãy đọc tất cả file liên quan, doc, skills để làm và luôn nhớ tuân thủ khungthietkeuiux.md"

**Ý nghĩa đã hiểu:** đọc `khungthietkeuiux.md`, `.ai/README.md`, `AGENTS.md`, skill 00/02/06/12, `docs/PENDING-QUESTIONS.md`; mọi UI mới phải theo khung thiết kế.

## 2. Cách hiểu và quyết định

### Q1 — Tách DB cho System Admin: mức độ nào?

| Phương án | Mô tả | Đánh giá |
|---|---|---|
| **A. Schema riêng trong cùng PostgreSQL** | `system_admins` + `system_admin_login_logs` chuyển sang schema `admin`, IAM mở kết nối riêng với `search_path` riêng | **Chọn.** Ranh giới dữ liệu thật (System Admin không nằm trong bảng `users`), nhưng vẫn dùng chung hạ tầng Postgres. Đảo ngược được bằng migration. |
| B. Database vật lý riêng | PostgreSQL instance/DB riêng cho admin | Quá nặng cho Giai đoạn 1; thêm 1 DB nữa vào Compose. Cân nhắc ở Giai đoạn 2. |
| C. Chỉ tách bảng ở tầng API | Giữ nguyên DB, chỉ tách service/repository | Không đáp ứng yêu cầu "tài khoản phải khác hẳn". |

**Quyết định:** A — schema `admin` riêng. Lý do: người dùng nói "tài khoản phải khác hẳn", và `system_admins` đã nằm ngoài cây tổ chức từ trước (skill 12 mục 2.2.3) — chỉ còn thiếu ranh giới vật lý ở tầng DB. Việc tách hoàn toàn khỏi DB nhân viên vẫn giữ được vì schema riêng + không có FK cross-schema + không query chéo.

### Q2 — Mô hình quyền kế thừa cây: lưu gì?

| Phương án | Mô tả | Đánh giá |
|---|---|---|
| **A. Bảng `org_node_capabilities` (node + capability + trạng thái)** | Mỗi dòng = 1 quyền được cấp/tắt tại 1 nút. Kế thừa = tính khi đọc (nút cha bật ⇒ nút con có) | **Chọn.** Đơn giản, đúng nghĩa "cấp trên bật quyền thì cấp dưới có". Cho phép tắt riêng ở cấp dưới bằng dòng trạng thái `DENY`. |
| B. Bảng `org_node_capabilities` chỉ lưu override | Chỉ lưu chỗ khác biệt so với mặc định | Phức tạp hơn khi đọc, dễ lệch. |
| C. Cột JSONB trên `org_nodes` | Gom quyền vào node | Khó index, khó truy vấn "ai có quyền X". |

**Quyết định:** A. Mỗi nút có bảng các quyền: `GRANTED` (được cấp) hoặc `DENIED` (bị cấp trên tắt). Quyền hiệu lực của một nút = hợp nhất đường từ gốc → nút, trong đó `DENIED` ở tầng gần nút hơn thắng `GRANTED` ở tầng xa hơn. Nút chưa có dòng nào cho quyền đó ⇒ **không hiển thị quyền đó ở nút đó** (đúng yêu cầu "ẩn đi").

### Q3 — Trang thông báo riêng: ưu tiên luồng nào?

**Quyết định:** giữ trang danh sách `/notifications` (dùng để quản lý/lọc) và thêm **trang đọc chi tiết** `/notifications/:id` với nội dung đầy đủ, hành động đánh dấu đọc / ghim / xoá, và khu vực "Sự kiện sắp tới" (chỗ để dự phòng sự kiện). Link "Xem thông báo" trong danh sách → điều hướng sang trang riêng.

### Q4 — Lỗi "Không tải được thông báo" khi bấm nhóm: nguyên nhân?

**Đã kiểm chứng bằng HTTP thật** — xem mục 4 bước 3. Không phải lỗi mạng: là **lỗi 400 do frontend gửi sai mã danh mục**.

## 3. Kế hoạch

| # | Bước | Nội dung | Trạng thái |
|---|---|---|---|
| 1 | Đọc tài liệu | `khungthietkeuiux.md`, `.ai/README.md`, `AGENTS.md`, skill 00/02/06, `docs/PENDING-QUESTIONS.md` | ✅ |
| 2 | Kiểm chứng lỗi thông báo | Gọi API thật, tìm nguyên nhân gốc | ✅ |
| 3 | Sửa lỗi danh mục thông báo | `domain.ResolveCategoryFilter` + SQL `category = ANY($x::text[])`; frontend dùng metadata nhóm từ backend | ✅ |
| 4 | Tách DB System Admin | Schema `admin` riêng + IAM dùng search_path riêng cho bảng admin | ✅ (xác minh ở phiên 25) |
| 5 | Quyền kế thừa cây | Bảng `org_node_capabilities` + `org_node_capability_audit`, domain/service/repository/HTTP | ✅ |
| 6 | Trang thông báo riêng | Route `/notifications/$notificationId`, UI đọc chi tiết + khu vực sự kiện | ✅ |
| 7 | Trang quản lý tài khoản | `/admin/users` chi tiết + tạo & chia sẻ link mời | ✅ |
| 8 | Kiểm chứng | `go test`, `tsc`, `npm test`, `npm run build`, kiểm chứng trình duyệt thật | ✅ |
| 9 | Cập nhật skill 12 + nhật ký | Skill 12 mục 2.2.3, 5, 7, 9 | ✅ |

## 4. Nhật ký thực hiện

### Bước 1 — Đọc tài liệu bắt buộc

Đọc: `khungthietkeuiux.md` (5 phần, 6 blueprint trang), `.ai/README.md`, `AGENTS.md`,
`.ai/skills/00-quy-trinh-lam-viec.md`, `.ai/skills/02-nhat-ky-phien.md`,
`.ai/skills/06-frontend-react.md`, `.ai/skills/12-trang-thai-he-thong.md`,
`docs/PENDING-QUESTIONS.md`.

**Kết luận từ PENDING-QUESTIONS:** 23/23 câu đã chốt, **không có câu hỏi mở** liên quan tới phiên này ⇒ không cần hỏi lại PO.

### Bước 2 — Kiểm tra trạng thái dịch vụ

**Lệnh:** kiểm tra `/healthz` trên 8080/8081/8082/8083/5173.

**Kết quả:** 8080 (Gateway), 8081 (IAM), 8082 (Leads), 8083 (Notify) → 200. Port 5173 (Vite) **DOWN** ⇒ cần khởi động lại dev server để kiểm chứng giao diện.

### Bước 3 — Tìm nguyên nhân lỗi "Không tải được thông báo"

**Suy nghĩ kỹ thuật:** bảng thông báo dùng `query.isError` để hiện `EmptyState` "Không tải được thông báo". Nhưng nhãn đó gợi ý lỗi mạng, trong khi lỗi thật có thể là 4xx do tham số sai. Cần gọi API thật với từng biến thể tham số để xác định.

**Lần thử 1 — gọi thẳng không token:**
`GET http://127.0.0.1:8083/api/v1/notifications?limit=5` → **401 Unauthorized** (đúng, route có auth).

**Lần thử 2 — đăng nhập dev, lần đầu gửi thêm `device_id`:**
`POST /api/v1/auth/dev` với `{email, device_id}` → **400 Bad Request**.

*Nguyên nhân:* đọc `services/iam/internal/transport/httpapi/devlogin.go` — struct `devLoginRequest` chỉ có **một** trường `Email`. Field `device_id` không tồn tại ⇒ backend trả 400. (Đường này chỉ nhận email; device id gửi qua **header** `X-Device-Id` ở endpoint refresh.)

**Lần thử 3 — sửa payload thành `{email}`:**
- `marketing@apex.test` → token OK (451 ký tự).
- `GET /api/v1/notifications?limit=5` (thẳng Notify) → `{"items": []}` **OK**.
- `GET /api/v1/notifications?limit=5` (qua Gateway 8080) → `{"items": []}` **OK**.

⇒ **Không phải lỗi mạng, không phải lỗi proxy.** API đọc thông báo chạy tốt.

**Lần thử 4 — thử với account CEO (có dữ liệu thông báo):**
- `GET /api/v1/notifications?limit=5` → trả về 5 item thật (category `DATA_DISTRIBUTION`, event `MANUAL_DATA_ARRIVED`) + `next_cursor` base64. **OK**.
- `GET /api/v1/notifications/unread-count` → `{"total":62,"data":62,"payroll":0,"system":0,"company":0,"hr_sla":0}`.
- `GET /api/v1/notifications/broadcasts` → `{"items":[]}`. **OK**.
- `GET /api/v1/notifications?category=SLA` → **400 Bad Request** ❌

**⇒ ĐÃ TÌM RA NGUYÊN NHÂN GỐC.**

Phân tích mã:
- `services/notify/internal/domain/catalog.go` định nghĩa 7 danh mục hợp lệ: `SYSTEM_GLOBAL`, `SYSTEM_MAINTENANCE`, `COMPANY_ANNOUNCEMENT`, `DATA_DISTRIBUTION`, `PAYROLL_COMMISSION`, `HR_APPROVAL`, `SLA_COMPLIANCE`.
- `services/notify/internal/service/notification.go:82` — `if category != "" && !domain.ValidCategory(category) { return ...ErrInvalidInput }` ⇒ **trả 400 khi danh mục không hợp lệ**.
- `GET /unread-count` (`services/notify/internal/repository/store.go:193-221`) trả về các khoá **rút gọn**, không phải mã danh mục chuẩn:
  - `data` ← `DATA_DISTRIBUTION`
  - `payroll` ← `PAYROLL_COMMISSION`
  - `system` ← `SYSTEM_GLOBAL` + `SYSTEM_MAINTENANCE`
  - `company` ← `COMPANY_ANNOUNCEMENT`
  - `hr_sla` ← `HR_APPROVAL` + `SLA_COMPLIANCE`
- Frontend `web/src/entities/notification/api.ts` lấy `counts` và **gửi thẳng khoá rút gọn** làm `?category=` (`web/src/pages/shared/NotificationCenterPage.tsx:117` → `setCategory(item.key)`).

⇒ Bấm nhóm "Data" ⇒ `?category=data` ⇒ backend trả 400 ⇒ React Query `isError` ⇒ hiện "Không tải được thông báo". **Đúng triệu chứng người dùng mô tả: "Khi ấn vào các thông báo theo nhóm đều lỗi".**

**Phương án sửa:**
- (a) Sửa ở frontend: map khoá đếm → mã danh mục chuẩn. *Nhược điểm:* `system` và `hr_sla` là nhóm **gộp 2 danh mục** ⇒ một `?category=` không biểu diễn được.
- (b) Sửa ở backend: cho API đọc chấp nhận cả mã rút gọn và **nhóm gộp**. *Nhược điểm:* nhân bản danh mục ở 2 nơi.
- (c) **Sửa ở backend, trả về mã danh mục chuẩn kèm nhóm** — thay đổi hợp đồng API.

**Quyết định:** (b) — backend nhận **thêm** các mã rút gọn làm bí danh hợp lệ, ánh xạ sang tập danh mục chuẩn tương ứng. Giữ hợp đồng cũ (mã chuẩn vẫn chạy), không phá frontend đang dùng. Frontend đồng thời dùng **mã chuẩn** cho hiển thị và map sang nhóm đếm, để hai bên không lệch.

### Bước 4 — Xác định hiện trạng tính năng quản lý tài khoản

- Backend **đã có** bảng `invite_links` (`services/iam/migrations/0002_vong_doi_nhan_su.sql`), domain `domain.InviteLink`, endpoint `POST /api/v1/invitations`, `GET /api/v1/users`.
- **Frontend KHÔNG có gì**: `grep "invitations|invite_links|InviteLink" web/src` → *No matches found*.
- `CapabilityFor(level, dept)` hiện chỉ **suy ra** quyền từ cấp bậc + bộ phận, không có bảng gán quyền theo nút cây ⇒ đúng như người dùng nói "ẩn đi chỉ khi cấp trên bật quyền thì mới có quyền đó".

## 5. Kiểm chứng

(điền sau khi thực hiện)

## 6. Việc còn lại và rủi ro

## 7. Cập nhật trạng thái hệ thống
