package httpapi

import (
	"net/http"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// NodeDTO là một nút tổ chức trả về cho client.
type NodeDTO struct {
	ID                  int64  `json:"id"`
	TreeID              int64  `json:"tree_id"`
	OrgPath             string `json:"org_path"`
	NodeName            string `json:"node_name"`
	DepartmentFunction  string `json:"department_function"`
	Headcount           int    `json:"headcount"`
	ManagerUserID       string `json:"manager_user_id,omitempty"`
	ManagerFullName     string `json:"manager_full_name,omitempty"`
	ManagerEmployeeCode string `json:"manager_employee_code,omitempty"`
}

func toNodeDTO(n domain.NodeWithHeadcount) NodeDTO {
	return NodeDTO{
		ID:                  n.ID,
		TreeID:              n.TreeID,
		OrgPath:             n.OrgPath,
		NodeName:            n.NodeName,
		DepartmentFunction:  n.DepartmentFunction,
		Headcount:           n.Headcount,
		ManagerUserID:       n.ManagerUserID,
		ManagerFullName:     n.ManagerFullName,
		ManagerEmployeeCode: n.ManagerEmployeeCode,
	}
}

// ListOrgNodes trả về cây tổ chức của người gọi.
//
// CEO và HR nhận toàn bộ cây. Cấp quản lý khác nhận nhánh của mình. Nhân viên
// cấp 6 bị từ chối với mã 403.
func (h *Handler) ListOrgNodes(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	nodes, err := h.svc.ListOrgNodes(r.Context(), domain.ActorFromUser(user))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]NodeDTO, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, toNodeDTO(n))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}
