# NHẬT KÝ PHIÊN 35: MA TRẬN QUYỀN HR 4 MỨC — TÁCH QUYỀN VÒNG ĐỜI NHÂN SỰ

- Ngày: 2026-12-02
- Trạng thái: Hoàn tất
- Phạm vi: `services/iam`, `services/gateway-bff`, `web`, `scripts`, `.ai/skills/12-trang-thai-he-thong.md`

## 1. Yêu cầu của người dùng

### Lượt 1 — "tiếp"

**Ý nghĩa đã hiểu:**

Tiếp tục phiên 34 (ma trận quyền chi tiết 3 tầng). Việc còn dở của phiên trước là
**mở rộng ma trận quyền sang 3 phạm vi TREE / NODE / USERS theo từng nhóm tính năng**,
và sửa lỗi 403 ở các route nhân sự.

**Việc phát sinh:** rà lại `yeucau.md` §2.4.B.1 và §2.2 cho thấy quyền nhân sự đang
bị gộp sai — mọi thao tác (tạo link mời, duyệt bước 1, kích hoạt, nghỉ việc, điều
chuyển, xem/sửa hồ sơ) nằm chung một quyền `hr.manage`, và route bị giới hạn cổng
`PortalAdmin`. Hệ quả: **cấp quản lý ở cổng CRM không tạo được link mời, không duyệt
được bước 1** — trái với `yeucau.md` §2.4.B.1.

### Lượt 2 — "tiếp" (sau khi báo cáo kết quả 4 task nền xong)

**Ý nghĩa đã hiểu:**

Vẫn là việc trên. Các task nền đã xong (test IAM, test service, khởi động lại hệ
thống) ⇒ có thể chạy kiểm chứng thật.

**Việc phát sinh:** không có.

## 2. Cách hiểu và quyết định

### 2.1. Tách quyền thành 4 mức, không phải 1

`yeucau.md` §2.4.B.1 nói rõ 3 việc khác nhau với người thực hiện khác nhau:

| Việc | Người thực hiện | Trích `yeucau.md` |
|---|---|---|
| Tạo link mời | L4 (Trưởng phòng) trở lên | §2.4.B.1 "cấp bậc tối thiểu được phép tạo Link mời đăng ký tài khoản" |
| Duyệt bước 1 | L4 trở lên | §2.4.B.1 "và duyệt nhân sự Bước 1" |
| Duyệt bước 2 + cấp mã NV | HR | §2.4.B.1 "HR kiểm tra hồ sơ, gán mã nhân viên chính thức và bấm Kích hoạt" |

Gộp chung một quyền thì không thể vừa cho phép L3 duyệt bước 1 vừa giữ bước 2 ở
HR ⇒ **phải tách**. Chọn 4 quyền:

- `hr.manage` — vòng đời: kích hoạt bước 2, cho nghỉ việc, điều chuyển. **HR + CEO**.
- `hr.invite.create` — tạo link mời. Cấp quản lý L1..L4 + HR.
- `hr.approve` — duyệt bước 1. Cấp quản lý L1..L4 + HR.
- `hr.personnel.manage` — xem/sửa hồ sơ, đặt lại mật khẩu, danh sách, tái tuyển dụng. Cấp quản lý L1..L4 + HR.

Cả 4 nằm trong module `module.hr` ⇒ tắt module HR tắt trọn vẹn cả 4.

### 2.2. CEO có `hr.manage` dù không thuộc HR

§2.4.B.1: *"Quyền can thiệp: Trong suốt quá trình chờ duyệt, các cấp trên trực tiếp
trong cùng nhánh cây (Giám đốc khối, CEO) đều có thể xem và duyệt thay nếu Trưởng
phòng vắng mặt."* ⇒ CEO phải kích hoạt/cho nghỉ việc/điều chuyển được. Thêm
`domain.CanManageHRLifecycle(level, dept)` = `dept == HR || level == MinLevel`.

