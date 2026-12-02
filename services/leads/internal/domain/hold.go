package domain

import "time"

// Trạng thái của một mục trong hộp thư chờ chia thủ công.
//
// `docs/03-data-distribution-engine.md` §3.3 mô tả vòng đời: data dừng lại
// hộp thư của cấp đó, quản lý chọn người nhận, rồi data rời hộp thư.
const (
	// LeadHoldPending là data đang chờ trong hộp thư.
	LeadHoldPending = "PENDING"
	// LeadHoldAssigned là data đã được chia cho một người nhận.
	LeadHoldAssigned = "ASSIGNED"
	// LeadHoldCancelled là data bị huỷ khỏi hộp thư (ví dụ nguồn bị tắt).
	LeadHoldCancelled = "CANCELLED"
)

// StatusPendingManualDistribution là trạng thái của lead đang chờ chia thủ công.
//
// Trạng thái này thuộc danh mục trạng thái động (`statuses`), được chèn bởi
// `defaultStatuses` của service Lead khi khởi động. Nhóm `CONTACT_ATTEMPT`
// vì lead vẫn đang trong quy trình tiếp cận, chỉ là chưa có người nhận.
const StatusPendingManualDistribution = "PENDING_MANUAL_DISTRIBUTION"

// LeadHold là một mục trong hộp thư chờ chia thủ công.
//
// Hộp thư thuộc về một nút tổ chức (`HolderOrgPath`), nên cấp trên nhìn thấy
// hộp thư của mọi nhánh con trong cây của mình.
type LeadHold struct {
	// ID là mã mục hộp thư.
	ID int64
	// TreeID là cây tổ chức.
	TreeID int64
	// LeadID là lead đang chờ chia.
	LeadID string
	// HolderOrgNodeID và HolderOrgPath là nút tổ chức giữ hộp thư.
	HolderOrgNodeID int64
	HolderOrgPath   string
	// SourceID là nguồn của data. Nil nghĩa là data không thuộc nguồn cụ thể.
	SourceID *int64
	// SourceCode là mã nguồn hiển thị.
	SourceCode string
	// Status là trạng thái mục hộp thư, xem LeadHold*.
	Status string
	// OriginalStatus là trạng thái của lead trước khi vào hộp thư.
	OriginalStatus string
	// CreatedAt là thời điểm data vào hộp thư.
	CreatedAt time.Time
	// AssignedAt là thời điểm chia. Nil nghĩa là chưa chia.
	AssignedAt *time.Time
	// AssignedToUserID là người nhận. Rỗng nghĩa là chưa chia.
	AssignedToUserID string
	// AssignedToOrgNodeID và AssignedToOrgPath là vị trí của người nhận.
	AssignedToOrgNodeID int64
	AssignedToOrgPath   string
	// ActorUserID là người thực hiện chia.
	ActorUserID string
	// LeadStatus là trạng thái hiện tại của lead (để hiển thị).
	LeadStatus string
	// AliasName là tên gợi nhớ của lead.
	AliasName string
	// PhoneMasked là SĐT đã che. Hộp thư không bao giờ trả SĐT thô cho người
	// không phải chủ sở hữu.
	PhoneMasked string
}
