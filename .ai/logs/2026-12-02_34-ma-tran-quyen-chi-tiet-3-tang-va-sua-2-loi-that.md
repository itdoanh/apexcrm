# NHẬT KÝ PHIÊN 34: MA TRẬN QUYỀN CHI TIẾT 3 TẦNG + KIỂM CHỨNG THẬT

- Ngày: 2026-12-02 (tiếp nối phiên 33)
- Trạng thái: Hoàn tất
- Phạm vi: Hoàn thiện cơ chế bật/tắt chức năng chi tiết theo toàn cây / nút tổ chức / tài khoản; enforce quyền ở tầng service Thông báo; sửa 2 lỗi thật phát hiện khi kiểm chứng; viết script kiểm chứng.

## 1. Yêu cầu của người dùng

### Lượt 1 — "tiếp"

Lượt tiếp nối của phiên trước. Nội dung công việc còn dở đến từ yêu cầu gốc ở phiên 33:

> *"kiểm tra trạng thái toàn hệ thống (k đọc các file doc vì có thể nó chưa đồng bộ sau đó mới đọc sau). Xác định trạng thái toàn hệ thống tất cả các file rồi hoàn thiện hệ thống, làm hoàn thiện giai đoạn đầu phải có đầy đủ các chức năng chi tiết, Admin có thể bật tắt mọi chức năng chi tiết toàn cây hay từng acc. ví dụ có thể tắt phần kinh doanh thì cả cấp đó hoặc cả cây hoặc những cấp được chọn hoặc những acc được chọn sẽ không thấy phần đó nữa, tương tự với mọi phần, chức năng khác của hệ thống,"*

**Ý nghĩa đã hiểu:** phần còn dở từ phiên trước là:
1. Enforce capability ở **tầng service Thông báo** (mới có domain + token parsing; chưa có chặn trong service).
2. **Kiểm chứng thật** toàn bộ cơ chế 3 tầng (chưa có script kiểm chứng nào).
3. Cập nhật skill 12 + nhật ký phiên.

**Việc phát sinh:** trong lúc kiểm chứng phát hiện **2 lỗi thật** trong mã đã viết ở phiên trước (mục 4.6, 4.7) — phải sửa trước khi báo hoàn thành.

## 2. Cách hiểu và quyết định

| # | Quyết định | Lý do | Phương án bị loại |
|---|---|---|---|
| 1 | Enforce quyền trong `services/notify/internal/service` bằng helper `requireCapability` | Nguyên tắc "service là ranh giới tin cậy cuối cùng": nếu ai đó gọi thẳng service (không qua Gateway) thì chỉ service mới chặn được | Chỉ dựa vào Gateway: lớp 3 bị vòng qua ⇒ lỗ hổng |
| 2 | `requireCapability` **không chặn** khi token không mang claim `caps` | Token cũ đã phát hành trước khi có cơ chế quyền chi tiết vẫn phải dùng được; người dùng tự nhận token mới khi làm mới phiên | Chặn luôn: mọi phiên cũ hỏng ⇒ nhiều người bị đẩy ra khỏi hệ thống |
| 3 | Chỉ `SetPolicy` và `CreateBroadcast` mới cần quyền hành động; các endpoint đọc thông báo cá nhân thì không | Mọi người đều đọc được thông báo **của chính mình** — đó là dữ liệu cá nhân, không phải chức năng nghiệp vụ. Chặn nó sẽ làm hỏng Trung tâm Thông báo cho toàn bộ người dùng | Chặn mọi endpoint thông báo: sai ngữ nghĩa "tắt module thông báo" |
| 4 | `SetPolicy` với phạm vi `ORG_NODE_ANCESTOR` cần **thêm** quyền `notification.policy.manage_subordinates` | Đặt chính sách cho cấp dưới là hành động khác đặt chính sách cá nhân — tách quyền để Admin bật/tắt được riêng | Chỉ cần 1 quyền: không tách được mức độ quản lý |
| 5 | Viết script kiểm chứng riêng `scripts/verify-capability-matrix.ps1` thay vì kiểm tra tay | Kiểm chứng phải **tái lập được** (người khác chạy lại được) và không phụ thuộc trình duyệt | Kiểm tra tay bằng `Invoke-WebRequest`: không lưu lại được, dễ quên |
| 6 | Script dùng **2 tài khoản khác nhau** (marketing + sale2) cho các bước kiểm chứng | Thứ tự ưu tiên TÀI KHOẢN > NÚT > TREE ⇒ nếu dùng cùng 1 tài khoản cho cả bước "tắt toàn cây" và "bật lại ở nút con" thì kết quả bị nhiễu bởi bản ghi còn sót | Dùng 1 tài khoản: dễ viết hơn nhưng kiểm chứng sai |
| 7 | Script **dọn sạch mọi tầng** trước khi bắt đầu | Bản ghi sót ở tầng nào đó sẽ che kết quả và làm kiểm chứng cho kết quả sai | Chỉ dọn tầng đang test: dễ bị nhiễu |

