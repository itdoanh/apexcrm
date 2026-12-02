package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// createCampaignRequest là body của POST /api/v1/marketing/campaigns.
type createCampaignRequest struct {
	SourceID int64  `json:"source_id"`
	Name     string `json:"name"`
	Channel  string `json:"channel"`
	// TrackingCode là mã tracking (UTM/Ref) gắn vào data của chiến dịch.
	TrackingCode string `json:"tracking_code"`
	Status       string `json:"status"`
	// Budget là ngân sách dự kiến, dạng chuỗi thập phân.
	Budget string `json:"budget"`
}

// createAdSpendRequest là body của POST /api/v1/marketing/ad-spend.
type createAdSpendRequest struct {
	SourceID int64 `json:"source_id"`
	// SpendDate là ngày áp dụng, định dạng YYYY-MM-DD.
	SpendDate string `json:"spend_date"`
	Amount    string `json:"amount"`
	Currency  string `json:"currency"`
	Channel   string `json:"channel"`
}

// createCommissionRequest là body của POST /api/v1/marketing/commissions.
type createCommissionRequest struct {
	UserID      string `json:"user_id"`
	Stream      string `json:"stream"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Amount      string `json:"amount"`
	Currency    string `json:"currency"`
	Formula     string `json:"formula"`
	Period      string `json:"period"`
}

// approveCommissionRequest là body của POST /api/v1/marketing/commissions/{id}/advance.
type approveCommissionRequest struct {
	// Status là trạng thái mới: APPROVED hoặc PAID.
	Status string `json:"status"`
}

// marketingSourceID đọc tham số `source_id` từ query string.
//
// Rỗng nghĩa là 0, tức không lọc theo nguồn.
func marketingSourceID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("source_id"))
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		return 0, invalidInput("source_id phải là số nguyên không âm")
	}
	return n, nil
}

// ListCampaigns xử lý GET /api/v1/marketing/campaigns.
func (h *Handler) ListCampaigns(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	sourceID, err := marketingSourceID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	campaigns, err := h.svc.ListCampaigns(r.Context(), actor, sourceID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": campaigns})
}

// CreateCampaign xử lý POST /api/v1/marketing/campaigns.
func (h *Handler) CreateCampaign(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req createCampaignRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.CreateCampaign(r.Context(), actor, service.MarketingCampaignInput{
		SourceID:     req.SourceID,
		Name:         req.Name,
		Channel:      req.Channel,
		TrackingCode: req.TrackingCode,
		Status:       req.Status,
		Budget:       req.Budget,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

// ListAdSpend xử lý GET /api/v1/marketing/ad-spend.
func (h *Handler) ListAdSpend(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	sourceID, err := marketingSourceID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	q := r.URL.Query()
	spends, err := h.svc.ListAdSpend(r.Context(), actor, sourceID, q.Get("from"), q.Get("to"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": spends})
}

// CreateAdSpend xử lý POST /api/v1/marketing/ad-spend.
func (h *Handler) CreateAdSpend(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req createAdSpendRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.CreateAdSpend(r.Context(), actor, service.AdSpendInput{
		SourceID:  req.SourceID,
		SpendDate: req.SpendDate,
		Amount:    req.Amount,
		Currency:  req.Currency,
		Channel:   req.Channel,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

// ListCommissionEntries xử lý GET /api/v1/marketing/commissions.
func (h *Handler) ListCommissionEntries(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	q := r.URL.Query()
	entries, err := h.svc.ListCommissionEntries(r.Context(), actor,
		q.Get("user_id"), q.Get("stream"), q.Get("period"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": entries})
}

// CreateCommissionEntry xử lý POST /api/v1/marketing/commissions.
func (h *Handler) CreateCommissionEntry(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req createCommissionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.CreateCommissionEntry(r.Context(), actor, service.CommissionEntryInput{
		UserID:      req.UserID,
		Stream:      req.Stream,
		Reference:   req.Reference,
		Description: req.Description,
		Amount:      req.Amount,
		Currency:    req.Currency,
		Formula:     req.Formula,
		Period:      req.Period,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, view)
}

// AdvanceCommission xử lý POST /api/v1/marketing/commissions/{id}/advance.
//
// Chuyển trạng thái đối soát sang bước kế tiếp: PENDING → APPROVED → PAID.
func (h *Handler) AdvanceCommission(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var req approveCommissionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.ApproveCommission(r.Context(), actor, id, req.Status)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// MarketingFunnel xử lý GET /api/v1/marketing/funnel.
func (h *Handler) MarketingFunnel(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	sourceID, err := marketingSourceID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	q := r.URL.Query()
	view, err := h.svc.Funnel(r.Context(), actor, sourceID, q.Get("from"), q.Get("to"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
