package domain

import (
	"fmt"
	"sort"
	"strings"
)

// PolicyCandidate là một dòng chính sách được đọc từ database, đã quy về
// dạng phẳng để phân giải 3 tầng.
//
// Độ sâu của nhánh tổ chức được tính sẵn ở tầng repository bằng `nlevel` của
// ltree, vì hàm đó chỉ có trong PostgreSQL.
type PolicyCandidate struct {
	// Policy là nội dung chính sách.
	Policy
	// OrgDepth là độ sâu của nhánh tổ chức mà chính sách này áp dụng.
	// Giá trị 0 cho chính sách toàn hệ thống và chính sách cá nhân.
	OrgDepth int
}

// MandatoryEventCodes là các mã sự kiện không được phép tắt.
//
// Theo `yeucau.md` §8.1 và §8.2:
//   - `LEAD_ASSIGNED_TO_ME` luôn giao tức thời và bật âm thanh, vì sale cần
//     gọi ngay trong "5 phút vàng".
//   - `PAYROLL_LOCKED` là thông báo chốt lương, luôn bắt buộc.
//   - `SLA_COMPLIANCE_ALERT` và `LEAD_RECLAIMED_TO_POOL` là thông báo thu hồi
//     và điều hành, luôn bắt buộc.
var MandatoryEventCodes = map[string]bool{
	EventLeadAssignedToMe:    true,
	EventPayrollLocked:       true,
	EventSLAComplianceAlert:  true,
	EventLeadReclaimedToPool: true,
	// `PASSWORD_SETUP_REQUIRED` luôn giao tức thời: link đặt mật khẩu kèm
	// token chỉ tồn tại hạn 7 ngày, nếu gom tin thì nhân sự có thể phải chờ
	// hàng giờ mới thấy thông báo, hoặc thậm chí không thấy nếu họ tắt nhóm
	// thông báo đó.
	EventPasswordSetupRequired: true,
}

// IsMandatoryEvent cho biết mã sự kiện có bắt buộc không.
func IsMandatoryEvent(eventCode string) bool {
	return MandatoryEventCodes[strings.ToUpper(strings.TrimSpace(eventCode))]
}

// ResolvePolicy phân giải chính sách hiệu lực cho một người dùng theo 3 tầng.
//
// Luồng phân giải theo `docs/05` §2.3:
//  1. Tầng `GLOBAL_ADMIN`: nếu chính sách này bật cờ khóa cấp dưới thì dừng
//     luôn ở đây, bỏ qua hai tầng còn lại.
//  2. Tầng `ORG_NODE_ANCESTOR`: trong các chính sách khớp nhánh tổ chức, chính
//     sách sâu nhất (gần người dùng nhất) được ưu tiên. Nếu nó khóa cấp dưới
//     thì dừng ở đây.
//  3. Tầng `USER_PERSONAL`: dùng nếu có.
//
// Khi không tầng nào quyết định, dùng chế độ giao mặc định của loại sự kiện.
// Sự kiện bắt buộc luôn được giao tức thời và bật âm thanh, bất kể cấu hình.
//
// Hàm này KHÔNG xét tầng cấu cây. Dùng `ResolvePolicyWithTree` để phân giải đầy
// đủ, kèm tầng cấu hình theo cây của System Admin.
func ResolvePolicy(eventCode string, candidates []PolicyCandidate) EffectivePolicy {
	code := NormalizeEventCode(eventCode)
	return resolvePolicy(code, candidates, nil)
}

// ResolvePolicyWithTree phân giải chính sách hiệu lực kèm tầng cấu hình cây.
//
// `tree` là dòng chính sách cấp cây của System Admin. Nil nghĩa là cây đó chưa
// có cấu hình riêng.
//
// Thứ tự ưu tiên đầy đủ:
// `GLOBAL_ADMIN` (khoá) → `TREE` (khoá) → `ORG_NODE_ANCESTOR` (khoá) →
// `USER_PERSONAL` → `ORG_NODE_ANCESTOR` → `TREE` → mặc định.
func ResolvePolicyWithTree(
	eventCode string, candidates []PolicyCandidate, tree *TreePolicyCandidate,
) EffectivePolicy {
	code := NormalizeEventCode(eventCode)
	return resolvePolicy(code, candidates, tree)
}

