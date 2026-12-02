package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// adminPathID đọc tham số `{id}` của một bản ghi cấu hình.
//
// Mã phải là số nguyên dương: mã không hợp lệ bị từ chối ngay ở tầng HTTP,
// không đi xuống tầng dữ liệu.
func adminPathID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, invalidInput("mã bản ghi phải là số nguyên dương")
	}
	return id, nil
}

// Endpoint quản trị trạng thái và luật SLA theo cây.
//
// Yêu cầu của PO (phiên 37 và 38): mỗi cây có cấu hình riêng hoàn toàn, và Admin
// phải "tùy chỉnh được mọi cây, mọi thông số như của tổng giám đốc".
//
// `ceo_user_id` là mã Tổng Giám Đốc của cây đích, do IAM tra cứu rồi truyền
// xuống: các bảng nghiệp vụ lưu "người đặt cấu hình" theo khoá ngoại tới bảng
// `users`, còn System Admin nằm ngoài cây tổ chức và không có mã hồ sơ ở đó.

// adminStatusRequest là body của POST/PATCH trạng thái trong tầng quản trị.
//
// Cùng cấu trúc với `statusRequest` của route nghiệp vụ: các trường con trỏ
// phân biệt "không gửi" với "gửi giá trị".
type adminStatusRequest struct {
	Code               *string `json:"code"`
	Name               *string `json:"name"`
	Group              *string `json:"group"`
	DisplayOrder       *int    `json:"display_order"`
	DisplayColor       *string `json:"display_color"`
	IsConversionStatus *bool   `json:"is_conversion_status"`
	IsCounterStatus    *bool   `json:"is_counter_status"`
	MaxCounter         *int    `json:"max_counter"`
	MinIntervalMinutes *int    `json:"min_interval_minutes"`
	IsActive           *bool   `json:"is_active"`
}

// toStatusInput chuyển request sang input của use case.
func (req adminStatusRequest) toStatusInput() service.StatusInput {
	return service.StatusInput{
		Code:               req.Code,
		Name:               req.Name,
		Group:              req.Group,
		DisplayOrder:       req.DisplayOrder,
		DisplayColor:       req.DisplayColor,
		IsConversionStatus: req.IsConversionStatus,
		IsCounterStatus:    req.IsCounterStatus,
		MaxCounter:         req.MaxCounter,
		MinIntervalMinutes: req.MinIntervalMinutes,
		IsActive:           req.IsActive,
	}
}

// AdminListTreeStatuses xử lý GET /internal/v1/admin/trees/{tree_id}/statuses.
//
// `include_inactive=1` trả cả trạng thái đã ẩn.
func (h *Handler) AdminListTreeStatuses(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	includeInactive := strings.TrimSpace(r.URL.Query().Get("include_inactive")) == "1"
	statuses, err := h.svc.AdminListTreeStatuses(r.Context(), treeID, includeInactive)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]statusDTO, 0, len(statuses))
	for _, s := range statuses {
		out = append(out, toStatusDTO(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "statuses": out})
}

// AdminCreateTreeStatus xử lý POST /internal/v1/admin/trees/{tree_id}/statuses.
func (h *Handler) AdminCreateTreeStatus(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	ceoUserID := strings.TrimSpace(r.PathValue("ceo_user_id"))
	var req adminStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminCreateTreeStatus(r.Context(), treeID, ceoUserID, req.toStatusInput())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toStatusDTO(view))
}

// AdminUpdateTreeStatus xử lý
// PATCH /internal/v1/admin/trees/{tree_id}/statuses/{code}.
func (h *Handler) AdminUpdateTreeStatus(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	ceoUserID := strings.TrimSpace(r.PathValue("ceo_user_id"))
	code := strings.TrimSpace(r.PathValue("code"))
	if code == "" {
		writeError(w, h.logger, r, invalidInput("mã trạng thái không được để trống"))
		return
	}
	var req adminStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminUpdateTreeStatus(r.Context(), treeID, ceoUserID, code, req.toStatusInput())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toStatusDTO(view))
}

// adminSlaRuleRequest là body của POST/PATCH luật SLA trong tầng quản trị.
type adminSlaRuleRequest struct {
	StatusCode        *string `json:"status_code"`
	CounterStep       *int    `json:"counter_step"`
	DurationMinutes   *int    `json:"duration_minutes"`
	BusinessHoursOnly *bool   `json:"business_hours_only"`
	Timezone          *string `json:"timezone"`
	ActionType        *string `json:"action_type"`
	ReturnPoolScope   *string `json:"return_pool_scope"`
	HiddenScoreDelta  *int    `json:"hidden_score_delta"`
	Priority          *int    `json:"priority"`
	IsActive          *bool   `json:"is_active"`
}

// toSlaRuleInput chuyển request sang input của use case.
func (req adminSlaRuleRequest) toSlaRuleInput() service.SlaRuleInput {
	return service.SlaRuleInput{
		StatusCode:        req.StatusCode,
		CounterStep:       req.CounterStep,
		DurationMinutes:   req.DurationMinutes,
		BusinessHoursOnly: req.BusinessHoursOnly,
		Timezone:          req.Timezone,
		ActionType:        req.ActionType,
		ReturnPoolScope:   req.ReturnPoolScope,
		HiddenScoreDelta:  req.HiddenScoreDelta,
		Priority:          req.Priority,
		IsActive:          req.IsActive,
	}
}

// AdminListTreeSlaRules xử lý GET /internal/v1/admin/trees/{tree_id}/sla-rules.
//
// `status_code` lọc theo một mã trạng thái. Rỗng nghĩa là trả tất cả.
func (h *Handler) AdminListTreeSlaRules(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	includeInactive := strings.TrimSpace(r.URL.Query().Get("include_inactive")) == "1"
	rules, err := h.svc.AdminListTreeSlaRules(r.Context(), treeID,
		r.URL.Query().Get("status_code"), includeInactive)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]slaRuleDTO, 0, len(rules))
	for _, rule := range rules {
		out = append(out, toSlaRuleDTO(rule))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "sla_rules": out})
}

// AdminCreateTreeSlaRule xử lý POST /internal/v1/admin/trees/{tree_id}/sla-rules.
func (h *Handler) AdminCreateTreeSlaRule(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	ceoUserID := strings.TrimSpace(r.PathValue("ceo_user_id"))
	var req adminSlaRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminCreateTreeSlaRule(r.Context(), treeID, ceoUserID, req.toSlaRuleInput())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSlaRuleDTO(view))
}

// AdminUpdateTreeSlaRule xử lý
// PATCH /internal/v1/admin/trees/{tree_id}/sla-rules/{id}.
func (h *Handler) AdminUpdateTreeSlaRule(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	ceoUserID := strings.TrimSpace(r.PathValue("ceo_user_id"))
	ruleID, err := adminPathID(r.PathValue("id"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req adminSlaRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminUpdateTreeSlaRule(r.Context(), treeID, ceoUserID, ruleID, req.toSlaRuleInput())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSlaRuleDTO(view))
}
