package domain

// Kiểm tra quyền theo module ở tầng service Lead.
//
// Gateway/BFF đã chặn ở tầng edge theo bản sao quyền trên Valkey hoặc claim
// `caps` trong token. Tuy nhiên service Lead phải tự kiểm tra lại: nếu ai đó
// gọi thẳng service (không qua Gateway) thì chỉ service mới là ranh giới
// tin cậy cuối cùng.
//
// Danh mục ở đây phải khớp với `services/iam/internal/domain/manifest.go` và
// `services/iam/internal/domain/capability_module.go`. Mọi thay đổi ở một bên
// phải sửa cả bên kia và ghi vào nhật ký phiên.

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
	// CapabilityCustomerRead cho phép xem danh sách khách hàng.
	CapabilityCustomerRead = "customer.read"
	// CapabilityCustomerConvert cho phép chuyển đổi lead thành khách hàng.
	CapabilityCustomerConvert = "customer.convert"
	// CapabilityPoolClaim cho phép nhận số từ kho số.
	CapabilityPoolClaim = "pool.claim"
	// CapabilityPoolReturn cho phép trả số về kho số.
	CapabilityPoolReturn = "pool.return"
	// CapabilityPoolScopeConfigure cho phép cấu hình phạm vi kho số.
	CapabilityPoolScopeConfigure = "pool.scope.configure"
	// CapabilityDistributionConfigure cho phép cấu hình chính sách phân bổ.
	CapabilityDistributionConfigure = "distribution.configure"
	// CapabilityMarketingManage cho phép quản lý chiến dịch, chi phí quảng cáo
	// và sổ cái hoa hồng.
	CapabilityMarketingManage = "marketing.manage"
	// CapabilitySLAConfigure cho phép cấu hình luật SLA và trạng thái.
	CapabilitySLAConfigure = "sla.rule.configure"
	// CapabilityStatusRead cho phép đọc danh mục trạng thái.
	//
	// Không thuộc module nào: đây là dữ liệu dùng chung toàn hệ thống, mọi
	// người dùng đã xác thực đều cần để hiển thị trạng thái của lead.
	CapabilityStatusRead = "status.read"
	// CapabilityAuditInspect cho phép tra cứu nhật ký kiểm toán.
	CapabilityAuditInspect = "audit.inspect"
)

// Quyền module. Mỗi quyền module là một mã capability thật, được Gateway
// kiểm tra kèm khi kiểm tra quyền hành động.
const (
	// CapabilityModuleSales là module kinh doanh: data và khách hàng.
	CapabilityModuleSales = "module.sales"
	// CapabilityModulePool là module kho số.
	CapabilityModulePool = "module.pool"
	// CapabilityModuleDistribution là module phân bổ data.
	CapabilityModuleDistribution = "module.distribution"
	// CapabilityModuleMarketing là module marketing và hoa hồng.
	CapabilityModuleMarketing = "module.marketing"
	// CapabilityModuleHR là module nhân sự.
	CapabilityModuleHR = "module.hr"
	// CapabilityModuleOrg là module cây tổ chức.
	CapabilityModuleOrg = "module.org"
	// CapabilityModuleSLA là module trạng thái và luật SLA.
	CapabilityModuleSLA = "module.sla"
	// CapabilityModuleAudit là module nhật ký kiểm toán.
	CapabilityModuleAudit = "module.audit"
	// CapabilityModuleNotifications là module thông báo.
	CapabilityModuleNotifications = "module.notifications"
	// CapabilityModulePolicy là module quản trị quyền.
	CapabilityModulePolicy = "module.policy"
)

// capabilityModuleMap ánh xạ quyền hành động sang module của nó.
//
// Bảng này phải khớp với `services/iam/internal/domain/capability_module.go`.
var capabilityModuleMap = map[string]string{
	CapabilityLeadReadOwn:           CapabilityModuleSales,
	CapabilityLeadReadBranch:        CapabilityModuleSales,
	CapabilityLeadReadAll:           CapabilityModuleSales,
	CapabilityLeadCreate:            CapabilityModuleSales,
	CapabilityLeadAssign:            CapabilityModuleSales,
	CapabilityCustomerRead:          CapabilityModuleSales,
	CapabilityCustomerConvert:       CapabilityModuleSales,
	CapabilityPoolClaim:             CapabilityModulePool,
	CapabilityPoolReturn:            CapabilityModulePool,
	CapabilityPoolScopeConfigure:    CapabilityModulePool,
	CapabilityDistributionConfigure: CapabilityModuleDistribution,
	CapabilityMarketingManage:       CapabilityModuleMarketing,
	CapabilitySLAConfigure:          CapabilityModuleSLA,
	CapabilityAuditInspect:          CapabilityModuleAudit,
}

// ModuleOfCapability trả về module của một quyền hành động.
//
// Trả false khi quyền không thuộc module nào.
func ModuleOfCapability(capability string) (string, bool) {
	m, ok := capabilityModuleMap[capability]
	return m, ok
}

// ModuleEnabled kiểm tra module của quyền hành động có đang mở hay không.
//
// Quyền hành động nằm trong module đang tắt thì không dùng được, kể cả khi
// claim `caps` vẫn còn mã quyền đó. Lớp phòng thủ này bảo đảm lệnh "tắt phần
// kinh doanh" của Admin luôn có hiệu lực trọn vẹn.
func (a Actor) ModuleEnabled(capability string) bool {
	module, ok := ModuleOfCapability(capability)
	if !ok {
		return true
	}
	return a.Capabilities[module]
}

// Can cho biết người gọi có quyền hành động này hay không.
//
// Quyền phải có trong claim `caps` VÀ module của nó phải đang mở.
func (a Actor) Can(capability string) bool {
	return a.Capabilities[capability] && a.ModuleEnabled(capability)
}

// CanAny cho biết người gọi có ít nhất một trong các quyền được liệt kê hay không.
//
// Dùng cho các quyền thay thế nhau, ví dụ xem lead: người có
// `lead.read.all` thì xem được, không cần `lead.read.branch`.
func (a Actor) CanAny(capabilities ...string) bool {
	for _, c := range capabilities {
		if a.Can(c) {
			return true
		}
	}
	return false
}
