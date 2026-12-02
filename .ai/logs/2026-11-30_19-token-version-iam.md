# NHẬT KÝ PHIÊN 19: `TOKEN_VERSION` CHO IAM + GHI TOKEN_VERSION VÀO VALKEY

- Ngày: 2026-11-30
- Trạng thái: Đang thực hiện
- Phạm vi: `services/iam/` (migration, domain, repository, service, transport, config), `infra/compose/`, `.ai/skills/12-trang-thai-he-thong.md`
- Phiên trước: `.ai/logs/2026-11-30_18-gateway-bff-va-trang-thai-he-thong.md`

---

## 1. Yêu cầu của người dùng

### Lượt 1 — 17:43

> "tiếp"

**Ý nghĩa đã hiểu:** tiếp tục chuỗi công việc đang dở từ phiên 18. Phiên 18 đã đóng với danh sách "việc còn lại" ghi ở mục 6.1. Trong đó việc còn lại số 2 là **bổ sung `token_version` cho IAM** (migration + `TokenIssuer.Issue` + ghi Valkey khi chuyển `INACTIVE`) — đây là yêu cầu trực tiếp từ `yeucau.md` §5.4 và §5.6, và là mắt xích còn thiếu khiến cơ chế thu hồi phiên của Gateway (đã code ở phiên 18) không thể hoạt động end-to-end.

**Ưu tiên các việc còn lại:**

| STT | Việc | Phụ thuộc Docker | Chọn |
|---|---|---|---|
| 1 | Chạy Gateway thật trong compose + test E2E | **Có** | Bị chặn |
| 2 | Bổ sung `token_version` cho IAM | Không | **Chọn** |
| 3 | Test E2E WebSocket qua Nginx | **Có** | Bị chặn |
| 4 | Grafana dashboard cho Gateway | Không (nhưng cần số đo thật để biết đúng) | Kế tiếp |
| 5 | Endpoint `POST /api/v1/session/logout` | Không | Sau |
| 6 | Endpoint `POST /api/v1/session/refresh` | Không | Sau |
| 7 | 7 màn hình Web còn lại | Không | Sau |
| 8 | `/metrics` cho crate Rust | Không | Sau |

**Quyết định:** Docker daemon vẫn treo (xem mục 3), nên việc số 1 và 3 không làm được. Chọn việc số 2 vì nó là **mắt xích bị đứt** giữa hai phần đã có: Gateway đã đọc `token_version` từ Valkey và so sánh với claim trong token, nhưng IAM chưa phát claim đó và chưa ghi giá trị thu hồi. Không có bước này thì cơ chế thu hồi phiên chỉ là mã chết.

---

## 2. Cách hiểu và quyết định

### 2.1 Trạng thái hiện tại đã kiểm chứng (đọc code thật)

**Đã có (đọc và xác minh trong phiên này):**

| Thành phần | Vị trí | Trạng thái |
|---|---|---|
| Cột `token_version` trong DB | `services/iam/migrations/*.sql` | **KHÔNG có** — grep `token_version` trong toàn bộ `services/iam` không ra kết quả nào |
| Claim `token_version` trong JWT | `services/iam/internal/transport/httpapi/token.go` | **KHÔNG có** — `TokenClaims` không có trường này |
| Gateway đọc claim | `services/gateway-bff/internal/transport/httpapi/token.go:64` | **CÓ** — `TokenVersion int64 \`json:"token_version,omitempty"\`` |
| Gateway đọc Valkey | `services/gateway-bff/internal/platform/valkeycache/cache.go:89` | **CÓ** — `TokenVersion(ctx, userID) (version, found, err)` |
| Gateway so sánh | `services/gateway-bff/internal/transport/httpapi/proxy.go:220` | **CÓ** — `isRevoked` trả `caller.TokenVersion < current` |
| Hàm ghi vào Valkey | `services/gateway-bff/internal/platform/valkeycache/cache.go:71` | **CÓ** — `SetTokenVersion(ctx, userID, version)` |

**Nhận xét quan trọng:** Hàm `SetTokenVersion` đã tồn tại ở Gateway nhưng **không service nào gọi**. Chính tác giả đã ghi rõ trong chú thích: *"Hàm này được IAM gọi khi nhân sự được kích hoạt hoặc chuyển sang INACTIVE."* — đó là ý định thiết kế, chưa phải hiện thực.

**Vấn đề phát hiện khi đọc kỹ `isRevoked`:**

