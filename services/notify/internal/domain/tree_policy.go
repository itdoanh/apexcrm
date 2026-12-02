package domain

import (
	"fmt"
	"strings"
	"time"
)

// TreePolicy là một dòng chính sách thông báo cấp cây.
//
// Khác với `Policy` (cấu hình theo tài khoản), dòng này áp dụng cho **toàn bộ**
// nhân sự của một cây, bất kể nhánh hay cấp bậc. Ai cũng trong cây đều nhận
// chính sách này trước khi phân giải tới tầng cấp trên và tầng cá nhân.
type TreePolicy struct {
	ID int64 `json:"id"`
	// TreeID là cây tổ chức mà chính sách này áp dụng.
	TreeID int64 `json:"tree_id"`
	// EventCode là mã sự kiện.
	EventCode string `json:"event_code"`
	// DefinedByAdminID là tài khoản System Admin đã đặt chính sách này.
	DefinedByAdminID string `json:"defined_by_admin_id"`
	// IsEnabled cho biết chính sách có bật không.
	IsEnabled bool `json:"is_enabled"`
	// Delivery là chế độ giao.
	Delivery DeliveryMode `json:"delivery_mode"`
	// Channels là các kênh giao.
	Channels Channels `json:"channels"`
	// LockSubordinate khóa cấp dưới trong cây không cho tự đổi.
	LockSubordinate bool `json:"lock_subordinate_override"`
	// CreatedAt và UpdatedAt là mốc thời gian.
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TreePolicyCandidate là một dòng chính sách cấp cây đã quy về dạng phẳng để
// phân giải.
type TreePolicyCandidate struct {
	// TreePolicy là nội dung chính sách.
	TreePolicy
}

// ScopeTree là phạm vi mới cho chính sách cấp cây.
//
// Phạm vi này KHÔNG thay thế ba tầng đã có (`GLOBAL_ADMIN`,
// `ORG_NODE_ANCESTOR`, `USER_PERSONAL`). Nó là một tầng bổ sung do System Admin
// đặt cho cả cây.
//
// Vị trí trong thứ tự ưu tiên: sau `GLOBAL_ADMIN`, trước `ORG_NODE_ANCESTOR`.
//
// Lý do: System Admin là cấp cao nhất của hệ thống, nhưng cấu hình theo cây là
// cấu hình **cục bộ** cho một công ty. Cấu hình toàn hệ thống vẫn phải thắng, còn
// cấu hình cục bộ của cây phải thắng cấu trên bên trong cây đó — vì cấu trên
// trong cây không có quyền vượt quyết định của chủ doanh nghiệp.
const ScopeTree ScopeType = "TREE"

// ValidateTreePolicy kiểm tra tính nhất quán của một dòng chính sách cấp cây
// trước khi lưu.
func ValidateTreePolicy(p *TreePolicy) error {
	if p.TreeID <= 0 {
		return fmt.Errorf("mã cây tổ chức không hợp lệ: %w", ErrInvalidInput)
	}
	if err := ValidateEventCode(p.EventCode); err != nil {
		return err
	}
	p.EventCode = NormalizeEventCode(p.EventCode)
	if !IsUUID(p.DefinedByAdminID) {
		return fmt.Errorf("mã tài khoản quản trị không hợp lệ: %w", ErrInvalidInput)
	}
	if _, err := ParseDeliveryMode(string(p.Delivery)); err != nil {
		return err
	}
	return nil
}

// ApplyTreePolicy áp dụng một dòng chính sách cấp cây lên chính sách hiệu lực.
//
// Hàm này là phía "phân giải" của tầng cây: nó không tự quyết định, mà chỉ đè
// giá trị của tầng dưới lên chính sách đã phân giải, theo đúng quy tắc:
//   - Nếu dòng cấp cây bật cờ khoá thì không tầng nào bên dưới được ghi đè.
//   - Nếu không khoá thì tầng cấp trên và cá nhân vẫn có thể ghi đè.
//
// `base` là chính sách đã phân giải từ các tầng bên dưới.
func ApplyTreePolicy(base EffectivePolicy, tree *TreePolicyCandidate) EffectivePolicy {
	if tree == nil {
		return base
	}
	eff := base
	eff.EventCode = tree.EventCode
	eff.Delivery = tree.Delivery
	eff.Channels = tree.Channels
	eff.Enabled = tree.IsEnabled
	eff.DecidedBy = ScopeTree
	if tree.LockSubordinate {
		eff.LockedBy = ScopeTree
	} else {
		// Tầng cây không khoá: tầng dưới có thể ghi đè, nên không giữ khoá của
		// tầng dưới.
		eff.LockedBy = ""
	}

	// Sự kiện bắt buộc luôn được giao tức thời và bật, bất kể cấu hình cây.
	if IsMandatoryEvent(eff.EventCode) {
		eff.Enabled = true
		if eff.Delivery == DeliveryOff {
			eff.Delivery = DeliveryRealtime
		}
		if eff.EventCode == EventLeadAssignedToMe {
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

// TreeScopeLabel trả nhãn tiếng Việt của phạm vi cấp cây.
//
// Dùng cho thông báo lỗi và hiển thị trong giao diện.
func TreeScopeLabel(scope ScopeType) string {
	if scope == ScopeTree {
		return "cấp cây"
	}
	return strings.ToLower(string(scope))
}