**Phương án bị loại:** giữ nguyên `actor.DepartmentFunction != DepartmentHR` ⇒ CEO bị
chặn ở tầng service dù Gateway đã cho qua (`hr.manage` có trong claim) ⇒ lệch
giữa 2 tầng, lỗi khó tái hiện. Loại.

### 2.3. Bỏ giới hạn cổng `PortalAdmin` khỏi route nhân sự

Lập luận: cổng là **lớp phòng thủ thứ nhất**, quyền nghiệp vụ là lớp thứ hai
(`RequiredCapabilities` ở edge) và thứ ba (kiểm tra nhánh cây ở tầng service). Nếu
giữ `PortalAdmin`, thì cấp quản lý ở cổng CRM bị chặn ở lớp 1 dù đủ quyền ở lớp 2
⇒ mâu thuẫn với yêu cầu người dùng. Với các route nghiệp vụ dùng chung
(`/api/v1/leads`, `/api/v1/customers`, ...) cổng vốn đã là "cả hai".

**Phương án bị loại:** thêm `PortalCRM` riêng cho route nhân sự — vẫn chặn CEO/HR
ở cổng CRM, nhưng §2.4.B.1 nói rõ cấp Trưởng phòng đứng trong nhánh mới tạo được
link mời, và họ đăng nhập ở cổng Business. Loại.

### 2.4. Cần cơ chế khớp mẫu đường dẫn ở Gateway

Bảng định tuyến cần phân biệt `/api/v1/users/{id}/approve-step1` (cần `hr.approve`)
với `/api/v1/users/{id}/activate` (cần `hr.manage`) — nhưng `hasPathPrefix` chỉ so
tiền tố ⇒ mọi subpath rơi vào route `/api/v1/users`. Thêm `Route.Matches(path)` +
`hasPathPattern`: mỗi thẻ `{...}` khớp đúng **MỘT** segment.

### 2.5. `Reactivate` dùng `CanSeeWholeTree` thay `isHR`

`yeucau.md` §2.4.B: *"HR hoặc Quản lý cấp cao của nhánh đó có thể bấm Kích hoạt lại
trên chính hồ sơ cũ"* ⇒ **mọi cấp quản lý trong nhánh**, không chỉ HR. Đổi điều kiện
phạm vi từ `isHR` sang `CanSeeWholeTree()` (CEO + HR toàn cây; cấp quản lý khác trong
nhánh của mình).

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | IAM: khai báo 4 quyền HR, cập nhật `CapabilityFor`, `CapabilityModuleHR`, `NavigationFor` | Xong |
| 2 | IAM: `CanManageHRLifecycle` + áp dụng cho `ActivateByHR`/`Deactivate`/`Transfer`/`Reactivate` | Xong |
| 3 | Gateway: `Route.Matches` + `hasPathPattern` + bảng định tuyến 10 route con của `/users` | Xong |
| 4 | Frontend: capability constants, nhãn, guard, route `/users` ở cổng CRM, tách ô hạn phiên | Xong |
| 5 | Test Go + typecheck + web test | Xong |
| 6 | Script kiểm chứng thật `verify-hr-capability.ps1` (7 bước) | Xong |
| 7 | Kiểm chứng trình duyệt thật ở cả 2 cổng | Xong |
| 8 | Cập nhật skill 12 + nhật ký | Xong |

## 4. Nhật ký thực hiện

### Bước 1 — 07:00 — IAM: 4 quyền HR

Sửa `services/iam/internal/domain/manifest.go` (khai báo 4 hằng), `capability.go`
(`CapabilityFor` + `actionCapabilities` + `NavigationFor`), `capability_module.go`
(`CapabilityModuleHR.Capabilities`), `services/gateway-bff/internal/domain/capability.go`
(`capabilityModuleMap`).

Trong `CapabilityFor`:

