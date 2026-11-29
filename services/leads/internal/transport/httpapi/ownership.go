package httpapi

import (
	"net/http"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// transferLeadRequest là body của POST /api/v1/leads/{id}/transfer.
//
// ToUserID rỗng nghĩa là trả lead về kho số: chủ sở hữu được xoá.
type transferLeadRequest struct {
	ToUserID    string `json:"to_user_id"`
	ToOrgNodeID int64  `json:"to_org_node_id"`
	ToOrgPath   string `json:"to_org_path"`
	Reason      string `json:"reason"`
}

// transferLeadDTO là kết quả chuyển nhân sự trả cho client.
type transferLeadDTO struct {
	LeadID          string `json:"lead_id"`
	FromUserID      string `json:"from_user_id"`
	ToUserID        string `json:"to_user_id"`
	CounterReset    bool   `json:"counter_reset"`
	CounterAtChange int    `json:"counter_at_change"`
}

// ownershipHistoryDTO là một dòng lịch sử sở hữu.
type ownershipHistoryDTO struct {
	FromUserID      string         `json:"from_user_id"`
	ToUserID        string         `json:"to_user_id"`
	ToOrgNodeID     int64          `json:"to_org_node_id"`
	ToOrgPath       string         `json:"to_org_path"`
	ChangeType      string         `json:"change_type"`
	CounterAtChange int            `json:"counter_at_change"`
	ActorUserID     string         `json:"actor_user_id"`
	Detail          map[string]any `json:"detail"`
	OccurredAt      string         `json:"occurred_at"`
}

// TransferLead xử lý POST /api/v1/leads/{id}/transfer.
//
// Chuyển nhân sự bắt đầu chu kỳ sở hữu mới nên bộ đếm "Không nghe máy" được đặt lại
// về 0 (`yeucau.md` §3.4.B). Lịch sử chuyển đổi được ghi lại để không mất dấu vết.
func (h *Handler) TransferLead(w http.ResponseWriter, r *http.Request) {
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
	var req transferLeadRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.TransferLead(r.Context(), actor, id, service.TransferInput{
		ToUserID:    req.ToUserID,
		ToOrgNodeID: req.ToOrgNodeID,
		ToOrgPath:   req.ToOrgPath,
		Reason:      req.Reason,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, transferLeadDTO{
		LeadID:          view.LeadID,
		FromUserID:      view.FromUserID,
		ToUserID:        view.ToUserID,
		CounterReset:    view.CounterReset,
		CounterAtChange: view.CounterAtChange,
	})
}

// ListOwnershipHistory xử lý GET /api/v1/leads/{id}/ownership-history.
func (h *Handler) ListOwnershipHistory(w http.ResponseWriter, r *http.Request) {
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
	history, err := h.svc.ListOwnershipHistory(r.Context(), actor, id)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items := make([]ownershipHistoryDTO, 0, len(history))
	for _, h := range history {
		items = append(items, ownershipHistoryDTO{
			FromUserID:      h.FromUserID,
			ToUserID:        h.ToUserID,
			ToOrgNodeID:     h.ToOrgNodeID,
			ToOrgPath:       h.ToOrgPath,
			ChangeType:      h.ChangeType,
			CounterAtChange: h.CounterAtChange,
			ActorUserID:     h.ActorUserID,
			Detail:          h.Detail,
			OccurredAt:      h.OccurredAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
