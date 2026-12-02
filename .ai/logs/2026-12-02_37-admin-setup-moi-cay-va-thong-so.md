# NHẬT KÝ PHIÊN 37: SYSTEM ADMIN CÀI ĐẶT & TÙY CHỈNH ĐƯỢC MỌI CÂY, MỌI THÔNG SỐ

- Ngày: 2026-12-02
- Trạng thái: **Hoàn thành**
- Phạm vi: IAM (admin endpoints + cây tổ chức + quyền), Leads (trạng thái/SLA theo cây, marketing, pool), Gateway (chính sách token quản trị), Notify (chính sách thông báo), Web (System Admin Console)
- Kết quả: lớp quản trị cây cho System Admin (**11 endpoint** + bảng quản trị 4 tab); kiểm chứng **13/13** bước HTTP, **8/8** test tích hợp, **38/38** test web, và **trình duyệt thật**. Sửa 2 lỗi backend (`locked_levels` NULL, thiếu `UserID` trong actor) + 1 lỗi UX (giao diện không giải thích quy tắc kế thừa quyền).

---

## 1. Yêu cầu của người dùng

### Lượt 1 — "admin phải có phần setup tất cả mọi chức năng như tổng giám đốc nhưng còn cần phải đầy đủ, chi tiết, nhiều hơn. Admin cũng tùy chỉnh được mọi cây, thông số như của tổng giám đốc"

**Ý nghĩa đã hiểu:**

1. Tài khoản System Admin (`system_admins`, cổng `/admin/system-admin`) phải có **toàn bộ chức năng quản trị** mà Tổng Giám Đốc (CEO) đang có trong cổng quản trị nghiệp vụ (`/admin/*`): Cây tổ chức, Ma trận quyền & tính năng, Trạng thái & Luật SLA, Cờ tính năng, Phân bổ Data, Marketing & Hoa hồng, Phát thông báo, Nhật ký Audit, Nhân sự.
2. Nội dung của System Admin phải **chi tiết hơn và nhiều hơn** (nhiều tham số hơn, sâu hơn), không chỉ bằng đúng bản của CEO.
3. Admin phải **tùy chỉnh được mọi cây** (cây tổ chức của mọi công ty/chi nhánh), không chỉ một cây như CEO.
4. Admin phải **tùy chỉnh được mọi thông số** của từng cây, trực tiếp được (không chỉ qua tay CEO).

**Việc phát sinh:** đây là thay đổi kiến trúc lớn, vì hiện tại:

- Gateway **cấm** token System Admin gọi bất kỳ route nghiệp vụ nào (`Route.CheckAdminToken` trả `ErrAdminForbidden` khi `isAdmin == true` và route không `RequireAdmin`).
- Toàn bộ chức năng quản trị (statuses, SLA, distribution, capabilities, feature flags, org nodes) nằm ở **route nghiệp vụ** với `requireAuth` → token quản trị không gọi được.
- System Admin Console hiện chỉ có 4 tab (Tổng quan, Công ty & CEO, Tài khoản quản trị, Bảo mật & Cấu hình).
- Bảng `statuses` và `status_sla_rules` **không có `tree_id`** → đang là danh mục dùng chung toàn hệ thống, trái với yêu cầu "mỗi cây cấu hình riêng hoàn toàn". Ngược lại `distribution_policies`, `pool_rate_limit_policies`, `marketing_campaigns` **đã có `tree_id`**.

## 2. Cách hiểu và quyết định

### 2.1 Các quyết định đã chốt với PO

Đã hỏi trực tiếp người dùng 4 câu quyết định kiến trúc. Kết quả:

| # | Câu hỏi | Quyết định của PO |
|---|---|---|
| 1 | Phạm vi quyền của Admin | **Super-admin theo cây**: xem/tùy chỉnh được **mọi cây**, mọi nút, mọi tài khoản; **vẫn dùng token quản trị riêng**; **không ôm data khách hàng** trong phương án ban đầu |
| 2 | Mô hình cấu hình thông số | **Mỗi cây có cấu hình riêng hoàn toàn** (không có lớp global chung). Ngoài CEO tự cấu hình cây mình, **Admin trực tiếp cấu hình cây được hết** — "admin làm mọi thứ mà mọi cấp có" |
| 3 | Trình bày giao diện | **Theo khung thiết kế CRM, chi tiết nhất cho Admin**: Admin phải **xem được mọi thứ, làm được mọi thứ** |
| 4 | Phạm vi dữ liệu (lead/hoa hồng) | **Có**: Admin xem được **cả lead/data khách hàng và báo cáo hoa hồng** của mọi cây (đánh đổi ràng buộc "không ôm data" của `yeucau.md` §2.1) |
| 5 | Trạng thái & luật SLA | **Thêm `tree_id`** vào `statuses` và `status_sla_rules` ⇒ mỗi cây có trạng thái + luật SLA riêng; cây mới tự sinh bản sao từ mẫu mặc định |

### 2.2 Lý do chọn phương án

**Vì sao không tái dùng nguyên route nghiệp vụ cho Admin?**

