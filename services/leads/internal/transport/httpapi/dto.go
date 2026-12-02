package httpapi

import (
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
)

// LeadDTO là lead trả cho client. Phone chỉ có khi người gọi là chủ lead; danh sách không bao giờ có phone.
// Không có phone_encrypted, phone_hash hay bất kỳ trường nội bộ nào khác.
type LeadDTO struct {
	ID              string         `json:"id"`
	Phone           string         `json:"phone,omitempty"`
	PhoneMasked     string         `json:"phone_masked"`
	AliasName       string         `json:"alias_name"`
	Info            map[string]any `json:"info"`
	SourceCode      string         `json:"source_code"`
	Status          string         `json:"status"`
	OwnerUserID     string         `json:"owner_user_id"`
	OwnerOrgPath    string         `json:"owner_org_path"`
	CreatedByUserID string         `json:"created_by_user_id"`
	Version         int            `json:"version"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

// toLeadDTO chuyển lead sang DTO đầu ra. Phone chỉ được điền khi service đã quyết định trả.
func toLeadDTO(v service.LeadView) LeadDTO {
	l := v.Lead
	return LeadDTO{
		ID:              l.ID,
		Phone:           v.Phone,
		PhoneMasked:     l.PhoneMasked,
		AliasName:       l.AliasName,
		Info:            l.Info,
		SourceCode:      l.SourceCode,
		Status:          l.Status,
		OwnerUserID:     l.OwnerUserID,
		OwnerOrgPath:    l.OwnerOrgPath,
		CreatedByUserID: l.CreatedByUserID,
		Version:         l.Version,
		CreatedAt:       l.CreatedAt,
		UpdatedAt:       l.UpdatedAt,
	}
}

// leadListDTO chỉ chứa thông tin đã che SĐT. Kiểu này không có trường phone để tránh rò rỉ nhầm.
type leadListDTO struct {
	ID              string         `json:"id"`
	PhoneMasked     string         `json:"phone_masked"`
	AliasName       string         `json:"alias_name"`
	Info            map[string]any `json:"info"`
	SourceCode      string         `json:"source_code"`
	Status          string         `json:"status"`
	OwnerUserID     string         `json:"owner_user_id"`
	OwnerOrgPath    string         `json:"owner_org_path"`
	CreatedByUserID string         `json:"created_by_user_id"`
	Version         int            `json:"version"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

func toLeadListDTO(l domain.Lead) leadListDTO {
	return leadListDTO{
		ID:              l.ID,
		PhoneMasked:     l.PhoneMasked,
		AliasName:       l.AliasName,
		Info:            l.Info,
		SourceCode:      l.SourceCode,
		Status:          l.Status,
		OwnerUserID:     l.OwnerUserID,
		OwnerOrgPath:    l.OwnerOrgPath,
		CreatedByUserID: l.CreatedByUserID,
		Version:         l.Version,
		CreatedAt:       l.CreatedAt,
		UpdatedAt:       l.UpdatedAt,
	}
}

// leadPageDTO là một trang danh sách. next_cursor rỗng nghĩa là đã hết dữ liệu.
type leadPageDTO struct {
	Items      []leadListDTO `json:"items"`
	NextCursor string        `json:"next_cursor"`
}

// createLeadRequest là body của POST /api/v1/leads.
type createLeadRequest struct {
	Phone      string         `json:"phone"`
	AliasName  string         `json:"alias_name"`
	SourceCode string         `json:"source_code"`
	Status     string         `json:"status"`
	Info       map[string]any `json:"info"`
	// SourceID là mã nguồn data. Khi có, lead được gắn vào nguồn đó để động
	// cơ phân bổ biết áp dụng chính sách nào, và số liệu phễu marketing đếm
	// theo từng nguồn. Rỗng thì lead thuộc nguồn chung.
	SourceID int64 `json:"source_id"`
}

// updateLeadRequest là body của PATCH /api/v1/leads/{id}. Trường không gửi thì giữ nguyên.
// Version là bắt buộc, lấy từ lần đọc gần nhất.
type updateLeadRequest struct {
	Version    int            `json:"version"`
	AliasName  *string        `json:"alias_name"`
	SourceCode *string        `json:"source_code"`
	Status     *string        `json:"status"`
	Info       map[string]any `json:"info"`
}
