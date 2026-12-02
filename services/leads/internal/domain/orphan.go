package domain

import "time"

// Loại bàn giao data treo của nhân sự nghỉ việc.
//
// `yeucau.md` §2.4.4 yêu cầu cấp trên trực tiếp chọn một trong hai cách:
// chuyển thủ công từng data cho từng sale cụ thể, hoặc chuyển hàng loạt về
// kho số của Nhóm/Phòng.
const (
	// OrphanTransferManual là chuyển một data treo cho một nhân viên cụ thể.
	OrphanTransferManual = "MANUAL_TO_USER"
	// OrphanTransferBatchPool là chuyển hàng loạt data treo về kho số.
	OrphanTransferBatchPool = "BATCH_TO_POOL"
)

// Nhãn hiển thị của trạng thái treo.
//
// `yeucau.md` §2.4.4: "ORPHAN_HOLD gắn nhãn *Thuộc NV đã nghỉ việc*".
const OrphanHoldLabel = "Thuộc NV đã nghỉ việc"

// OrphanHold là một lead đang ở trạng thái treo vì chủ sở hữu nghỉ việc.
//
// Lead treo vẫn neo tại nhánh của nhân sự nghỉ việc (`OwnerOrgPath`), nên cấp
// trên nhìn thấy trong phạm vi cây của mình và có thể bàn giao.
type OrphanHold struct {
	// LeadID là mã lead.
	LeadID string
	// TreeID là cây tổ chức sở hữu lead.
	TreeID int64
	// OrphanUserID là nhân sự đã nghỉ việc đang giữ data.
	OrphanUserID string
	// OwnerOrgNodeID và OwnerOrgPath là vị trí của nhân sự nghỉ việc.
	OwnerOrgNodeID int64
	OwnerOrgPath   string
	// AliasName là tên gợi nhớ của lead.
	AliasName string
	// PhoneMasked là SĐT đã che. Lead treo không được trả SĐT thô cho người
	// không phải chủ sở hữu.
	PhoneMasked string
	// SourceCode là nguồn của lead.
	SourceCode string
	// Status là trạng thái chăm sóc hiện tại.
	Status string
	// OrphanHoldAt là thời điểm lead được đánh dấu treo.
	OrphanHoldAt time.Time
	// LeadCreatedAt là thời điểm lead được tạo.
	LeadCreatedAt time.Time
}

// OrphanTransfer là một dòng nhật ký bàn giao data treo.
type OrphanTransfer struct {
	// ID là mã dòng nhật ký.
	ID int64
	// TreeID là cây tổ chức.
	TreeID int64
	// OrphanUserID là nhân sự nghỉ việc.
	OrphanUserID string
	// LeadID là lead được bàn giao.
	LeadID string
	// TransferType là loại bàn giao, xem OrphanTransfer*.
	TransferType string
	// ToUserID là người nhận. Rỗng khi chuyển về kho số.
	ToUserID string
	// ToOrgNodeID và ToOrgPath là vị trí của người nhận.
	ToOrgNodeID int64
	ToOrgPath   string
	// PoolOrgPath là kho số nhận lead khi chuyển hàng loạt.
	PoolOrgPath string
	// ActorUserID là cấp trên thực hiện bàn giao.
	ActorUserID string
	// Detail là chi tiết thêm.
	Detail map[string]any
	// CreatedAt là thời điểm bàn giao.
	CreatedAt time.Time
}
