package domain

// Danh mục module (chức năng) của hệ thống.
//
// Yêu cầu người dùng: "Admin có thể bật tắt mọi chức năng chi tiết toàn cây
// hay từng acc. Ví dụ có thể tắt phần kinh doanh thì cả cấp đó hoặc cả cây
// hoặc những cấp được chọn hoặc những acc được chọn sẽ không thấy phần đó nữa,
// tương tự với mọi phần".
//
// Vì vậy quyền được chia làm hai tầng:
//
//   - Quyền hành động (atom): ví dụ `lead.read.own`, `pool.claim`,
//     `marketing.manage`. Tắt riêng từng quyền này.
//   - Quyền module: ví dụ `module.sales`, `module.pool`. Tắt cả module, mọi
//     quyền hành động thuộc module đó bị tắt theo.
//
// Mỗi quyền module là MỘT capability thật trong danh mục, nên có thể ghi
// bản ghi GRANT/DENY cho nó ở mọi phạm vi (toàn cây, nút, tài khoản) giống
// như quyền hành động.
//
// Nguồn sự thật duy nhất cho danh mục nằm ở file này. Backend trả danh mục
// này cho giao diện qua endpoint `/api/v1/capabilities/catalog`, nên frontend
// không tự chế danh sách module.

const (
	// CapabilityModuleSales là module kinh doanh: data (lead), tạo lead,
	// chia data và khách hàng.
	CapabilityModuleSales = "module.sales"
	// CapabilityModulePool là module kho số.
	CapabilityModulePool = "module.pool"
	// CapabilityModuleDistribution là module phân bổ data.
	CapabilityModuleDistribution = "module.distribution"
	// CapabilityModuleMarketing là module marketing & hoa hồng.
	CapabilityModuleMarketing = "module.marketing"
	// CapabilityModuleHR là module nhân sự.
	CapabilityModuleHR = "module.hr"
	// CapabilityModuleOrg là module cây tổ chức.
	CapabilityModuleOrg = "module.org"
	// CapabilityModuleSLA là module trạng thái & luật SLA.
	CapabilityModuleSLA = "module.sla"
	// CapabilityModuleAudit là module nhật ký kiểm toán.
	CapabilityModuleAudit = "module.audit"
	// CapabilityModuleNotifications là module thông báo.
	CapabilityModuleNotifications = "module.notifications"
	// CapabilityModulePolicy là module quản trị chính sách quyền.
	//
	// Tách riêng khỏi module cây tổ chức: tắt module cây tổ chức không được
	// làm mất chính màn hình dùng để bật lại quyền.
	CapabilityModulePolicy = "module.policy"
)

// CapabilityModule mô tả một module chức năng và các quyền hành động thuộc
// về nó.
//
// Khi module bị tắt (DENY) thì mọi quyền hành động trong `Capabilities` bị
// tắt theo, kể cả khi quyền hành động đó đang được cấp ở phạm vi khác.
type CapabilityModule struct {
	// Code là mã quyền của module, ví dụ `module.sales`.
	Code string `json:"code"`
	// Label là tên hiển thị tiếng Việt có dấu.
	Label string `json:"label"`
	// Description mô tả ngắn phạm vi của module.
	Description string `json:"description"`
	// Capabilities là các quyền hành động thuộc module.
	Capabilities []string `json:"capabilities"`
}