```go
func (h *Handler) isRevoked(ctx context.Context, caller Caller) (bool, error) {
	current, found, err := h.store.TokenVersion(ctx, caller.UserID)
	...
	if !found {
		// Chưa có bản ghi nghĩa là phiên chưa từng bị thu hồi.
		return false, nil
	}
	return caller.TokenVersion < current, nil
}
```

Gateway **đọc** Valkey nhưng **không ghi**. Vậy ai ghi? Theo thiết kế, IAM ghi. Nhưng nếu IAM ghi thì nó phải dùng **cùng một chỉ số database Valkey** với Gateway. Hiện tại:

- Gateway: `GATEWAY_VALKEY_DB=1`
- Notify: `NOTIFY_VALKEY_DB=0`

→ **IAM cần cấu hình Valkey riêng trỏ tới DB 1** (cùng DB với Gateway), và phải dùng **cùng tiền tố key** `gw:tv:`.

### 2.2 Quyết định: IAM tự quản lý `token_version` trong PostgreSQL, Valkey chỉ là bản sao cache

**Phương án A — chỉ dùng Valkey (không thêm cột DB):**
- Ưu: không phải migration, ít code.
- Nhược **nghiêm trọng**: Valkey là bộ nhớ không bền. Mất Valkey = mất toàn bộ thông tin thu hồi phiên. Đồng thời không thể truy vết "phiên này bị thu hồi lúc mấy giờ, do ai" — nằm ngoài phạm vi sở hữu dữ liệu của IAM.

**Phương án B — PostgreSQL là nguồn sự thật, Valkey là bản sao:**
- `users.token_version BIGINT NOT NULL DEFAULT 0` trong IAM DB.
- IAM tăng cột này **trong cùng transaction** với việc chuyển trạng thái hồ sơ (đúng nguyên tắc transactional outbox đang dùng: trạng thái nghiệp vụ và dữ liệu phái sinh phải cùng transaction).
- Sau khi commit, IAM ghi bản sao sang Valkey (best-effort, fail-open).
- Gateway đọc Valkey (nhanh, không cần gọi IAM mỗi request).

**Chọn phương án B.** Lý do:
1. `yeucau.md` §5.3.1 liệt kê `token_version` như một **cột trong bảng `users`** — đúng lược đồ mà thiết kế mong đợi. Phương án A lệch khỏi đặc tả.
2. Transactional outbox trong hệ thống này đã chọn nguyên tắc "ghi sự kiện trong cùng transaction với nghiệp vụ" — `token_version` là dữ liệu phái sinh có tính chất tương tự.
3. Valkey mất dữ liệu sẽ không làm mất khả năng thu hồi phiên vĩnh viễn.

**Hệ quả cần ghi nhận:** nếu IAM ghi Valkey thất bại (Valkey chết), Gateway vẫn cho token cũ đi qua cho tới khi token hết hạn 15 phút. Đây là đánh đánh đổi **fail-open** đã được chốt ở phiên 18 (mục 2.4 của nhật ký 18): rate limit và kiểm tra phiên là lớp phòng ngừa, không phải lớp bảo mật; chặn nhầm người dùng hợp lệ tệ hơn là không chặn.

### 2.3 Quyết định: khi nào tăng `token_version`

Cần chính xác, vì tăng quá sớm thì phiên bị đá vô lý, tăng quá muộn thì phiên không được thu hồi.

**Khi nào tăng (bắt buộc):**
- `Deactivate` (ACTIVE → INACTIVE): tăng. Đây là yêu cầu trực tiếp `yeucau.md` §5.4.

**Khi nào KHÔNG tăng:**
- `ActivateByHR`, `Reactivate` (→ ACTIVE): **không** tăng.

**Suy nghĩ kỹ thuật về trường hợp tái kích hoạt:** nhân viên nghỉ việc thì `token_version` tăng lên 1. Khi tái tuyển dụng, họ đăng nhập lại và nhận token mới. Nếu token mới mang `token_version = 1` (giá trị hiện tại trong DB) thì nó **hợp lệ** — vì Gateway so sánh `caller.TokenVersion < current` mà `current` cũng bằng 1. Nhưng nếu giữ nguyên `token_version = 1` mà token cũ (đã phát trước khi nghỉ việc, cũng mang version 1) vẫn còn trong Valkey, thì token cũ **không bị chặn** — vì `1 < 1` là sai.

→ Vì vậy khi tái kích hoạt, `token_version` **phải tăng thêm một lần nữa**. Đây là điểm dễ sót. Sẽ ghi rõ trong code và trong skill 12.

**Quyết định cụ thể:**

