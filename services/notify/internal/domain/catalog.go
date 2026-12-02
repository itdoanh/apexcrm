package domain

import (
	"fmt"
	"strings"
)

// Danh mục thông báo. Theo `yeucau.md` §8.1 có 7 nhóm nghiệp vụ.
const (
	// CategorySystemGlobal là thông báo toàn hệ thống.
	CategorySystemGlobal = "SYSTEM_GLOBAL"
	// CategorySystemMaintenance là thông báo bảo trì và cập nhật.
	CategorySystemMaintenance = "SYSTEM_MAINTENANCE"
	// CategoryCompanyAnnouncement là thông báo nội bộ công ty.
	CategoryCompanyAnnouncement = "COMPANY_ANNOUNCEMENT"
	// CategoryDataDistribution là thông báo về data và phân bổ.
	CategoryDataDistribution = "DATA_DISTRIBUTION"
	// CategoryPayrollCommission là thông báo lương và hoa hồng.
	CategoryPayrollCommission = "PAYROLL_COMMISSION"
	// CategoryHRApproval là thông báo nhân sự và phê duyệt.
	CategoryHRApproval = "HR_APPROVAL"
	// CategorySLACompliance là thông báo SLA, kho số và giám sát.
	CategorySLACompliance = "SLA_COMPLIANCE"
)

// Mức ưu tiên thông báo.
const (
	PriorityCritical = "CRITICAL"
	PriorityHigh     = "HIGH"
	PriorityNormal   = "NORMAL"
	PriorityLow      = "LOW"
)

// Mã sự kiện thông báo. Đây là danh mục chuẩn dùng để cấu hình chính sách.
const (
	// EventManualDataArrived: có data mới chờ chia thủ công.
	EventManualDataArrived = "MANUAL_DATA_ARRIVED"
	// EventAutoDataDistributed: hệ thống đã tự động chia data xuống nhánh dưới.
	EventAutoDataDistributed = "AUTO_DATA_DISTRIBUTED"
	// EventLeadAssignedToMe: sale vừa được giao data mới.
	EventLeadAssignedToMe = "LEAD_ASSIGNED_TO_ME"
	// EventCommissionRecorded: có bút toán hoa hồng mới.
	EventCommissionRecorded = "COMMISSION_RECORDED"
	// EventPayrollLocked: bảng lương tháng đã chốt.
	EventPayrollLocked = "PAYROLL_LOCKED"
	// EventUserPendingApproval: hồ sơ nhân sự chờ duyệt.
	EventUserPendingApproval = "USER_PENDING_APPROVAL"
	// EventCompanyAnnouncement: thông báo nội bộ công ty.
	EventCompanyAnnouncement = "COMPANY_ANNOUNCEMENT"
	// EventSLAComplianceAlert: cảnh báo data sắp vượt hạn SLA.
	EventSLAComplianceAlert = "SLA_COMPLIANCE_ALERT"
	// EventLeadReclaimedToPool: data bị hệ thống thu hồi về kho số.
	EventLeadReclaimedToPool = "LEAD_RECLAIMED_TO_POOL"
	// EventPoolCooldownEnded: hết thời gian chờ ở kho số.
	EventPoolCooldownEnded = "POOL_COOLDOWN_ENDED"
	// EventPasswordSetupRequired: hồ sơ đã được duyệt, cần đặt mật khẩu.
	//
	// Yêu cầu người dùng: "sau khi đăng ký được phê duyệt thành công thì tự
	// động có thông báo đặt mật khẩu mới bấm vào ra trang đặt mật khẩu để lần
	// sau có thể lựa chọn đăng nhập bằng google hoặc tài khoản."
	EventPasswordSetupRequired = "PASSWORD_SETUP_REQUIRED"
)

// Phạm vi nhận của một thông báo broadcast.
const (
	// TargetGlobal là toàn hệ thống.
	TargetGlobal = "GLOBAL"
	// TargetTree là toàn bộ cây của một CEO.
	TargetTree = "TREE"
	// TargetOrgSubtree là một nhánh con trong cây.
	TargetOrgSubtree = "ORG_SUBTREE"
	// TargetDeptFunction là một chức năng phòng ban.
	TargetDeptFunction = "DEPT_FUNCTION"
)

