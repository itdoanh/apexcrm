package domain

// Quy tắc phân quyền hiển thị cho UI Capability Manifest.
//
// Nguyên tắc: quyền được tính từ cấp bậc và bộ phận của người dùng, không
// hard-code ở tầng giao diện (docs/07 §3.2). Mỗi quyền có một nguồn sự thật
// duy nhất trong hàm này.

// CapabilityFor tính tập quyền hiển thị của một người dùng.
//
// level: cấp bậc 1..6, số càng lớn cấp càng thấp.
// dept: bộ phận của người dùng.
//
// Quy tắc bộ phận theo docs/07 §3.2:
//   - HR không có Data, Kho số và Khách hàng.
//   - Nhân viên nghiệp vụ chỉ thấy phần của mình.
//   - Cấp quản lý thấy thêm phần trong nhánh của mình.
func CapabilityFor(level int, dept string) map[string]bool {
	caps := make(map[string]bool, len(allCapabilities))
	// Khởi tạo đủ khoá với giá trị false để frontend luôn thấy danh mục quyền
	// đầy đủ, không phải đoán quyền nào không có trong bản đồ.
	for _, c := range allCapabilities {
		caps[c] = false
	}

	// Mọi người đều cấu hình được thông báo cá nhân của mình.
	caps[CapabilityNotificationPolicyConfigure] = true

	// Bộ phận được phép thấy dữ liệu nghiệp vụ. HR quản lý nhân sự nên
	// không thấy Data, Kho số và Khách hàng.
	if dept != DepartmentHR {
		caps[CapabilityLeadReadOwn] = true
		caps[CapabilityPoolClaim] = true
		caps[CapabilityPoolReturn] = true
	}

	// Cấp quản lý (L1..L4) xem được lead trong nhánh của mình.
	if CanManage(level) && dept != DepartmentHR {
		caps[CapabilityLeadReadBranch] = true
		caps[CapabilityLeadCreate] = true
		caps[CapabilityLeadAssign] = true
	}

	// CEO (L1) và Giám đốc (L2) xem được toàn bộ cây.
	if level <= 2 && dept != DepartmentHR {
		caps[CapabilityLeadReadAll] = true
	}

	// Cấu hình chính sách phân bổ và phạm vi kho số: cấp quản lý trở lên,
	// trừ HR vì HR không quản lý phân bổ data.
	if CanManage(level) && dept != DepartmentHR {
		caps[CapabilityDistributionConfigure] = true
		caps[CapabilityPoolScopeConfigure] = true
	}

	// HR quản lý vòng đời nhân sự và cây tổ chức.
	if dept == DepartmentHR {
		caps[CapabilityHRManage] = true
		caps[CapabilityOrgTreeManage] = true
	}

	// Luật SLA là quy trình vận hành chung: CEO cấu hình, HR duy trì.
	if level == MinLevel || dept == DepartmentHR {
		caps[CapabilitySLAConfigure] = true
	}

	// Thông báo hàng loạt và chính sách thông báo cho tuyển dưới: cấp quản lý.
	if CanManage(level) {
		caps[CapabilityNotificationBroadcast] = true
		caps[CapabilityNotificationPolicyManageSubordinates] = true
	}

	// Tra cứu nhật ký kiểm toán: CEO, HR và vận hành.
	if level == MinLevel || dept == DepartmentHR || dept == DepartmentOperations {
		caps[CapabilityAuditInspect] = true
	}

	// Quản lý cây tổ chức và cờ tính năng: CEO và HR.
	if level == MinLevel || dept == DepartmentHR {
		caps[CapabilityOrgTreeManage] = true
	}

	return caps
}

// allCapabilities là danh mục capability đầy đủ, dùng để manifest luôn trả
// về đủ khoá (giá trị false nếu không có quyền) để frontend không phải đoán.
var allCapabilities = []string{
	CapabilityLeadReadOwn,
	CapabilityLeadReadBranch,
	CapabilityLeadReadAll,
	CapabilityLeadCreate,
	CapabilityLeadAssign,
	CapabilityPoolClaim,
	CapabilityPoolReturn,
	CapabilityPoolScopeConfigure,
	CapabilityDistributionConfigure,
	CapabilitySLAConfigure,
	CapabilityHRManage,
	CapabilityNotificationPolicyConfigure,
	CapabilityNotificationPolicyManageSubordinates,
	CapabilityNotificationBroadcast,
	CapabilityAuditInspect,
	CapabilityOrgTreeManage,
}

// NavigationFor trả về các mục menu mà người dùng được phép thấy.
//
// Menu chỉ hiển thị khi quyền tương ứng có hiệu lực. Không có nhánh nào
// hiển thị "readonly" cho người thiếu quyền (docs/07 §3.2).
func NavigationFor(caps map[string]bool, portal string) []NavigationItem {
	items := make([]NavigationItem, 0, 16)
	add := func(key, label, href, icon string, required ...string) {
		for _, r := range required {
			if !caps[r] {
				return
			}
		}
		items = append(items, NavigationItem{Key: key, Label: label, Href: href, Icon: icon})
	}

	if portal == PortalAdmin {
		add("admin.overview", "Tổng quan", "/admin", "layout-dashboard")
		add("admin.statuses", "Trạng thái & Luật SLA", "/admin/statuses", "list-checks", CapabilitySLAConfigure)
		add("admin.audit", "Nhật ký kiểm toán", "/admin/audit", "scroll-text", CapabilityAuditInspect)
		add("admin.broadcast", "Phát thông báo & Bảo trì", "/admin/notifications", "megaphone", CapabilityNotificationBroadcast)
		add("admin.org", "Cây tổ chức", "/admin/org", "network", CapabilityOrgTreeManage)
		add("admin.flags", "Cờ tính năng", "/admin/feature-flags", "toggle-right", CapabilityOrgTreeManage)
		add("admin.notifications", "Thông báo", "/admin/notifications/inbox", "bell")
		return items
	}

	// Business CRM Portal.
	add("crm.overview", "Tổng quan", "/crm", "layout-dashboard")
	add("crm.leads.mine", "Data của tôi", "/crm/leads", "users", CapabilityLeadReadOwn)
	add("crm.leads.branch", "Data nhánh", "/crm/leads/branch", "git-branch", CapabilityLeadReadBranch)
	add("crm.pool", "Kho số", "/crm/pool", "inbox", CapabilityPoolClaim)
	add("crm.distribution", "Phân bổ data", "/crm/distribution", "shuffle", CapabilityDistributionConfigure)
	add("crm.org", "Cây tổ chức", "/crm/org", "network", CapabilityOrgTreeManage)
	add("crm.customers", "Khách hàng", "/crm/customers", "contact", CapabilityLeadReadOwn)
	add("crm.notifications", "Thông báo", "/crm/notifications", "bell")
	return items
}

// Cổng đăng nhập. Tách hai cổng là nguyên tắc Strict Identity Separation.
const (
	// PortalCRM là Business CRM Portal.
	PortalCRM = "crm"
	// PortalAdmin là System Admin Portal.
	PortalAdmin = "admin"
)

// PortalFor xác định cổng mà người dùng đăng nhập.
//
// Cổng Admin dành cho CEO và HR của cây, vì đó là hai bộ phận cấu hình được
// chính sách phân bổ, luật SLA và cây tổ chức. Nhân viên nghiệp vụ và các
// bộ phận khác chỉ dùng Business Portal.
func PortalFor(level int, dept string) string {
	if level == MinLevel || dept == DepartmentHR {
		return PortalAdmin
	}
	return PortalCRM
}