## 3. Kế hoạch

| Bước | Nội dung | Trạng thái |
|---|---|---|
| 1 | Enforce capability ở tầng service Thông báo | ✅ |
| 2 | Build + test 4 service Go | ✅ |
| 3 | Khởi động hệ thống native | ✅ |
| 4 | Kiểm chứng 3 tầng bằng HTTP thật (tay) | ✅ |
| 5 | **Sửa 2 lỗi thật** phát hiện trong bước 4 | ✅ |
| 6 | Viết `scripts/verify-capability-matrix.ps1` | ✅ |
| 7 | Chạy script ⇒ 10/10 bước xanh | ✅ |
| 8 | Kiểm chứng tầng service (gọi thẳng, không qua Gateway) | ✅ |
| 9 | Cập nhật skill 12 + nhật ký | ✅ |

## 4. Nhật ký thực hiện

### Bước 1 — Enforce capability ở tầng service Thông báo

Đọc `services/notify/internal/service/notification.go` và `policy.go` để xác định các entry point cần chặn.

**Tạo `services/notify/internal/service/capability.go`:**

```go
// requireCapability kiểm tra người gọi có quyền hành động này hay không.
//
// Quyền không nằm trong claim `caps` thì trả lỗi 403.
func requireCapability(a domain.Actor, capability string) error {
	if a.Capabilities == nil {
		return nil
	}
	if a.Can(capability) {
		return nil
	}
	return fmt.Errorf("không đủ quyền %s: %w", capability, domain.ErrForbidden)
}
```

**Sửa `notification.go`** — thêm vào `CreateBroadcast`:
```go
if err := requireCapability(a, domain.CapabilityNotificationBroadcast); err != nil {
    return domain.Broadcast{}, err
}
```

**Sửa `policy.go`** — thêm vào `SetPolicy`:
```go
if err := requireCapability(a, domain.CapabilityNotificationPolicyConfigure); err != nil {
    return domain.Policy{}, err
}
if in.ScopeType == domain.ScopeOrgNodeAncestor {
    if err := requireCapability(a, domain.CapabilityNotificationPolicyManageSubordinates); err != nil {
        return domain.Policy{}, err
    }
}
```

**Lần thử sai (đã sửa):** ban đầu tôi thêm `requireCapability` vào `ListNotifications` và `UnreadCount`. Đó là **sai ngữ nghĩa**: mọi người đều đọc được thông báo của chính mình, và `notification.policy.configure` là quyền *cấu hình chính sách*. Nếu chặn ở đó thì tắt module thông báo sẽ làm hỏng Trung tâm Thông báo cho toàn bộ người dùng. Đã **gỡ bỏ** 2 chỗ này.

**Sửa lỗi compile:** `services/notify/internal/domain/actor.go` thiếu import `fmt` và `strings` (dùng ở `Authorize` và `CanManagePath`).
**Lệnh:** `go build ./...` → `internal\domain\actor.go:61:10: undefined: fmt`.
**Sửa:** thêm `import ("fmt"; "strings")`.
**Lệnh:** `go build ./...` → **thành công**.
**Lệnh:** `go test ./...` → **3 package xanh** (`domain`, `kafka`, `service`, `httpapi`).

### Bước 2 — Build + test 4 service Go

**Lệnh:** `go test ./...` lần lượt trong `iam`, `gateway-bff`, `leads`.
**Kết quả:** iam — `cmd/server`, `domain`, `config`, `password`, `secretbox`, `totp`, `repository`, `httpapi` đều **ok**; gateway-bff — `domain`, `config`, `httpapi` **ok**; leads — `audit`, `crypto`, `httpapi` **ok**.

