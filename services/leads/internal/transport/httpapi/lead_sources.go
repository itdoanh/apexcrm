package httpapi

import (
	"net/http"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// leadSourceDTO là nguồn data trả về cho người gọi.
//
// Không có `webhook_token` và `webhook_secret`: đó là bí mật của đường nạp
// liệu, chỉ chủ nguồn mới cần, và secret thô chỉ hiển thị đúng một lần lúc
// tạo nguồn.
type leadSourceDTO struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	SourceType   string `json:"source_type"`
	OwnerUserID  string `json:"owner_user_id"`
	OwnerOrgPath string `json:"owner_org_path"`
	IsActive     bool   `json:"is_active"`
}

func toLeadSourceDTO(s service.LeadSourceView) leadSourceDTO {
	return leadSourceDTO{
		ID:           s.ID,
		Name:         s.Name,
		SourceType:   s.SourceType,
		OwnerUserID:  s.OwnerUserID,
		OwnerOrgPath: s.OwnerOrgPath,
		IsActive:     s.IsActive,
	}
}

// ListLeadSources xử lý GET /api/v1/lead-sources.
//
// Danh sách nguồn data trong phạm vi người gọi. Màn hình Marketing dùng
// danh sách này để chọn nguồn thay vì bắt người dùng nhớ mã nguồn.
func (h *Handler) ListLeadSources(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items, err := h.svc.ListLeadSources(r.Context(), actor)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]leadSourceDTO, 0, len(items))
	for _, s := range items {
		out = append(out, toLeadSourceDTO(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}