// ValidCategory cho biết danh mục có hợp lệ không.
func ValidCategory(c string) bool {
	switch c {
	case CategorySystemGlobal, CategorySystemMaintenance, CategoryCompanyAnnouncement,
		CategoryDataDistribution, CategoryPayrollCommission, CategoryHRApproval,
		CategorySLACompliance:
		return true
	}
	return false
}

// Nhóm danh mục dùng để gom bộ đếm chưa đọc.
//
// Bảng đếm `user_notification_unread_counts` chỉ có 5 cột nhóm, còn danh mục
// chuẩn có 7 mã. Vì vậy hai danh mục bị gộp vào một nhóm:
//
//   - `system` gộp `SYSTEM_GLOBAL` và `SYSTEM_MAINTENANCE`.
//   - `hr_sla` gộp `HR_APPROVAL` và `SLA_COMPLIANCE`.
//
// Hằng số nhóm dùng chung cho cả tầng lưu trữ (tên cột) và tầng API (bộ
// đếm trả về), để hai bên không lệch nhau.
const (
	// CategoryGroupData là nhóm danh mục về data và phân bổ.
	CategoryGroupData = "data"
	// CategoryGroupPayroll là nhóm danh mục về lương và hoa hồng.
	CategoryGroupPayroll = "payroll"
	// CategoryGroupSystem là nhóm danh mục toàn hệ thống.
	CategoryGroupSystem = "system"
	// CategoryGroupCompany là nhóm danh mục thông báo nội bộ công ty.
	CategoryGroupCompany = "company"
	// CategoryGroupHRSLA là nhóm danh mục nhân sự và SLA.
	CategoryGroupHRSLA = "hr_sla"
)

// CategoriesForGroup trả về danh sách mã danh mục chuẩn thuộc một nhóm.
//
// Nhóm nào không có danh mục con thì trả về danh sách rỗng.
func CategoriesForGroup(group string) []string {
	switch group {
	case CategoryGroupData:
		return []string{CategoryDataDistribution}
	case CategoryGroupPayroll:
		return []string{CategoryPayrollCommission}
	case CategoryGroupSystem:
		return []string{CategorySystemGlobal, CategorySystemMaintenance}
	case CategoryGroupCompany:
		return []string{CategoryCompanyAnnouncement}
	case CategoryGroupHRSLA:
		return []string{CategoryHRApproval, CategorySLACompliance}
	default:
		return nil
	}
}

// CategoryGroupLabel trả về tên hiển thị tiếng Việt có dấu của một nhóm.
func CategoryGroupLabel(group string) string {
	switch group {
	case CategoryGroupData:
		return "Data & Phân bổ"
	case CategoryGroupPayroll:
		return "Lương & Hoa hồng"
	case CategoryGroupSystem:
		return "Hệ thống"
	case CategoryGroupCompany:
		return "Công ty"
	case CategoryGroupHRSLA:
		return "Nhân sự & SLA"
	default:
		return group
	}
}

// CategoryGroups là danh sách nhóm danh mục theo thứ tự hiển thị cố định.
//
// Thứ tự cố định để giao diện không nhảy danh sách khi số đếm thay đổi.
var CategoryGroups = []string{
	CategoryGroupData,
	CategoryGroupPayroll,
	CategoryGroupCompany,
	CategoryGroupHRSLA,
	CategoryGroupSystem,
}

// GroupForCategory trả về nhóm danh mục chứa mã danh mục cho trước.
//
// Hàm này là chiều ngược của `CategoriesForGroup`. Dùng để ghi bộ đếm chưa
// đọc vào đúng cột nhóm.
func GroupForCategory(category string) string {
	switch category {
	case CategoryDataDistribution:
		return CategoryGroupData
	case CategoryPayrollCommission:
		return CategoryGroupPayroll
	case CategoryCompanyAnnouncement:
		return CategoryGroupCompany
	case CategoryHRApproval, CategorySLACompliance:
		return CategoryGroupHRSLA
	default:
		return CategoryGroupSystem
	}
}

