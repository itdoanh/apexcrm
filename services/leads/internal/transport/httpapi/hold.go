package httpapi

import (
	"net/http"
	"strconv"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// leadHoldDTO là một mục hộp thư chờ chia trả cho client.
type leadHoldDTO struct {
	// LeadID là mã lead đang chờ chia.
	LeadID string `json:"lead_id"`
	// HolderOrgPath là nhánh tổ chức giữ hộp thư.
	HolderOrgPath string `json:"holder_org_path"`
	// SourceCode là nguồn của data.
	SourceCode string `json:"source_code"`
	// Status là trạng thái mục hộp thư.
	Status string `json:"status"`
	// LeadStatus là trạng thái chăm sóc hiện tại của lead.
	LeadStatus string `json:"lead_status"`
	// OriginalStatus là trạng thái của lead trước khi vào hộp thư.
	OriginalStatus string `json:"original_status"`
	// AliasName là tên gợi nhớ của lead.
	AliasName string `json:"alias_name"`
	// PhoneMasked là SĐT đã che. Hộp thư không bao giờ trả SĐT thô.
	PhoneMasked string `json:"phone_masked"`
	// CreatedAt là thời điểm data vào hộp thư.
	CreatedAt string `json:"created_at"`
}

// leadHoldPageDTO là một trang hộp thư.
type leadHoldPageDTO struct {
	Items      []leadHoldDTO `json:"items"`
	NextCursor string        `json:"next_cursor"`
	Total      int           `json:"total"`
}

// assignHoldRequest là body của POST /api/v1/holds/assign.
type assignHoldRequest struct {
	// LeadIDs là danh sách lead trong hộp thư cần chia.
	LeadIDs []string `json:"lead_ids"`
	// ToUserID là người nhận.
	ToUserID string `json:"to_user_id"`
	// ToOrgNodeID và ToOrgPath là vị trí của người nhận trong cây tổ chức.
	ToOrgNodeID int64  `json:"to_org_node_id"`
	ToOrgPath   string `json:"to_org_path"`
	// Reason là lý do chia, ghi vào lịch sử.
	Reason string `json:"reason"`
}

// assignHoldDTO là kết quả chia dữ liệu từ hộp thư.
type assignHoldDTO struct {
	Assigned int      `json:"assigned"`
	LeadIDs  []string `json:"lead_ids"`
	ToUserID string   `json:"to_user_id"`
}

// ListLeadHolds xử lý GET /api/v1/holds.
//
// Hộp thư chờ chia thủ công trong phạmvi cây của người gọi. Tham số
// `source_id` lọc theo một nguồn cụ thể.
func (h *Handler) ListLeadHolds(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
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
	if raw := r.URL.Query().Get("source_id"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeError(w, h.logger, r, invalidInput("source_id phải là số nguyên không âm"))
			return
		}
		sourceID = n
	}
	page, err := h.svc.ListLeadHolds(r.Context(), actor, sourceID, limit, r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items := make([]leadHoldDTO, 0, len(page.Items))
	for _, hold := range page.Items {
		items = append(items, leadHoldDTO{
			LeadID:         hold.LeadID,
			HolderOrgPath:  hold.HolderOrgPath,
			SourceCode:     hold.SourceCode,
			Status:         hold.Status,
			LeadStatus:     hold.LeadStatus,
			OriginalStatus: hold.OriginalStatus,
			AliasName:      hold.AliasName,
			PhoneMasked:    hold.PhoneMasked,
			CreatedAt:      hold.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
		})
	}
	writeJSON(w, http.StatusOK, leadHoldPageDTO{
		Items:      items,
		NextCursor: page.NextCursor,
		Total:      page.Total,
	})
}

// AssignLeadHolds xử lý POST /api/v1/holds/assign.
//
// Chọn một số data trong hộp thư và giao cho một người nhận.
func (h *Handler) AssignLeadHolds(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req assignHoldRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	result, err := h.svc.AssignLeadHolds(r.Context(), actor, service.AssignHoldInput{
		LeadIDs:     req.LeadIDs,
		ToUserID:    req.ToUserID,
		ToOrgNodeID: req.ToOrgNodeID,
		ToOrgPath:   req.ToOrgPath,
		Reason:      req.Reason,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, assignHoldDTO{
		Assigned: result.Assigned,
		LeadIDs:  result.LeadIDs,
		ToUserID: result.ToUserID,
	})
}
