package httpapi

import (
	"net/http"
	"strconv"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// customerListDTO là khách hàng trong danh sách.
//
// Không có trường `phone`: danh sách chỉ trả SĐT đã che, không bao giờ trả
// SĐT thô cho cả người có quyền xem.
type customerListDTO struct {
	ID                   string `json:"id"`
	CustomerCode         string `json:"customer_code"`
	FullName             string `json:"full_name"`
	PhoneMasked          string `json:"phone_masked"`
	MXVAccountCode       string `json:"mxv_account_code"`
	CQGAccountCode       string `json:"cqg_account_code"`
	PrimarySalesUserID   string `json:"primary_sales_user_id"`
	MarketingOwnerID     string `json:"marketing_owner_id"`
	TotalCourseRevenue   string `json:"total_course_revenue"`
	TotalMarginDeposited string `json:"total_margin_deposited"`
	TotalLotsTraded      string `json:"total_lots_traded"`
	CustomerTier         string `json:"customer_tier"`
	ConvertedAt          string `json:"converted_at"`
}

// customerPageDTO là một trang danh sách khách hàng.
type customerPageDTO struct {
	Items      []customerListDTO `json:"items"`
	NextCursor string            `json:"next_cursor"`
}

func toCustomerListDTO(c domain.Customer) customerListDTO {
	return customerListDTO{
		ID:                   c.ID,
		CustomerCode:         c.CustomerCode,
		FullName:             c.FullName,
		PhoneMasked:          c.PhoneMasked,
		MXVAccountCode:       c.MXVAccountCode,
		CQGAccountCode:       c.CQGAccountCode,
		PrimarySalesUserID:   c.PrimarySalesUserID,
		MarketingOwnerID:     c.MarketingOwnerID,
		TotalCourseRevenue:   c.TotalCourseRevenue,
		TotalMarginDeposited: c.TotalMarginDeposited,
		TotalLotsTraded:      c.TotalLotsTraded,
		CustomerTier:         c.CustomerTier,
		ConvertedAt:          c.ConvertedAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
	}
}

// ListCustomers xử lý GET /api/v1/customers?limit=&cursor=.
//
// Danh sách khách hàng trong phạm vi người gọi. SĐT luôn ở dạng đã che.
func (h *Handler) ListCustomers(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, h.logger, r, invalidInput("limit phải là số nguyên dương"))
			return
		}
		limit = n
	}
	page, err := h.svc.ListCustomers(r.Context(), actor, limit, r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items := make([]customerListDTO, 0, len(page.Items))
	for _, c := range page.Items {
		items = append(items, toCustomerListDTO(c))
	}
	writeJSON(w, http.StatusOK, customerPageDTO{Items: items, NextCursor: page.NextCursor})
}

// activityDTO là một dòng lịch sử thao tác của lead.
type activityDTO struct {
	Action      string         `json:"action"`
	ActorUserID string         `json:"actor_user_id"`
	Detail      map[string]any `json:"detail"`
	CreatedAt   string         `json:"created_at"`
}

func toActivityDTO(a domain.Activity) activityDTO {
	return activityDTO{
		Action:      a.Action,
		ActorUserID: a.ActorUserID,
		Detail:      a.Detail,
		CreatedAt:   a.CreatedAt.UTC().Format("2006-01-02T15:04:05.000000Z"),
	}
}

// ListLeadActivities xử lý GET /api/v1/leads/{id}/activities.
//
// Lịch sử chăm sóc của một lead, mới nhất trước. Bảng `lead_activities` là
// append-only nên lịch sử không bao giờ bị sửa hay xoá.
func (h *Handler) ListLeadActivities(w http.ResponseWriter, r *http.Request) {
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
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, h.logger, r, invalidInput("limit phải là số nguyên dương"))
			return
		}
		limit = n
	}
	items, err := h.svc.ListLeadActivities(r.Context(), actor, id, limit)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]activityDTO, 0, len(items))
	for _, a := range items {
		out = append(out, toActivityDTO(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}
