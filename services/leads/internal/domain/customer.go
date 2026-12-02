package domain

import (
	"fmt"
	"strings"
	"time"
)

// Loại giao dịch tài chính của khách hàng.
//
// Theo `yeucau.md` §5.3, bảng `customer_transactions` có cột `tx_type` với các
// giá trị này.
const (
	TxTypeCourseDeposit  = "COURSE_DEPOSIT"
	TxTypeCourseFull     = "COURSE_FULL"
	TxTypeMarginDeposit  = "MARGIN_DEPOSIT"
	TxTypeMarginWithdraw = "MARGIN_WITHDRAW"
	TxTypeTradingLotFee  = "TRADING_LOT_FEE"
)

// Trạng thái đối soát của giao dịch.
const (
	VerifyStatusPending  = "PENDING"
	VerifyStatusVerified = "VERIFIED"
	VerifyStatusRejected = "REJECTED"
)

// Customer là một khách hàng đã chuyển đổi từ lead.
//
// Cùng cấu trúc bảo vệ dữ liệu như lead: SĐT chỉ tồn tại dưới dạng mã hoá và
// chỉ mục HMAC, không bao giờ lưu bản rõ.
type Customer struct {
	ID     string
	TreeID int64
	// OriginLeadID là lead đầu tiên tạo ra khách hàng này. Rỗng khi khách hàng
	// đến từ nguồn khác.
	OriginLeadID string
	// CustomerCode là mã nghiệp vụ dạng KH-YYYYMM-XXXXX.
	CustomerCode       string
	FullName           string
	PhoneEncrypted     []byte
	PhoneHash          []byte
	PhoneMasked        string
	MXVAccountCode     string
	CQGAccountCode     string
	PrimarySalesUserID string
	// OwnerOrgPath là nhánh ltree của chủ sở hữu tại thời điểm chuyển đổi.
	//
	// Dùng để áp dụng BOLA guard khi đọc danh sách khách hàng: cấp quản lý
	// chỉ thấy khách hàng có nhánh nằm trong nhánh của mình. Rỗng khi khách
	// hàng đến từ nguồn khác, không gắn với một nút nào.
	OwnerOrgPath string
	// MarketingOwnerID là người marketing giới thiệu, dùng cho hoa hồng nguồn 2
	// và nguồn 3.
	MarketingOwnerID     string
	TotalCourseRevenue   string
	TotalMarginDeposited string
	TotalLotsTraded      string
	CustomerTier         string
	ConvertedAt          time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// CustomerTransaction là một giao dịch tài chính của khách hàng.
//
// Số tiền và khối lượng lô được giữ dạng chuỗi thập phân vì cột trong DB là
// NUMERIC: chuyển sang float sẽ làm mất chính xác đến đồng.
type CustomerTransaction struct {
	ID               string
	CustomerID       string
	LeadID           string
	TxType           string
	Amount           string
	Currency         string
	LotVolume        string
	EvidenceS3Key    string
	RecordedByUserID string
	VerifiedByUserID string
	VerifyStatus     string
	OccurredAt       time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ValidateTxType kiểm tra loại giao dịch nằm trong danh mục cho phép.
func ValidateTxType(txType string) error {
	switch txType {
	case TxTypeCourseDeposit, TxTypeCourseFull, TxTypeMarginDeposit,
		TxTypeMarginWithdraw, TxTypeTradingLotFee:
		return nil
	}
	return fmt.Errorf("loại giao dịch không hợp lệ: %w", ErrInvalidInput)
}

// ValidateCurrency kiểm tra mã tiền tệ.
//
// `yeucau.md` §3.4.D chỉ nêu VND và USD, nên chỉ hai mã này được chấp nhận.
func ValidateCurrency(currency string) error {
	switch currency {
	case "VND", "USD":
		return nil
	}
	return fmt.Errorf("đơn vị tiền tệ không hợp lệ: %w", ErrInvalidInput)
}

// ValidateAmount kiểm tra một chuỗi số tiền thập phân.
//
// Số tiền được nhận dạng bằng chuỗi để không đi qua float: float64 chỉ giữ
// chính xác 15-16 chữ số có nghĩa, còn yêu cầu là chính xác tuyệt đối
// (`yeucau.md` §3.4.D). Chuỗi phải là số thập phân không âm, tối đa 18 chữ số
// phần nguyên và 2 chữ số phần thập phân, đúng khoảng NUMERIC(18,2).
func ValidateAmount(amount string) error {
	amount = strings.TrimSpace(amount)
	if amount == "" {
		return fmt.Errorf("số tiền không được để trống: %w", ErrInvalidInput)
	}
	if strings.ContainsAny(amount, "eE") {
		return fmt.Errorf("số tiền không được dùng ký hiệu khoa học: %w", ErrInvalidInput)
	}
	parts := strings.Split(amount, ".")
	if len(parts) > 2 {
		return fmt.Errorf("số tiền không hợp lệ: %w", ErrInvalidInput)
	}
	phan_nguyen := parts[0]
	if phan_nguyen == "" {
		phan_nguyen = "0"
	}
	if len(phan_nguyen) > 18 {
		return fmt.Errorf("số tiền vượt quá 18 chữ số phần nguyên: %w", ErrInvalidInput)
	}
	for _, r := range phan_nguyen {
		if r < '0' || r > '9' {
			return fmt.Errorf("số tiền không hợp lệ: %w", ErrInvalidInput)
		}
	}
	if len(parts) == 2 {
		if len(parts[1]) > 2 {
			return fmt.Errorf("số tiền tối đa 2 chữ số phần thập phân: %w", ErrInvalidInput)
		}
		for _, r := range parts[1] {
			if r < '0' || r > '9' {
				return fmt.Errorf("số tiền không hợp lệ: %w", ErrInvalidInput)
			}
		}
	}
	return nil
}
