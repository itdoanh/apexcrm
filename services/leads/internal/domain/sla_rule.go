package domain

import (
	"fmt"
	"strings"
	"time"
)

// Loại hành động tự động của động cơ SLA.
//
// Theo `yeucau.md` §3.4.C, mỗi trạng thái có thể gắn một hoặc nhiều luật SLA.
const (
	SLAActionNotifyOwner       = "NOTIFY_OWNER"
	SLAActionNotifyManager     = "NOTIFY_MANAGER"
	SLAActionAutoReturnToPool  = "AUTO_RETURN_TO_POOL"
	SLAActionAdjustHiddenScore = "ADJUST_HIDDEN_SCORE"
)

// Phạm vi kho đích khi thu hồi lead về kho.
const (
	SLAReturnScopeTeam        = "TEAM"
	SLAReturnScopeDept        = "DEPT"
	SLAReturnScopeBlock       = "BLOCK"
	SLAReturnScopeTree        = "TREE"
	SLAReturnScopeCompanyRoot = "COMPANY_ROOT"
)

// Múi giờ mặc định dùng để tính giờ hành chính.
const SLADefaultTimezone = "Asia/Ho_Chi_Minh"

// SlaRule là một luật SLA: điều kiện kích hoạt và hành động tự động.
//
// Luật SLA có hiệu lực toàn hệ thống, áp dụng cho mọi cây tổ chức, vì vậy
// luật tham chiếu trạng thái bằng mã chữ `status_code` chứ không phải `status_id`.
type SlaRule struct {
	ID int64
	// TreeID là cây tổ chức sở hữu luật SLA này.
	//
	// Mỗi cây có bộ luật SLA riêng (migration 0015). TreeID = 0 là bộ mẫu của
	// hệ thống, dùng để sinh bản sao cho cây mới.
	TreeID int64
	// StatusCode là mã trạng thái mà luật theo dõi.
	StatusCode string
	// CounterStep là bậc đếm cụ thể mà luật áp dụng. Nil nghĩa là áp dụng cho
	// mọi bậc của trạng thái đếm.
	CounterStep *int
	// DurationMinutes là thời gian không có cập nhật mới để kích hoạt luật.
	DurationMinutes int
	// BusinessHoursOnly là true khi chỉ tính trong giờ hành chính.
	BusinessHoursOnly bool
	// Timezone là múi giờ dùng để xác định giờ hành chính.
	Timezone string
	// ActionType là hành động tự động khi luật kích hoạt.
	ActionType string
	// ReturnPoolScope là đích khi thu hồi về kho. Chỉ có ý nghĩa với
	// ActionType = AUTO_RETURN_TO_POOL.
	ReturnPoolScope string
	// HiddenScoreDelta là điểm ẩn cộng/trừ khi điều chỉnh. Chỉ có ý nghĩa với
	// ActionType = ADJUST_HIDDEN_SCORE.
	HiddenScoreDelta *int
	// Priority là thứ tự ưu tiên khi nhiều luật cùng kích hoạt.
	Priority int
	// IsActive cho biết luật còn hiệu lực hay không.
	IsActive         bool
	CreatedByAdminID string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ValidateSLAActionType kiểm tra loại hành động nằm trong danh mục cho phép.
func ValidateSLAActionType(actionType string) error {
	switch actionType {
	case SLAActionNotifyOwner, SLAActionNotifyManager,
		SLAActionAutoReturnToPool, SLAActionAdjustHiddenScore:
		return nil
	}
	return fmt.Errorf("loại hành động SLA không hợp lệ: %w", ErrInvalidInput)
}

// ValidateSLAReturnScope kiểm tra phạm vi kho đích nằm trong danh mục cho phép.
func ValidateSLAReturnScope(scope string) error {
	switch scope {
	case SLAReturnScopeTeam, SLAReturnScopeDept, SLAReturnScopeBlock,
		SLAReturnScopeTree, SLAReturnScopeCompanyRoot:
		return nil
	}
	return fmt.Errorf("phạm vi kho SLA không hợp lệ: %w", ErrInvalidInput)
}

// ValidateSLAParams kiểm tra tham số riêng của từng loại hành động.
//
// Ràng buộc này khớp với `chk_sla_action_params` trong migration 0007: hành động
// thu hồi về kho cần phạm vi kho, hành động điều chỉnh điểm ẩn cần điểm ẩn, và
// hai hành động thông báo không được mang tham số nào.
func ValidateSLAParams(actionType, returnPoolScope string, hiddenScoreDelta *int) error {
	switch actionType {
	case SLAActionAutoReturnToPool:
		if returnPoolScope == "" {
			return fmt.Errorf("hành động thu hồi về kho cần phạm vi kho: %w", ErrInvalidInput)
		}
		if hiddenScoreDelta != nil {
			return fmt.Errorf("hành động thu hồi về kho không được có điểm ẩn: %w", ErrInvalidInput)
		}
	case SLAActionAdjustHiddenScore:
		if hiddenScoreDelta == nil {
			return fmt.Errorf("hành động điều chỉnh điểm ẩn cần điểm ẩn: %w", ErrInvalidInput)
		}
		if *hiddenScoreDelta == 0 {
			return fmt.Errorf("điểm ẩn điều chỉnh không được bằng 0: %w", ErrInvalidInput)
		}
		if *hiddenScoreDelta < -1000 || *hiddenScoreDelta > 1000 {
			return fmt.Errorf("điểm ẩn điều chỉnh nằm ngoài khoảng -1000 đến 1000: %w", ErrInvalidInput)
		}
		if returnPoolScope != "" {
			return fmt.Errorf("hành động điều chỉnh điểm ẩn không được có phạm vi kho: %w", ErrInvalidInput)
		}
	default:
		if returnPoolScope != "" {
			return fmt.Errorf("hành động thông báo không được có phạm vi kho: %w", ErrInvalidInput)
		}
		if hiddenScoreDelta != nil {
			return fmt.Errorf("hành động thông báo không được có điểm ẩn: %w", ErrInvalidInput)
		}
	}
	return nil
}

// ValidateSLATimezone kiểm tra chuỗi múi giờ có dạng IANA hợp lệ không.
//
// Múi giờ sai làm luật SLA kích hoạt sai thời điểm, nên phải từ chối sớm thay
// vì để worker phát hiện lúc chạy.
func ValidateSLATimezone(tz string) error {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return fmt.Errorf("múi giờ không được để trống: %w", ErrInvalidInput)
	}
	// Danh sách rút gọn: đủ các múi giờ dùng trong vận hành nội địa. Kiểm tra
	// đầy đủ nằm ở crate Rust (`doc_mui_gio`) vì Go không có thư viện IANA.
	switch tz {
	case "Asia/Ho_Chi_Minh", "Asia/Singapore", "UTC":
		return nil
	}
	return fmt.Errorf("múi giờ không được hỗ trợ: %w", ErrInvalidInput)
}