```go
if CanManage(level) {
    caps[CapabilityHRInviteCreate] = true
    caps[CapabilityHRApprove] = true
    caps[CapabilityHRPersonnelManage] = true
}
if dept == DepartmentHR && CanManage(level) {
    caps[CapabilityHRManage] = true
    caps[CapabilityOrgTreeManage] = true
}
if level == MinLevel {
    caps[CapabilityHRManage] = true
}
```

`NavigationFor`: `admin.accounts` đổi từ `hr.manage` → `hr.personnel.manage`; thêm
`crm.accounts` (`/crm/users`) cùng quyền.

### Bước 2 — 07:10 — Gateway: `Route.Matches`

Thêm vào `services/gateway-bff/internal/domain/route.go`:

```go
func (r Route) Matches(path string) bool {
    if strings.Contains(r.Prefix, "{") {
        return hasPathPattern(path, r.Prefix)
    }
    return hasPathPrefix(path, r.Prefix)
}
```

**Sai lầm 1:** lần đầu gọi `route.Matches` trong `routing.go` nhưng chưa thêm method
⇒ lỗi biên dịch `route.Matches undefined`. Đã thêm method.

### Bước 3 — 07:20 — Bảng định tuyến

Sửa `services/gateway-bff/internal/domain/routing.go`: bỏ `Portal: PortalAdmin` khỏi
`/api/v1/users` và `/api/v1/invitations`; thêm 8 route con `/api/v1/users/{id}/...`
mỗi route một quyền; thêm `/api/v1/personnel`.

### Bước 4 — 07:30 — IAM: quyền ở tầng service

Thêm `services/iam/internal/domain/actor.go`:

```go
func CanManageHRLifecycle(level int, dept string) bool {
    return dept == DepartmentHR || level == MinLevel
}
func (a Actor) CanManageHRLifecycle() bool { ... }
```

Áp dụng cho `ActivateByHR`, `Deactivate`, `Transfer`. `Reactivate`: `isHR` →
`isWholeTree := domain.ActorFromUser(actor).CanSeeWholeTree()`.

**Sai lầm 2:** sửa file `service.go` trong lúc các task nền (`go test`) đang chạy
⇒ lỗi biên dịch `actor.CanManageHRLifecycle undefined (type domain.User has no
field or method ...)`. Nguyên nhân: `requireManager` trả `domain.User`, không phải
`domain.Actor`. Sửa: gọi `domain.ActorFromUser(actor).CanManageHRLifecycle()`.

**Sai lầm 3:** lần sửa đầu tiên viết `}		target, err := ...` trên cùng dòng
(do thay chuỗi bằng `StrReplace` khi file đang có CRLF/tab lẫn lộn) ⇒ đã sửa lại
bằng cách thay cả khối.

### Bước 5 — 08:00 — Frontend

- `web/src/entities/manifest/types.ts`: thêm `hrInviteCreate`, `hrApprove`, `hrPersonnelManage`.
- `web/src/entities/org/capability.ts`: thêm nhãn + gom nhóm "Nhân sự".
- `web/src/shared/hooks/useCapabilityGuard.ts`: `/users` → `hr.personnel.manage`.
- `web/src/app/router.ts`: **thêm route `/users` cho cổng CRM** — dùng chung
  `AccountManagementPage` (import từ `@/pages/admin/AccountManagementPage`).
- `web/src/pages/admin/AccountManagementPage.tsx`: thêm prop `showSessionSettings`
  (mặc định `false`) vì cấu hình hạn phiên ghi cho **toàn cây** ⇒ chỉ cổng Admin.
- `web/src/pages/admin/AdminAccountManagementPage.tsx` (file mới): bọc component với
  `showSessionSettings`.
- `web/src/app/router.admin.ts`: dùng `AdminAccountManagementPage`.

### Bước 6 — 08:40 — Test

```
go build ./...            (iam)  → OK
go vet ./...              (iam)  → OK
go test ./internal/domain/... ./internal/transport/...  (iam) → ok, ok (80.5s)
go test ./internal/repository/...  (iam) → ok (66.3s)
go test ./...  (gateway-bff) → ok domain, ok config, ok httpapi
npx tsc --noEmit  (web) → sạch
npm test  (web) → 38/38
gofmt -l .  (iam + gateway-bff) → sạch
```