// capabilityModules là danh mục module đầy đủ.
//
// Thứ tự là thứ tự hiển thị trên giao diện: nhóm nghiệp vụ trước, nhóm
// quản trị sau.
var capabilityModules = []CapabilityModule{
	{
		Code:        CapabilityModuleSales,
		Label:       "Kinh doanh (Data & Khách hàng)",
		Description: "Data của tôi, data nhánh, tạo lead, chia data và danh sách khách hàng.",
		Capabilities: []string{
			CapabilityLeadReadOwn,
			CapabilityLeadReadBranch,
			CapabilityLeadReadAll,
			CapabilityLeadCreate,
			CapabilityLeadAssign,
			CapabilityCustomerRead,
			CapabilityCustomerConvert,
		},
	},
	{
		Code:        CapabilityModulePool,
		Label:       "Kho số",
		Description: "Nhận số từ kho số, trả số về kho số và cấu hình phạm vi kho số.",
		Capabilities: []string{
			CapabilityPoolClaim,
			CapabilityPoolReturn,
			CapabilityPoolScopeConfigure,
		},
	},
	{
		Code:        CapabilityModuleDistribution,
		Label:       "Phân bổ data",
		Description: "Chính sách phân bổ data và khóa xuyên tầng.",
		Capabilities: []string{
			CapabilityDistributionConfigure,
		},
	},
	{
		Code:        CapabilityModuleMarketing,
		Label:       "Marketing & Hoa hồng",
		Description: "Chiến dịch, chi phí quảng cáo và sổ cái hoa hồng 3 nguồn.",
		Capabilities: []string{
			CapabilityMarketingManage,
		},
	},
	{
		Code:        CapabilityModuleHR,
		Label:       "Nhân sự",
		Description: "Vòng đời hồ sơ nhân sự, duyệt hồ sơ, nghỉ việc và mã nhân viên.",
		Capabilities: []string{
			CapabilityHRManage,
			CapabilityHRInviteCreate,
			CapabilityHRApprove,
			CapabilityHRPersonnelManage,
		},
	},
	{
		Code:        CapabilityModuleOrg,
		Label:       "Cây tổ chức",
		Description: "Cây tổ chức, cờ tính năng và cấu hình nhánh.",
		Capabilities: []string{
			CapabilityOrgTreeManage,
		},
	},
	{
		Code:        CapabilityModuleSLA,
		Label:       "Trạng thái & Luật SLA",
		Description: "Danh mục trạng thái và luật SLA của quy trình vận hành.",
		Capabilities: []string{
			CapabilitySLAConfigure,
		},
	},
	{
		Code:        CapabilityModuleAudit,
		Label:       "Nhật ký kiểm toán",
		Description: "Trình khám phá nhật ký kiểm toán dữ liệu.",
		Capabilities: []string{
			CapabilityAuditInspect,
		},
	},
	{
		Code:        CapabilityModuleNotifications,
		Label:       "Thông báo",
		Description: "Trung tâm thông báo, phát thông báo hàng loạt và chính sách thông báo.",
		Capabilities: []string{
			CapabilityNotificationPolicyConfigure,
			CapabilityNotificationPolicyManageSubordinates,
			CapabilityNotificationBroadcast,
		},
	},
	{
		Code:        CapabilityModulePolicy,
		Label:       "Quản trị quyền",
		Description: "Ma trận quyền và tính năng theo toàn cây, theo nút và theo tài khoản.",
		Capabilities: []string{
			CapabilityPolicyManage,
		},
	},
}

// CapabilityModules trả về danh mục module đầy đủ.
func CapabilityModules() []CapabilityModule {
	ketQua := make([]CapabilityModule, len(capabilityModules))
	copy(ketQua, capabilityModules)
	return ketQua
}

// ModuleFor trả về module theo mã. Trả false khi mã không thuộc danh mục.
func ModuleFor(code string) (CapabilityModule, bool) {
	for _, m := range capabilityModules {
		if m.Code == code {
			return m, true
		}
	}
	return CapabilityModule{}, false
}

// IsModuleCode cho biết mã quyền có phải quyền module hay không.
func IsModuleCode(code string) bool {
	_, ok := ModuleFor(code)
	return ok
}

// ModuleCapabilities trả về các quyền hành động thuộc module.
//
// Mã không thuộc danh mục module thì trả về danh sách rỗng.
func ModuleCapabilities(code string) []string {
	m, ok := ModuleFor(code)
	if !ok {
		return []string{}
	}
	return m.Capabilities
}

// ApplyModuleDefaults điền quyền module theo quyền hành động đã tính.
//
// Quyền module mặc định là mở khi module có ít nhất một quyền hành động
// đang được cấp. Nhờ vậy quyền mới thêm vào module không cần sửa
// `CapabilityFor`: cấp quyền hành động là module tự mở theo.
//
// Quyền module đã được gán rõ ràng (GRANT/DENY) không bị hàm này ghi đè:
// hàm này chỉ điền cho khoá chưa có trong bản đồ.
func ApplyModuleDefaults(caps map[string]bool) {
	for _, m := range capabilityModules {
		if _, daCo := caps[m.Code]; daCo {
			continue
		}
		for _, c := range m.Capabilities {
			if caps[c] {
				caps[m.Code] = true
				break
			}
		}
		if _, daCo := caps[m.Code]; !daCo {
			caps[m.Code] = false
		}
	}
}

// ApplyModuleGates tắt các quyền hành động của module đang bị tắt.
//
// Đây là lớp phòng thủ cuối cùng: kể cả khi một quyền hành động đang được
// cấp ở phạm vi khác, module bị tắt thì quyền hành động đó vẫn không dùng
// được. Nhờ vậy "tắt phần kinh doanh cho cả cây" luôn có hiệu lực trọn vẹn.
func ApplyModuleGates(caps map[string]bool) {
	for _, m := range capabilityModules {
		if caps[m.Code] {
			continue
		}
		for _, c := range m.Capabilities {
			caps[c] = false
		}
	}
}
