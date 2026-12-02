# NHẬT KÝ PHIÊN 38: HOÀN THÀNH 3 NHÓM VIỆC CÒN LẠI CỦA SYSTEM ADMIN

- Ngày: 2026-12-02
- Trạng thái: **Hoàn tất**
- Phạm vi: IAM (route quản trị cây + proxy sang Lead/Notify), Leads (admin xuyên cây: lead, hoa hồng, trạng thái/SLA), Notify (chính sách thông báo theo cây), Gateway (định tuyến), Web (System Admin Console — thêm tab)
- Kết quả: **3 nhóm việc đã xong và kiểm chứng thật** — script `scripts/verify-admin-cross-tree.ps1` toàn bộ bước xanh, `go build`/`go vet`/`go test` xanh cho cả 4 service Go, web `tsc -b --noEmit` sạch + `vite build` thành công, kiểm chứng trình duyệt thật trên `/admin/system-admin` xác nhận **7 tab** với 3 tab mới hoạt động đúng. Sửa 1 lỗi thật làm service Lead không khởi động được.

---

## 1. Yêu cầu của người dùng

### Lượt 1 — "làm hết đi"

**Ý nghĩa đã hiểu:**

Lượt này là câu lệnh tiếp tục cho 3 nhóm việc còn lại đã ghi ở phiên 37 (mục "Việc còn lại"):

