package domain

import (
	"fmt"
	"strings"
	"time"
)

// Nhóm trạng thái. Theo `yeucau.md` §3.4.B và `docs/04` §2.3.
const (
	StatusGroupContactAttempt = "CONTACT_ATTEMPT"
	StatusGroupQualification  = "QUALIFICATION"
	StatusGroupConversion     = "CONVERSION"
)

// Ràng buộc của trạng thái đếm "Không nghe máy".
const (
	// CounterStatusMaxCounterMặcĐịnh là trần đếm khi Admin không cấu hình.
	CounterStatusMaxCounterMặcĐịnh = 3
)

// Status là một trạng thái trong danh mục trạng thái động.
//
// Danh mục này do quản trị viên quản lý: thêm, sửa, sắp xếp và ẩn trạng thái
// của **từng cây tổ chức** (`yeucau.md` §3.4.B).
//
// Mỗi cây có bộ trạng thái riêng: cùng một mã trạng thái có thể mang nghĩa
// khác nhau giữa các cây (migration 0015). Vì vậy `TreeID` là một phần của
// danh tính trạng thái, không phải thông tin để hiển thị.
type Status struct {
	ID int64
	// TreeID là cây tổ chức sở hữu trạng thái này.
	//
	// TreeID = 0 là cây mặc định của hệ thống: nơi lưu bộ mẫu để sinh bản
	// sao cho cây mới, và nơi lưu dữ liệu tồn đọng từ trước khi cây tồn tại.
	TreeID             int64
	Code               string
	Name               string
	Group              string
	DisplayOrder       int
	DisplayColor       string
	IsConversionStatus bool
	IsCounterStatus    bool
	// MaxCounter là trần số lần đếm. Nil nghĩa là trạng thái không đếm.
	MaxCounter *int
	// MinIntervalMinutes là khoảng cách tối thiểu giữa hai lần bấm cùng trạng thái
	// đếm trong một chu kỳ sở hữu. Cơ chế chống gian lận do Admin cấu hình.
	MinIntervalMinutes int
	IsActive           bool
	CreatedByAdminID   string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// IsCounter cho biết trạng thái này có phải trạng thái đếm hay không.
func (s Status) IsCounter() bool {
	return s.IsCounterStatus
}

// ValidateStatusCode kiểm tra mã trạng thái đúng định dạng SNAKE_CASE.
func ValidateStatusCode(code string) error {
	code = strings.TrimSpace(code)
	if !codePattern.MatchString(code) {
		return fmt.Errorf("mã trạng thái phải gồm chữ in hoa, chữ số hoặc dấu gạch dưới, tối đa 64 ký tự: %w", ErrInvalidInput)
	}
	return nil
}

// ValidateStatusName kiểm tra tên trạng thái không rỗng và không vượt độ dài cột.
func ValidateStatusName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("tên trạng thái không được để trống: %w", ErrInvalidInput)
	}
	if len([]rune(name)) > 100 {
		return fmt.Errorf("tên trạng thái tối đa 100 ký tự: %w", ErrInvalidInput)
	}
	return nil
}

// ValidateStatusGroup kiểm tra nhóm trạng thái nằm trong danh mục cho phép.
func ValidateStatusGroup(group string) error {
	switch group {
	case StatusGroupContactAttempt, StatusGroupQualification, StatusGroupConversion:
		return nil
	}
	return fmt.Errorf("nhóm trạng thái không hợp lệ: %w", ErrInvalidInput)
}

// ValidateCounterConfig kiểm tra cấu hình của trạng thái đếm.
//
// Trạng thái đếm bắt buộc có trần số lần. Trạng thái không đếm thì không được có
// trần, để tránh cấu hình thừa gây hiểu nhầm trong màn hình quản trị.
func ValidateCounterConfig(isCounter bool, maxCounter *int, minIntervalMinutes int) error {
	if isCounter {
		if maxCounter == nil {
			return fmt.Errorf("trạng thái đếm phải có trần số lần: %w", ErrInvalidInput)
		}
		if *maxCounter <= 0 {
			return fmt.Errorf("trần số lần phải lớn hơn 0: %w", ErrInvalidInput)
		}
	} else if maxCounter != nil {
		return fmt.Errorf("trạng thái không đếm thì không được đặt trần số lần: %w", ErrInvalidInput)
	}
	if minIntervalMinutes < 0 {
		return fmt.Errorf("khoảng cách tối thiểu không được âm: %w", ErrInvalidInput)
	}
	return nil
}

// CounterLabel là nhãn hiển thị động của trạng thái đếm, ví dụ "Không nghe máy - Lần 2".
//
// `yeucau.md` §3.4.B yêu cầu hệ thống tự động đánh dấu "Không nghe máy - Lần 1",
// lần tiếp theo tự nhảy "Lần 2", "Lần 3" với nhãn động rõ ràng.
func CounterLabel(statusName string, step int) string {
	if step <= 0 {
		return statusName
	}
	return fmt.Sprintf("%s - Lần %d", statusName, step)
}
