package httpapi

import (
	"net/http"
	"strconv"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// DTO cho cấp quyền theo nút tổ chức.
//
// Giao diện hiển thị ba lớp thông tin:
//   - `effective`: quyền đang có sau khi giải quyết kế thừa.
//   - `direct`: quyền gán trực tiếp tại nút (cấu hình của chính nút này).
//   - `available`: danh mục quyền còn lại để người quản lý bật.

// CapabilityGrantDTO là một quyền đã giải quyết kế thừa.
type CapabilityGrantDTO struct {
	// Capability là mã quyền.
	Capability string `json:"capability"`
	// Effect là "GRANT" hoặc "DENY".
	Effect string `json:"effect"`
	// Inherited là true khi quyền đến từ nút cha.
	Inherited bool `json:"inherited"`
	// SourceNodeID là nút đã quyết định quyền này.
	SourceNodeID int64 `json:"source_node_id"`
}

// DirectCapabilityDTO là một quyền gán trực tiếp tại nút.
type DirectCapabilityDTO struct {
	Capability string `json:"capability"`
	Effect     string `json:"effect"`
}

// NodeCapabilityViewDTO là trạng thái quyền của một nút.
type NodeCapabilityViewDTO struct {
	OrgNodeID int64                 `json:"org_node_id"`
	OrgPath   string                `json:"org_path"`
	NodeName  string                `json:"node_name"`
	Effective []CapabilityGrantDTO  `json:"effective"`
	Direct    []DirectCapabilityDTO `json:"direct"`
	Available []string              `json:"available"`
}

// setNodeCapabilityRequest là yêu cầu bật/tắt một quyền tại một nút.
type setNodeCapabilityRequest struct {
	// Capability là mã quyền.
	Capability string `json:"capability"`
	// Effect là "GRANT", "DENY" hoặc chuỗi rỗng (xoá cấu hình, kế thừa
	// từ nút cha).
	Effect string `json:"effect"`
}

func toNodeCapabilityViewDTO(v service.NodeCapabilityView) NodeCapabilityViewDTO {
	out := NodeCapabilityViewDTO{
		OrgNodeID: v.OrgNodeID,
		OrgPath:   v.OrgPath,
		NodeName:  v.NodeName,
		Effective: make([]CapabilityGrantDTO, 0, len(v.Effective)),
		Direct:    make([]DirectCapabilityDTO, 0, len(v.Direct)),
		Available: v.Available,
	}
	for _, g := range v.Effective {
		out.Effective = append(out.Effective, CapabilityGrantDTO{
			Capability:   g.Capability,
			Effect:       g.Effect,
			Inherited:    g.Inherited,
			SourceNodeID: g.SourceNodeID,
		})
	}
	for _, c := range v.Direct {
		out.Direct = append(out.Direct, DirectCapabilityDTO{
			Capability: c.Capability,
			Effect:     c.Effect,
		})
	}
	return out
}

// GetNodeCapabilities trả về trạng thái quyền của một nút, đã giải quyết kế thừa.
//
// Cấp quản lý thấy quyền đang có, quyền bị chặn và quyền kế thừa từ nút cha.
// Nhân viên cấp 6 bị từ chối với mã 403.
func (h *Handler) GetNodeCapabilities(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	nodeID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || nodeID <= 0 {
		writeError(w, h.logger, r, invalidInput("mã nút tổ chức phải là số nguyên dương"))
		return
	}
	view, err := h.svc.GetNodeCapabilityView(r.Context(), domain.ActorFromUser(user), nodeID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toNodeCapabilityViewDTO(view))
}

// SetNodeCapability bật, tắt hoặc xoá một quyền tại một nút.
//
// Quyền được cấp tại một nút thì kế thừa xuống nhánh con. Nút cha có thể
// tắt quyền của nút con bằng cách ghi DENY.
func (h *Handler) SetNodeCapability(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	nodeID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || nodeID <= 0 {
		writeError(w, h.logger, r, invalidInput("mã nút tổ chức phải là số nguyên dương"))
		return
	}
	var req setNodeCapabilityRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.SetNodeCapability(
		r.Context(), domain.ActorFromUser(user), nodeID, req.Capability, req.Effect,
	)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toNodeCapabilityViewDTO(view))
}
