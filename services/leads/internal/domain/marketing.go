package domain

import (
	"fmt"
	"strings"
	"time"
)

// Module Marketing: chiến dịch, chi phí quảng cáo và sổ cái hoa hồng 3 nguồn.
//
// Theo `yeucau.md` §2 mục 2 (Khối Marketing), nhân sự Marketing bộ sổ cái
// hoa hồng 3 nguồn:
//  1. Hoa hồng tuyển dụng nội bộ.
//  2. Hoa hồng khách đạt điều kiện (CPA).
//  3. Hoa hồng doanh số (Revenue Share / Rebate).
//
// Mọi khoản hoa hồng đều có trạng thái đối soát để không chi tiền trước khi
// được duyệt.

// Loại nguồn hoa hồng.
const (
	// CommissionStreamRecruit là hoa hồng tuyển dụng nội bộ.
	CommissionStreamRecruit = "RECRUIT"
	// CommissionStreamCPA là hoa hồng khách đạt điều kiện.
	CommissionStreamCPA = "CPA"
	// CommissionStreamRevenue là hoa hồng doanh số.
	CommissionStreamRevenue = "REVENUE"
)

// CommissionStreams là danh sách nguồn hoa hồng hợp lệ.
var CommissionStreams = []string{
	CommissionStreamRecruit,
	CommissionStreamCPA,
	CommissionStreamRevenue,
}

// Trạng thái đối soát của một bút toán hoa hồng.
const (
	// CommissionStatusPending là tạm tính, chờ duyệt.
	CommissionStatusPending = "PENDING"
	// CommissionStatusApproved là đã duyệt, chờ chi trả.
	CommissionStatusApproved = "APPROVED"
	// CommissionStatusPaid là đã chi trả.
	CommissionStatusPaid = "PAID"
)

// CommissionStatuses là danh sách trạng thái đối soát hợp lệ.
var CommissionStatuses = []string{
	CommissionStatusPending,
	CommissionStatusApproved,
	CommissionStatusPaid,
}

// ValidateCommissionStream kiểm tra nguồn hoa hồng có hợp lệ không.
func ValidateCommissionStream(stream string) error {
	for _, s := range CommissionStreams {
		if s == stream {
			return nil
		}
	}
	return fmt.Errorf("nguồn hoa hồng không hợp lệ: %w", ErrInvalidInput)
}

// ValidateCommissionStatus kiểm tra trạng thái đối soát có hợp lệ không.
func ValidateCommissionStatus(status string) error {
	for _, s := range CommissionStatuses {
		if s == status {
			return nil
		}
	}
	return fmt.Errorf("trạng thái đối soát không hợp lệ: %w", ErrInvalidInput)
}