// ResolveCategoryFilter chuẩn hoá tham số lọc theo danh mục.
//
// Người dùng có thể lọc bằng mã danh mục chuẩn (`DATA_DISTRIBUTION`) hoặc bằng
// tên nhóm rút gọn mà bộ đếm chưa đọc trả về (`data`). Cả hai đều hợp lệ.
//
// Hàm trả về `nil` khi tham số rỗng (không lọc) và trả về lỗi khi tham số
// không khớp mã danh mục chuẩn lẫn tên nhóm.
//
// Lý do cần hỗ trợ cả hai: bộ đếm chưa đọc gom theo nhóm nên giao diện hiện
// nhóm, nhưng danh mục chuẩn là nguồn sự thật của dữ liệu. Nếu chỉ nhận mã
// chuẩn thì nhóm `system` và `hr_sla` (mỗi nhóm gộp 2 danh mục) không lọc
// được; nếu chỉ nhận tên nhóm thì API mất khả năng lọc theo danh mục đơn lẻ.
func ResolveCategoryFilter(raw string) ([]string, error) {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	if raw == "" {
		return nil, nil
	}
	if ValidCategory(raw) {
		return []string{raw}, nil
	}
	// Tên nhóm viết thường trong JSON (khoá của bộ đếm), nên thử cả dạng
	// thường lẫn dạng HOA.
	switch strings.ToLower(raw) {
	case CategoryGroupData:
		return CategoriesForGroup(CategoryGroupData), nil
	case CategoryGroupPayroll:
		return CategoriesForGroup(CategoryGroupPayroll), nil
	case CategoryGroupSystem:
		return CategoriesForGroup(CategoryGroupSystem), nil
	case CategoryGroupCompany:
		return CategoriesForGroup(CategoryGroupCompany), nil
	case CategoryGroupHRSLA:
		return CategoriesForGroup(CategoryGroupHRSLA), nil
	}
	return nil, fmt.Errorf("danh mục không hợp lệ: %q", raw)
}

// ValidPriority cho biết mức ưu tiên có hợp lệ không.
func ValidPriority(p string) bool {
	switch p {
	case PriorityCritical, PriorityHigh, PriorityNormal, PriorityLow:
		return true
	}
	return false
}

// ValidTargetScope cho biết phạm vi nhận của broadcast có hợp lệ không.
func ValidTargetScope(s string) bool {
	switch s {
	case TargetGlobal, TargetTree, TargetOrgSubtree, TargetDeptFunction:
		return true
	}
	return false
}

// CategoryForEvent trả danh mục của một mã sự kiện.
//
// Hàm này là nguồn sự thật duy nhất về ánh xạ sự kiện sang danh mục, dùng
// chung cho cả Rust aggregator và Go API để hai bên không lệch nhau.
func CategoryForEvent(eventCode string) string {
	switch strings.ToUpper(eventCode) {
	case EventManualDataArrived, EventAutoDataDistributed, EventLeadAssignedToMe:
		return CategoryDataDistribution
	case EventCommissionRecorded, EventPayrollLocked:
		return CategoryPayrollCommission
	case EventCompanyAnnouncement:
		return CategoryCompanyAnnouncement
	case EventUserPendingApproval:
		return CategoryHRApproval
	case EventPasswordSetupRequired:
		// Yêu cầu đặt mật khẩu là thông báo nhân sự: cùng nhóm với duyệt hồ sơ.
		return CategoryHRApproval
	case EventSLAComplianceAlert, EventLeadReclaimedToPool, EventPoolCooldownEnded:
		return CategorySLACompliance
	default:
		return CategorySystemGlobal
	}
}

// PriorityForEvent trả mức ưu tiên mặc định của một mã sự kiện.
func PriorityForEvent(eventCode string) string {
	switch strings.ToUpper(eventCode) {
	case EventLeadAssignedToMe, EventSLAComplianceAlert, EventLeadReclaimedToPool:
		return PriorityHigh
	case EventPayrollLocked:
		return PriorityCritical
	case EventPasswordSetupRequired:
		// Yêu cầu đặt mật khẩu là việc nhân sự cần làm ngay: link hết hạn
		// sau 7 ngày.
		return PriorityHigh
	default:
		return PriorityNormal
	}
}

// NormalizePriority đưa mức ưu tiên về dạng chuẩn, rỗng thì dùng mặc định.
func NormalizePriority(p string) (string, error) {
	p = strings.ToUpper(strings.TrimSpace(p))
	if p == "" {
		return PriorityNormal, nil
	}
	if !ValidPriority(p) {
		return "", fmt.Errorf("mức ưu tiên không hợp lệ: %s: %w", p, ErrInvalidInput)
	}
	return p, nil
}