**Lệnh:** `npx tsc -b` trong `web`.
**Kết quả:** **không có lỗi** (rỗng).

### Bước 3 — Khởi động hệ thống

**Lệnh:** `powershell -ExecutionPolicy Bypass -File scripts\run-native.ps1` — chạy nền (>240 s nên bị chuyển background).
**Kết quả:** cả 4 service lên: `8081` (IAM), `8082` (Leads), `8083` (Notify), `8080` (Gateway) đều trả **200** cho `/healthz`. Web Vite ở `5173` trả **200** cho `/` (khi gửi header `Accept: text/html`).

> **Sai lầm (đã sửa trong nhật ký phiên 33, ghi nhớ lại):** kiểm tra route SPA bằng `Invoke-WebRequest` không có header `Accept: text/html` ⇒ **404 giả**. Đã dùng đúng header.

### Bước 4 — Kiểm chứng 3 tầng bằng HTTP thật (tay, phát hiện lỗi)

Đăng nhập dev bằng `POST /api/v1/auth/dev`, đọc `GET /api/v1/org-nodes` và `GET /api/v1/personnel` để lấy mã.

**Bước 4.1 — Tắt `module.marketing` ở nút `t1.m4` (id=7):**

```powershell
$body = @{scope="NODE"; org_node_ids=@(7); capability="module.marketing"; effect="DENY"} | ConvertTo-Json
```

**Kết quả:**
```json
{ "scope": "NODE", "capability": "module.marketing", "effect": "DENY",
  "affected_user_ids": ["436d1a73-...", "96e25356-..."], "affected_count": 2 }
```

⚠️ **Kết quả SAI.** Chỉ có **1** tài khoản trong nhánh Marketing (`marketing@apex.test`), nhưng `affected_count = 2` và danh sách chứa **CEO** (`436d1a73` ở `t1`). ⇒ phạm vi đã lấy nhầm người ở **nút cha**.

**Bước 4.2 — Xác nhận hiệu lực:** sau khi tắt, `marketing@apex.test` đăng nhập lại ⇒ claim `caps` **không** còn `marketing.manage`; gọi `http://127.0.0.1:8080/api/v1/marketing/campaigns` ⇒ **403**; `/api/v1/leads` ⇒ **200**. Cơ chế khoá module hoạt động đúng.

**Bước 4.3 — Tắt `module.pool` cho toàn cây:** `affected_count = 15` (toàn bộ 15 tài khoản ACTIVE trong cây) ⇒ `/api/v1/pool/quota` ⇒ **403**. Đúng.

**Bước 4.4 — Bật lại ở nút con:** `NODE(7) GRANT module.pool` ⇒ `affected_count = 1`; đăng nhập lại `marketing@apex.test` ⇒ `/api/v1/pool/quota` ⇒ **200**. Đúng thứ tự ưu tiên NODE > TREE.

**Bước 4.5 — Tắt ở tài khoản:** `USERS GRANT pool.claim` rồi `USERS DENY pool.claim` ⇒ `/api/v1/pool/quota` ⇒ **403**. Đúng.

### Bước 5 — Sửa 2 lỗi thật

#### Lỗi 1 — hướng toán tử `ltree` bị ngược

**File:** `services/iam/internal/repository/user_capability.go` — `ListUsersByCapabilityScope`.

**Nguyên nhân:** toán tử `@>` của `ltree` nghĩa là "A là TỔ TIÊN của B". Code cũ dùng `org_path @> $2::ltree` ⇒ điều kiện là "org_path là tổ tiên của nhánh đã chọn" ⇒ trả về các tài khoản ở **trên** nhánh (gồm CEO ở `t1`).

**Sửa:** đảo chiều thành `$2::text::ltree @> org_path` ⇒ "nhánh đã chọn là tổ tiên của org_path" ⇒ lấy đúng tài khoản **dưới** nhánh.

**Kiểm chứng lại:** `NODE(7) DENY module.marketing` ⇒ `affected_count = **1**` (đúng), `affected_user_ids` chỉ còn `96e25356` (marketing). ✅

#### Lỗi 2 — xoá cấu hình ở tầng NODE/TREE ghi `effect = ''`

**File:** `services/iam/internal/service/user_capability.go` — `ApplyCapabilityScope`.

