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
}
