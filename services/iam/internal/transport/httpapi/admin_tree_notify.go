package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/service"
)

// Endpoint quản trị chính sách thông báo theo cây.
//
// Yêu cầu của PO (phiên 38): Admin phải "tùy chỉnh được mọi cây, mọi thông số
// như của tổng giám đốc", kể cả cấu hình thông báo.
//
// IAM làm cầu nối tới service Thông báo qua credential nội bộ. Tài khoản
// System Admin đang thao tác được truyền xuống, để service Thông báo ghi lại
// ai đã cấu hình cây đó.

// adminNotifyPolicyDTO là một dòng chính sách thông báo cấp cây trả cho client.
type adminNotifyPolicyDTO struct {
	ID         int64  `json:"id"`
	TreeID     int64  `json:"tree_id"`
	EventCode  string `json:"event_code"`
	DefinedBy  string `json:"defined_by_admin_id"`
	IsEnabled  bool   `json:"is_enabled"`
	Delivery   string `json:"delivery_mode"`
	LockSub    bool   `json:"lock_subordinate_override"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// toAdminNotifyPolicyDTO chuyển dữ liệu tầng service sang DTO đầu ra.
func toAdminNotifyPolicyDTO(p service.NotifyPolicyRow) adminNotifyPolicyDTO {
	return adminNotifyPolicyDTO{
		ID:        p.ID,
		TreeID:    p.TreeID,
		EventCode: p.EventCode,
		DefinedBy: p.DefinedBy,
		IsEnabled: p.IsEnabled,
		Delivery:  p.Delivery,
		LockSub:   p.LockSub,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

// adminNotifyPolicyRequest là body của đặt chính sách thông báo cấp cây.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị". Vì vậy khi sửa
// chính sách, chỉ trường khác nil mới được áp dụng.
type adminNotifyPolicyRequest struct {
	EventCode       *string        `json:"event_code"`
	IsEnabled       *bool          `json:"is_enabled"`
	DeliveryMode    *string        `json:"delivery_mode"`
	Channels        map[string]any `json:"channels"`
	LockSubordinate *bool          `json:"lock_subordinate_override"`
}

// AdminListTreeNotifyPolicies xử lý
// GET /api/v1/admin/trees/{tree_id}/notification-policies.
//
// `event_code` lọc theo một mã sự kiện. Rỗng nghĩa là trả tất cả.
func (h *Handler) AdminListTreeNotifyPolicies(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	policies, err := h.svc.AdminTreeNotifyPolicies(r.Context(), treeID, r.URL.Query().Get("event_code"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]adminNotifyPolicyDTO, 0, len(policies))
	for _, p := range policies {
		out = append(out, toAdminNotifyPolicyDTO(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "policies": out})
}

// AdminSetTreeNotifyPolicy xử lý
// PUT /api/v1/admin/trees/{tree_id}/notification-policies.
func (h *Handler) AdminSetTreeNotifyPolicy(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req adminNotifyPolicyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminSetTreeNotifyPolicy(r.Context(), treeID, admin.ID, service.NotifyPolicyInput{
		EventCode:       req.EventCode,
		IsEnabled:       req.IsEnabled,
		DeliveryMode:    req.DeliveryMode,
		Channels:        req.Channels,
		LockSubordinate: req.LockSubordinate,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAdminNotifyPolicyDTO(view))
}

// AdminDeleteTreeNotifyPolicy xử lý
// DELETE /api/v1/admin/trees/{tree_id}/notification-policies/{id}.
func (h *Handler) AdminDeleteTreeNotifyPolicy(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, h.logger, r, invalidInput("mã chính sách phải là số nguyên dương"))
		return
	}
	if err := h.svc.AdminDeleteTreeNotifyPolicy(r.Context(), treeID, id); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