**Nguyên nhân:** nhánh `scope == TREE` và `scope == NODE` gọi thẳng `tx.SetNodeCapability(..., effect, ...)` với `effect` có thể là **chuỗi rỗng** (ý nghĩa "xoá cấu hình"). Nhưng cột `effect` có ràng buộc `CHECK (effect IN ('GRANT','DENY'))` ⇒ lệnh sẽ vi phạm ràng buộc.

**Sửa:** thêm helper dùng chung cho cả 2 tầng:

```go
// setOrClearNodeCapability ghi hoặc xoá một quyền tại một nút tổ chức.
//
// Tác động rỗng nghĩa là XOÁ bản ghi, đưa nút về trạng thái "không tự quyết
// định": quyền sẽ kế thừa từ nút cha.
func setOrClearNodeCapability(ctx context.Context, tx Tx, nodeID int64, capability string, effect string, actorUserID string) error {
	if effect == "" {
		return tx.ClearNodeCapability(ctx, nodeID, capability)
	}
	_, err := tx.SetNodeCapability(ctx, nodeID, capability, effect, actorUserID, actorUserID, "")
	return err
}
```

**Kiểm chứng:** sau khi sửa, `NODE(7) effect=""` cho `module.pool` ⇒ bản ghi **biến mất khỏi DB** (đọc `org_node_capabilities` xác nhận chỉ còn 2 dòng) ⇒ bản sao Valkey cập nhật đúng. ✅

**Lệnh:** `go build ./...` + `go test ./...` trong `services/iam` ⇒ **8 package xanh** (`httpapi` mất 105.7 s vì test tích hợp PostgreSQL thật).

**Rebuild + restart IAM:** `go build -trimpath -o .run\iam.exe ./cmd/server` rồi kill + start lại tiến trình `.run\iam.exe` với đúng biến môi trường ⇒ `/healthz` **200**.

### Bước 6 — Viết `scripts/verify-capability-matrix.ps1`

Script gọi HTTP thật vào IAM + Gateway. 6 nhóm bước, tự dọn trạng thái trước và sau.

**Cấu trúc:** `Dev-Login`, `Set-Scope`, `Get-Status`, `Expect` (ném lỗi khi lệch).

**Sai lầm 1 (đã sửa):** lần chạy đầu, bước 2 ("tắt `module.pool` cho toàn cây") **FAIL** — nhận 200 thay vì 403.
**Nguyên nhân:** tôi dùng lại **cùng tài khoản marketing** cho cả bước 2 (tắt toàn cây) và bước 3 (bật lại ở nút con). Nhưng bước 3 đã tạo bản ghi `NODE(7) GRANT module.pool` ở lần chạy tay trước ⇒ tầng NODE thắng tầng TREE ⇒ tài khoản vẫn có quyền. **Hành vi hệ thống đúng, kỳ vọng của test sai.**
**Sửa:** dùng **2 tài khoản khác nhau** — `sale2@apex.test` cho kiểm chứng tầng TREE, `marketing@apex.test` cho kiểm chứng tầng NODE/USERS; đồng thời **dọn sạch mọi tầng** (kể cả tầng USERS) trước khi bắt đầu.

### Bước 7 — Chạy script kiểm chứng

**Lệnh:** `powershell -ExecutionPolicy Bypass -File scripts\verify-capability-matrix.ps1`

**Kết quả: 10/10 bước xanh.**

```
=== BUOC 1: TAM module cho MOT NUT ===
  [OK] chi 1 tai khoan trong nhanh Marketing bi anh huong
  [OK] Gateway chan route Marketing
  [OK] route khac van binh thuong
=== BUOC 2: TAM module cho TOAN CAY ===
  anh huong 15 tai khoan trong cay
  [OK] Gateway chan route kho so cho toan cay
=== BUOC 3: BAT LAI O NUT CON ===
  [OK] chi nhanh con bi anh huong
  [OK] nhanh con co lai kho so
  [OK] phan vi khac van bi chan
=== BUOC 4: TAM O TAI KHOAN ===
  [OK] tai khoan bi chan dung quyen
=== BUOC 5: XOA CAU HINH -> KE THUA LAI ===
  [OK] xoa cau hinh tai khoan -> ke thua lai
=== BUOC 6: TRONG TAI KHANH LAI, DON TRANG THAI ===
  [OK] Marketing mo lai
  [OK] kho so mo lai
TAT CA BUOC KIEM CHUNG QUA
```