### Bước 7 — 09:00 — Khởi động lại hệ thống

`scripts/run-native.ps1 -Stop` rồi `scripts/run-native.ps1` (chạy nền, >5 phút vì
phải build + seed + chờ Kafka rebalance). 4 `/healthz` = 200, Web CRM/Admin = 200.

### Bước 8 — 09:10 — Viết script `scripts/verify-hr-capability.ps1`

7 bước: (1) ma trận quyền 5 tài khoản; (2) NV L6 bị 403 ở edge; (3) TP L3 tạo link
mời qua cổng CRM; (4) duyệt bước 1 theo nhánh; (5) bước 2 / nghỉ việc / tái
tuyển dụng; (6) xem/sửa hồ sơ theo nhánh; (7) ranh giới cổng.

**Sai lầm 4:** hash literal trong `@{ ... }` nằm trên nhiều dòng với `-UseBasicParsing`
ở dòng sau ⇒ lỗi cú pháp PowerShell "The hash literal was incomplete". Sửa: viết
mỗi cặp khóa trên một dòng.

**Sai lầm 5:** `GET /api/v1/org-nodes` bắt buộc `org.tree.manage` ⇒ TP L3 không có
quyền đó ⇒ 403. Sửa: lấy node bằng token CEO.

**Sai lầm 6:** kỳ vọng "kích hoạt lại hồ sơ đã ACTIVE" là 400 nhưng thực tế là
**409** (đã tồn tại ⇒ conflict). Sửa kỳ vọng thành 409.

**Sai lầm 7:** bước 6 cần hồ sơ **ngoài nhánh** của TP L3 nhưng `GET /personnel`
của TP L3 chỉ trả về nhân sự **trong nhánh** ⇒ không tìm thấy `marketing@apex.test`.
Sửa: lấy danh sách từ CEO.

Kết quả: **7/7 bước xanh**.

### Bước 9 — 09:30 — Kiểm chứng trình duyệt thật

- `/crm/login` → đăng nhập `truong.phong@apex.test` → `/crm/users`: menu có mục
  "Quản lý Tài khoản", bảng hiện **16 tài khoản** (giới hạn theo nhánh), có nút
  "Tạo link đăng ký", **không** có phần "Thời gian lưu trữ đăng nhập".
- `/admin/login` → đăng nhập `ceo@apex.test` → `/admin/users`: hiện **thêm** phần
  "Thời gian lưu trữ đăng nhập" (ô "Tài khoản nhân sự (bao gồm giám đốc)").
- Đăng nhập `sale2@apex.test` (L6) → vào thẳng `/crm/users` ⇒ bị chuyển
  `/crm/unauthorized`; menu **không** có "Quản lý Tài khoản".

**Sai lầm 8:** token của phiên CRM còn trong `sessionStorage` ⇒ mở `/admin/login` bị
router Admin chuyển hướng về `/crm/` vì đã có token. Sửa: xoá `sessionStorage`
trước khi đăng nhập cổng Admin.

### Bước 10 — 09:45 — Kiểm chứng hồi quy

- `scripts/verify-capability-matrix.ps1` → **10/10 bước xanh** (không hồi quy).
- `scripts/verify-password-setup-notification.ps1` → **6/6 bước xanh**.
- `go test ./...` IAM + Gateway → xanh.

