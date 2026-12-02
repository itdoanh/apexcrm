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
	caps := make(map[string]bool, len(actionCapabilities))
	// Khởi tạo đủ khoá với giá trị false để frontend luôn thấy danh mục quyền
	// đầy đủ, không phải đoán quyền nào không có trong bản đồ.
	for _, c := range actionCapabilities {
		caps[c] = false
	}

	// Mọi người đều cấu hình được thông báo cá nhân của mình.
	caps[CapabilityNotificationPolicyConfigure] = true

	// Mọi người đều đọc được danh mục trạng thái: đó là dữ liệu dùng chung
	// toàn hệ thống, màn hình CRM cần hiển thị trạng thái của lead.
	caps[CapabilityStatusRead] = true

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
	//
	// Điều kiện `CanManage` khớp với kiểm tra ở tầng service: mọi thao tác
	// vòng đời nhân sự đều yêu cầu người thực hiện là cấp quản lý đang hoạt
	// động (`requireManager`). HR ở cấp 6 (nhân viên) không có quyền này.
	if dept == DepartmentHR && CanManage(level) {
		caps[CapabilityHRManage] = true
		caps[CapabilityOrgTreeManage] = true
	}

	// Tạo link mời, duyệt hồ sơ bước 1 và quản lý hồ sơ trong nhánh: mọi cấp
	// quản lý (L1..L4).
	//
	// `yeucau.md` §2.4.B.1: chỉ cấp Trưởng phòng (L3) trở lên mới có nút
	// tạo link mời, và các cấp trên trong cùng nhánh đều duyệt thay được.
	// Vì vậy cấp quản lý ở mọi bộ phận đều có ba quyền này, kể cả khi bộ
	// phận của họ không phải HR.
	//
	// Ba quyền tách riêng vì phạm vi nghiệp vụ khác nhau:
	//   - `hr.invite.create`: sinh link mời (chỉ cần quyền quản lý).
	//   - `hr.approve`: duyệt bước 1 (chỉ cần quyền quản lý).
	//   - `hr.personnel.manage`: xem/sửa hồ sơ, giới hạn theo nhánh của
	//     người thực hiện.
	if CanManage(level) {
		caps[CapabilityHRInviteCreate] = true
		caps[CapabilityHRApprove] = true
		caps[CapabilityHRPersonnelManage] = true
	}

	// CEO quản lý được vòng đời nhân sự toàn hệ thống: kích hoạt hồ sơ, cho
	// nghỉ việc, tái tuyển dụng và điều chuyển. Cấp quản lý khác không có
	// quyền này, vì đó là thao tác thay đổi trạng thái hồ sơ toàn hệ thống.
	//
	// `yeucau.md` §2.4.B.1 "Quyền can thiệp": các cấp trên trực tiếp trong
	// cùng nhánh cây (Giám đốc khối, CEO) đều có thể xem và duyệt thay khi
	// bộ phận Nhân sự vắng mặt. Vì vậy CEO có `hr.manage` dù không thuộc
	// bộ phận HR.
	if level == MinLevel {
		caps[CapabilityHRManage] = true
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

	// Module Marketing: chiến dịch, chi phí quảng cáo và sổ cái hoa hồng.
	//
	// Khối Marketing quản lý được, và cấp quản lý (L1..L4) xem được để chốt
	// hoa hồng tổng hợp cuối tháng.
	if dept == DepartmentMarketing || CanManage(level) {
		caps[CapabilityMarketingManage] = true
	}

	// Khách hàng: xem danh sách khách hàng và chuyển đổi lead thành khách
	// hàng. Cùng phạm vi với quyền xem lead của chính mình.
	if dept != DepartmentHR {
		caps[CapabilityCustomerRead] = true
		caps[CapabilityCustomerConvert] = true
	}

	// Quản trị ma trận quyền: CEO và HR. Cấp quản lý khác không được bật tắt
	// quyền cho cả cây hay cho tài khoản khác.
	if level == MinLevel || dept == DepartmentHR {
		caps[CapabilityPolicyManage] = true
	}

	// Mở module theo quyền hành động đang có, rồi tắt các quyền hành động
	// của module đang đóng.
	//
	// Thứ tự này quan trọng: quyền module được tính từ quyền hành động,
	// rồi module đóng mới tắt ngược lại các quyền hành động của nó.
	ApplyModuleDefaults(caps)
	ApplyModuleGates(caps)

	return caps
}

