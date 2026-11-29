package httpapi

import (
	"net/http"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// convertLeadRequest là body của POST /api/v1/leads/{id}/convert.
//
// Đây là dữ liệu Modal Xác nhận Giao dịch mà `yeucau.md` §3.4.D yêu cầu bắt buộc
// khi nhân viên chuyển lead sang trạng thái thuộc nhóm tài chính.
type convertLeadRequest struct {
	// FullName là tên khách hàng.
	FullName string `json:"full_name"`
	// TxType là loại giao dịch.
	TxType string `json:"tx_type"`
	// Amount là số tiền dạng chuỗi, để không đi qua float.
	Amount string `json:"amount"`
	// Currency là đơn vị tiền tệ: VND hoặc USD.
	Currency string `json:"currency"`
	// MXVAccountCode và CQGAccountCode là mã tài khoản, nếu có.
	MXVAccountCode string `json:"mxv_account_code"`
	CQGAccountCode string `json:"cqg_account_code"`
	// MarketingOwnerID là người marketing giới thiệu.
	MarketingOwnerID string `json:"marketing_owner_id"`
	// EvidenceS3Key là khoá ảnh biên lai chuyển khoản trên S3/MinIO.
	EvidenceS3Key string `json:"evidence_s3_key"`
	// Note là ghi chú về giao dịch.
	Note string `json:"note"`
	// OccurredAt là thời điểm phát sinh giao dịch, dạng RFC3339.
	OccurredAt *string `json:"occurred_at"`
	// LotVolume là khối lượng lô, chỉ dùng với giao dịch lô.
	LotVolume string `json:"lot_volume"`
}

// customerDTO là khách hàng trả cho client.
//
// Số tiền và tổng số đều là chuỗi thập phân, không phải số float: client cần
// hiển thị và gửi lại đúng đến đồng.
type customerDTO struct {
	ID                   string `json:"id"`
	CustomerCode         string `json:"customer_code"`
	FullName             string `json:"full_name"`
	PhoneMasked          string `json:"phone_masked"`
	Phone                string `json:"phone,omitempty"`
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

// convertLeadDTO là kết quả chuyển đổi lead thành khách hàng.
type convertLeadDTO struct {
	Customer      customerDTO `json:"customer"`
	LeadID        string      `json:"lead_id"`
	TransactionID string      `json:"transaction_id"`
	// Linked là true khi khách hàng đã tồn tại trước đó và chỉ được liên kết.
	Linked bool `json:"linked"`
}

// toCustomerDTO chuyển view sang DTO đầu ra.
func toCustomerDTO(v service.CustomerView) customerDTO {
	return customerDTO{
		ID:                   v.ID,
		CustomerCode:         v.CustomerCode,
		FullName:             v.FullName,
		PhoneMasked:          v.PhoneMasked,
		Phone:                v.Phone,
		MXVAccountCode:       v.MXVAccountCode,
		CQGAccountCode:       v.CQGAccountCode,
		PrimarySalesUserID:   v.PrimarySalesUserID,
		MarketingOwnerID:     v.MarketingOwnerID,
		TotalCourseRevenue:   v.TotalCourseRevenue,
		TotalMarginDeposited: v.TotalMarginDeposited,
		TotalLotsTraded:      v.TotalLotsTraded,
		CustomerTier:         v.CustomerTier,
		ConvertedAt:          v.ConvertedAt,
	}
}

// ConvertLead xử lý POST /api/v1/leads/{id}/convert.
//
// Đây là endpoint của Luồng Chuyển đổi Data → Khách hàng (`yeucau.md` §3.4.D).
// Toàn bộ nghiệp vụ nằm trong một transaction ACID duy nhất: tạo khách hàng,
// chuyển trạng thái lead, ghi giao dịch và bắn sự kiện doanh thu.
func (h *Handler) ConvertLead(w http.ResponseWriter, r *http.Request) {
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
	var req convertLeadRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.ConvertLead(r.Context(), actor, id, service.ConvertLeadInput{
		FullName:         req.FullName,
		TxType:           req.TxType,
		Amount:           req.Amount,
		Currency:         req.Currency,
		MXVAccountCode:   req.MXVAccountCode,
		CQGAccountCode:   req.CQGAccountCode,
		MarketingOwnerID: req.MarketingOwnerID,
		EvidenceS3Key:    req.EvidenceS3Key,
		Note:             req.Note,
		OccurredAt:       req.OccurredAt,
		LotVolume:        req.LotVolume,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, convertLeadDTO{
		Customer:      toCustomerDTO(view.Customer),
		LeadID:        view.LeadID,
		TransactionID: view.TransactionID,
		Linked:        view.Linked,
	})
}