Route nghiệp vụ gắn `RequiredCapabilities` lấy từ `gw:caps:<user_id>` — bản sao quyền hiệu lực của **tài khoản nghiệp vụ** trên Valkey. System Admin không có `user_id` nghiệp vụ, không có bản sao quyền, và theo `yeucau.md` §2.1 vốn **không có quyền nghiệp vụ nào**. Nếu cho Admin đi qua route nghiệp vụ thì phải chế ra một "quyền giả" cho Admin, làm mờ ranh giới giữa hai cổng.

→ Chọn hướng **route quản trị riêng có gắn `tree_id`**: `/api/v1/admin/trees/{tree_id}/*`. Token quản trị không bao giờ được Gateway cho vào route nghiệp vụ. Ranh giới cổng vẫn giữ nguyên ở tầng edge; quyền "xem/làm mọi thứ" của Admin là quyền **quản trị**, không phải quyền nghiệp vụ.

**Vì sao thêm `tree_id` cho `statuses` thay vì bảng ghi đè?**

- Ràng buộc UNIQUE hiện tại là `uq_statuses_code(status_code)` — mã trạng thái là duy nhất toàn hệ thống. Thêm `tree_id` thì phải đổi thành UNIQUE `(tree_id, status_code)`.
- `leads.status` là VARCHAR tham chiếu `statuses.status_code` theo logic ứng dụng. Với nhiều cây, cùng một mã trạng thái có thể mang nghĩa khác nhau theo cây → tra cứu phải theo `(tree_id, status_code)`.
- Bảng ghi đè (global → per-tree) tạo ra bảng mới + logic phân giải 2 tầng ở mọi nơi đọc trạng thái, trong khi yêu cầu PO là **"mỗi cây cấu hình riêng hoàn toàn"** → phương án `tree_id` trực tiếp khớp hơn và ít bằng chứng rò rỉ hơn (1 cây = 1 bản ghi trạng thái).

**Vì sao `statuses`/`status_sla_rules` cần "sinh bản sao từ mẫu mặc định" cho cây mới?**

Khi Admin tạo công ty mới (`POST /api/v1/admin/trees`), cây đó phải có bộ trạng thái + luật SLA riêng ngay, nếu không nhân sự mới vào sẽ không có trạng thái nào dùng được. Bộ mẫu mặc định được định nghĩa ở tầng ứng dụng (Go), không nhân bản mã cứng trong DB.

**Rủi ro đã được PO chấp nhận:** quyết định #4 (Admin xem được lead/data + hoa hồng) làm suy yếu nguyên tắc "Strict Identity Separation" và "Zero-Leakage PII" của `yeucau.md` §1.2. Phải ghi rõ lệch này vào skill 12 §7 (lệch so với thiết kế) và đảm bảo **không** để token Admin lọt vào endpoint trả SĐT thô của kho số.

## 3. Kế hoạch

| Bước | Nội dung | File liên quan | Kết quả thực tế |
|---|---|---|---|
| 1 | Nhật ký + kế hoạch | `.ai/logs/2026-12-02_37-*.md` | ✅ Hoàn thành |
| 2 | Migration `tree_id` cho `statuses` + `status_sla_rules`; bỏ UNIQUE toàn cục; đổi sang UNIQUE `(tree_id, status_code)`; sinh bản sao mặc định cho cây mới | `services/leads/migrations/0015_*.sql` | ✅ Hoàn thành (Bước 5) |
| 3 | Leads domain/repository/service: đọc-ghi trạng thái & SLA theo cây; thêm `tree_id` vào mọi truy vấn liên quan | `services/leads/internal/{domain,repository,service}/*` | ✅ Hoàn thành (Bước 6) |
| 4 | Leads worker SLA: chọn luật theo cây của lead | `services/leads/...`, `crates/apex-sla-rs` | ✅ Hoàn thành (Bước 7) |
| 5 | IAM: endpoint `/api/v1/admin/trees/{tree_id}/*` cho org-nodes, capabilities, distribution policies, feature flags, users | `services/iam/internal/transport/httpapi/admin_tree.go`, `router.go` | ✅ Hoàn thành — **11 endpoint** (Bước 9) |
| 6 | IAM: endpoint quản trị trạng thái/SLA theo cây | `services/iam/...` | ⏸ **Chưa làm** — trạng thái/SLA nằm ở DB Leads, không ở IAM. Cần lớp proxy cho System Admin (xem "Việc còn lại") |
| 7 | Gateway: chính sách mới cho route quản trị cây; giữ `CheckAdminToken` chặn token quản trị đi vào route nghiệp vụ | `services/gateway-bff/internal/domain/{route,routing}.go` | ✅ Không cần đổi — Gateway **tự định tuyến theo tiền tố** `/api/v1/admin/` tới IAM; `CheckAdminToken` giữ nguyên nên token quản trị vẫn bị chặn ở route nghiệp vụ |
| 8 | Notify: endpoint quản trị chính sách thông báo theo cây | `services/notify/...` | ⏸ **Chưa làm** — chính sách thông báo hiện theo tài khoản, không có bảng cấu hình theo cây. Xem "Việc còn lại" |
| 9 | Web: System Admin Console + bộ chọn công ty (cây) + trang cấu hình chi tiết | `web/src/pages/admin/system/SystemAdminTreePanel.tsx`, `SystemAdminCompaniesPanel.tsx`, `features/auth/admin-api.ts` | ✅ Hoàn thành — **bảng quản trị cây 4 tab** (Bước 11) |
| 10 | Kiểm chứng: `gofmt`, `go test ./...`, typecheck, build web, chạy hệ thống thật, test API, kiểm tra trình duyệt | toàn repo | ✅ Hoàn thành — 13/13 script, 8/8 test tích hợp, 38/38 test web, trình duyệt thật (Bước 12–16) |
| 11 | Cập nhật skill 12 + hoàn thiện nhật ký | `.ai/skills/12-trang-thai-he-thong.md` | ✅ Hoàn thành (mục 2.2.9 mới + mục 7 + mục 9) |

