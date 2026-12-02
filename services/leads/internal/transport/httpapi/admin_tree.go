package httpapi

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
)

// Endpoint nội bộ phục vụ System Admin.
//
// Yêu cầu của PO (phiên 38): System Admin phải "xem được cả lead/data khách
// hàng và báo cao hoa hồng" của mọi cây.
//
// Vì sao là endpoint nội bộ thay vì route nghiệp vụ:
//   - Token System Admin có issuer riêng (`apex-admin-system`) và **không** mang
//     `tree_id`, vì tài khoản quản trị nằm ngoài cây tổ chức (`yeucau.md` §2.1).
//   - Route nghiệp vụ của service Lead gắn `RequiredCapabilities` tra theo
//     `user_id` nghiệp vụ trên Valkey. Admin không có `user_id` nghiệp vụ, nên
//     không thể đi qua route nghiệp vụ mà vẫn giữ được ranh giới cổng.
//   - Vì vậy: IAM gọi thẳng vào service Lead qua mạng nội bộ, xác thực bằng
//     credential dùng chung. Endpoint này **không** được expose qua Gateway
//     hay Nginx.
//
// Ranh giới PII: SĐT luôn ở dạng đã che. Cột `phone_encrypted` không nằm trong
// bất kỳ truy vấn nào của tầng quản trị.

// internalTokenHeader là header mang credential nội bộ giữa IAM và service Lead.
const internalTokenHeader = "X-Internal-Token"

// requireInternalAuth xác thực credential nội bộ rồi mới cho phép gọi endpoint quản trị.
//
// So sánh bằng `subtle.ConstantTimeCompare` để không rò rỉ thông tin qua thời
// gian phản hồi.
func (h *Handler) requireInternalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		given := strings.TrimSpace(r.Header.Get(internalTokenHeader))
		if given == "" || h.internalToken == "" {
			writeError(w, h.logger, r, ErrSessionInvalid)
			return
		}
		if subtle.ConstantTimeCompare([]byte(given), []byte(h.internalToken)) != 1 {
			writeError(w, h.logger, r, ErrSessionInvalid)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// adminTreeID đọc tham số `{tree_id}` trong đường dẫn.
func adminTreeID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.PathValue("tree_id"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, invalidInput("mã cây tổ chức phải là số nguyên dương")
	}
	return id, nil
}

// adminLeadDTO là một dòng lead mà System Admin xem được.
//
// Không có trường SĐT thô: chỉ có `phone_masked`.
type adminLeadDTO struct {
	ID           string `json:"id"`
	TreeID       int64  `json:"tree_id"`
	PhoneMasked  string `json:"phone_masked"`
	AliasName    string `json:"alias_name"`
	SourceCode   string `json:"source_code"`
	SourceID     *int64 `json:"source_id"`
	Status       string `json:"status"`
	OwnerUserID  string `json:"owner_user_id"`
	OwnerOrgPath string `json:"owner_org_path"`
	// IsInPool cho biết lead đang nằm trong kho số hay không.
	IsInPool bool `json:"is_in_pool"`
	// PoolOrgPath là nhánh chứa kho đang giữ lead. Rỗng nếu lead không nằm kho.
	PoolOrgPath string `json:"pool_org_path"`
	// IsConvertedCustomer cho biết lead đã chuyển đổi thành khách hàng.
	IsConvertedCustomer bool `json:"is_converted_customer"`
	// IsOrphanHold cho biết lead đang ở trạng thái treo chờ bàn giao.
	IsOrphanHold bool `json:"is_orphan_hold"`
	// OrphanHoldUserID là nhân sự đã nghỉ việc đang giữ data treo.
	OrphanHoldUserID string `json:"orphan_hold_user_id"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// AdminListTreeLeads xử lý GET /internal/v1/admin/trees/{tree_id}/leads.
//
// Trả về một trang lead của cây, kèm con trỏ trang sau.
func (h *Handler) AdminListTreeLeads(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, h.logger, r, invalidInput("limit phải là số nguyên dương"))
			return
		}
		limit = n
	}
	sourceID := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("source_id")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeError(w, h.logger, r, invalidInput("source_id phải là số nguyên không âm"))
			return
		}
		sourceID = n
	}
	q := service.AdminTreeQuery{
		TreeID:   treeID,
		Status:   strings.TrimSpace(r.URL.Query().Get("status")),
		SourceID: sourceID,
		Limit:    limit,
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("cursor")); raw != "" {
		c, err := service.DecodeCursor(raw)
		if err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		q.After = &c
	}
	page, err := h.svc.AdminListTreeLeads(r.Context(), q)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items := make([]adminLeadDTO, 0, len(page.Items))
	for _, l := range page.Items {
		items = append(items, toAdminLeadDTO(l))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tree_id":     treeID,
		"leads":       items,
		"next_cursor": page.NextCursor,
	})
}

// toAdminLeadDTO chuyển lead thành DTO cho tầng quản trị.
func toAdminLeadDTO(l domain.Lead) adminLeadDTO {
	return adminLeadDTO{
		ID:                  l.ID,
		TreeID:              l.TreeID,
		PhoneMasked:         l.PhoneMasked,
		AliasName:           l.AliasName,
		SourceCode:          l.SourceCode,
		SourceID:            l.SourceID,
		Status:              l.Status,
		OwnerUserID:         l.OwnerUserID,
		OwnerOrgPath:        l.OwnerOrgPath,
		IsInPool:            l.IsInPool,
		PoolOrgPath:         l.PoolOrgPath,
		IsConvertedCustomer: l.IsConvertedCustomer,
		IsOrphanHold:        l.IsOrphanHold,
		OrphanHoldUserID:    l.OrphanHoldUserID,
		CreatedAt:           l.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:           l.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

// AdminCountTreeLeads xử lý GET /internal/v1/admin/trees/{tree_id}/leads/count.
func (h *Handler) AdminCountTreeLeads(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	sourceID := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("source_id")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeError(w, h.logger, r, invalidInput("source_id phải là số nguyên không âm"))
			return
		}
		sourceID = n
	}
	count, err := h.svc.AdminTreeLeadCount(r.Context(), treeID,
		strings.TrimSpace(r.URL.Query().Get("status")), sourceID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "count": count})
}

// AdminListTreeCommissions xử lý
// GET /internal/v1/admin/trees/{tree_id}/commissions.
func (h *Handler) AdminListTreeCommissions(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	entries, err := h.svc.AdminListTreeCommissions(r.Context(), treeID,
		r.URL.Query().Get("user_id"), r.URL.Query().Get("stream"), r.URL.Query().Get("period"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "commissions": entries})
}

// AdminTreeFunnel xử lý GET /internal/v1/admin/trees/{tree_id}/funnel.
func (h *Handler) AdminTreeFunnel(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	sourceID := int64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("source_id")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeError(w, h.logger, r, invalidInput("source_id phải là số nguyên không âm"))
			return
		}
		sourceID = n
	}
	from, err := parseAdminTime(r.URL.Query().Get("from"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	to, err := parseAdminTime(r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminTreeFunnel(r.Context(), treeID, sourceID, from, to)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// parseAdminTime đọc mốc thời gian ISO-8601 từ query string.
//
// Chuỗi rỗng nghĩa là không lọc theo mốc đó.
func parseAdminTime(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, invalidInput("mốc thời gian phải theo định dạng ISO-8601")
	}
	return &t, nil
}
