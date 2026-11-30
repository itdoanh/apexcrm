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