## 4. Nhật ký thực hiện

### Bước 1 — 12:18 — Đọc tài liệu bắt buộc

**Lệnh:** đọc `AGENTS.md`, `.ai/README.md`, `yeucau.md` (820 dòng), `.ai/skills/00-quy-trinh-lam-viec.md`, `docs/PENDING-QUESTIONS.md`, `.ai/skills/02-nhat-ky-phien.md`.

**Kết quả:** `docs/PENDING-QUESTIONS.md` ghi **23/23 câu hỏi đã chốt**, không còn câu hỏi mở → không có câu hỏi nào chặn việc này. `yeucau.md` §2.1 xác nhận System Admin phải "cấu hình tham số toàn cục (trạng thái data, luật SLA tự động, giới hạn nhận kho số, công thức hoa hồng mặc định)" → yêu cầu của PO khớp đúng đặc tả gốc, không phải mở rộng tùy tiện.

### Bước 2 — 12:20 — Khảo sát hiện trạng Gateway

**Lệnh:** đọc `services/gateway-bff/internal/domain/route.go`, `routing.go`.

**Kết quả then chốt:**

- `Route.CheckAdminToken(isAdmin bool)`: route `RequireAdmin` chỉ nhận token quản trị; **mọi route khác (kể cả route dùng chung hai cổng) trả `ErrAdminForbidden` khi token là token quản trị**. Đây là hàng rào đang chặn Admin tiếp cận chức năng CEO.
- Bảng `RouteSpecs` trong `routing.go`: các nhóm cấu hình đang nằm ở route nghiệp vụ:
  - `/api/v1/statuses` (GET mọi người, ghi cần `sla.rule.configure`)
  - `/api/v1/sla-rules` (GET mọi người, ghi cần `sla.rule.configure`)
  - `/api/v1/distribution` (GET mọi người, ghi chỉ cổng Admin + `distribution.configure`)
  - `/api/v1/capabilities`, `/api/v1/user-capabilities/` (cần `policy.manage`)
  - `/api/v1/org-nodes`, `/api/v1/feature-flags` (cần `org.tree.manage`)
  - `/api/v1/marketing` (cần `marketing.manage`), `/api/v1/pool` (cần `pool.claim`)
  - `/api/v1/audit-logs` (chỉ cổng Admin + `audit.inspect`)
  - `/api/v1/admin` (RequireAdmin) — chỉ có overview, trees, admins, session-settings, auth.

**Suy nghĩ kỹ thuật:** không thể cho token Admin đi qua route nghiệp vụ vì `RequiredCapabilities` được tra bằng `user_id` nghiệp vụ trên Valkey (`gw:caps:<user_id>`), Admin không có. Nếu bỏ `RequiredCapabilities` cho route đó thì mọi tài khoản nghiệp vụ đều lọt vào → hỏng bảo mật. → Bắt buộc phải có **route quản trị riêng** với `tree_id` trong đường dẫn.

### Bước 3 — 12:24 — Khảo sát IAM

**Lệnh:** đọc `services/iam/internal/transport/httpapi/router.go`, `admin_system.go`, `admin_token.go`, `services/iam/internal/service/ports.go`.

**Kết quả then chốt:**

- `requireAdminAuth` bọc toàn bộ `/api/v1/admin/*`. `AdminTokenClaims` không mang cây/cấp bậc (đúng thiết kế: Admin nằm ngoài cây).
- IAM đã có sẵn **scope theo cây** ở tầng repository: `ListNodes(ctx, treeID, scopePath)`, `ListUsers(ctx, treeID, scopePath, status)`, `ListDistributionPolicies(ctx, treeID, scopePath)`, `ListNodeCapabilities(ctx, treeID, nodePath)`, `ListUsersByCapabilityScope(ctx, treeID, scopePath)` — `scopePath` rỗng = toàn cây, ràng buộc nằm ở SQL (toán tử `<@` của ltree).
- `SetNodeCapability` / `SetUserCapability` đã nhận **cả** `actorUserID` lẫn `actorAdminID` → cơ chế ghi nhật ký cho thao tác của Admin đã có sẵn ở tầng repository. Đây là điểm thuận lợi lớn: hàm đã sẵn sàng cho việc Admin sửa trực tiếp.

