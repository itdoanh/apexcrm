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
	// ListStatuses đọc danh mục trạng thái động. Khi includeInactive = false thì bỏ trạng thái đã ẩn.
	ListStatuses(ctx context.Context, includeInactive bool) ([]domain.Status, error)
	// GetStatusByCode đọc một trạng thái theo mã. Khi lock = true, dòng bị khóa đến hết transaction.
	// Không tìm thấy thì trả ErrNotFound.
	GetStatusByCode(ctx context.Context, code string, lock bool) (domain.Status, error)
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
	// InsertCustomerTransaction ghi một giao dịch tài chính của khách hàng.
	InsertCustomerTransaction(ctx context.Context, tx domain.CustomerTransaction) error
	// AddCustomerTotals cộng dồn doanh thu, ký quỹ và khối lượng lô của khách hàng.
	AddCustomerTotals(ctx context.Context, customerID, revenue, margin, lotVolume string) error
	// MarkLeadConverted đánh dấu lead đã chuyển đổi thành khách hàng.
	MarkLeadConverted(ctx context.Context, leadID, customerID, statusCode string) error
	// ListSlaRules đọc danh sách luật SLA, sắp theo ưu tiên.
	ListSlaRules(ctx context.Context, statusCode string, includeInactive bool) ([]domain.SlaRule, error)
	// GetSlaRule đọc một luật SLA theo id. Khi lock = true, dòng bị khóa đến hết transaction.
	GetSlaRule(ctx context.Context, id int64, lock bool) (domain.SlaRule, error)
	// InsertSlaRule ghi luật SLA mới và trả bản ghi đã lưu.
	InsertSlaRule(ctx context.Context, r domain.SlaRule) (domain.SlaRule, error)
	// UpdateSlaRule ghi lại luật SLA sau khi sửa.
	UpdateSlaRule(ctx context.Context, r domain.SlaRule) (domain.SlaRule, error)
	// InsertAuditEvent ghi một dòng nhật ký kiểm toán vào bảng `outbox_audit_events`.
	//
	// Hàm này phải được gọi BÊN TRONG transaction của nghiệp vụ, để nghiệp vụ
	// thành công là chắc chắn có nhật ký (nguyên tắc Zero-Omission của
	// `yeucau.md` §4 tầng 2).
	InsertAuditEvent(ctx context.Context, ev domain.AuditEvent) error
}