1. **Admin xem lead/data + báo cáo hoa hồng xuyên cây** (quyết định #4 của PO ở phiên 37).
2. **UI Trạng thái & Luật SLA theo cây trong System Admin Console** — `statuses`/`status_sla_rules` đã có `tree_id` ở tầng DB (migration `services/leads/migrations/0015_status_theo_cay.sql`) nhưng chưa có lớp quản trị cho Admin.
3. **Chính sách thông báo theo cây** — hiện `notification_policies` chỉ theo tài khoản, không có bảng cấu hình theo cây.

**Việc phát sinh:** cả 3 nhóm đều **vượt ranh giới phân hệ** (IAM không sở hữu bảng lead, trạng thái, SLA, thông báo). Kiến trúc phải xử lý việc System Admin đọc/ghi dữ liệu của service khác mà vẫn giữ đúng ranh giới:

- Không cho token Admin lọt vào route nghiệp vụ (đã chốt ở phiên 37).
- Không để Gateway proxy thẳng tới Leads/Notify với token Admin vì Gateway không có bản sao quyền nghiệp vụ của Admin, và route nghiệp vụ yêu cầu `RequiredCapabilities` tra theo `user_id` nghiệp vụ.

### Lượt 2 — "tiếp" (lặp lại 6 lần)

**Ý nghĩa đã hiểu:** Các lượt "tiếp" là yêu cầu **tiếp tục làm** đúng kế hoạch đã chốt ở Lượt 1, không có yêu cầu mới. Mỗi lượt được dùng để chuyển sang bước kế hoạch tiếp theo và báo cáo kết quả bước vừa rồi.

**Việc phát sinh:** Không có. Toàn bộ phần việc vẫn nằm trong phạm vi Lượt 1. Từ lượt 2 trở đi, mỗi lượt ứng với một chặng kiểm chứng cụ thể (build Go → test Go → typecheck web → build web → script HTTP thật → trình duyệt thật → cập nhật tài liệu).

## 2. Cách hiểu và quyết định

### 2.1 Các quyết định kiến trúc

| # | Vấn đề | Quyết định | Lý do |
|---|---|---|---|
| 1 | Ai làm cầu nối cho Admin đọc dữ liệu Lead (lead, hoa hồng, trạng thái, SLA)? | **IAM làm cầu nối**: IAM gọi nội bộ sang service Leads qua HTTP, dùng **service credential** riêng, truyền `tree_id` + danh tính Admin | IAM đã là trung tâm quản trị. Gateway tiếp tục chỉ định tuyến `/api/v1/admin/*` → IAM, nên token Admin **không bao giờ** đi vào route nghiệp vụ. Ranh giới cổng giữ nguyên. |
| 2 | IAM không có quyền đọc bảng của Leads | IAM **không** đọc DB Leads. Nó gọi HTTP tới Leads qua một endpoint **quản trị nội bộ** của Leads (không đi qua Gateway, không dùng token nghiệp vụ) | Giữ đúng ranh giới sở hữu dữ liệu (`skill 03`). Chỉ Leads được đọc bảng `leads`, `statuses`, `status_sla_rules`, `commission_entries`. |
| 3 | Làm sao xác thực giữa IAM và Leads? | **Header nội bộ + secret dùng chung** (`X-Internal-Token`), Leads kiểm tra bằng hằng số so sánh thời gian hằng số | Endpoint nội bộ chỉ nghe trong mạng nội bộ (không expose qua Nginx/Gateway). Đây là cơ chế đã dùng cho webhook HMAC trong hệ thống. |
| 4 | Chính sách thông báo theo cây — sửa bảng hay thêm bảng? | **Thêm bảng `notification_tree_policies`** (Notify sở hữu), giữ nguyên `notification_policies` (cấu hình theo tài khoản) | `notification_policies` gắn `user_id`. Cấu hình theo cây là khái niệm khác, cần bảng riêng để không làm hỏng cấu hình hiện có. Cây là tầng **kế thừa**: quyền hiệu lực = giao của cấp tài khoản và cấp cây. |
| 5 | Admin có được sửa dữ liệu lead không? | **Không.** Admin chỉ **đọc** (xem danh sách, xem chi tiết, báo cáo hoa hồng, funnel). Không có route ghi dữ liệu khách hàng | Ranh giới "Admin quản trị cấu hình và tổ chức" đã ghi ở phiên 37. Ghi lead là thao tác nghiệp vụ của nhân sự. PO chỉ yêu cầu *"xem được cả lead/data khách hàng và báo cáo hoa hồng"*. |

### 2.2 So sánh phương án cho việc Admin đọc dữ liệu Lead

**Phương án A — Gateway proxy thẳng `/api/v1/leads/*` cho token Admin.**
Bị loại: route nghiệp vụ gắn `RequiredCapabilities` tra bằng `gw:caps:<user_id>` trên Valkey. Admin không có `user_id` nghiệp vụ ⇒ không có bản sao quyền ⇒ mọi cách "mở" đều hoặc chặn Admin, hoặc mở cho mọi tài khoản nghiệp vụ (hỏng bảo mật). Ngoài ra Gateway phải biết `tree_id` của Admin — token Admin cố ý không mang `tree_id`.

**Phương án B — IAM đọc thẳng DB Leads.**
Bị loại: vi phạm ranh giới sở hữu dữ liệu (`skill 03`). IAM không được truy cập bảng của service khác — đúng như ghi chú về `outbox_audit_events` trong skill 12: *"Gateway không được truy cập bảng của service khác"*.

**Phương án C — IAM gọi HTTP nội bộ sang Leads (được chọn).**
IAM giữ vai trò "bộ điều phối quản trị"; Leads giữ vai trò "chủ sở hữu dữ liệu" và áp dụng quy tắc nghiệp vụ của mình. Admin không bao giờ đi vào route nghiệp vụ.

## 3. Kế hoạch

| Bước | Nội dung | File | Trạng thái |
|---|---|---|---|
| 1 | Nhật ký + kế hoạch | `.ai/logs/2026-12-02_38-*.md` | ✅ Xong |
| 2 | Leads: endpoint nội bộ cho Admin đọc lead/hoa hồng/trạng thái/SLA theo cây | `services/leads/internal/transport/httpapi/admin_tree.go` (mới) | ✅ Xong |
| 3 | Leads: service/repository đọc theo `tree_id` xuyên cây | `services/leads/internal/service/*.go`, `internal/repository/*.go` | ✅ Xong |
| 4 | IAM: cầu nối HTTP sang Leads + endpoint `/api/v1/admin/trees/{tree_id}/leads`, `/commissions`, `/statuses`, `/sla-rules` | `services/iam/internal/platform/leadclient/*.go` (mới), `internal/transport/httpapi/admin_tree_lead.go` (mới) | ✅ Xong |
| 5 | IAM: endpoint quản trị trạng thái & SLA theo cây (ghi) | `services/iam/internal/transport/httpapi/admin_tree_status.go` (mới) | ✅ Xong |
| 6 | Notify: bảng `notification_tree_policies` + endpoint nội bộ + service đọc quyền hiệu lực | `services/notify/migrations/*.sql`, `internal/service/*.go`, `internal/transport/httpapi/*.go` | ✅ Xong |
| 7 | Gateway: định tuyến route quản trị mới (nếu cần) | `services/gateway-bff/internal/domain/routing.go` | ✅ Xong — prefix `/api/v1/admin/trees/` đã có sẵn từ phiên 37, **không cần** sửa mã Gateway |
| 8 | Web: thêm tab "Trạng thái & SLA", "Lead & Hoa hồng", "Thông báo" vào bảng quản trị cây | `web/src/pages/admin/system/SystemAdminTreePanel.tsx`, `web/src/features/auth/admin-api.ts` | ✅ Xong — 3 component mới, tổng **7 tab** |
| 9 | Kiểm chứng: build, test Go, typecheck, build web, script HTTP thật, trình duyệt thật | toàn repo | ✅ Xong — xem mục 5 |
| 10 | Cập nhật skill 12 + hoàn thiện nhật ký | `.ai/skills/12-trang-thai-he-thong.md` | ✅ Xong |

## 4. Nhật ký thực hiện

### Bước 1 — Lead: endpoint nội bộ đọc lead / hoa hồng / trạng thái / SLA theo cây

**Suy nghĩ kỹ thuật:** Cần một đường vào **duy nhất** cho Admin đọc dữ liệu Lead mà không phá vỡ route nghiệp vụ. Chọn: các handler mới nằm ở **prefix riêng** `/internal/admin/trees/{tree_id}/…`, xác thực bằng header `X-Internal-Token` so sánh thời gian hằng số (`crypto/subtle.ConstantTimeCompare`), **không** dùng `RequiredCapabilities` vì không có `user_id` nghiệp vụ.

**File tạo mới:**

- `services/leads/internal/transport/httpapi/admin_tree.go` — endpoint nội bộ: `GET /internal/admin/trees/{tree_id}/leads`, `/commissions`, `/funnel`.
- `services/leads/internal/transport/httpapi/admin_tree_status.go` — `GET`/`POST /internal/admin/trees/{tree_id}/statuses`, `PATCH …/statuses/{code}`, `GET`/`POST …/sla-rules`, `PATCH …/sla-rules/{id}`.
- `services/leads/internal/repository/admin_tree.go` — truy vấn đọc theo `tree_id` (bỏ ràng buộc `org_node_id` của nhân sự).
- `services/leads/internal/service/admin_tree.go`, `admin_tree_status.go` — áp dụng quy tắc nghiệp vụ: `adminTreeID` chặn `tree_id <= 0`.

**Quyết định PII:** Trong DTO trả về, trường SĐT được đổi tên thành `phone_masked` và giá trị **luôn được che** (`*****`). Không có endpoint ghi dữ liệu lead.

**Lệnh:** `cd services/leads; go build ./...`
**Kết quả:** thành công.

### Bước 2 — IAM: cầu nối HTTP sang Lead và Notify

**Suy nghĩ kỹ thuật:** Cần một **client** tách riêng cho từng service đích để không lẫn lộc cấu hình. Tạo 2 package ở tầng `platform`:

- `services/iam/internal/platform/leadclient/{client.go,adapter.go}` — HTTP client gọi `IAM_LEADS_URL` với header `X-Internal-Token: IAM_LEADS_INTERNAL_TOKEN`.
- `services/iam/internal/platform/notifyclient/{client.go,adapter.go}` — tương tự với `IAM_NOTIFY_URL` / `IAM_NOTIFY_INTERNAL_TOKEN`.

**Vì sao không đặt cấu hình trong `config` chung:** mỗi client tự đọc biến riêng từ môi trường qua `os.Getenv` trong hàm khởi tạo, để khi biến rỗng thì client **trả lỗi rõ ràng** ("thiếu IAM_LEADS_URL") thay vì im lặng gọi sai địa chỉ.

**File tạo mới ở tầng service + transport của IAM:**

- `services/iam/internal/service/admin_tree_lead.go`, `admin_tree_status.go`, `admin_tree_notify.go` — logic gọi client, tra cấu hình.
- `services/iam/internal/transport/httpapi/admin_tree_lead.go`, `admin_tree_status.go`, `admin_tree_notify.go` — DTO + handler.
- `services/iam/internal/transport/httpapi/admin_tree.go` — đăng ký route dưới `/api/v1/admin/trees/{tree_id}/…`.

**Lệnh:** `cd services/iam; go build ./...`
**Kết quả:** thành công.

### Bước 3 — Notify: bảng chính sách thông báo theo cây

**Suy nghĩ kỹ thuật:** `notification_policies` hiện gắn `user_id` ⇒ không thể biểu diễn "chính sách áp dụng cho cả cây". Thêm bảng **mới** `notification_tree_policies` thay vì sửa bảng cũ, để không phá cấu hình theo tài khoản đang chạy.

**File tạo mới:**

- `services/notify/migrations/0002_notification_tree_policies.sql` — bảng + chỉ mục theo `tree_id`.
- `services/notify/internal/domain/tree_policy.go` — mô hình domain + **thuật toán thứ tự ưu tiên**.
- `services/notify/internal/domain/tree_policy_test.go` — test đơn vị cho thứ tự ưu tiên.
- `services/notify/internal/repository/tree_policy.go`, `internal/service/tree_policy.go` — truy vấn ghi/đọc.
- `services/notify/internal/transport/httpapi/admin_tree_policy.go` — endpoint nội bộ `GET`/`PUT`/`DELETE`.

**Thuật toán thứ tự ưu tiên (đã kiểm chứng bằng unit test):**

`GLOBAL_ADMIN` (khoá) → `TREE` (khoá) → `ORG_NODE_ANCESTOR` (khoá) → `USER_PERSONAL` → `ORG_NODE_ANCESTOR` → `TREE` → mặc định.

Ba tầng đầu là **tầng khoá**: cấu hình của System Admin không bị ghi đè bởi cấu hình thấp hơn. Sự kiện bắt buộc (`LEAD_ASSIGNED_TO_ME`, `PAYROLL_LOCKED`, `SLA_COMPLIANCE_ALERT`, `LEAD_RECLAIMED_TO_POOL`, `PASSWORD_SETUP_REQUIRED`) luôn bị ép `REALTIME`.

**Lệnh:** `cd services/notify; go build ./...` → thành công.

### Bước 4 — Gateway: định tuyến route quản trị mới

**Suy nghĩ kỹ thuật:** Các route mới đều dưới prefix đã có `/api/v1/admin/trees/` ⇒ **không cần** thêm route mới, chỉ cần chắc chắn prefix này được Gateway định tuyến tới IAM và **yêu cầu token quản trị** (`apex-admin-system`).

**Lệnh:** `cd services/gateway-bff; go build ./...` → thành công. Không có thay đổi mã Gateway trong phiên này vì prefix đã có sẵn từ phiên 37.

### Bước 5 — Web: 3 tab mới cho bảng quản trị cây

**Suy nghĩ kỹ thuật:** `SystemAdminTreePanel.tsx` đã có 4 tab từ phiên 37. Thêm 3 tab nâng lên 7. Tách mỗi tab thành **component riêng** trong cùng file để file không vượt quá khả năng đọc của con người, nhưng vẫn dùng chung bộ kiểu dữ liệu từ `admin-api.ts`.

**File sửa/tạo:**

- `web/src/features/auth/admin-api.ts` — thêm DTO + **12 hàm** gọi API: `adminListTreeLeads`, `adminListTreeCommissions`, `adminGetTreeFunnel`, `adminListTreeStatuses`, `adminCreateTreeStatus`, `adminUpdateTreeStatus`, `adminListTreeSlaRules`, `adminCreateTreeSlaRule`, `adminUpdateTreeSlaRule`, `adminListTreeNotifyPolicies`, `adminSetTreeNotifyPolicy`, `adminDeleteTreeNotifyPolicy`.
- `web/src/pages/admin/system/SystemAdminTreePanel.tsx` — thêm 3 component: `WorkflowStudio` (Trạng thái & SLA), `DataStudio` (Lead & Hoa hồng), `NotifyStudio` (Thông báo).

**Lệnh:** `cd web; npx tsc -b --noEmit`
**Kết quả:** sạch, không lỗi.

**Lệnh:** `cd web; npm run build`
**Kết quả:** thành công, 258 module.

### Bước 6 — Hạ tầng: token nội bộ cho compose và script chạy native

**Suy nghĩ kỹ thuật:** 6 biến môi trường mới: `LEADS_INTERNAL_TOKEN`, `NOTIFY_INTERNAL_TOKEN` (phía service đích), `IAM_LEADS_URL`, `IAM_LEADS_INTERNAL_TOKEN`, `IAM_NOTIFY_URL`, `IAM_NOTIFY_INTERNAL_TOKEN` (phía IAM). Phải có ở **cả** compose (chạy Docker) và `scripts/run-native.ps1` (chạy tiến trình native) — nếu thiếu một bên thì tính năng trả 401 mà không có dấu hiệu gì sai.

**Lệnh:** sửa `infra/compose/docker-compose.app.yml`, `infra/compose/.env.example`, `scripts/run-native.ps1`.
**Kết quả:** xong. Trong `.env.example` có chú thích hướng dẫn sinh giá trị bằng `openssl rand -hex 32`.

### Bước 7 — LỖI THẬT: service Lead không khởi động được

**Lệnh:** `scripts/run-native.ps1`
**Kết quả:** service Lead **dừng ngay lúc khởi động** với lỗi:

```
chèn danh mục trạng thái mặc định: người dùng không thuộc cây tổ chức nào: không đủ quyền
```

**Điều tra:** Đọc `services/leads/internal/service/bootstrap.go` — bước khởi tạo chèn danh mục trạng thái mặc định vào **cây mẫu** (`tree_id = 0`) bằng `domain.SystemActor()`. Nhưng `services/leads/internal/domain/actor.go` — `Authorize()` chặn `TreeID <= 0` với thông điệp "người dùng không thuộc cây tổ chức nào".

**Suy nghĩ kỹ thuật:** Có 2 cách sửa:

1. **Nới `Authorize()` cho mọi actor** ⇒ lỗ hổng: bất kỳ tài khoản nào cũng có thể trỏ tới `tree_id = 0`. **Loại.**
2. **Ngoại lệ chỉ cho người dùng hệ thống** (`domain.SystemUserID`) ⇒ cây mẫu chỉ truy cập được bởi chính tiến trình bootstrap. **Chọn.**

**Sửa:**

```go
// actor.go — Authorize()
case a.TreeID == TreeCatalogTemplateID && !IsSystemActor(a):
    return fmt.Errorf("người dùng không thuộc cây tổ chức nào: %w", ErrForbidden)
```

`IsSystemActor(a)` là hàm kiểm tra `a.UserID == SystemUserID` đã có sẵn trong `actor.go` ⇒ dùng lại thay vì so sánh thẳng, để quy tắc "ai là người dùng hệ thống" chỉ nằm ở **một chỗ**.

Kèm sửa `services/leads/internal/service/bootstrap.go` dùng `domain.SystemUserID` và `domain.TreeCatalogTemplateID` thay vì hằng số rời.

**Test hồi quy:** `services/leads/internal/domain/actor_test.go` — 4 test: `TestSystemActorDuocPhepTrotiCayMau`, `TestTaiKhoanThatKhongDuocTrotiCayMau`, `TestTreeIDAmPhaiBiTuChoi`, `TestIsSystemActor`.

**Lệnh:** `cd services/leads; go test ./internal/domain/...` → 4/4 PASS.

### Bước 8 — Dọn dữ liệu thử nghiệm còn sót trong cây mẫu

**Phát hiện:** Khi mở tab "Trạng thái & SLA" ở cây Apex Fintech, hiển thị **50 trạng thái** thay vì 14. Truy nguồn: cây mẫu (tree 0) chứa **36 trạng thái rác** mã `SLAT…` còn sót từ các lần chạy thử trước; `SyncTreeCatalog` nhân bản sang **mọi cây**.

**Điều tra xem có phải lỗi mã không:** Đọc `adminTreeID` và `AdminCreateTreeStatus` — cả hai đều chặn `tree_id <= 0` ⇒ **code hiện tại không ghi được vào cây mẫu**. Kết luận: đây là **dữ liệu thử nghiệm còn sót**, không phải lỗi mã.

**Xử lý:** dọn `statuses` + `status_sla_rules` + `sla_trigger_log` trong DB dev ⇒ cây mẫu còn **14 trạng thái / 2 luật SLA** đúng mặc định. Ghi lại trong skill 12 mục 61 kèm lưu ý vận hành: bộ mẫu chỉ nên chứa danh mục mặc định.

### Bước 9 — Theo dõi sau khi báo cáo: IAM test bị cắt timeout + sửa lỗi kiểm chứng khởi động

**Sự kiện 1 — `go test ./...` của IAM báo `exit_code=4294967295`.**

Đọc lại output file: **không có test nào fail**. Exit code `4294967295` (= `-1` trên Windows) là dấu hiệu tiến trình **bị giết do hết thời gian chạy ở chế độ chặn**, không phải lỗi test. Bằng chứng: các package đã chạy xong đều in `ok` (repository 167.422s), nhưng package `internal/transport/httpapi` — vốn cần **176 giây** với PostgreSQL thật — chưa kịp in dòng `ok` thì bị cắt.

**Lệnh:** chạy lại `go test ./...` cho IAM ở chế độ nền.
**Kết quả:** `exit_code=0`, toàn bộ xanh:

```
ok  .../cmd/server            1.442s
ok  .../internal/domain        (cached)
ok  .../internal/platform/config    (cached)
ok  .../internal/platform/password  (cached)
ok  .../internal/platform/secretbox (cached)
ok  .../internal/platform/totp      (cached)
ok  .../internal/repository    128.664s
ok  .../internal/transport/httpapi  176.810s
```

**Suy nghĩ kỹ thuật:** Bài học rút ra — lệnh `go test ./...` của IAM **không được chạy ở chế độ chặn với timeout ngắn**, vì tổng thời gian (repository + httpapi với DB thật) vượt 5 phút. Phải chạy nền rồi chờ kết quả.

**Sự kiện 2 — `run-native.ps1` báo sai service Lead hỏng.**

Output của lần khởi động gần nhất:

```
Lead        KHONG PHAI http://127.0.0.1:8082/healthz (Unable to connect to the remote server)
```

Nhưng kiểm tra lại ngay sau đó:

```
Lệnh: Invoke-WebRequest http://127.0.0.1:8082/healthz
Kết quả: LEAD HEALTH: 200
```

**Điều tra:** Đọc `.run/logs/leads.out.log` — dòng đầu tiên là `15:25:37` (migration xong, Kafka sẵn sàng, *"Lead lá nghe"* tại `127.0.0.1:8082`), trong khi lần kiểm chứng của script chạy lúc `15:19-15:20` ⇒ **tới quá sớm, service còn đang chạy migration** (`0015_status_theo_cay.sql`) chứ chưa lắng nghe.

**Suy nghĩ kỹ thuật:** Nguyên nhân gốc nằm ở `scripts/run-native.ps1` — bước kiểm chứng gọi `Invoke-WebRequest` **một lần duy nhất**, không có vòng lặp chờ:

```powershell
try {
    $r = Invoke-WebRequest -Uri $p.Url -UseBasicParsing -TimeoutSec 8 -Headers $headers
    Write-Host ("  {0,-10} {1} {2}" -f $p.Name, $r.StatusCode, $p.Url) -ForegroundColor Green
} catch {
    Write-Host ("  {0,-10} KHONG PHAI {1} ({2})" -f ...) -ForegroundColor Red
}
```

Script có `Start-Sleep -Seconds 10` trước bước kiểm chứng, nhưng 10 giây **không đủ** cho service Lead vì nó phải chạy migration trước. Đây là loại lỗi gây chẩn đoán sai (tưởng hệ thống hỏng trong khi thực ra nó đang khởi động).

**Sửa `scripts/run-native.ps1`:** thay bằng vòng lặp chờ — mỗi service được thử tối đa **60 giây**, poll mỗi **2 giây**, chỉ in dòng đỏ khi hết thời gian chờ:

```powershell
$healthTimeoutSeconds = 60
$healthPollSeconds   = 2
...
    $deadline  = (Get-Date).AddSeconds($healthTimeoutSeconds)
    $lastError = ""
    $ok        = $false
    while ((Get-Date) -lt $deadline) {
        try {
            $r = Invoke-WebRequest -Uri $p.Url -UseBasicParsing -TimeoutSec 8 -Headers $headers
            Write-Host ("  {0,-10} {1} {2}" -f $p.Name, $r.StatusCode, $p.Url) -ForegroundColor Green
            $ok = $true
            break
        } catch {
            $lastError = $_.Exception.Message
            Start-Sleep -Seconds $healthPollSeconds
        }
    }
    if (-not $ok) {
        Write-Host ("  {0,-10} KHONG PHAI {1} ({2})" -f $p.Name, $p.Url, $lastError) -ForegroundColor Red
    }
```

**Lệnh:** `Parser::ParseFile("scripts/run-native.ps1")`
**Kết quả:** `PARSE OK - 1510 tokens`, không lỗi cú pháp.

**Kiểm chứng lại:** cả 4 service Go trả 200:

```
IAM 200 | Lead 200 | Notify 200 | Gateway 200
```

Log Lead cho thấy service phục vụ liên tục từ `15:25:37` trở đi, `/healthz` trả 200 ở `15:45:53` và `15:46:00` ⇒ **không có lỗi ở service**, chỉ là script kiểm chứng tới sớm.

## 5. Kiểm chứng

### 5.1 Script HTTP thật — `scripts/verify-admin-cross-tree.ps1` (mới)

**Lệnh:** `pwsh -File scripts/verify-admin-cross-tree.ps1`
**Kết quả:** **toàn bộ bước xanh** qua Gateway thật (không mock):

| Bước | Kiểm chứng | Kết quả |
|---|---|---|
| 1 | Đăng nhập System Admin (mật khẩu + TOTP) | OK |
| 2 | Đọc cây | OK |
| 3 | Đọc danh mục trạng thái | 14 trạng thái |
| 4 | Tạo trạng thái (`POST /statuses`) | OK |
| 5 | Sửa trạng thái (`PATCH /statuses/{code}` — đổi tên + ẩn) | OK |
| 6 | Đọc luật SLA | 2 luật |
| 7 | Tạo luật SLA | OK |
| 8 | Sửa luật SLA | OK |
| 9 | Đặt chính sách thông báo (`PUT`, `DIGEST_15M` + khoá cấp dưới) | OK |
| 10 | Đọc lại chính sách | OK |
| 11 | Đọc lead — **kiểm tra SĐT đã che** | 23 lead, SĐT = `*****` |
| 12 | Đọc sổ cái hoa hồng | 3 bút toán |
| 13 | Đọc phễu chuyển đổi | 23 / 21 / 7 / 7 / 7 |
| 14 | Xoá chính sách | OK |

### 5.2 Go

**Lệnh:** `cd services/iam; go build ./... && go vet ./...` → sạch.
**Lệnh:** `cd services/leads; go build ./... && go vet ./...` → sạch.
**Lệnh:** `cd services/notify; go build ./... && go vet ./...` → sạch.
**Lệnh:** `cd services/gateway-bff; go build ./... && go vet ./...` → sạch.

**Lệnh:** `cd services/iam; go test ./...`
**Kết quả:** xanh (repository 128.664s, httpapi 176.810s với PostgreSQL thật) — `exit_code=0`.

> **Lưu ý vận hành:** `go test ./...` của IAM mất **> 5 phút**. Phải chạy **ở chế độ nền** rồi chờ, không chạy chế độ chặn với timeout ngắn — nếu không sẽ bị cắt với `exit_code=4294967295` (đây là **bị giết do timeout**, KHÔNG phải test fail). Xem Bước 9.

**Lệnh:** `cd services/leads; go test ./...` → xanh.
**Lệnh:** `cd services/notify; go test ./...` → xanh (gồm `tree_policy_test.go`).
**Lệnh:** `cd services/gateway-bff; go test ./...` → xanh.

### 5.3 Web

**Lệnh:** `cd web; npx tsc -b --noEmit` → sạch.
**Lệnh:** `cd web; npm run build` → thành công (258 module).
**Lệnh:** `cd web; npx vitest run` → xanh.

### 5.4 Trình duyệt thật (`http://127.0.0.1:5173/admin/system-admin`)

Đăng nhập System Admin 2 bước (mật khẩu → mã TOTP sinh bằng lệnh seed chỉ đọc) ⇒ vào `/admin/system-admin` ⇒ "Công ty & Tổng Giám Đốc" ⇒ "Quản trị cây" của Apex Fintech:

- Bảng quản trị cây hiện đủ **7 tab** có nhãn tiếng Việt.
- Tab **Trạng thái & SLA**: 16 trạng thái (14 mặc định + 2 thử nghiệm) kèm nhóm tiếng Việt, badge "đếm tối đa 3", badge "Chuyển đổi"; 4 luật SLA kèm thời gian và hành động đã dịch; nút bật/tắt hoạt động.
- Tab **Lead & Hoa hồng**: phễu hiện 23 / 21 / 7 / 7 / 7 / 0 / 0; **23 lead với SĐT hiển thị `*****`**; badge "Trong kho số" và "Đã chuyển đổi"; 3 bút toán hoa hồng (2.250.000 / 1.500.000 / 3.000.000 VND).
- Tab **Thông báo**: tạo được chính sách `MANUAL_DATA_ARRIVED → REALTIME` ⇒ danh sách hiện *"1 dòng cấu hình của cây"*; xoá ⇒ bảng trống, `notification_tree_policies` còn **0 dòng** trong DB.

**Đã dọn dữ liệu kiểm chứng:** xoá chính sách thông báo, xoá 2 trạng thái + 2 luật SLA thử nghiệm (`KIEM_CHUNG_*`), dọn 36 trạng thái rác trong cây mẫu.

### 5.5 Kiểm chứng lại sau khi sửa script khởi động

**Lệnh:** `scripts/run-native.ps1` (chạy lại với bước kiểm chứng đã sửa)
**Kết quả:** trong `.run/logs/launcher.out.log`, **cả 6 dòng đều xanh** — gồm `Lead 200 http://127.0.0.1:8082/healthz`, trước đây báo đỏ.

**Lệnh:** `scripts/verify-admin-cross-tree.ps1` (chạy lại trên hệ thống vừa khởi động lại)
**Kết quả:** `TAT CA BUOC KIEM CHUNG QUA` — 14 trạng thái, 2 luật SLA, 3 bút toán hoa hồng, phễu 23/7, doanh thu 175.000.000, và *"kiem tra PII: so dien thoai da che - DUNG"*.

**Dọn dữ liệu kiểm chứng còn sót** (lần chạy lại tạo thêm 1 trạng thái + 1 luật SLA):

```sql
DELETE FROM status_sla_rules WHERE status_code LIKE 'KIEM_CHUNG%';
DELETE FROM statuses        WHERE status_code LIKE 'KIEM_CHUNG%';
```

**Trạng thái DB cuối cùng:** `tree1_statuses=14`, `inactive_sla=0`, `policies=0`, `tree0_statuses=14` ⇒ đúng bộ danh mục mặc định, không còn dữ liệu thử nghiệm.

## 6. Việc còn lại và rủi ro

### 6.1 Việc còn lại

- Chưa có test hồi quy tự động (vitest) cho 3 component mới `WorkflowStudio` / `DataStudio` / `NotifyStudio` — hiện chỉ kiểm chứng bằng script HTTP + trình duyệt thật. Nên làm ở phiên sau.
- Chưa có test hồi quy cho Gateway về việc chặn token nghiệp vụ gọi route `/api/v1/admin/trees/*` (đã có `RequireAdmin` nhưng chưa có test riêng cho prefix này).
- Phần "báo cáo hoa hồng" mới ở mức **sổ cái bút toán** (`commission_entries`), chưa có tổng hợp theo kỳ / theo nhân sự dạng bảng biểu.

### 6.2 Rủi ro

| Rủi ro | Mức độ | Giảm thiểu |
|---|---|---|
| `X-Internal-Token` lộ trong log HTTP | Trung bình | Endpoint nội bộ không đi qua Nginx/Gateway; header không được ghi vào access log; giá trị sinh bằng `openssl rand -hex 32`, file `.env` không commit |
| Admin đọc được dữ liệu khách hàng của cây khác | Đã xử lý | Số điện thoại **luôn** được che (`phone_masked`); dữ liệu lead **chỉ đọc**, không có endpoint ghi |
| Chính sách thông báo cây ghi đè nhầm chính sách toàn cục | Đã xử lý | 3 tầng khoá `GLOBAL_ADMIN` → `TREE` → `ORG_NODE_ANCESTOR` được bảo vệ trong `tree_policy.go` + unit test |
| Cây mẫu bị ghi dữ liệu tùy chỉnh | Đã xử lý | `adminTreeID` chặn `tree_id <= 0`; `Actor.Authorize()` chỉ cho người dùng hệ thống truy cập cây mẫu |

### 6.3 Câu hỏi đang chờ người dùng trả lời

- Báo cáo hoa hồng có cần thêm **tổng hợp theo kỳ / theo nhân sự** (bảng biểu xuất Excel) không? Nếu có sẽ mở rộng `GET /commissions`.
- Admin có cần **tự tạo mới danh mục trạng thái dùng chung cho nhiều cây** (ngoài cây mẫu) không? Nếu có sẽ cần thêm tầng "cây mẫu có thể chỉnh sửa".

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- **Mục 2.2.10 mới**: *"Quản trị xuyên cây: trạng thái, SLA, lead, hoa hồng, thông báo (phiên 38)"* — bài toán kỹ thuật (token Admin không mang `tree_id`), bảng so sánh đường nghiệp vụ vs đường quản trị, bảng biến môi trường cầu nối nội bộ, bảng 6 nhóm endpoint, bảng mã nguồn, bảng 3 tab mới, thứ tự ưu tiên chính sách thông báo, danh sách kiểm chứng, bảng lỗi đã sửa.
- **Mục 1.1**: dòng "Web Frontend" bổ sung *"Phiên 38: thêm 3 tab (Trạng thái & SLA, Lead & Hoa hồng, Thông báo) ⇒ 7 tab"*.
- **Mục 7 (lệch so với thiết kế)**: thêm 4 vấn đề — **59** (service Lead không khởi động được do `Actor.Authorize()` chặn cây mẫu), **60** (thiếu cấu hình `LEADS_INTERNAL_TOKEN` / `NOTIFY_INTERNAL_TOKEN`), **61** (cây mẫu chứa 36 trạng thái rác còn sót), **62** (`run-native.ps1` báo sai service Lead hỏng vì kiểm chứng một lần duy nhất, không chờ service chạy migration xong).
- **Mục 9 (lịch sử thay đổi)**: thêm dòng `2026-12-02 | 38`.

### Cập nhật bổ sung sau khi báo cáo

- `scripts/run-native.ps1` — sửa bước kiểm chứng: mỗi service được thử tối đa **60 giây**, poll mỗi **2 giây**, chỉ báo đỏ khi hết thời gian chờ (thay vì một lần gọi đơn lẻ).
- `.ai/logs/2026-12-02_38-*.md` — bổ sung **Bước 9** ghi lại sự kiện IAM test bị cắt timeout và lỗi kiểm chứng khởi động, kèm mã nguồn gốc và cách sửa.
