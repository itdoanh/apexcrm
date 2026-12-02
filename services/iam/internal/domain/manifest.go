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
	// CapabilityStatusRead cho phép đọc danh mục trạng thái.
	//
	// Tách riêng khỏi `CapabilitySLAConfigure`: mọi người dùng đã xác thực
	// đều cần biết trạng thái của lead để hiển thị danh sách và cập nhật
	// data. Nếu gộp chung, tắt quyền cấu hình SLA sẽ khiến màn hình CRM
	// không hiện được trạng thái.
	CapabilityStatusRead = "status.read"
	// CapabilityHRManage cho phép quản lý vòng đời nhân sự: kích hoạt hồ sơ
	// (bước 2, việc của HR), cho nghỉ việc, điều chuyển và tái tuyển dụng.
	//
	// Đây là quyền của bộ phận Nhân sự và của CEO. Cấp quản lý khác không
	// có quyền này, vì các thao tác này thay đổi trạng thái hồ sơ ở cấp
	// toàn hệ thống.
	CapabilityHRManage = "hr.manage"
	// CapabilityHRInviteCreate cho phép tạo link mời nhân sự.
	//
	// `yeucau.md` §2.4.B.1: "Chỉ tài khoản từ cấp Trưởng phòng (Level 3)
	// trở lên (hoặc Giám đốc/CEO) mới có nút tạo link mời".
	//
	// Tách riêng khỏi `CapabilityHRManage` vì quyền tạo link mời rộng hơn
	// quyền quản lý vòng đời hồ sơ. Gộp chung sẽ chặn nhầm Trưởng phòng
	// không tạo được link mời cho nhân sự của mình.
	CapabilityHRInviteCreate = "hr.invite.create"
	// CapabilityHRApprove cho phép duyệt hồ sơ nhân sự ở bước 1.
	//
	// `yeucau.md` §2.4.B.1: "Bước duyệt 1 (Duyệt chuyên môn): ... Người này
	// xác nhận 'Đúng người của team tôi' và gán cấp bậc ban đầu", và "Quyền
	// can thiệp: ... các cấp trên trực tiếp trong cùng nhánh cây (Giám đốc
	// khối, CEO) đều có thể xem và duyệt thay".
	CapabilityHRApprove = "hr.approve"
	// CapabilityHRPersonnelManage cho phép xem và sửa hồ sơ nhân sự trong
	// phạm vi quản lý: xem danh sách, xem chi tiết, sửa thông tin hồ sơ và
	// đặt lại mật khẩu.
	//
	// Tách riêng khỏi `CapabilityHRManage` vì các thao tác này giới hạn theo
	// nhánh cây của người thực hiện, nên mọi cấp quản lý đều làm được với
	// nhân sự trong nhánh của mình.
	CapabilityHRPersonnelManage = "hr.personnel.manage"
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
	// CapabilityMarketingManage cho phép quản lý chiến dịch, chi phí quảng cáo
	// và sổ cái hoa hồng 3 nguồn của khối Marketing.
	CapabilityMarketingManage = "marketing.manage"
	// CapabilityCustomerRead cho phép xem danh sách khách hàng.
	CapabilityCustomerRead = "customer.read"
	// CapabilityCustomerConvert cho phép chuyển đổi lead thành khách hàng
	// và ghi nhận giao dịch tài chính.
	CapabilityCustomerConvert = "customer.convert"
	// CapabilityPolicyManage cho phép quản lý ma trận quyền và tính năng.
	//
	// Quyền này tách riêng khỏi `CapabilityOrgTreeManage` vì tắt module cây
	// tổ chức không được làm mất chính màn hình dùng để bật lại quyền.
	CapabilityPolicyManage = "policy.manage"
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
