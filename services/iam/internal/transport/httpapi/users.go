package httpapi

import (
	"net/http"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// ListUsers trả về danh sách nhân sự trong phạm vi người gọi được phép thấy.
//
// Tham số truy vấn:
//   - status: lọc theo trạng thái vòng đời. Bỏ trống thì trả mọi trạng thái.
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	users, err := h.svc.ListUsers(r.Context(), domain.ActorFromUser(user), status)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]UserDTO, 0, len(users))
	for _, u := range users {
		out = append(out, toUserDTO(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}
