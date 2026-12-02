// Package domain chứa quy tắc nghiệp vụ IAM. Package này không import hạ tầng.
package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Status là trạng thái vòng đời của một tài khoản nghiệp vụ.
type Status string

const (
	StatusNew                 Status = "NEW"
	StatusPendingDeptApproval Status = "PENDING_DEPT_APPROVAL"
	StatusPendingHRApproval   Status = "PENDING_HR_APPROVAL"
	StatusActive              Status = "ACTIVE"
	StatusInactive            Status = "INACTIVE"
)

const (
	// MinLevel là cấp cao nhất (CEO). Số càng lớn, cấp càng thấp.
	MinLevel = 1
	// MaxLevel là cấp thấp nhất.
	MaxLevel = 6
	// MaxManagerLevel là cấp thấp nhất còn được tạo link mời và duyệt (Trưởng phòng trở lên).
	MaxManagerLevel = 4
)

var (
	ErrInvalidTransition = errors.New("chuyển trạng thái không hợp lệ")
	ErrForbidden         = errors.New("không có quyền thực hiện thao tác này")
	ErrNotFound          = errors.New("không tìm thấy dữ liệu")
	ErrConflict          = errors.New("dữ liệu xung đột")
	ErrInvalidInput      = errors.New("dữ liệu đầu vào không hợp lệ")
	ErrInviteUnusable    = errors.New("link mời không còn hiệu lực")
)

var allowedTransitions = map[Status][]Status{
	StatusNew:                 {StatusPendingDeptApproval, StatusActive},
	StatusPendingDeptApproval: {StatusPendingHRApproval, StatusActive},
	StatusPendingHRApproval:   {StatusActive},
	StatusActive:              {StatusInactive},
	StatusInactive:            {StatusActive},
}

// ValidateTransition trả lỗi nếu không được phép chuyển từ 'from' sang 'to'.
func ValidateTransition(from, to Status) error {
	for _, next := range allowedTransitions[from] {
		if next == to {
			return nil
		}
	}
	return fmt.Errorf("%w: từ %s sang %s", ErrInvalidTransition, from, to)
}

// IsValidLevel kiểm tra cấp bậc nằm trong khoảng 1..6.
func IsValidLevel(level int) bool {
	return level >= MinLevel && level <= MaxLevel
}

// CanManage cho biết cấp bậc có quyền tạo link mời và duyệt hồ sơ (cấp 1..4).
func CanManage(level int) bool {
	return level >= MinLevel && level <= MaxManagerLevel
}

// LevelCode trả mã cấp bậc dạng L1..L6.
func LevelCode(level int) string {
	return fmt.Sprintf("L%d", level)
}

// IsValidStatus kiểm tra mã trạng thái có nằm trong danh mục vòng đời hay không.
func IsValidStatus(s string) bool {
	switch Status(s) {
	case StatusNew, StatusPendingDeptApproval, StatusPendingHRApproval,
		StatusActive, StatusInactive:
		return true
	}
	return false
}

// IsAncestorPath cho biết ancestor là tổ tiên hoặc chính path.
func IsAncestorPath(ancestor, path string) bool {
	if ancestor == "" || path == "" {
		return false
	}
	return path == ancestor || strings.HasPrefix(path, ancestor+".")
}

// IsValidOrgPath kiểm tra nhãn ltree: mỗi nhãn gồm chữ thường, số hoặc gạch dưới.
func IsValidOrgPath(path string) bool {
	if path == "" {
		return false
	}
	for _, label := range strings.Split(path, ".") {
		if label == "" {
			return false
		}
		for _, r := range label {
			isLower := r >= 'a' && r <= 'z'
			isDigit := r >= '0' && r <= '9'
			if !isLower && !isDigit && r != '_' {
				return false
			}
		}
	}
	return true
}
