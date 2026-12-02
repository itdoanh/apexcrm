// Package domain chứa quy tắc định tuyến, tách cổng và kiểm tra quyền của
// Gateway/BFF.
package domain

import (
	"context"
	"errors"
)

// Kiểm tra quyền theo route ở tầng edge.
//
// Yêu cầu người dùng: "Admin có thể bật tắt mọi chức năng chi tiết toàn cây
// hay từng acc... những acc được chọn sẽ không thấy phần đó nữa".
//
// Ẩn menu ở giao diện chưa đủ: người dùng vẫn gọi được API bằng tay. Vì
// vậy Gateway kiểm tra quyền theo từng route và trả 403 khi thiếu quyền.
//
// Nguồn quyền:
//   - Bản sao trên Valkey (`gw:caps:<user_id>`) do IAM ghi khi đăng nhập và
//     khi quyền thay đổi. Đây là nguồn chính.
//   - Claim `caps` trong access token, làm phương án dự phòng khi bản sao
//     Valkey không có (Valkey lỗi hoặc bản ghi đã hết hạn).
//
// Module được kiểm tra như một quyền thường: `module.sales` là một mã quyền
// trong danh mục. Tắt module thì mọi route thuộc module đó bị chặn.

// CapabilityModuleSales và các module khác: khai báo ở đây để Gateway
// không phải import package của IAM (hai service có `go.mod` riêng và phải
// triển khai độc lập).
//
// Danh sách này phải khớp với `services/iam/internal/domain/capability_module.go`.
// Mọi thay đổi ở một bên phải sửa cả bên kia và ghi vào nhật ký phiên.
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

// ErrCapabilityForbidden báo người gọi không có quyền dùng chức năng này.
var ErrCapabilityForbidden = errors.New("tài khoản không được phép dùng chức năng này")

// CapabilityChecker kiểm tra người gọi có quyền dùng route hay không.
type CapabilityChecker interface {
	// Capabilities trả về danh sách mã quyền hiệu lực của người gọi.
	//
	// found = false nghĩa là chưa có bản sao, lúc đó Gateway dùng claim
	// `caps` trong token làm phương án dự phòng.
	Capabilities(ctx context.Context, userID string) (caps []string, found bool, err error)
}

// CapabilitySet là tập quyền hiệu lực của một người gọi.
type CapabilitySet map[string]bool

// Has cho biết người gọi có quyền này hay không.
func (s CapabilitySet) Has(capability string) bool {
	return s[capability]
}

// NewCapabilitySet dựng tập quyền từ danh sách mã quyền.
func NewCapabilitySet(codes []string) CapabilitySet {
	set := make(CapabilitySet, len(codes))
	for _, c := range codes {
		set[c] = true
	}
	return set
}

// RequireCapability kiểm tra route có yêu cầu quyền nào mà người gọi thiếu.
//
// Route không yêu cầu quyền nào thì mọi người đều gọi được.
//
// Quyền module được kiểm tra kèm: nếu route yêu cầu quyền hành động
// `lead.read.own` mà module `module.sales` đang tắt thì route đó cũng bị
// chặn. Nhờ vậy tắt module luôn có hiệu lực trọn vẹn ở tầng edge.
func (r Route) RequireCapability(caps CapabilitySet) error {
	if len(r.RequiredCapabilities) == 0 {
		return nil
	}
	for _, c := range r.RequiredCapabilities {
		if !caps.Has(c) {
			return ErrCapabilityForbidden
		}
	}
	// Kiểm tra module của từng quyền yêu cầu.
	for _, c := range r.RequiredCapabilities {
		if module, ok := ModuleOfCapability(c); ok && !caps.Has(module) {
			return ErrCapabilityForbidden
		}
	}
	return nil
}

// moduleOf maps một quyền hành động sang module của nó.
//
// Bảng ánh xạ phải khớp với `services/iam/internal/domain/capability_module.go`.
var capabilityModuleMap = map[string]string{
	"lead.read.own":                 CapabilityModuleSales,
	"lead.read.branch":              CapabilityModuleSales,
	"lead.read.all":                 CapabilityModuleSales,
	"lead.create":                   CapabilityModuleSales,
	"lead.assign":                   CapabilityModuleSales,
	"customer.read":                 CapabilityModuleSales,
	"customer.convert":              CapabilityModuleSales,
	"pool.claim":                    CapabilityModulePool,
	"pool.return":                   CapabilityModulePool,
	"pool.scope.configure":          CapabilityModulePool,
	"distribution.configure":        CapabilityModuleDistribution,
	"marketing.manage":              CapabilityModuleMarketing,
	"hr.manage":                     CapabilityModuleHR,
	"hr.invite.create":              CapabilityModuleHR,
	"hr.approve":                    CapabilityModuleHR,
	"hr.personnel.manage":           CapabilityModuleHR,
	"org.tree.manage":               CapabilityModuleOrg,
	"sla.rule.configure":            CapabilityModuleSLA,
	"audit.inspect":                 CapabilityModuleAudit,
	"notification.policy.configure": CapabilityModuleNotifications,
	"notification.policy.manage_subordinates": CapabilityModuleNotifications,
	"notification.broadcast":                  CapabilityModuleNotifications,
	"policy.manage":                           CapabilityModulePolicy,
}

// ModuleOfCapability trả về module của một quyền hành động.
//
// Trả false khi quyền không thuộc module nào (ví dụ chính quyền module, hoặc
// quyền không còn dùng).
func ModuleOfCapability(capability string) (string, bool) {
	m, ok := capabilityModuleMap[capability]
	return m, ok
}