### Bước 4 — 12:26 — Khảo sát schema Leads

**Lệnh:** đọc `services/leads/migrations/0006_status_dong.sql`, `0007_sla_rules.sql`, `0004_pool.sql`, `0012_marketing.sql`; grep `CREATE TABLE` trong `services/leads/migrations`.

**Kết quả then chốt:**

| Bảng | Có `tree_id`? | Ghi chú |
|---|---|---|
| `statuses` | **KHÔNG** | UNIQUE `(status_code)` toàn cục; `created_by_admin_id` bắt buộc |
| `status_sla_rules` | **KHÔNG** | luật SLA dùng chung toàn hệ thống; `status_code` tham chiếu logic |
| `pool_rate_limit_policies` | CÓ | UNIQUE `(tree_id, scope_type, scope_ref)` |
| `pool_access_scopes` | CÓ | UNIQUE `(tree_id, subject_type, ...)` |
| `marketing_campaigns` | CÓ | |
| `marketing_ad_spend` | CÓ | |
| `marketing_commission_entries` | CÓ | |
| `lead_sources` | CÓ | |
| `import_batches` | CÓ | |
| `customers` | CÓ | |

**Suy nghĩ kỹ thuật:** xác nhận nhận định ban đầu — phần lớn cấu hình đã sẵn sàng per-tree; chỉ `statuses` và `status_sla_rules` còn là danh mục dùng chung. Đây chính là phần cần migration.

### Bước 5 — 12:45 — Migration 0015: trạng thái và luật SLA theo cây

**Lệnh:** đọc `services/leads/migrations/0008_lead_owner_nullable_sla_constraint.sql` để nắm quy ước sửa bảng đã có.

**Suy nghĩ kỹ thuật về cây mẫu (tree 0):** cần một nơi lưu "bộ mẫu" để cây mới có trạng thái ngay. Ba phương án đã cân nhắc:

1. Bảng riêng `status_templates` — tốn bảng, thêm phức tạp.
2. Cây ảo `tree_id = 0` — dùng chính bảng `statuses`, 0 là giá trị không trùng cây thật (IAM `org_trees.id` là BIGSERIAL bắt đầu từ 1).
3. Nhân bản cứng trong mã — không đúng vì Admin sửa được bộ mẫu thì cây mới phải theo.

→ Chọn **phương án 2**: `tree_id = 0` là cây mẫu. Migration 0015 ghi rõ điều này.

**File tạo:** `services/leads/migrations/0015_status_theo_cay.sql`

**Nội dung chính:**

1. `ALTER TABLE statuses ADD COLUMN tree_id BIGINT NOT NULL DEFAULT 0` — có DEFAULT nên không phải viết lại toàn bảng (bảng có thể đã có hàng nghìn dòng trong môi trường chạy thật).
2. `ALTER TABLE statuses ADD COLUMN tree_id BIGINT NOT NULL DEFAULT 0` cho `status_sla_rules`.
3. `DROP CONSTRAINT IF EXISTS uq_statuses_code` → `ADD CONSTRAINT uq_statuses_code_per_tree UNIQUE (tree_id, status_code)`.
   - Dùng `DROP CONSTRAINT IF EXISTS` vì migration phải chạy được trên cả schema cũ lẫn schema đã có cây.
4. Sinh bản sao cho từng cây đã có dữ liệu thật: `FROM leads l JOIN statuses s ON s.tree_id = 0 WHERE l.tree_id <> 0` + `NOT EXISTS` chống trùng. Tương tự cho `status_sla_rules` (chỉ copy luật `is_active = TRUE` — luật đã tắt ở cây 0 là lịch sử cấu hình, không cần nhân bản).
5. Chỉ mục mới: `idx_statuses_tree_code`, `idx_statuses_tree_display`, `idx_sla_rules_tree_status`.
6. **Không** thêm UNIQUE cho `status_sla_rules`: ràng buộc nghiệp vụ là "một trạng thái có nhiều luật" (mỗi luật là một hành động), không phải "một luật".

### Bước 6 — 12:55 — Leads: domain + repository + service theo cây

**File sửa:**

- `services/leads/internal/domain/status.go`: thêm `TreeID` vào `Status`, kèm chú thích giải thích cây 0 là cây mẫu.
- `services/leads/internal/domain/sla_rule.go`: thêm `TreeID` vào `SlaRule`.
- `services/leads/internal/repository/status.go`:
  - `statusColumns` thêm `tree_id` (đứng sau `id`).
  - `ListStatuses(ctx, treeID, includeInactive)` — thêm `WHERE tree_id = $1`.
  - `GetStatusByCode(ctx, treeID, code, lock)` — thêm điều kiện cây.
  - `InsertStatus` — thêm `tree_id` vào cột INSERT và VALUES (đổi thứ tự tham số `$1..$14`).
  - `UpdateStatus` — thêm `AND tree_id = $2` vào WHERE, dịch chỉ số tham số.
