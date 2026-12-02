package httpapi

import (
	"net/http"
	"strconv"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
)

// orphanHoldDTO là một data treo trả cho client.
type orphanHoldDTO struct {
	LeadID        string `json:"lead_id"`
	Label         string `json:"label"`
	OrphanUserID  string `json:"orphan_user_id"`
	OwnerOrgPath  string `json:"owner_org_path"`
	AliasName     string `json:"alias_name"`
	PhoneMasked   string `json:"phone_masked"`
	SourceCode    string `json:"source_code"`
	Status        string `json:"status"`
	OrphanHoldAt  string `json:"orphan_hold_at"`
	LeadCreatedAt string `json:"lead_created_at"`
}

// orphanHoldPageDTO là một trang danh sách data treo.
type orphanHoldPageDTO struct {
	Items      []orphanHoldDTO `json:"items"`
	NextCursor string          `json:"next_cursor"`
	Total      int             `json:"total"`
}

// transferOrphanRequest là body của POST /api/v1/orphan-holds/{id}/transfer.
type transferOrphanRequest struct {
	ToUserID    string `json:"to_user_id"`
	ToOrgNodeID int64  `json:"to_org_node_id"`
	ToOrgPath   string `json:"to_org_path"`
	Reason      string `json:"reason"`
}

// batchTransferOrphanRequest là body của POST /api/v1/orphan-holds/batch-transfer.
type batchTransferOrphanRequest struct {
	// OrphanUserID là nhân sự nghỉ việc. Rỗng nghĩa là toàn bộ data treo trong phạm vi.
	OrphanUserID string `json:"orphan_user_id"`
	// LeadIDs là danh sách lead treo cụ thể. Rỗng nghĩa là toàn bộ data treo.
	LeadIDs []string `json:"lead_ids"`
	// PoolOrgPath là kho nhận data. Rỗng nghĩa là dùng kho của người gọi.
	PoolOrgPath string `json:"pool_org_path"`
}

// batchTransferOrphanDTO là kết quả bàn giao hàng loạt.
type batchTransferOrphanDTO struct {
	Transferred int      `json:"transferred"`
	PoolOrgPath string   `json:"pool_org_path"`
	LeadIDs     []string `json:"lead_ids"`
}

// transferOrphanDTO là kết quả bàn giao một data treo.
type transferOrphanDTO struct {
	LeadID             string `json:"lead_id"`
	FromUserID         string `json:"from_user_id"`
	ToUserID           string `json:"to_user_id"`
	OrphanHoldReleased bool   `json:"orphan_hold_released"`
}

// orphanTransferDTO là một dòng lịch sử bàn giao data treo.
type orphanTransferDTO struct {
	LeadID       string         `json:"lead_id"`
	TransferType string         `json:"transfer_type"`
	ToUserID     string         `json:"to_user_id"`
	ToOrgPath    string         `json:"to_org_path"`
	PoolOrgPath  string         `json:"pool_org_path"`
	ActorUserID  string         `json:"actor_user_id"`
	Detail       map[string]any `json:"detail"`
	CreatedAt    string         `json:"created_at"`
}

// ListOrphanHolds xử lý GET /api/v1/orphan-holds.
//
// Danh sách data treo của nhân sự nghỉ việc trong phạm vi cây của người gọi.
// Tham số `orphan_user_id` lọc theo một nhân sự cụ thể.
func (h *Handler) ListOrphanHolds(w http.ResponseWriter, r *http.Request) {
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
	page, err := h.svc.ListOrphanHolds(r.Context(), actor,
		r.URL.Query().Get("orphan_user_id"), limit, r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items := make([]orphanHoldDTO, 0, len(page.Items))
	for _, h := range page.Items {
		items = append(items, orphanHoldDTO{
			LeadID:        h.LeadID,
			Label:         domain.OrphanHoldLabel,
			OrphanUserID:  h.OrphanUserID,
			OwnerOrgPath:  h.OwnerOrgPath,
			AliasName:     h.AliasName,
			PhoneMasked:   h.PhoneMasked,
			SourceCode:    h.SourceCode,
			Status:        h.Status,
			OrphanHoldAt:  h.OrphanHoldAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
			LeadCreatedAt: h.LeadCreatedAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
		})
	}
	writeJSON(w, http.StatusOK, orphanHoldPageDTO{
		Items:      items,
		NextCursor: page.NextCursor,
		Total:      page.Total,
	})
}

// TransferOrphanLead xử lý POST /api/v1/orphan-holds/{id}/transfer.
//
// Bàn giao một data treo cho một nhân viên cụ thể (nhánh (a) của `yeucau.md`
// §2.4.4).
func (h *Handler) TransferOrphanLead(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := pathLeadID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req transferOrphanRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	result, err := h.svc.TransferOrphanLead(r.Context(), actor, id, service.TransferOrphanInput{
		ToUserID:    req.ToUserID,
		ToOrgNodeID: req.ToOrgNodeID,
		ToOrgPath:   req.ToOrgPath,
		Reason:      req.Reason,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transferOrphanDTO{
		LeadID:             result.LeadID,
		FromUserID:         result.FromUserID,
		ToUserID:           result.ToUserID,
		OrphanHoldReleased: result.OrphanHoldReleased,
	})
}

// BatchTransferOrphanHolds xử lý POST /api/v1/orphan-holds/batch-transfer.
//
// Chuyển hàng loạt data treo về kho số của Nhóm/Phòng (nhánh (b) của
// `yeucau.md` §2.4.4).
func (h *Handler) BatchTransferOrphanHolds(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req batchTransferOrphanRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	result, err := h.svc.BatchTransferOrphanHolds(r.Context(), actor, service.BatchTransferOrphanInput{
		OrphanUserID: req.OrphanUserID,
		LeadIDs:      req.LeadIDs,
		PoolOrgPath:  req.PoolOrgPath,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchTransferOrphanDTO{
		Transferred: result.Transferred,
		PoolOrgPath: result.PoolOrgPath,
		LeadIDs:     result.LeadIDs,
	})
}

// ListOrphanTransfers xử lý GET /api/v1/orphan-holds/{user_id}/transfers.
//
// Lịch sử bàn giao data treo của một nhân sự nghỉ việc.
func (h *Handler) ListOrphanTransfers(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	userID := r.PathValue("user_id")
	if err := domain.ValidateID(userID); err != nil {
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
	transfers, err := h.svc.ListOrphanTransfers(r.Context(), actor, userID, limit)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items := make([]orphanTransferDTO, 0, len(transfers))
	for _, t := range transfers {
		items = append(items, orphanTransferDTO{
			LeadID:       t.LeadID,
			TransferType: t.TransferType,
			ToUserID:     t.ToUserID,
			ToOrgPath:    t.ToOrgPath,
			PoolOrgPath:  t.PoolOrgPath,
			ActorUserID:  t.ActorUserID,
			Detail:       t.Detail,
			CreatedAt:    t.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
