package httpapi

import (
	"net/http"
	"strconv"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// slaRuleRequest là body của POST /api/v1/sla-rules và PATCH /api/v1/sla-rules/{id}.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị". Vì vậy khi sửa luật,
// chỉ trường khác nil mới được áp dụng.
type slaRuleRequest struct {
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

// slaRuleDTO là luật SLA trả cho client.
type slaRuleDTO struct {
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

// toSlaRuleDTO chuyển view sang DTO đầu ra.
func toSlaRuleDTO(v service.SlaRuleView) slaRuleDTO {
	return slaRuleDTO{
		ID:                v.ID,
		StatusCode:        v.StatusCode,
		CounterStep:       v.CounterStep,
		DurationMinutes:   v.DurationMinutes,
		BusinessHoursOnly: v.BusinessHoursOnly,
		Timezone:          v.Timezone,
		ActionType:        v.ActionType,
		ReturnPoolScope:   v.ReturnPoolScope,
		HiddenScoreDelta:  v.HiddenScoreDelta,
		Priority:          v.Priority,
		IsActive:          v.IsActive,
	}
}

// ListSlaRules xử lý GET /api/v1/sla-rules?status_code=&include_inactive=.
func (h *Handler) ListSlaRules(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	includeInactive := false
	if raw := r.URL.Query().Get("include_inactive"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, h.logger, r, invalidInput("include_inactive phải là true hoặc false"))
			return
		}
		includeInactive = v
	}
	views, err := h.svc.ListSlaRules(r.Context(), actor, r.URL.Query().Get("status_code"), includeInactive)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	dtos := make([]slaRuleDTO, 0, len(views))
	for _, v := range views {
		dtos = append(dtos, toSlaRuleDTO(v))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": dtos})
}

// CreateSlaRule xử lý POST /api/v1/sla-rules.
func (h *Handler) CreateSlaRule(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req slaRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.CreateSlaRule(r.Context(), actor, service.SlaRuleInput{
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
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSlaRuleDTO(view))
}

// UpdateSlaRule xử lý PATCH /api/v1/sla-rules/{id}.
func (h *Handler) UpdateSlaRule(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, h.logger, r, invalidInput("mã luật SLA không hợp lệ"))
		return
	}
	var req slaRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.UpdateSlaRule(r.Context(), actor, id, service.SlaRuleInput{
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
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSlaRuleDTO(view))
}