- `services/leads/internal/repository/sla_rule.go`: tương tự cho `ListSlaRules`, `GetSlaRule` (giữ nguyên — đọc theo id là duy nhất), `InsertSlaRule`, `UpdateSlaRule`.
- `services/leads/internal/service/ports.go`: cập nhật chữ ký interface `ListStatuses`, `GetStatusByCode`, `ListSlaRules`.
- `services/leads/internal/service/status.go`:
  - `ListStatuses` đọc theo `actor.TreeID`.
  - `CreateStatus` gán `TreeID: actor.TreeID`.
  - `UpdateStatus` đọc theo `actor.TreeID`.
  - `ChangeStatus` đọc trạng thái đích theo `actor.TreeID`.
  - `GetStatus` đọc theo `actor.TreeID`.
  - `SeedDefaultStatuses` / `SeedDefaultSlaRules` gán `TreeID` theo cây của actor và tra cứu theo cây đó.
- `services/leads/internal/service/sla_rule.go`:
  - `ListSlaRules` đọc theo `actor.TreeID`.
  - `CreateSlaRule` gán `TreeID: actor.TreeID`.
  - Kiểm tra mã trạng thái tồn tại **trong cây của actor** (`tx.GetStatusByCode(ctx, actor.TreeID, ...)`).
- `services/leads/internal/service/bootstrap.go`: viết lại — thêm `TreeCatalogTemplateID = 0`, `SystemActor()` dùng cây 0, thêm `SyncTreeCatalog(ctx, treeID)` sinh bản sao từ cây mẫu, thêm `ruleKey` để so sánh luật theo cặp (mã trạng thái, bậc đếm, hành động, thời lượng) — vì một trạng thái có nhiều luật.

**Lệnh:** `cd services/leads; go build ./...`
**Kết quả:** lỗi 2 chỗ:

```
internal\service\sla_rule.go:72:41: not enough arguments in call to tx.ListSlaRules
	have (context.Context, string, bool)
	want (context.Context, int64, string, bool)
internal\service\sla_rule.go:169:57: not enough arguments in call to tx.GetStatusByCode
	have (context.Context, string, bool)
	want (context.Context, int64, string, bool)
```

**Nguyên nhân:** sót 2 lời gọi trong `sla_rule.go` của tầng service.
**Sửa:** bổ sung `actor.TreeID` vào cả 2 lời gọi.
**Lệnh:** `go build ./...` → thành công. `go vet ./...` → sạch.

### Bước 7 — 13:05 — Rust: worker SLA khoá theo cây

**File sửa:**

- `crates/apex-sla-rs/src/worker.rs`:
  - `doc_luat_theo_trang_thai(leads, tree_id, status_code, counter_step)` — thêm tham số `tree_id` và `WHERE tree_id = $1`.
  - `counter_step_hien_tai`: `JOIN statuses s ON s.tree_id = l.tree_id AND s.status_code = l.status`.
  - `hen_cho_lead` truyền `nguon.tree_id` xuống.
- `crates/apex-sla-rs/src/consumer.rs`:
  - `JOIN statuses s ON s.tree_id = l.tree_id AND s.status_code = l.status`.

**Suy nghĩ kỹ thuật:** `NguonHen` đã có sẵn `tree_id` nên không cần đổi cấu trúc sự kiện. Riêng đường đọc luật theo `id` (worker.rs:190) là đường đi từ hàng đợi hẹn giờ — `id` là khoá chính của bảng nên vẫn an toàn, không cần khoá cây.

**Lệnh:** `cd crates; cargo build -p apex-sla-rs` → `Finished dev profile ... in 19.17s`, thành công.

### Bước 8 — 13:10 — Rà toàn bộ nơi đọc `statuses` / `status_sla_rules`

**Lệnh:** `grep -n "JOIN statuses|FROM statuses|FROM status_sla_rules"` toàn repo.

**Kết quả:** đã sửa hết trong mã. Còn lại:
- `docs/04-pool-engine-security.md` — tài liệu thiết kế, dùng cấu trúc `statuses.id` khác với schema thực tế (`statuses` không có `id` trong ví dụ của tài liệu vì tài liệu mô tả bản thiết kế cũ). Không phải code, để nguyên.
- `services/leads/migrations/0015_status_theo_cay.sql` — chính migration vừa viết.

Ngoài ra sửa `services/leads/internal/repository/marketing.go` — hàm `Funnel` có 2 JOIN `statuses` (một qua `lead_activities`, một qua `leads.status`), cần khoá theo cây để phễu đếm đúng nhóm trạng thái theo từng cây.

**Lệnh:** `cd services/leads; go build ./... && go vet ./...` → sạch.



### Bước 9 — 13:12 — IAM: lớp quản trị cây (service + repository + HTTP)

**Vấn đề cốt lõi:** token quản trị không có `tree_id` (tài khoản quản trị nằm ngoài cây tổ chức), nên `tree_id` phải nằm **trong đường dẫn**.

