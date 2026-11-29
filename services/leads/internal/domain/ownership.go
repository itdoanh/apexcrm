package domain

import "time"

// Loại chuyển đổi sở hữu lead.
//
// `yeucau.md` §3.4.A yêu cầu lưu trọn vẹn "sự kiện gán/chuyển nhân sự & cấp bậc,
// lịch sử trả kho/nhận kho".
const (
	OwnershipCreated             = "CREATED"
	OwnershipAssigned            = "ASSIGNED"
	OwnershipTransferred         = "TRANSFERRED"
	OwnershipReturnedToPool      = "RETURNED_TO_POOL"
	OwnershipClaimedFromPool     = "CLAIMED_FROM_POOL"
	OwnershipSLAReclaimed        = "SLA_RECLAIMED"
	OwnershipConvertedToCustomer = "CONVERTED_TO_CUSTOMER"
)

// OwnershipHistory là một dòng lịch sử sở hữu của lead.
//
// Bảng này là nguồn sự thật cho chu kỳ sở hữu. Bộ đếm "Không nghe máy" được
// theo dõi theo từng chu kỳ sở hữu của từng sale, nên mỗi lần đổi chủ sở hữu là
// một ranh giới: bộ đếm bắt đầu lại từ 0 cho chủ mới.
type OwnershipHistory struct {
	LeadID string
	// FromUserID là chủ sở hữu trước đó. Rỗng nghĩa là lead vừa được tạo.
	FromUserID string
	// ToUserID là chủ sở hữu sau đó. Rỗng nghĩa là lead không còn chủ (ví dụ vừa trả kho).
	ToUserID string
	// ToOrgNodeID và ToOrgPath là vị trí của chủ sở hữu sau đó trong cây tổ chức.
	ToOrgNodeID int64
	ToOrgPath   string
	// ChangeType là loại chuyển đổi, xem các hằng số Ownership*.
	ChangeType string
	// CounterAtChange là bộ đếm "Không nghe máy" tính đến thời điểm chuyển đổi.
	// Giữ lại để audit biết chu kỳ sở hữu mới bắt đầu từ số nào.
	CounterAtChange int
	// ActorUserID là người thực hiện. Rỗng nghĩa là hệ thống tự thực hiện.
	ActorUserID string
	Detail      map[string]any
	OccurredAt  time.Time
}
