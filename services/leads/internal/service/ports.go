// Package service chứa use case Lead. Các cổng (port) bên dưới do tầng repository hiện thực.
package service

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// Clock cung cấp thời gian. Được inject để kiểm thử.
type Clock interface {
	Now() time.Time
}

// PhoneCipher mã hóa và giải mã SĐT. Hiện thực bởi crypto.Cipher (AES-256-GCM).
type PhoneCipher interface {
	Encrypt(plaintext []byte) ([]byte, error)
	Decrypt(sealed []byte) ([]byte, error)
}

// PhoneIndexer tính chỉ mục HMAC của SĐT E.164. Hiện thực bởi crypto.BlindIndexer.
type PhoneIndexer interface {
	Index(phoneE164 string) []byte
}

// Repository mở transaction và cung cấp các thao tác dữ liệu trong đó.
type Repository interface {
	WithTx(ctx context.Context, fn func(tx Tx) error) error
}

// LeadQuery mô tả phạm vi và phân trang của danh sách lead.
// Nhân viên (StaffOnly) chỉ thấy lead do UserID sở hữu. Quản lý thấy lead có owner_org_path nằm trong OrgPath.
type LeadQuery struct {
	TreeID    int64
	StaffOnly bool
	UserID    string
	OrgPath   string
	// After là vị trí con trỏ của trang trước. Nil nghĩa là trang đầu.
	After *Cursor
	// Limit là số dòng tối đa cần lấy. Repository trả về tối đa Limit dòng.
	Limit int
}

// CustomerQuery mô tả phạm vi và phân trang của danh sách khách hàng.
//
// Áp dụng cùng quy tắc BOLA guard như lead: nhân viên cấp 6 chỉ thấy khách
// hàng của mình, cấp quản lý thấy khách hàng trong nhánh của mình.
type CustomerQuery struct {
	TreeID    int64
	StaffOnly bool
	UserID    string
	OrgPath   string
	// After là vị trí con trỏ của trang trước. Nil nghĩa là trang đầu.
	After *Cursor
	// Limit là số dòng tối đa cần lấy.
	Limit int
}

// FunnelQuery mô tả phạm vi đọc số liệu phễu chuyển đổi.
//
// From và To là mốc thời gian, kiểu any để truyền nil khi không lọc. Dùng any
// thay vì *time.Time để repository không phải dựng nhiều biến thể câu truy vấn.
type FunnelQuery struct {
	TreeID int64
	// SourceID là nguồn data. 0 nghĩa là tất cả nguồn.
	SourceID int64
	// From là mốc bắt đầu (không bao gồm). Nil nghĩa là không lọc.
	//
	// Dùng *time.Time thay vì any: đóng gói con trỏ nil vào interface `any` tạo
	// ra interface khác nil, khiến câu truy vấn luôn ghép điều kiện lọc với
	// giá trị NULL và luôn trả về 0 dòng.
	From *time.Time
	// To là mốc kết thúc (không bao gồm). Nil nghĩa là không lọc.
	To *time.Time
}

// OrphanHoldQuery mô tả phạm vi và phân trang của danh sách data treo.
//
// Data treo neo tại nhánh của nhân sự nghỉ việc, nên phạm vi lọc theo
// `OrgPath` (nhánh cha bao gồm mọi nhánh con).
type OrphanHoldQuery struct {
	TreeID int64
	// OrgPath là nhánh cây của người gọi. Rỗng nghĩa là không lọc theo nhánh.
	OrgPath string
	// OrphanUserID là nhân sự nghỉ việc cần xem data treo. Rỗng nghĩa là tất cả.
	OrphanUserID string
	// After là vị trí con trỏ của trang trước. Nil nghĩa là trang đầu.
	After *Cursor
	// Limit là số dòng tối đa cần lấy.
	Limit int
}