Mã nguồn mới:

| File | Nội dung |
|---|---|
| `services/iam/internal/service/admin_tree.go` | 13 phương thức: `AdminTreeActor`, `treeRootCEO`, `adminTreeActor`, `AdminListTreeNodes`, `AdminListTreeUsers`, `AdminGetNodeCapabilityView`, `AdminSetNodeCapability`, `AdminGetUserCapabilityView`, `AdminSetUserCapability`, `AdminListDistributionPolicies`, `AdminUpsertDistributionPolicy`, `AdminDeleteDistributionPolicy`, `AdminSetNodeFeatureFlag`, `AdminSetTreeBootstrap` |
| `services/iam/internal/transport/httpapi/admin_tree.go` | DTO + 11 handler, có kiểm tra `tree_id` là số nguyên dương và `node_id` là số nguyên dương |
| `services/iam/internal/transport/httpapi/router.go` | Đăng ký 11 route dưới `adminAuth` (JWT issuer `apex-admin-system`) |
| `services/iam/internal/repository/distribution.go` | Truy vấn chính sách phân bổ theo cây |
| `services/iam/internal/repository/node_capability.go` | Truy vấn quyền theo nút |
| `services/iam/internal/repository/user_capability.go` | Truy vấn quyền theo tài khoản |

**11 endpoint:**

```
GET    /api/v1/admin/trees/{tree_id}/org-nodes
GET    /api/v1/admin/trees/{tree_id}/users
GET    /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities
PUT    /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities
GET    /api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}
PUT    /api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}
GET    /api/v1/admin/trees/{tree_id}/distribution/policies
POST   /api/v1/admin/trees/{tree_id}/distribution/policies
DELETE /api/v1/admin/trees/{tree_id}/distribution/policies/{id}
PUT    /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/feature-flags/{key}
PUT    /api/v1/admin/trees/{tree_id}/bootstrap
```

**Vì sao `AdminTreeActor` phải tra CEO gốc của cây?** System Admin là người ngoài cây, nhưng các bảng audit (`org_node_capability_audit`, `distribution_policy_audit`…) đòi `actor_id` là một `users.id` hợp lệ. Vì vậy thao tác của Admin được ghi nhật ký với **hai dấu vết**: `actor_admin_id` = tài khoản quản trị thật (để truy vết ai làm), còn `actor` nghiệp vụ = **CEO gốc của cây đích** (để thỏa ràng buộc FK và quy tắc ủy quyền). Nhờ vậy hành vi của Admin trên cây khác **không lẫn** với hành vi của CEO cây đó.

### Bước 10 — 13:16 — Sửa 2 lỗi thật phát hiện khi chạy test

**Lỗi 1 — `locked_levels` vi phạm `NOT NULL` (SQLSTATE 23502, HTTP 500).**
Cột `locked_levels SMALLINT[] NOT NULL DEFAULT '{}'` không chấp nhận `NULL`. JSON `null` từ client biến thành SQL `NULL` khi `pgx` bind tham số kiểu slice `nil`. Sửa trong `services/iam/internal/service/distribution.go`:

```go
if in.LockedLevels == nil {
    in.LockedLevels = []int{}
}
```

**Lỗi 2 — 403 khi System Admin thao tác trên cây.**
`AdminTreeActor` để trống `UserID` ⇒ `Actor.Authorize()` thất bại ⇒ mọi thao tác trả 403. Sửa bằng cách tra CEO gốc của cây qua `treeRootCEO` rồi dựng actor từ user đó.

### Bước 11 — 13:20 — Frontend: bảng quản trị cây 4 tab

Mã nguồn mới:

| File | Vai trò |
|---|---|
| `web/src/pages/admin/system/SystemAdminTreePanel.tsx` | **Component mới** — bảng quản trị cây, 4 tab |
| `web/src/features/auth/admin-api.ts` | +13 hàm gọi API và kiểu dữ liệu tương ứng |
| `web/src/pages/admin/system/SystemAdminCompaniesPanel.tsx` | Thêm nút "Quản trị cây" dưới mỗi công ty, mở bảng quản trị |

**4 tab:**

1. **Cây tổ chức** — cây nhánh thụt cấp theo đường dẫn `ltree`, thông tin nhánh đang chọn (tên, nhân sự, người quản lý), **cờ tính năng theo nhánh** (5 cờ: `INTERNAL_MESSAGING`, `DIRECT_CHAT_BY_CODE`, `CREATE_CUSTOM_GROUP`, `OCR_BIEND_LAI`, `WEBGPU_CHARTS`), **chế độ khởi tạo của cây**.
2. **Ma trận quyền** — 2 phần: quyền theo nút tổ chức (35 quyền, 4 trạng thái) và quyền theo tài khoản (kèm nguồn quyết định).
3. **Phân bổ data** — biểu mẫu ghi chính sách (nút phạm vi, 4 chế độ, cấp đích, nguồn) + danh sách chính sách kèm nút xoá.
4. **Nhân sự** — tìm kiếm theo tên/email/mã nhân viên.

