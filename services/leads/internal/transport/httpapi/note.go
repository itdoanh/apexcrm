package httpapi

import (
	"net/http"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// addNoteRequest là phần thân của yêu cầu ghi chú.
type addNoteRequest struct {
	Note string `json:"note"`
}

// noteDTO là dạng trả về của một ghi chú vừa tạo.
type noteDTO struct {
	LeadID    string `json:"lead_id"`
	Action    string `json:"action"`
	Note      string `json:"note"`
	CreatedAt string `json:"created_at"`
}

// AddNote xử lý POST /api/v1/leads/{id}/notes.
//
// Ghi chú là append-only: endpoint này chỉ tạo, không có đường sửa hay xoá.
// Quyền ghi do use case kiểm tra (BOLA guard), nên nhân viên cấp 6 chỉ ghi được
// lên lead của chính mình.
func (h *Handler) AddNote(w http.ResponseWriter, r *http.Request) {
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
	var req addNoteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AddNote(r.Context(), actor, id, service.AddNoteInput{Note: req.Note})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, noteDTO{
		LeadID:    view.LeadID,
		Action:    view.Action,
		Note:      view.Note,
		CreatedAt: view.CreatedAt,
	})
}
