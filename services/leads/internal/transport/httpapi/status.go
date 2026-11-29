package httpapi

import (
	"net/http"
	"strconv"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// statusRequest là body của POST /api/v1/statuses và PATCH /api/v1/statuses/{code}.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị". Vì vậy khi sửa trạng
// thái, chỉ trường khác nil mới được áp dụng.
type statusRequest struct {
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

// changeStatusRequest là body của PUT /api/v1/leads/{id}/status.
type changeStatusRequest struct {
	// StatusCode là mã trạng thái đích. Khi là trạng thái đếm thì hệ thống tự
	// tính bậc đếm và trả về nhãn động "Lần N".
	StatusCode string `json:"status_code"`
}

// statusDTO là trạng thái trả cho client.
type statusDTO struct {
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
	// CounterStep là bậc đếm hiện tại của lead khi xem trạng thái cụ thể.
	CounterStep int `json:"counter_step"`
	// CounterLabel là nhãn động, ví dụ "Không nghe máy - Lần 2".
	CounterLabel string `json:"counter_label"`
}

// toStatusDTO chuyển view sang DTO đầu ra.
func toStatusDTO(v service.StatusView) statusDTO {
	return statusDTO{
		ID:                 v.ID,
		Code:               v.Code,
		Name:               v.Name,
		Group:              v.Group,
		DisplayOrder:       v.DisplayOrder,
		DisplayColor:       v.DisplayColor,
		IsConversionStatus: v.IsConversionStatus,
		IsCounterStatus:    v.IsCounterStatus,
		MaxCounter:         v.MaxCounter,
		MinIntervalMinutes: v.MinIntervalMinutes,
		IsActive:           v.IsActive,
		CounterStep:        v.CounterStep,
		CounterLabel:       v.CounterLabel,
	}
}

// statusChangeDTO là kết quả đổi trạng thái trả cho client.
type statusChangeDTO struct {
	LeadID        string `json:"lead_id"`
	StatusCode    string `json:"status_code"`
	StatusName    string `json:"status_name"`
	CounterStep   int    `json:"counter_step"`
	CounterLabel  string `json:"counter_label"`
	StatusVersion int    `json:"status_version"`
}

// ListStatuses xử lý GET /api/v1/statuses.
//
// Tham số `include_inactive=true` trả cả trạng thái đã ẩn, dùng cho màn hình quản
// trị. Mặc định chỉ trả trạng thái đang hoạt động.
func (h *Handler) ListStatuses(w http.ResponseWriter, r *http.Request) {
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
	views, err := h.svc.ListStatuses(r.Context(), actor, includeInactive)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	dtos := make([]statusDTO, 0, len(views))
	for _, v := range views {
		dtos = append(dtos, toStatusDTO(v))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": dtos})
}

// GetStatus xử lý GET /api/v1/statuses/{code}.
func (h *Handler) GetStatus(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	code := r.PathValue("code")
	view, err := h.svc.GetStatus(r.Context(), actor, code)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toStatusDTO(view))
}

// CreateStatus xử lý POST /api/v1/statuses.
func (h *Handler) CreateStatus(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req statusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.CreateStatus(r.Context(), actor, service.StatusInput{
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
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toStatusDTO(view))
}

// UpdateStatus xử lý PATCH /api/v1/statuses/{code}.
func (h *Handler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	code := r.PathValue("code")
	var req statusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.UpdateStatus(r.Context(), actor, code, service.StatusInput{
		Name:               req.Name,
		Group:              req.Group,
		DisplayOrder:       req.DisplayOrder,
		DisplayColor:       req.DisplayColor,
		IsConversionStatus: req.IsConversionStatus,
		IsCounterStatus:    req.IsCounterStatus,
		MaxCounter:         req.MaxCounter,
		MinIntervalMinutes: req.MinIntervalMinutes,
		IsActive:           req.IsActive,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toStatusDTO(view))
}

// ChangeStatus xử lý PUT /api/v1/leads/{id}/status.
//
// Khi trạng thái đích là trạng thái đếm, hệ thống tự tính bậc đếm theo chu kỳ sở hữu
// hiện tại và trả về nhãn động. Bấm quá sớm so với khoảng cách tối thiểu Admin cấu
// hình thì trả 409, đây là cơ chế chống gian lận.
func (h *Handler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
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
	var req changeStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.ChangeStatus(r.Context(), actor, id, req.StatusCode)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, statusChangeDTO{
		LeadID:        view.LeadID,
		StatusCode:    view.StatusCode,
		StatusName:    view.StatusName,
		CounterStep:   view.CounterStep,
		CounterLabel:  view.CounterLabel,
		StatusVersion: view.StatusVersion,
	})
}