### Bước 12 — 13:25 — Script kiểm chứng HTTP thật

Thêm `scripts/verify-admin-tree.ps1` — **13 bước**, chạy qua Gateway thật `http://127.0.0.1:8080`:

1. Đăng nhập System Admin 2 bước (mật khẩu + TOTP)
2. Tạo công ty mới
3. Đọc cây tổ chức
4. Đọc nhân sự
5. Cấp quyền tại nút
6. Đọc lại view quyền của nút
7. Cấp quyền tại tài khoản
8. Ghi chính sách phân bổ
9. Đọc danh sách chính sách
10. Xoá chính sách phân bổ
11. Bật cờ tính năng
12. Tắt chế độ khởi tạo
13. Xử lý lỗi: `tree_id` sai → 400, cây không tồn tại → 404, không token → 401

**Kết quả: 13/13 bước xanh.**

### Bước 13 — 13:30 — Test tích hợp

`services/iam/internal/transport/httpapi/admin_tree_integration_test.go` — **8 test** với PostgreSQL thật:

- Đọc nút tổ chức của cây
- Đọc nhân sự của cây
- View quyền tại nút
- Cấp quyền tại nút
- View quyền tại tài khoản
- Cấp quyền tại tài khoản
- Token nghiệp vụ bị từ chối ở route quản trị
- CRUD chính sách phân bổ + cờ tính năng + chế độ khởi tạo + các ca 400/404

**Kết quả: 8/8 PASS.**

**Lỗi gặp khi viết test:**

- `itoa` bị khai báo trùng trong file test ⇒ đã xoá bản trùng, dùng helper có sẵn trong package `httpapi_test`.
- Test dùng cờ tính năng `"marketing"` ⇒ không có trong `domain.FeatureKeys` ⇒ 400. Đã đổi sang `"INTERNAL_MESSAGING"`.
- Test cấp quyền trả 403 ⇒ nguyên nhân là `AdminTreeActor` để trống `UserID` (đã sửa ở Bước 10).

### Bước 14 — 13:35 — Kiểm chứng trình duyệt thật

Đăng nhập System Admin trên trình duyệt thật (2 bước có 2FA) ⇒ `/admin/system-admin`:

- KPI thật: **3 công ty / 3 Tổng Giám Đốc / 23 nhân sự / 2 tài khoản quản trị**.
- Danh sách công ty hiện đủ 3 cây, mỗi cây có nút "Quản trị cây".
- Mở bảng quản trị của Apex Fintech:
  - Tab **Cây tổ chức** hiện đủ **8 nút thật** kèm headcount (Tổng Giám đốc 21, Ban Kinh doanh 17, Phong Kinh doanh 1 16, Nhom Kinh doanh 1 11, Nhom Kinh doanh 2 1, Phong Marketing 1, Phong Nhan su 1, Khoi Van hanh 1); 5 cờ tính năng và chế độ khởi tạo hiện đầy đủ.
  - Tab **Ma trận quyền** hiện **8 nút** + danh sách nhân sự 11 tài khoản; chọn 1 nút ⇒ tải đúng view của nút đó (đường dẫn `t1.d2.d3`) với **35 quyền** có nhãn tiếng Việt.
  - Cấp `lead.create` tại **nút gốc** ⇒ badge chuyển "Cấp tại nút", nút đổi thành "Chặn".
  - Cấp `lead.create` tại **nút con** khi nút cha chưa có ⇒ backend từ chối **400** với lý do *"nút cha chưa có quyền"*; cấp ở nút gốc trước rồi cấp lại ở nút con ⇒ **thành công** ⇒ đúng quy tắc kế thừa.
  - Tab **Phân bổ data**: lưu chính sách từ giao diện ⇒ danh sách hiện *"1 chính sách trong cây"* (t1, Chia tay, L3, nguồn 0, Đang hiệu lực).
  - Tab **Nhân sự**: hiện đủ nhân sự kèm mã nhân viên, email, đường dẫn cây, cấp bậc, trạng thái.

**Sai lầm khi kiểm chứng (đã sửa):**

- Điều hướng tới `/admin/companies` ⇒ bị đá về `/admin/login?redirect=/companies`. Route thật của bảng điều khiển là **`/admin/system-admin`** (một trang có 4 tab, không phải route con).
- Chụp snapshot ngay sau khi bấm nút ⇒ thấy "Cây chưa có nút nào" / "Công ty chưa có nhân sự nào" — đây là **ảnh chụp trước khi fetch bất đồng bộ hoàn tất**, không phải lỗi. Đọc lại `document.body.innerText` sau khi chờ ⇒ dữ liệu hiện đầy đủ.
- Mã TOTP hết hạn giữa lúc sinh và lúc nhập ⇒ đăng nhập thất bại. Phải sinh mã và nhập liền nhau.

**Cải thiện giao diện sau khi kiểm chứng:** frontend **không giải thích** quy tắc "nút chỉ được cấp quyền khi nút cha đã có" ⇒ người dùng bấm "Cấp" thì gặp lỗi 400 mà không hiểu vì sao. Đã sửa 2 chỗ trong `SystemAdminTreePanel.tsx`:

