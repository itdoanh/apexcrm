package domain

import (
	"fmt"
	"strings"
)

// Kiểm tra quyền theo module ở tầng service Thông báo.
//
// Gateway/BFF đã chặn ở tầng edge. Tuy nhiên service phải tự kiểm tra lại:
// nếu ai đó gọi thẳng service (không qua Gateway) thì chỉ service mới là
// ranh giới tin cậy cuối cùng.
//
// Danh mục ở đây phải khớp với `services/iam/internal/domain/manifest.go` và
// `services/iam/internal/domain/capability_module.go`.

const (
	// CapabilityNotificationPolicyConfigure cho phép cấu hình chính sách
	// thông báo.
	CapabilityNotificationPolicyConfigure = "notification.policy.configure"
	// CapabilityNotificationPolicyManageSubordinates cho phép cấu hình chính
	// sách thông báo cho cấp dưới.
	CapabilityNotificationPolicyManageSubordinates = "notification.policy.manage_subordinates"
	// CapabilityNotificationBroadcast cho phép phát thông báo hàng loạt.
	CapabilityNotificationBroadcast = "notification.broadcast"
	// CapabilityModuleNotifications là module thông báo.
	CapabilityModuleNotifications = "module.notifications"
)

// Actor là người gọi API, lấy từ claim của access token do IAM phát hành.
type Actor struct {
	UserID             string
	TreeID             int64
	OrgNodeID          int64
	OrgPath            string
	Level              int
	DepartmentFunction string
	// Capabilities là tập quyền hiệu lực, lấy từ claim `caps` của access
	// token do IAM phát hành.
	//
	// Rỗng nghĩa là token không mang claim `caps`: khi đó service chỉ dựa
	// vào quy tắc cấp bậc và bộ phận trong `Authorize`.
	Capabilities map[string]bool
}

// Can cho biết người gọi có quyền hành động này hay không.
//
// Quyền phải nằm trong claim `caps` VÀ module thông báo phải đang mở.
func (a Actor) Can(capability string) bool {
	if a.Capabilities == nil {
		return false
	}
	if !a.Capabilities[CapabilityModuleNotifications] {
		return false
	}
	return a.Capabilities[capability]
}

// Authorize kiểm tra người gọi có dùng được Trung tâm Thông báo hay không.
//
// Quyền theo nhánh cây và cấp bậc do use case trong service kiểm tra. Ở đây chỉ
// kiểm tra những điều kiện mà mọi endpoint đều cần.
func (a Actor) Authorize() error {
	switch {
	case !IsUUID(a.UserID):
		return fmt.Errorf("mã người dùng không hợp lệ: %w", ErrForbidden)
	case a.TreeID <= 0:
		return fmt.Errorf("người dùng không thuộc cây tổ chức nào: %w", ErrForbidden)
	case !IsOrgPath(a.OrgPath):
		return fmt.Errorf("nhánh tổ chức không hợp lệ: %w", ErrForbidden)
	case a.Level < 1 || a.Level > 6:
		return fmt.Errorf("cấp bậc không được phép truy cập: %w", ErrForbidden)
	}
	return nil
}

// IsManager cho biết người gọi có phải cấp quản lý (cấp 1 đến 5) hay không.
//
// Cấp quản lý mới được đặt chính sách thông báo cho cấp dưới. Nhân viên cấp 6
// chỉ được đặt chính sách cá nhân của chính mình.
func (a Actor) IsManager() bool {
	return a.Level >= 1 && a.Level <= 5
}

// CanManagePath cho biết người gọi có quyền đặt chính sách cho nhánh tổ chức đó.
//
// Quy tắc là quản lý chỉ quản lý được nhánh nằm trong nhánh của mình, và không
// quản lý được nhánh bằng nhánh của mình hoặc nút cha (vì cấp trên đã lo).
func (a Actor) CanManagePath(path string) bool {
	if !IsOrgPath(path) {
		return false
	}
	if path == a.OrgPath {
		return false
	}
	return strings.HasPrefix(path, a.OrgPath+".")
}
