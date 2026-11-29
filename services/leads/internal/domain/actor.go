package domain

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	// LevelStaff là cấp nhân viên (Level 6). Nhân viên chỉ thấy lead do chính mình sở hữu.
	LevelStaff = 6
	// levelMin là cấp cao nhất (CEO). Cấp 1 đến 5 là quản lý, thấy lead trong nhánh cây của mình.
	levelMin = 1
	// DepartmentHR là phòng Nhân sự, bị chặn hoàn toàn khỏi dữ liệu Lead.
	DepartmentHR = "HR"
)

var (
	uuidPattern      = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	ltreePathPattern = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)
)

// IsUUID cho biết chuỗi có đúng định dạng UUID 8-4-4-4-12 hay không.
func IsUUID(s string) bool {
	return uuidPattern.MatchString(s)
}

// Actor là người gọi API, lấy từ claim của access token do IAM phát hành.
type Actor struct {
	UserID             string
	TreeID             int64
	OrgNodeID          int64
	OrgPath            string
	Level              int
	DepartmentFunction string
}

// Authorize kiểm tra người gọi có được phép dùng module Lead không.
// Phòng HR và cấp bậc ngoài 1 đến 6 bị từ chối.
func (a Actor) Authorize() error {
	switch {
	case !IsUUID(a.UserID):
		return fmt.Errorf("mã người dùng không hợp lệ: %w", ErrForbidden)
	case a.TreeID <= 0:
		return fmt.Errorf("người dùng không thuộc cây tổ chức nào: %w", ErrForbidden)
	case !ltreePathPattern.MatchString(a.OrgPath):
		return fmt.Errorf("nhánh tổ chức không hợp lệ: %w", ErrForbidden)
	case a.DepartmentFunction == DepartmentHR:
		return fmt.Errorf("phòng Nhân sự không được truy cập dữ liệu Lead: %w", ErrForbidden)
	case a.Level < levelMin || a.Level > LevelStaff:
		return fmt.Errorf("cấp bậc không được phép truy cập Lead: %w", ErrForbidden)
	}
	return nil
}

// IsStaff cho biết người gọi có phải nhân viên cấp 6 hay không.
func (a Actor) IsStaff() bool {
	return a.Level == LevelStaff
}

// CanAccess áp dụng BOLA guard. Nhân viên cấp 6 chỉ truy cập lead do mình sở hữu.
// Quản lý cấp 1 đến 5 truy cập lead có owner_org_path nằm trong nhánh của mình, cùng cây.
// Phải gọi Authorize trước.
func (a Actor) CanAccess(l Lead) bool {
	if l.TreeID != a.TreeID {
		return false
	}
	if a.IsStaff() {
		return l.OwnerUserID == a.UserID
	}
	return l.OwnerOrgPath == a.OrgPath || strings.HasPrefix(l.OwnerOrgPath, a.OrgPath+".")
}