// resolvePolicy là phần lõi của phân giải, dùng chung cho cả bản 3 tầng và
// bản có tầng cây.
//
// `tree` là dòng chính sách cấp cây. Nil nghĩa là không có tầng cây.
func resolvePolicy(code string, candidates []PolicyCandidate, tree *TreePolicyCandidate) EffectivePolicy {
	var admin *PolicyCandidate
	var ancestor *PolicyCandidate
	var personal *PolicyCandidate

	for i := range candidates {
		c := candidates[i]
		switch c.ScopeType {
		case ScopeGlobalAdmin:
			if admin == nil {
				admin = &candidates[i]
			}
		case ScopeOrgNodeAncestor:
			// Chính sách sâu hơn được ưu tiên. Vì danh sách có thể không được
			// sắp xếp sẵn, ta so sánh trực tiếp.
			if ancestor == nil || c.OrgDepth > ancestor.OrgDepth {
				ancestor = &candidates[i]
			}
		case ScopeUserPersonal:
			if personal == nil {
				personal = &candidates[i]
			}
		}
	}

	// Tầng 1: System Admin toàn hệ thống.
	if admin != nil && admin.LockSubordinate {
		return effectiveFrom(code, *admin, admin.ScopeType, admin.LockSubordinate)
	}
	// Tầng 2: cấu hình theo cây. Nếu khoá thì cấp trên và cá nhân trong cây
	// không được ghi đè.
	if tree != nil && tree.LockSubordinate {
		return ApplyTreePolicy(EffectivePolicy{EventCode: code}, tree)
	}
	// Tầng 3: cấp trên.
	if ancestor != nil && ancestor.LockSubordinate {
		return effectiveFrom(code, *ancestor, ancestor.ScopeType, ancestor.LockSubordinate)
	}
	// Tầng 4: cá nhân. Có cá nhân thì cá nhân quyết định.
	if personal != nil {
		return effectiveFrom(code, *personal, personal.ScopeType, false)
	}
	// Không có chính sách cá nhân: chính sách của cấp trên vẫn có hiệu lực,
	// vì cấp trên chỉ bị bỏ qua khi người dùng tự đặt chính sách khác.
	if ancestor != nil {
		return effectiveFrom(code, *ancestor, ancestor.ScopeType, false)
	}
	// Không có tầng nào quyết định: dùng cấu hình theo cây nếu có.
	if tree != nil {
		return ApplyTreePolicy(EffectivePolicy{EventCode: code}, tree)
	}
	// Không có tầng nào quyết định: dùng mặc định của loại sự kiện.
	defaults := EffectivePolicy{
		EventCode: code,
		Delivery:  DeliveryRealtime,
		Channels:  DefaultChannels(),
		DecidedBy: ScopeGlobalAdmin,
		Enabled:   true,
	}
	if IsMandatoryEvent(code) {
		defaults.LockedBy = ScopeGlobalAdmin
	}
	return defaults
}

// effectiveFrom dựng chính sách hiệu lực từ một dòng chính sách đã chọn.
func effectiveFrom(code string, p PolicyCandidate, decidedBy ScopeType, locked bool) EffectivePolicy {
	eff := EffectivePolicy{
		EventCode: code,
		Delivery:  p.Delivery,
		Channels:  p.Channels,
		DecidedBy: decidedBy,
		Enabled:   p.IsEnabled,
	}
	if locked {
		eff.LockedBy = decidedBy
	}

	// Sự kiện bắt buộc không bao giờ được tắt, và luôn giao tức thời.
	if IsMandatoryEvent(code) {
		eff.Enabled = true
		if eff.Delivery == DeliveryOff {
			eff.Delivery = DeliveryRealtime
		}
		if code == EventLeadAssignedToMe {
			eff.Delivery = DeliveryRealtime
			eff.Channels.Sound = true
			eff.Channels.InApp = true
		}
	}
	if eff.Delivery == DeliveryOff {
		eff.Enabled = false
	}
	return eff
}

// SortPolicyCandidates sắp xếp danh sách chính sách theo thứ tự ưu tiên giảm dần:
// tầng cấp trên sâu hơn trước, sau đó tầng cá nhân, cuối cùng là tầng toàn hệ thống.
//
// Hàm này dùng để trả về danh sách chính sách cho người dùng theo thứ tự
// dễ hiểu, không phải thứ tự phân giải.
func SortPolicyCandidates(candidates []PolicyCandidate) {
	sort.SliceStable(candidates, func(i, j int) bool {
		return policyRank(candidates[i]) < policyRank(candidates[j])
	})
}

func policyRank(c PolicyCandidate) int {
	switch c.ScopeType {
	case ScopeOrgNodeAncestor:
		return c.OrgDepth * 10
	case ScopeUserPersonal:
		return 1000
	case ScopeGlobalAdmin:
		return 2000
	default:
		return 3000
	}
}

// ValidatePolicy kiểm tra tính nhất quán của một dòng chính sách trước khi lưu.
func ValidatePolicy(p *Policy) error {
	if err := ValidateEventCode(p.EventCode); err != nil {
		return err
	}
	p.EventCode = NormalizeEventCode(p.EventCode)
	if p.DefinedBy < 1 || p.DefinedBy > 6 {
		return fmt.Errorf("cấp bậc người đặt chính sách không hợp lệ: %w", ErrInvalidInput)
	}
	if _, err := ParseDeliveryMode(string(p.Delivery)); err != nil {
		return err
	}
	switch p.ScopeType {
	case ScopeGlobalAdmin:
		if p.TargetPath != "" || p.TargetUser != "" {
			return fmt.Errorf("chính sách toàn hệ thống không được có đích nhận: %w", ErrInvalidInput)
		}
	case ScopeOrgNodeAncestor:
		if !IsOrgPath(p.TargetPath) {
			return fmt.Errorf("nhánh tổ chức không hợp lệ: %w", ErrInvalidInput)
		}
		if p.TargetUser != "" {
			return fmt.Errorf("chính sách theo nhánh không được có đích nhận người dùng: %w", ErrInvalidInput)
		}
	case ScopeUserPersonal:
		if !IsUUID(p.TargetUser) {
			return fmt.Errorf("mã người dùng không hợp lệ: %w", ErrInvalidInput)
		}
		if p.TargetPath != "" {
			return fmt.Errorf("chính sách cá nhân không được có nhánh tổ chức: %w", ErrInvalidInput)
		}
	default:
		return fmt.Errorf("phạm vi chính sách không hợp lệ: %w", ErrInvalidInput)
	}
	return nil
}
