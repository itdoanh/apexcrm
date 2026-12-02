package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/service"
)

// Endpoint quản trị trạng thái và luật SLA theo cây.
//
// Yêu cầu của PO (phiên 37 và 38): mỗi cây có cấu hình riêng hoàn toàn, và Admin
// phải "tùy chỉnh được mọi cây, mọi thông số như của tổng giám đốc".
//
// IAM làm cầu nối tới service Lead. Mã Tổng Giám Đốc của cây đích được IAM tra
// cứu rồi truyền xuống, vì cột "người đặt cấu hình" của Lead là khoá ngoại tới
// bảng `users` của IAM.

// adminStatusRequest là body của POST/PATCH trạng thái trong tầng quản trị.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị". Vì vậy khi sửa
// trạng thái, chỉ trường khác nil mới được áp dụng.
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

// adminStatusDTO là một trạng thái trả cho client.
type adminStatusDTO struct {
	ID                 int64  `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	Group              string `json:"group"`
	DisplayOrder       int    `json:"display_order"`
	DisplayColor       string `json:"display_color"`
	IsConversionStatus bool   `json:"is_conversion_status"`
	IsCounterStatus    bool   `json:"is_counter_status"`
	MaxCounter         *int   `json:"max_counter"`
	MinIntervalMinutes int    `json:"min_interval_minutes"`
	IsActive           bool   `json:"is_active"`
}

// toAdminStatusDTO chuyển dữ liệu tầng service sang DTO đầu ra.
func toAdminStatusDTO(s service.StatusRow) adminStatusDTO {
	return adminStatusDTO{
		ID:                 s.ID,
		Code:               s.Code,
		Name:               s.Name,
		Group:              s.Group,
		DisplayOrder:       s.DisplayOrder,
		DisplayColor:       s.DisplayColor,
		IsConversionStatus: s.IsConversionStatus,
		IsCounterStatus:    s.IsCounterStatus,
		MaxCounter:         s.MaxCounter,
		MinIntervalMinutes: s.MinIntervalMinutes,
		IsActive:           s.IsActive,
	}
}

// AdminListTreeStatuses xử lý GET /api/v1/admin/trees/{tree_id}/statuses.
//
// `include_inactive=1` trả cả trạng thái đã ẩn.
func (h *Handler) AdminListTreeStatuses(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	includeInactive := strings.TrimSpace(r.URL.Query().Get("include_inactive")) == "1"
	statuses, err := h.svc.AdminTreeStatuses(r.Context(), treeID, includeInactive)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]adminStatusDTO, 0, len(statuses))
	for _, s := range statuses {
		out = append(out, toAdminStatusDTO(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "statuses": out})
}

// AdminCreateTreeStatus xử lý POST /api/v1/admin/trees/{tree_id}/statuses.
func (h *Handler) AdminCreateTreeStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req adminStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminCreateTreeStatus(r.Context(), treeID, req.toStatusInput())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAdminStatusDTO(view))
}

// AdminUpdateTreeStatus xử lý
// PATCH /api/v1/admin/trees/{tree_id}/statuses/{code}.
func (h *Handler) AdminUpdateTreeStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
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
	view, err := h.svc.AdminUpdateTreeStatus(r.Context(), treeID, code, req.toStatusInput())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAdminStatusDTO(view))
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

// adminSlaRuleDTO là một luật SLA trả cho client.
type adminSlaRuleDTO struct {
	ID                int64  `json:"id"`
	StatusCode        string `json:"status_code"`
	CounterStep       *int   `json:"counter_step"`
	DurationMinutes   int    `json:"duration_minutes"`
	BusinessHoursOnly bool   `json:"business_hours_only"`
	Timezone          string `json:"timezone"`
	ActionType        string `json:"action_type"`
	ReturnPoolScope   string `json:"return_pool_scope"`
	HiddenScoreDelta  *int   `json:"hidden_score_delta"`
	Priority          int    `json:"priority"`
	IsActive          bool   `json:"is_active"`
}

// toAdminSlaRuleDTO chuyển dữ liệu tầng service sang DTO đầu ra.
func toAdminSlaRuleDTO(r service.SlaRuleRow) adminSlaRuleDTO {
	return adminSlaRuleDTO{
		ID:                r.ID,
		StatusCode:        r.StatusCode,
		CounterStep:       r.CounterStep,
		DurationMinutes:   r.DurationMinutes,
		BusinessHoursOnly: r.BusinessHoursOnly,
		Timezone:          r.Timezone,
		ActionType:        r.ActionType,
		ReturnPoolScope:   r.ReturnPoolScope,
		HiddenScoreDelta:  r.HiddenScoreDelta,
		Priority:          r.Priority,
		IsActive:          r.IsActive,
	}
}

// AdminListTreeSlaRules xử lý GET /api/v1/admin/trees/{tree_id}/sla-rules.
//
// `status_code` lọc theo một mã trạng thái. Rỗng nghĩa là trả tất cả.
func (h *Handler) AdminListTreeSlaRules(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	includeInactive := strings.TrimSpace(r.URL.Query().Get("include_inactive")) == "1"
	rules, err := h.svc.AdminTreeSlaRules(r.Context(), treeID,
		r.URL.Query().Get("status_code"), includeInactive)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]adminSlaRuleDTO, 0, len(rules))
	for _, rule := range rules {
		out = append(out, toAdminSlaRuleDTO(rule))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "sla_rules": out})
}

// AdminCreateTreeSlaRule xử lý POST /api/v1/admin/trees/{tree_id}/sla-rules.
func (h *Handler) AdminCreateTreeSlaRule(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req adminSlaRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminCreateTreeSlaRule(r.Context(), treeID, req.toSlaRuleInput())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAdminSlaRuleDTO(view))
}

// AdminUpdateTreeSlaRule xử lý
// PATCH /api/v1/admin/trees/{tree_id}/sla-rules/{id}.
func (h *Handler) AdminUpdateTreeSlaRule(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	ruleID, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || ruleID <= 0 {
		writeError(w, h.logger, r, invalidInput("mã luật SLA phải là số nguyên dương"))
		return
	}
	var req adminSlaRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminUpdateTreeSlaRule(r.Context(), treeID, ruleID, req.toSlaRuleInput())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAdminSlaRuleDTO(view))
}