// LeadHoldQuery mô tả phạm vi và phân trang của hộp thư chờ chia thủ công.
//
// Hộp thư neo tại nhánh của cấp đang giữ data, nên phạm vi lọc theo
// `OrgPath` (nhánh cha bao gồm mọi nhánh con).
type LeadHoldQuery struct {
	TreeID int64
	// OrgPath là nhánh cây của người gọi. Rỗng nghĩa là không lọc theo nhánh.
	OrgPath string
	// Status là trạng thái mục hộp thư cần lọc. Rỗng nghĩa là chỉ lấy hộp thư
	// đang chờ (`PENDING`), vì đó là hộp thư mà quản lý cần xử lý.
	Status string
	// SourceID là nguồn của data. 0 nghĩa là tất cả nguồn.
	SourceID int64
	// After là vị trí con trỏ của trang trước. Nil nghĩa là trang đầu.
	After *Cursor
	// Limit là số dòng tối đa cần lấy.
	Limit int
}

// Tx gom các thao tác dữ liệu chạy trong cùng một transaction.
type Tx interface {
	// InsertLead ghi lead mới. Trùng SĐT trong cây thì trả ErrDuplicatePhone.
	InsertLead(ctx context.Context, lead domain.Lead) error
	// GetLead đọc lead theo id trong đúng cây. Khi lock = true, dòng bị khóa đến hết transaction.
	// Không tìm thấy thì trả ErrNotFound.
	GetLead(ctx context.Context, treeID int64, id string, lock bool) (domain.Lead, error)
	// ListLeads đọc lead theo phạm vi và keyset (created_at DESC, id DESC).
	ListLeads(ctx context.Context, q LeadQuery) ([]domain.Lead, error)
	// UpdateLead ghi lại các cột có thể sửa, khi version trong DB còn bằng expectedVersion.
	// Không khớp thì trả ErrStaleVersion.
	UpdateLead(ctx context.Context, lead domain.Lead, expectedVersion int) error
	// InsertActivity ghi lịch sử thao tác. Detail không được chứa SĐT thô.
	InsertActivity(ctx context.Context, act domain.Activity) error
	// InsertOutbox ghi sự kiện vào outbox trong cùng transaction với nghiệp vụ (Transactional Outbox).
	InsertOutbox(ctx context.Context, ev OutboxEvent) error
	// InsertLeadSource ghi nguồn webhook mới và trả ID.
	InsertLeadSource(ctx context.Context, src domain.LeadSource) (int64, error)
	// ListLeadSources đọc danh sách nguồn data của một cây.
	ListLeadSources(ctx context.Context, treeID int64, ownerOrgPath string) ([]domain.LeadSource, error)
	// GetLeadSourceByToken đọc nguồn đang hoạt động theo webhook token. Không có thì trả ErrNotFound.
	GetLeadSourceByToken(ctx context.Context, token string) (domain.LeadSource, error)
	// InsertImportBatch ghi lô nhập và trả ID. Trùng (source_id, idempotency_key) thì trả ErrConflict.
	InsertImportBatch(ctx context.Context, batch domain.ImportBatch) (int64, error)
	// GetImportBatchByKey đọc lô đã nhập theo idempotency key của một nguồn.
	GetImportBatchByKey(ctx context.Context, sourceID int64, key string) (domain.ImportBatch, error)
	// UpdateImportBatchCounts ghi số dòng theo từng kết quả khi lô đã xử lý xong.
	UpdateImportBatchCounts(ctx context.Context, batchID int64, created, merged, skipped, failed int) error
	// InsertImportLog ghi kết quả từng dòng. Không chứa SĐT thô.
	InsertImportLog(ctx context.Context, log domain.ImportLog) error
	// GetLeadByPhoneHash đọc lead theo phone_hash trong cây. Không có thì trả ErrNotFound.
	GetLeadByPhoneHash(ctx context.Context, treeID int64, phoneHash []byte) (domain.Lead, error)
	// LockTreeForImport khóa tư vấn theo cây đến hết transaction, để các lô nhập cùng cây chạy tuần tự.
	LockTreeForImport(ctx context.Context, treeID int64) error
	// ListStatuses đọc danh mục trạng thái động của một cây. Khi includeInactive = false thì bỏ trạng thái đã ẩn.
	ListStatuses(ctx context.Context, treeID int64, includeInactive bool) ([]domain.Status, error)
	// GetStatusByCode đọc một trạng thái theo mã trong một cây. Khi lock = true, dòng bị khóa đến hết transaction.
	// Không tìm thấy thì trả ErrNotFound.
	GetStatusByCode(ctx context.Context, treeID int64, code string, lock bool) (domain.Status, error)
	// InsertStatus ghi trạng thái mới và trả bản ghi đã lưu. Trùng mã thì trả ErrConflict.
	InsertStatus(ctx context.Context, st domain.Status) (domain.Status, error)
	// UpdateStatus ghi lại trạng thái sau khi sửa và trả bản ghi đã lưu.
	UpdateStatus(ctx context.Context, st domain.Status) (domain.Status, error)
	// InsertOwnershipHistory ghi một dòng lịch sử sở hữu của lead.
	InsertOwnershipHistory(ctx context.Context, h domain.OwnershipHistory) error
	// ListOwnershipHistory đọc lịch sử sở hữu của một lead, mới nhất trước.
	ListOwnershipHistory(ctx context.Context, leadID string) ([]domain.OwnershipHistory, error)
	// InsertCustomer ghi khách hàng mới. Mã khách hàng do DB sinh.
	InsertCustomer(ctx context.Context, c domain.Customer) (domain.Customer, error)
	// GetCustomer đọc khách hàng theo id trong cây.
	GetCustomer(ctx context.Context, treeID int64, id string) (domain.Customer, error)
	// GetCustomerByPhoneHash đọc khách hàng theo chỉ mục HMAC SĐT trong cây.
	GetCustomerByPhoneHash(ctx context.Context, treeID int64, phoneHash []byte) (domain.Customer, error)
	// ListCustomers đọc danh sách khách hàng trong cây theo phạm vi và keyset.
	//
	// Ràng buộc phạm vi nằm ở tầng SQL, không phải kiểm tra ở tầng ứng dụng.
	ListCustomers(ctx context.Context, q CustomerQuery) ([]domain.Customer, error)
	// ListActivities đọc lịch sử thao tác của một lead, mới nhất trước.
	ListActivities(ctx context.Context, leadID string, limit int) ([]domain.Activity, error)
	// InsertCustomerTransaction ghi một giao dịch tài chính của khách hàng.
	InsertCustomerTransaction(ctx context.Context, tx domain.CustomerTransaction) error
	// AddCustomerTotals cộng dồn doanh thu, ký quỹ và khối lượng lô của khách hàng.
	AddCustomerTotals(ctx context.Context, customerID, revenue, margin, lotVolume string) error
	// MarkLeadConverted đánh dấu lead đã chuyển đổi thành khách hàng.
	MarkLeadConverted(ctx context.Context, leadID, customerID, statusCode string) error
	// ListSlaRules đọc danh sách luật SLA của một cây, sắp theo ưu tiên.
	ListSlaRules(ctx context.Context, treeID int64, statusCode string, includeInactive bool) ([]domain.SlaRule, error)
	// GetSlaRule đọc một luật SLA theo id. Khi lock = true, dòng bị khóa đến hết transaction.
	GetSlaRule(ctx context.Context, id int64, lock bool) (domain.SlaRule, error)
	// InsertSlaRule ghi luật SLA mới và trả bản ghi đã lưu.
	InsertSlaRule(ctx context.Context, r domain.SlaRule) (domain.SlaRule, error)
	// UpdateSlaRule ghi lại luật SLA sau khi sửa.
	UpdateSlaRule(ctx context.Context, r domain.SlaRule) (domain.SlaRule, error)

	// ListAdminTreeLeads đọc danh sách lead của một cây cho System Admin.
	//
	// Không lọc theo nhánh cây và không lọc theo chủ sở hữu: đây là phạm vi
	// xuyên cây của tầng quản trị. Cột SĐT đã che là cột duy nhất được đọc.
	ListAdminTreeLeads(ctx context.Context, treeID int64, status string, sourceID int64, after *Cursor, limit int) ([]domain.Lead, error)
	// CountAdminTreeLeads đếm số lead của một cây theo bộ lọc trạng thái và nguồn.
	CountAdminTreeLeads(ctx context.Context, treeID int64, status string, sourceID int64) (int, error)
	// InsertAuditEvent ghi một dòng nhật ký kiểm toán vào bảng `outbox_audit_events`.
	//
	// Hàm này phải được gọi BÊN TRONG transaction của nghiệp vụ, để nghiệp vụ
	// thành công là chắc chắn có nhật ký (nguyên tắc Zero-Omission của
	// `yeucau.md` §4 tầng 2).
	InsertAuditEvent(ctx context.Context, ev domain.AuditEvent) error

	// InsertCampaign ghi chiến dịch marketing mới.
	InsertCampaign(ctx context.Context, c domain.MarketingCampaign) (domain.MarketingCampaign, error)
	// ListCampaigns đọc danh sách chiến dịch của một cây. sourceID = 0 là tất cả.
	ListCampaigns(ctx context.Context, treeID int64, sourceID int64) ([]domain.MarketingCampaign, error)
	// InsertAdSpend ghi chi phí quảng cáo của một nguồn trong một ngày.
	InsertAdSpend(ctx context.Context, s domain.AdSpend) (domain.AdSpend, error)
	// ListAdSpend đọc chi phí quảng cáo trong khoảng thời gian.
	//
	// from và to là mốc ngày. Nil nghĩa là không lọc theo ngày.
	ListAdSpend(ctx context.Context, treeID int64, sourceID int64, from, to *time.Time) ([]domain.AdSpend, error)
	// InsertCommissionEntry ghi một bút toán hoa hồng mới.
	InsertCommissionEntry(ctx context.Context, e domain.CommissionEntry) (domain.CommissionEntry, error)
	// ListCommissionEntries đọc sổ cái hoa hồng theo người, nguồn và kỳ.
	ListCommissionEntries(ctx context.Context, treeID int64, userID, stream, period string) ([]domain.CommissionEntry, error)
	// GetCommissionEntry đọc một bút toán hoa hồng theo id.
	GetCommissionEntry(ctx context.Context, id string, lock bool) (domain.CommissionEntry, error)
	// UpdateCommissionStatus ghi trạng thái đối soát mới, chỉ đi được một chiều.
	UpdateCommissionStatus(ctx context.Context, id, status, approvedBy string) (domain.CommissionEntry, error)
	// Funnel đếm số liệu phễu chuyển đổi của một nguồn trong khoảng thời gian.
	Funnel(ctx context.Context, q FunnelQuery) (domain.MarketingFunnel, error)

	// ListOrphanHolds đọc danh sách lead đang treo trong phạm vi cây.
	ListOrphanHolds(ctx context.Context, q OrphanHoldQuery) ([]domain.OrphanHold, error)
	// CountOrphanHolds đếm số lead treo trong phạm vi, dùng cho phân trang.
	CountOrphanHolds(ctx context.Context, q OrphanHoldQuery) (int, error)
	// InsertOrphanTransfer ghi một dòng nhật ký bàn giao data treo.
	InsertOrphanTransfer(ctx context.Context, tr domain.OrphanTransfer) error
	// ListOrphanTransfers đọc lịch sử bàn giao data treo của một nhân sự.
	ListOrphanTransfers(ctx context.Context, treeID int64, orphanUserID string, limit int) ([]domain.OrphanTransfer, error)
	// MarkLeadsOrphanHold đánh dấu lead của nhân sự nghỉ việc là đang treo.
	// Trả về danh sách mã lead đã đánh dấu.
	MarkLeadsOrphanHold(ctx context.Context, treeID int64, orphanUserID, orgPath string, at time.Time) ([]string, error)

	// InsertLeadHold ghi một lead vào hộp thư chờ chia thủ công.
	//
	// Trùng lead đã có trong hộp thư thì trả ErrConflict, để một data không
	// nằm trong hai hộp thư cùng lúc.
	InsertLeadHold(ctx context.Context, h domain.LeadHold) error
	// ListLeadHolds đọc danh sách mục hộp thư theo phạm vi cây và trạng thái.
	ListLeadHolds(ctx context.Context, q LeadHoldQuery) ([]domain.LeadHold, error)
	// CountLeadHolds đếm số mục hộp thư trong phạmvi, dùng cho phân trang.
	CountLeadHolds(ctx context.Context, q LeadHoldQuery) (int, error)
	// GetLeadHold đọc một mục hộp thư theo mã lead, khoá dòng khi lock = true.
	// Không tìm thấy thì trả ErrNotFound.
	GetLeadHold(ctx context.Context, leadID string, lock bool) (domain.LeadHold, error)
	// AssignLeadHold đánh dấu một mục hộp thư đã chia cho người nhận.
	AssignLeadHold(ctx context.Context, leadID string, toUserID string, toOrgNodeID int64, toOrgPath string, actorUserID string, at time.Time) error
}