| Sự kiện | `token_version` | Lý do |
|---|---|---|
| Tạo hồ sơ mới (`InsertUser`) | 0 | Chưa có phiên nào |
| `ActivateByHR` (→ ACTIVE lần đầu) | **không đổi** (vẫn 0) | Chưa từng bị thu hồi; token đầu tiên phải hợp lệ |
| `Deactivate` (→ INACTIVE) | **+1** | Yêu cầu `yeucau.md` §5.4 |
| `Reactivate` (INACTIVE → ACTIVE) | **+1** | Đảm bảo token cũ (phát trước khi nghỉ việc) không sống lại |
| `TransferUser` | không đổi | Nhân sự vẫn đang hoạt động; không cần thu hồi phiên |

**Lý do không tăng khi activate lần đầu:** nếu tăng ở lần activate đầu tiên thì `token_version` của người dùng mới là 1, token phát ra cũng là 1, Gateway so `1 < 1` → không thu hồi. Vẫn chạy đúng. Nhưng để **quy ước thống nhất** ("mỗi lần thoát khỏi ACTIVE thì tăng 1"), tôi chọn quy tắc: **`token_version` chỉ tăng khi rời khỏi ACTIVE**. Nhờ vậy trạng thái ban đầu luôn là 0 và quy tắc dễ kiểm chứng.

### 2.4 Quyết định: Gateway so `<` hay `!=`

Gateway hiện dùng `caller.TokenVersion < current`. Với quy tắc "tăng 1 mỗi lần", `<` và `!=` là tương đương về hành vi (token cũ luôn có version nhỏ hơn). Nhưng `<` có một điểm yếu: nếu token mang version **lớn hơn** giá trị trong Valkey (trường hợp ghi Valkey bị lỗi hoặc dữ liệu bị lệch), token đó vẫn được chấp nhận.

**Quyết định:** giữ nguyên `<` ở Gateway (đã test, đã hoạt động), **không** sửa trong phiên này. Lý do: `<` là phép so sánh "an toàn theo hướng lỏng", cùng triết lý fail-open đã chốt. Sửa thành `!=` sẽ là thay đổi hành vi đã có test. Ghi vào skill 12 mục "lệch so với thiết kế" là đủ.

### 2.5 Quyết định: cổng ghi Valkey

Gateway và IAM là hai service khác nhau. Gateway **đọc** `gw:tv:<user_id>`, IAM **ghi** cùng key đó. Đây là một **hợp đồng dữ liệu giữa hai service** chưa có hợp đồng kiểu (contract) chính thức.

**Quyết định:** khai báo hợp đồng này **bằng chính tên key và tên hàm**, ghi rõ trong:
- `services/iam/internal/platform/valkeycache/cache.go` — chú thích nêu rõ phải khớp Gateway.
- `services/gateway-bff/internal/platform/valkeycache/cache.go` — chú thích nói rõ IAM ghi vào.
- `.ai/skills/12-trang-thai-he-thong.md` — mục hợp đồng liên service.

**Không** tạo package dùng chung giữa hai service: IAM và Gateway là hai service độc lập, mỗi service có `go.mod` riêng; dùng chung package sẽ tạo ràng buộc triển khai (phải deploy cùng lúc). Với hợp đồng key đơn giản, chấp nhận rủi ro lệch cấu hình và ghi vào skill 12.

### 2.6 Quyết định: IAM có bắt buộc phải có Valkey không

Nếu IAM bắt buộc cần Valkey để khởi động, thì hệ thống sẽ không chạy được khi Valkey chết — trong khi Gateway lại fail-open. Không nhất quán.

**Quyết định:**
- Valkey là **tùy chọn** cho IAM. Không có `IAM_VALKEY_ADDR` → IAM vẫn chạy, chỉ không ghi bản sao cache. Có `IAM_VALKEY_ADDR` → IAM ghi bản sao, lỗi ghi chỉ được ghi log cảnh báo, không làm hỏng nghiệp vụ.
- Lý do: nghiệp vụ chuyển trạng thái hồ sơ **không được** phụ thuộc vào hạ tầng cache. Transaction commit thành công là đủ; cache là tối ưu.

---

## 3. Nhật ký thực hiện

### Bước 1 — 17:45 — Kiểm tra lại trạng thái Docker

**Lệnh:** `docker info --format "{{.ServerVersion}}"`
**Kết quả:** lệnh không hoàn tất trong 30 giây, chuyển sang chạy nền. Docker daemon vẫn treo như ở phiên 18.

**Quyết định:** không chặn phiên này vào việc cần Docker. Chuyển sang việc số 2 trong danh sách còn lại.

---