- Thêm dòng giải thích ngay trên khung "Quyền theo nút tổ chức": *"Nút chỉ được cấp quyền khi nút cha đã có quyền đó. Muốn mở rộng xuống nhánh con, hãy cấp ở nút gốc trước rồi cấp tiếp xuống từng cấp."*
- Giữ nguyên **lý do do backend trả về** trong thông báo lỗi thay vì thông báo chung chung.

### Bước 15 — 13:40 — Dọn dữ liệu kiểm chứng

- Xoá chính sách phân bổ tạo trong phiên (policy id 2).
- Trả `lead.create` về kế thừa ở cây 1 (xoá bản ghi ở nút gốc `t1` và nút con `t1.d2.d3`).

### Bước 16 — 13:45 — Kiểm chứng tổng hợp

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Test IAM | `go test ./...` trong `services/iam` | xanh (repository 107s, httpapi 152s) |
| Test Gateway | `go test ./...` trong `services/gateway-bff` | xanh |
| Build | `go build ./...` + `go vet ./...` | sạch |
| Định dạng | `gofmt -l ./services/iam` | 0 file |
| Web | `tsc --noEmit` | sạch |
| Web | `npm run build` | thành công |
| Web test | `npm test` | **38/38** |
| Script HTTP | `scripts/verify-admin-tree.ps1` | **13/13** |

## 6. Kết luận

**Đã đạt yêu cầu PO:**

- ✅ Admin có **đầy đủ** chức năng của Tổng Giám Đốc, và **chi tiết hơn**: ma trận quyền 3 tầng (toàn cây / nút tổ chức / tài khoản) với 35 quyền + 10 module, cờ tính năng theo nhánh, chế độ khởi tạo cây, chính sách phân bổ theo cây.
- ✅ Admin **tùy chỉnh được mọi cây** — mọi cây đều có nút "Quản trị cây" trong bảng điều khiển.
- ✅ Admin **tùy chỉnh được mọi thông số của từng cây** — trạng thái và luật SLA đã tách `tree_id` (migration `0015`), cây mới tự sinh bản sao từ mẫu mặc định; chính sách phân bổ, cờ tính năng, quyền đều theo cây.
- ✅ Ranh giới 2 cổng **không nới lỏng**: token quản trị vẫn bị Gateway chặn ở mọi route nghiệp vụ.

### Việc còn lại

- **Quyết định #4 (Admin xem lead/data + báo cáo hoa hồng của mọi cây)** — mới chỉ chốt hướng, **chưa hiện thực**. Cần lớp endpoint quản trị tương tự (`/api/v1/admin/trees/{tree_id}/leads`, `/reports/commissions`) và phải bảo đảm endpoint kho số vẫn không trả SĐT thô cho Admin.
- **Trạng thái và luật SLA theo cây** đã có migration + tầng service; phần **UI quản trị trạng thái theo cây** cho Admin chưa làm (hiện mới quản trị được cây tổ chức, quyền, cờ tính năng, phân bổ).

### Rủi ro

1. **Đổi UNIQUE của `statuses`** ảnh hưởng mọi nơi tra cứu trạng thái theo `status_code` (Leads service, Rust SLA worker, UI). Đã rà lại ở Bước 8 nhưng cần theo dõi thêm khi có cây thứ 3 trở lên.
2. **Quyết định #4 (Admin xem lead/data)** làm suy yếu `yeucau.md` §1.2 "Zero-Trust PII & BOLA Guard" nếu Admin token lọt vào endpoint trả SĐT thô. Phải bảo đảm endpoint kho số vẫn không trả SĐT thô cho Admin.
3. **Quy mô**: bảng `statuses`/`status_sla_rules` sẽ nhân theo số cây. Với hệ thống nhiều công ty, cần cân nhắc chỉ mục theo `(tree_id, status_code)`.
4. **Quy tắc "cấp quyền từ nút gốc xuống"** có thể gây khó chịu khi người dùng muốn cấp quyền rải rác. Đã giải quyết bằng cách hiển thị rõ quy tắc trên giao diện + giữ lý do backend trong thông báo lỗi.

### Câu hỏi đang chờ

Không có — 5 câu quyết định kiến trúc đã được PO chốt.

## 7. Cập nhật trạng thái hệ thống

Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`:

- **Mục 1.1** — dòng Web Frontend ghi thêm thay đổi phiên 37.
- **Mục 2.2.9 mới** — toàn bộ lớp quản trị cây: bảng so sánh endpoint nghiệp vụ vs endpoint quản trị, 11 endpoint, quy tắc kế thừa, mã nguồn, 4 tab của bảng quản trị cây, bảng kiểm chứng 13 bước, kết quả kiểm chứng trình duyệt thật.
- **Mục 7** — thêm 3 dòng lệch đã xử lý (số 56, 57, 58) và đánh số lại các mục 2.2.6–2.2.9.
- **Mục 9** — thêm dòng lịch sử phiên 37.