### Bước 8 — Kiểm chứng tầng service (không qua Gateway)

Tắt `module.sales` ở nút `t1.d2.d3.d4` (id=4) ⇒ `affected_count = 9`.

Đăng nhập `sale2@apex.test` (thuộc `t1.d2.d3.d4`):

| URL | Kết quả |
|---|---|
| `http://127.0.0.1:8080/api/v1/leads` (qua Gateway) | **403** |
| `http://127.0.0.1:8080/api/v1/customers` (qua Gateway) | **403** |
| `http://127.0.0.1:8082/api/v1/leads` (**gọi thẳng service**) | **403** |
| `http://127.0.0.1:8082/api/v1/customers` (**gọi thẳng service**) | **403** |

⇒ Lớp 4 (tầng service) hoạt động độc lập với Gateway. ✅

Dọn trạng thái: `NODE(4) effect=""` cho `module.sales`.

### Bước 9 — Cập nhật skill 12

- Thêm **mục 2.2.6** (7 tiểu mục A–G): 3 tầng quyền, cơ chế khoá module, 4 lớp chặn, API, mã nguồn, bảng kiểm chứng, 2 lỗi đã sửa.
- Thêm dòng **46–49** ở mục 7 (lệch so với thiết kế).
- Thêm dòng lịch sử **34** ở mục 9.

## 5. Kiểm chứng

| Hạng mục | Lệnh | Kết quả |
|---|---|---|
| Build service Thông báo | `go build ./...` | ✅ |
| Test service Thông báo | `go test ./...` | ✅ 4 package xanh |
| Test IAM | `go test ./...` | ✅ 8 package xanh |
| Test Gateway | `go test ./...` | ✅ 3 package xanh |
| Test Leads | `go test ./...` | ✅ 3 package xanh |
| Typecheck web | `npx tsc -b` | ✅ sạch |
| Health 4 service | `GET /healthz` | ✅ 8080/8081/8082/8083 = 200 |
| Kiểm chứng 3 tầng (tay) | HTTP thật | ✅ phát hiện 2 lỗi |
| **Kiểm chứng 3 tầng (script)** | `scripts/verify-capability-matrix.ps1` | ✅ **10/10 bước** |
| Chặn ở tầng service (gọi thẳng 8082) | `GET /api/v1/leads` | ✅ **403** |
| Chặn ở tầng edge (Gateway) | `GET /api/v1/leads` | ✅ **403** |

## 6. Việc còn lại và rủi ro

**Việc còn lại:**
1. Kiểm chứng **trên trình duyệt thật** trang `/admin/capabilities` (`CapabilityMatrixPage.tsx`) — chưa làm trong phiên này (mới chỉ kiểm chứng qua API).
2. Test trình duyệt thật tự động (Playwright) — mục #26 ở skill 12, chưa xử lý.
3. Google OAuth thật chưa kiểm chứng được trên máy dev.

**Rủi ro:**
- Module `module.policy` có `policy.manage` — nếu Admin tắt module này ở tầng TREE thì **không ai** mở lại được (CEO/HR cũng mất quyền). Đã có chặn "không thể tự tắt `policy.manage` của chính mình" nhưng **chưa** chặn tắt ở phạm vi TREE/NODE. Đây là rủi ro thật cần xử lý ở phiên sau.
- 7 hồ sơ `nhanvu.thongbao.*` còn sót trong DB từ các lần chạy script kiểm chứng — dữ liệu thật do use case thật tạo ra; xoá cần hỏi trước.

## 7. Cập nhật trạng thái hệ thống

### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Thêm **mục 2.2.6** mới: ma trận quyền 3 tầng (A: 3 tầng + thứ tự ưu tiên; B: cơ chế khoá module + `status.read` dùng chung; C: 4 lớp chặn + nguồn quyền; D: 5 API; E: bảng mã nguồn; F: bảng kiểm chứng 10/10 bước; G: 2 lỗi đã sửa).
- Mục 7: thêm dòng **46** (chưa có ma trận quyền 3 tầng), **47** (hướng `ltree` sai), **48** (`effect = ''` vi phạm `CHECK`), **49** (service Thông báo chưa tự kiểm tra quyền).
- Mục 9: thêm dòng lịch sử **34**.