## 5. Kiểm chứng

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Ma trận quyền HR 4 mức | `scripts/verify-hr-capability.ps1` | **7/7 bước xanh** |
| Ma trận quyền 3 tầng (hồi quy) | `scripts/verify-capability-matrix.ps1` | **10/10 bước xanh** |
| Thông báo đặt mật khẩu (hồi quy) | `scripts/verify-password-setup-notification.ps1` | **6/6 bước xanh** |
| Test Go IAM | `go test ./...` | domain ok, repository ok (66.3s), transport ok (80.5s) |
| Test Go Gateway | `go test ./...` | domain ok, config ok, httpapi ok |
| Typecheck web | `npx tsc --noEmit` | sạch |
| Test web | `npm test` | **38/38** |
| Định dạng Go | `gofmt -l .` (iam, gateway-bff) | sạch |
| Vet Go | `go vet ./...` (iam) | sạch |
| Health | 4 `/healthz` + 2 web | đều 200 |
| Trình duyệt thật | `/crm/users`, `/admin/users`, `/crm/unauthorized` | đúng như kỳ vọng |

**Chi tiết 7 bước của script HR:**

| Bước | Kiểm chứng | Kết quả |
|---|---|---|
| 1 | CEO L1 / GD L2 / TP L3 / HR L3 / NV L6 | 4 quyền đúng cấu hình; NV L6 không có quyền HR; `module.hr` đóng theo |
| 2 | NV L6 gọi `/users`, `/personnel` | **403**; TP L3 **200** |
| 3 | TP L3 `POST /invitations` (cổng CRM) | **200**; NV L6 **403** |
| 4 | NV L6 / TP L3 `POST /users/{id}/approve-step1` | **403** / **200** |
| 5 | `activate` (TP **403**, HR **200**, CEO **409**), `deactivate` (TP **403**, HR **200**), `reactivate` (TP **200**) | đúng |
| 6 | TP L3 xem hồ sơ ngoài nhánh **403**, trong nhánh **200**; sửa hồ sơ **200**; đặt lại mật khẩu **200** | đúng |
| 7 | TP L3 `PUT /session-settings` | **403** (giữ ranh giới cổng) |

**Chưa kiểm chứng:** Kubernetes/Terraform (`terraform apply` cần cụm thật); Docker
image cho 3 service còn lại; test trình duyệt tự động (Playwright) — vẫn là việc
còn lại của Giai đoạn 1 (mục 8).

## 6. Việc còn lại và rủi ro

- **Câu hỏi đang mở:** không có câu hỏi mới.
- **Rủi ro 1:** `hr.manage` cho CEO là để quyền can thiệp theo §2.4.B.1. Nếu người
  dùng muốn CEO **không** được can thiệp (chỉ xem), cần đổi `CanManageHRLifecycle`
  thành `dept == HR` và bỏ `caps[CapabilityHRManage]` ở `level == MinLevel`.
- **Rủi ro 2:** `/api/v1/users` bỏ giới hạn cổng ⇒ mọi cấp quản lý đều gọi được ở
  **cả hai cổng**. Phạm vi dữ liệu vẫn giới hạn theo nhánh ở tầng service, nhưng nếu
  sau này muốn tách cổng thì phải thêm `Portal` lại.
- **Việc còn lại:** xem mục 8 của `.ai/skills/12-trang-thai-he-thong.md`.

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- **Thêm mục 2.2.7** "Ma trận quyền HR 4 mức — tách quyền vòng đời nhân sự
  (phiên 35)": bảng 4 quyền + ai có, điều kiện tầng service theo từng thao tác, cơ
  chế `Route.Matches`, thay đổi frontend, bảng 7 bước kiểm chứng.
- **Sửa mục 2.1**: bảng định tuyến Gateway — `/api/v1/users`, `/api/v1/personnel`,
  `/api/v1/invitations` và 8 route con `/api/v1/users/{id}/...` đổi từ "Admin"
  sang "Cả hai" kèm quyền yêu cầu.
- **Sửa mục 7**: thêm mục 50 (cấp quản lý cổng CRM không tạo được link mời / duyệt
  bước 1) và mục 51 (Gateway không phân biệt subpath `{id}`).
- **Sửa mục 8.1**: menu của `truong.phong@apex.test` (L3) và `truong.nhom@apex.test`
  (L4) nay có thêm **Quản lý Tài khoản**.
- **Sửa mục 9**: thêm dòng lịch sử phiên 35.