// MarketingCampaign là một chiến dịch thu hút.
//
// Chiến dịch gắn với một nguồn data. Data của chiến dịch chuyển về cây tổ
// giám đốc theo chính sách phân bổ của nguồn tương ứng.
type MarketingCampaign struct {
	ID       string
	TreeID   int64
	SourceID int64
	Name     string
	// Channel là kênh chạy: Facebook, Zalo OA, Google Forms, TikTok...
	Channel string
	// TrackingCode là mã tracking (UTM/Ref) gắn vào data của chiến dịch.
	TrackingCode string
	// Status là trạng thái: DRAFT, RUNNING, PAUSED, ENDED.
	Status string
	// Budget là ngân sách dự kiến của chiến dịch.
	Budget string
	// StartedAt và EndedAt là mốc thời gian của chiến dịch.
	StartedAt time.Time
	EndedAt   time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// AdSpend là chi phí quảng cáo theo ngày của một nguồn.
//
// Chi phí được nhập theo ngày để hệ thống tính được CPL (chi phí trên mỗi
// lead) và ROI một cách nhất quán với số lead và số khách chuyển đổi trong
// cùng ngày.
type AdSpend struct {
	ID       string
	TreeID   int64
	SourceID int64
	// SpendDate là ngày áp dụng chi phí.
	SpendDate time.Time
	// Amount là số tiền chi phí quảng cáo.
	Amount string
	// Currency là đơn vị tiền tệ.
	Currency string
	// Channel là kênh chạy, để tách chi phí khi một nguồn chạy nhiều kênh.
	Channel   string
	CreatedAt time.Time
}

// CommissionEntry là một bút toán hoa hồng của một nhân sự marketing.
//
// Bút toán là append-only: trạng thái đối soát đi từ PENDING sang APPROVED
// rồi PAID, không bao giờ quay ngược. Mỗi bút toán có mã tham chiếu để
// đối soát với hệ thống kế toán.
type CommissionEntry struct {
	ID     string
	TreeID int64
	// UserID là nhân sự marketing được ghi nhận hoa hồng.
	UserID string
	// Stream là nguồn hoa hồng: RECRUIT, CPA hoặc REVENUE.
	Stream string
	// Reference là mã tham chiếu tới đối tượng gốc: mã nhân sự tuyển dụng,
	// mã khách hàng, hoặc mã giao dịch.
	Reference string
	// Description mô tả ngắn bút toán.
	Description string
	// Amount là giá trị hoa hồng.
	Amount string
	// Currency là đơn vị tiền tệ.
	Currency string
	// Formula là công thức áp dụng, lưu dạng văn bản để đối soát.
	Formula string
	// Status là trạng thái đối soát: PENDING, APPROVED, PAID.
	Status string
	// Period là kỳ đối soát, định dạng YYYY-MM.
	Period string
	// OccurredAt là thời điểm phát sinh bút toán.
	OccurredAt time.Time
	// ApprovedByUserID và ApprovedAt ghi lại người duyệt.
	ApprovedByUserID string
	ApprovedAt       time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// MarketingFunnel là số liệu phễu chuyển đổi của một nguồn trong một khoảng thời gian.
//
// Đây là dữ liệu tổng hợp, không phải bảng gốc: backend đếm trực tiếp từ
// `leads` và `customers` nên không lệch với dữ liệu vận hành.
type MarketingFunnel struct {
	SourceID int64
	// TotalLeads là tổng lead của nguồn.
	TotalLeads int
	// ReachedOut là lead đã được liên hệ (có hoạt động chăm sóc).
	ReachedOut int
	// Learned là lead đã học xong khóa BMDTHH.
	Learned int
	// Deposited là lead đã cọc hoặc mua khóa.
	Deposited int
	// Converted là lead đã chuyển thành khách hàng.
	Converted int
	// OpenedAccount là khách đã mở tài khoản MXV.
	OpenedAccount int
	// Traded là khách đã phát sinh giao dịch lot.
	Traded int
	// TotalSpend là tổng chi phí quảng cáo trong khoảng.
	TotalSpend string
	// TotalRevenue là tổng doanh thu của các khách từ nguồn.
	TotalRevenue string
}

// CPL là chi phí trên mỗi lead.
//
// Trả về 0 khi chưa có lead để tránh chia cho không. Dùng số thập phân dạng
// chuỗi vì tiền tệ phải tuyệt đối chính xác.
func (f MarketingFunnel) CPL() string {
	if f.TotalLeads == 0 {
		return "0"
	}
	return divideDecimal(f.TotalSpend, int64(f.TotalLeads))
}

// CAC là chi phí trên mỗi khách chuyển đổi.
func (f MarketingFunnel) CAC() string {
	if f.Converted == 0 {
		return "0"
	}
	return divideDecimal(f.TotalSpend, int64(f.Converted))
}

// ROI là tỷ lệ doanh thu trên chi phí quảng cáo.
//
// Trả về số phần trăm đã nhân 100, làm tròn 2 chữ số thập phân.
func (f MarketingFunnel) ROI() string {
	return ratioPercent(f.TotalRevenue, f.TotalSpend)
}

// IsValidCampaignStatus kiểm tra trạng thái chiến dịch có hợp lệ không.
func IsValidCampaignStatus(status string) bool {
	switch status {
	case "DRAFT", "RUNNING", "PAUSED", "ENDED":
		return true
	}
	return false
}

// IsValidPeriod kiểm tra kỳ đối soát định dạng YYYY-MM.
func IsValidPeriod(period string) bool {
	if len(period) != 7 || period[4] != '-' {
		return false
	}
	for i, r := range period {
		if i == 4 {
			continue
		}
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// NormalizePeriod chuẩn hoá kỳ đối soát về định dạng YYYY-MM.
//
// Chuỗi rỗng nghĩa là "không lọc theo kỳ".
func NormalizePeriod(period string) (string, error) {
	period = strings.TrimSpace(period)
	if period == "" {
		return "", nil
	}
	if !IsValidPeriod(period) {
		return "", fmt.Errorf("kỳ đối soát phải có dạng YYYY-MM: %w", ErrInvalidInput)
	}
	return period, nil
}