// actionCapabilities là danh mục quyền HÀNH ĐỘNG, dùng để manifest luôn trả
// về đủ khoá (giá trị false nếu không có quyền) để frontend không phải đoán.
//
// Quyền module không nằm trong danh sách này: quyền module được tính từ
// quyền hành động, không phải cấp trực tiếp theo cấp bậc.
var actionCapabilities = []string{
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
	CapabilityStatusRead,
	CapabilityHRManage,
	CapabilityHRInviteCreate,
	CapabilityHRApprove,
	CapabilityHRPersonnelManage,
	CapabilityNotificationPolicyConfigure,
	CapabilityNotificationPolicyManageSubordinates,
	CapabilityNotificationBroadcast,
	CapabilityAuditInspect,
	CapabilityOrgTreeManage,
	CapabilityMarketingManage,
	CapabilityCustomerRead,
	CapabilityCustomerConvert,
	CapabilityPolicyManage,
}

// allCapabilities là danh mục capability đầy đủ: quyền hành động và quyền
// module.
//
// Đây là bộ mã duy nhất được phép ghi vào bảng cấp quyền. Ghi mã ngoài bộ
// này sẽ tạo ra quyền "ma" không bao giờ được hiển thị.
var allCapabilities = func() []string {
	ketQua := make([]string, 0, len(actionCapabilities)+len(capabilityModules))
	ketQua = append(ketQua, actionCapabilities...)
	for _, m := range capabilityModules {
		ketQua = append(ketQua, m.Code)
	}
	return ketQua
}()

// IsKnownCapability kiểm tra mã quyền có nằm trong danh mục hay không.
//
// Dùng để chặn ghi bản ghi cấp quyền với mã lạ: bảng cấp quyền phải dùng
// đúng bộ mã, nếu không sẽ có quyền "ma" không bao giờ được hiển thị.
func IsKnownCapability(capability string) bool {
	for _, c := range allCapabilities {
		if c == capability {
			return true
		}
	}
	return false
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
		add("admin.accounts", "Quản lý Tài khoản", "/admin/users", "users", CapabilityHRPersonnelManage)
		add("admin.policy", "Ma trận quyền & Tính năng", "/admin/capabilities", "shield-check", CapabilityPolicyManage)
		add("admin.statuses", "Trạng thái & Luật SLA", "/admin/statuses", "list-checks", CapabilitySLAConfigure)
		add("admin.audit", "Nhật ký kiểm toán", "/admin/audit", "scroll-text", CapabilityAuditInspect)
		add("admin.broadcast", "Phát thông báo & Bảo trì", "/admin/broadcasts", "megaphone", CapabilityNotificationBroadcast)
		add("admin.org", "Cây tổ chức", "/admin/org", "network", CapabilityOrgTreeManage)
		add("admin.flags", "Cờ tính năng", "/admin/feature-flags", "toggle-right", CapabilityOrgTreeManage)
		add("admin.distribution", "Phân bổ Data & Khóa xuyên tầng", "/admin/distribution", "shuffle", CapabilityDistributionConfigure)
		add("admin.marketing", "Marketing & Hoa hồng", "/admin/marketing", "trending-up", CapabilityMarketingManage)
		add("admin.notifications", "Thông báo", "/admin/notifications", "bell")
		return items
	}

	// Business CRM Portal.
	add("crm.overview", "Tổng quan", "/crm", "layout-dashboard")
	add("crm.leads.mine", "Data của tôi", "/crm/leads", "users", CapabilityLeadReadOwn)
	add("crm.leads.branch", "Data nhánh", "/crm/leads/branch", "git-branch", CapabilityLeadReadBranch)
	add("crm.pool", "Kho số", "/crm/pool", "inbox", CapabilityPoolClaim)
	add("crm.distribution", "Phân bổ data", "/crm/distribution", "shuffle", CapabilityDistributionConfigure)
	// Hộp thư chờ chia thủ công.
	//
	// `yeucau.md` §3.2.A: cấp nào KHÔNG bật tự động chia thì data dừng lại ở
	// cấp đó, có thông báo cho quản lý và có phần giao cho cấp dưới hoặc
	// nhân viên. Mục này là nơi làm việc đó.
	//
	// Điều kiện hiển thị là `lead.read.branch`: cấp quản lý L1..L5 đọc được
	// hộp thư trong nhánh của mình. Nhân viên L6 không có hộp thư riêng.
	add("crm.holds", "Hộp thư chờ chia", "/crm/distribution/queue", "inbox", CapabilityLeadReadBranch)
	add("crm.org", "Cây tổ chức", "/crm/org", "network", CapabilityOrgTreeManage)
	add("crm.customers", "Khách hàng", "/crm/customers", "contact", CapabilityCustomerRead)
	add("crm.accounts", "Quản lý Tài khoản", "/crm/users", "users", CapabilityHRPersonnelManage)
	add("crm.marketing", "Marketing & Hoa hồng", "/crm/marketing", "trending-up", CapabilityMarketingManage)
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
