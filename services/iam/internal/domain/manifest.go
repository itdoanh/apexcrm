// Package domain chứa quy tắc nghiệp vụ IAM. Package này không import hạ tầng.
package domain

// Capability là quyền mà giao diện kiểm tra trước khi hiển thị chức năng.
//
// Manifest là nguồn sự thật cho quyền hiển thị. Frontend không được tự suy
// luận quyền từ cấp bậc hay bộ phận (docs/07 §3.2).
const (
	// CapabilityLeadReadOwn cho phép xem lead của chính mình.
	CapabilityLeadReadOwn = "lead.read.own"
	// CapabilityLeadReadBranch cho phép xem lead trong nhánh tổ chức của mình.
	CapabilityLeadReadBranch = "lead.read.branch"
	// CapabilityLeadReadAll cho phép xem toàn bộ lead của cây.
	CapabilityLeadReadAll = "lead.read.all"
	// CapabilityLeadCreate cho phép tạo lead.
	CapabilityLeadCreate = "lead.create"
	// CapabilityLeadAssign cho phép chia data thủ công.
	CapabilityLeadAssign = "lead.assign"
	// CapabilityPoolClaim cho phép nhận số từ kho số.
	CapabilityPoolClaim = "pool.claim"
	// CapabilityPoolReturn cho phép trả số về kho số.
	CapabilityPoolReturn = "pool.return"
	// CapabilityPoolScopeConfigure cho phép cấu hình phạm vi kho số.
	CapabilityPoolScopeConfigure = "pool.scope.configure"
	// CapabilityDistributionConfigure cho phép cấu hình chính sách phân bổ.
	CapabilityDistributionConfigure = "distribution.configure"
	// CapabilitySLAConfigure cho phép cấu hình luật SLA và trạng thái động.
	CapabilitySLAConfigure = "sla.rule.configure"
	// CapabilityHRManage cho phép quản lý vòng đời nhân sự.
	CapabilityHRManage = "hr.manage"
	// CapabilityNotificationPolicyConfigure cho phép cấu hình chính sách thông báo
	// của chính mình.
	CapabilityNotificationPolicyConfigure = "notification.policy.configure"
	// CapabilityNotificationPolicyManageSubordinates cho phép cấu hình chính sách
	// thông báo cho cấp dưới.
	CapabilityNotificationPolicyManageSubordinates = "notification.policy.manage_subordinates"
	// CapabilityNotificationBroadcast cho phép phát thông báo hàng loạt.
	CapabilityNotificationBroadcast = "notification.broadcast"
	// CapabilityAuditInspect cho phép tra cứu nhật ký kiểm toán.
	CapabilityAuditInspect = "audit.inspect"
	// CapabilityOrgTreeManage cho phép quản lý cây tổ chức và cờ tính năng.
	CapabilityOrgTreeManage = "org.tree.manage"
)

// NavigationItem là một mục trên thanh điều hướng mà giao diện sẽ hiển thị.
type NavigationItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Href  string `json:"href"`
	Icon  string `json:"icon"`
}

// ManifestUser là thông tin người dùng trong manifest.
type ManifestUser struct {
	ID                 string `json:"id"`
	Level              int    `json:"level"`
	LevelCode          string `json:"level_code"`
	DepartmentFunction string `json:"department_function"`
	OrgPath            string `json:"org_path"`
	EmployeeCode       string `json:"employee_code"`
	FullName           string `json:"full_name"`
}

// Manifest là tài liệu quyền hiển thị do backend sinh ra.
//
// Theo docs/07 §4, frontend đọc manifest để dựng menu, kiểm tra quyền và
// biết cờ tính năng. Frontend không hard-code phân quyền theo cấp bậc.
type Manifest struct {
	// Portal là cổng đang hoạt động: "crm" cho Business Portal, "admin" cho System Admin Portal.
	Portal string `json:"portal"`
	// User là thông tin người đang đăng nhập.
	User ManifestUser `json:"user"`
	// Navigation là danh sách mục menu đã được lọc theo quyền.
	Navigation []NavigationItem `json:"navigation"`
	// Permissions là bản đồ quyền, khóa là mã capability.
	Permissions map[string]bool `json:"permissions"`
	// FeatureFlags là bản đồ cờ tính năng đang mở.
	FeatureFlags map[string]bool `json:"feature_flags"`
	// Density là chế độ mật độ bảng: "compact" hoặc "comfortable".
	Density string `json:"density"`
}

// Can cho biết người dùng có quyền capability hay không.
func (m Manifest) Can(capability string) bool {
	return m.Permissions[capability]
}

// IsFeatureEnabled cho biết cờ tính năng có đang mở hay không.
func (m Manifest) IsFeatureEnabled(key string) bool {
	return m.FeatureFlags[key]
}

// Mật độ bảng theo docs/07 §2.4.
const (
	DensityCompact     = "compact"
	DensityComfortable = "comfortable"
)

// IsValidDensity kiểm tra chế độ mật độ có hợp lệ hay không.
func IsValidDensity(d string) bool {
	return d == DensityCompact || d == DensityComfortable
}

// DirectoryEntry là một mục tra cứu danh bạ nội bộ.
//
// Theo yeucau.md §9.2, endpoint này chỉ trả thông tin công khai trong tổ chức.
// Tuyệt đối không trả SĐT, email hay thông tin nhạy cảm nào.
type DirectoryEntry struct {
	UserID       string `json:"user_id"`
	EmployeeCode string `json:"employee_code"`
	FullName     string `json:"full_name"`
	Title        string `json:"title"`
	OrgNodeName  string `json:"org_node_name"`
}
