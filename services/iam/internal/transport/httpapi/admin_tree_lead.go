package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/service"
)

// Endpoint quản trị dữ liệu lead xuyên cây.
//
// Yêu cầu của PO (phiên 38): System Admin phải "xem được cả lead/data khách
// hàng và báo cáo hoa hồng" của mọi cây.
//
// Kiến trúc: IAM làm cầu nối, gọi service Lead qua mạng nội bộ. IAM không đọc
// bảng của Lead — ranh giới sở hữu dữ liệu được giữ nguyên.
//
// Ranh giới PII: SĐT luôn ở dạng đã che. Không có route nào cho Admin ghi dữ liệu
// khách hàng: tầng quản trị chỉ đọc.

// AdminListTreeLeads xử lý GET /api/v1/admin/trees/{tree_id}/leads.
//
// Trả về một trang lead của cây, kèm tổng số lead khớp bộ lọc và con trỏ trang
// sau.
func (h *Handler) AdminListTreeLeads(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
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
	sourceID, err := adminSourceID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	page, err := h.svc.AdminTreeLeads(r.Context(), treeID,
		r.URL.Query().Get("status"), sourceID, r.URL.Query().Get("cursor"), limit)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items := make([]adminLeadDTO, 0, len(page.Leads))
	for _, l := range page.Leads {
		items = append(items, toAdminLeadDTO(l))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tree_id":     treeID,
		"leads":       items,
		"total":       page.Total,
		"next_cursor": page.NextCursor,
	})
}

// adminLeadDTO là một dòng lead mà System Admin xem được.
//
// Không có trường SĐT thô: chỉ có `phone_masked`.
type adminLeadDTO struct {
	ID                  string `json:"id"`
	TreeID              int64  `json:"tree_id"`
	PhoneMasked         string `json:"phone_masked"`
	AliasName           string `json:"alias_name"`
	SourceCode          string `json:"source_code"`
	SourceID            *int64 `json:"source_id"`
	Status              string `json:"status"`
	OwnerUserID         string `json:"owner_user_id"`
	OwnerOrgPath        string `json:"owner_org_path"`
	IsInPool            bool   `json:"is_in_pool"`
	PoolOrgPath         string `json:"pool_org_path"`
	IsConvertedCustomer bool   `json:"is_converted_customer"`
	IsOrphanHold        bool   `json:"is_orphan_hold"`
	OrphanHoldUserID    string `json:"orphan_hold_user_id"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
}

// toAdminLeadDTO chuyển dòng lead thành DTO trả về cho client.
func toAdminLeadDTO(l service.LeadRow) adminLeadDTO {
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
		CreatedAt:           l.CreatedAt,
		UpdatedAt:           l.UpdatedAt,
	}
}

// adminSourceID đọc tham số `source_id` từ query string.
//
// Mã nguồn không bắt buộc: 0 nghĩa là tất cả nguồn.
func adminSourceID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("source_id"))
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0, invalidInput("source_id phải là số nguyên không âm")
	}
	return id, nil
}

// AdminListTreeCommissions xử lý
// GET /api/v1/admin/trees/{tree_id}/commissions.
func (h *Handler) AdminListTreeCommissions(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	entries, err := h.svc.AdminTreeCommissions(r.Context(), treeID,
		r.URL.Query().Get("user_id"), r.URL.Query().Get("stream"), r.URL.Query().Get("period"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]adminCommissionDTO, 0, len(entries))
	for _, e := range entries {
		out = append(out, adminCommissionDTO{
			ID:          e.ID,
			TreeID:      e.TreeID,
			UserID:      e.UserID,
			Stream:      e.Stream,
			Reference:   e.Reference,
			Description: e.Description,
			Amount:      e.Amount,
			Currency:    e.Currency,
			Formula:     e.Formula,
			Status:      e.Status,
			Period:      e.Period,
			OccurredAt:  e.OccurredAt,
			CreatedAt:   e.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "commissions": out})
}

// adminCommissionDTO là một dòng sổ cái hoa hồng mà System Admin xem được.
type adminCommissionDTO struct {
	ID          string `json:"id"`
	TreeID      int64  `json:"tree_id"`
	UserID      string `json:"user_id"`
	Stream      string `json:"stream"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
	Formula     string `json:"formula"`
	Status      string `json:"status"`
	Period      string `json:"period"`
	OccurredAt  string `json:"occurred_at"`
	CreatedAt   string `json:"created_at"`
}

// AdminTreeFunnel xử lý GET /api/v1/admin/trees/{tree_id}/funnel.
//
// `from` và `to` là mốc thời gian ISO-8601. Rỗng nghĩa là không lọc.
func (h *Handler) AdminTreeFunnel(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	sourceID, err := adminSourceID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminTreeFunnel(r.Context(), treeID, sourceID,
		r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tree_id":        view.TreeID,
		"total_leads":    view.TotalLeads,
		"reached_out":    view.ReachedOut,
		"learned":        view.Learned,
		"deposited":      view.Deposited,
		"converted":      view.Converted,
		"opened_account": view.OpenedAccount,
		"traded":         view.Traded,
		"total_spend":    view.TotalSpend,
		"total_revenue":  view.TotalRevenue,
	})
}
