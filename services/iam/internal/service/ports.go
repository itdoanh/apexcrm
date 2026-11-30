// Package service chứa use case IAM. Các cổng (port) bên dưới do tầng repository hiện thực.
package service

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Clock cung cấp thời gian. Được inject để kiểm thử hạn sử dụng link mời.
type Clock interface {
	Now() time.Time
}

// Repository mở transaction và cung cấp các thao tác dữ liệu trong đó.
type Repository interface {
	WithTx(ctx context.Context, fn func(tx Tx) error) error
}

// Tx gom các thao tác dữ liệu chạy trong cùng một transaction.
type Tx interface {
	InsertTree(ctx context.Context, code, name string, bootstrap bool) (domain.Tree, error)
	GetTree(ctx context.Context, id int64) (domain.Tree, error)
	SetTreeBootstrap(ctx context.Context, id int64, on bool) error

	InsertNode(ctx context.Context, treeID int64, path, name, dept string) (domain.Node, error)
	GetNode(ctx context.Context, id int64) (domain.Node, error)
	NodeExistsByPath(ctx context.Context, treeID int64, path string) (bool, error)

	InsertUser(ctx context.Context, u domain.User) (string, error)
	// GetUser đọc người dùng. Khi lock = true, dòng bị khóa đến hết transaction.
	GetUser(ctx context.Context, id string, lock bool) (domain.User, error)
	// GetUserByGoogleSub đọc người dùng theo google_sub đã xác minh. Không có thì trả ErrNotFound.
	GetUserByGoogleSub(ctx context.Context, sub string) (domain.User, error)
	SaveUser(ctx context.Context, u domain.User) error
	NextEmployeeCode(ctx context.Context) (string, error)

	InsertInvite(ctx context.Context, link domain.InviteLink, createdBy string, createdLevel int) error
	// ConsumeInvite tăng số lần dùng nguyên tử nếu link còn hiệu lực. Link hết hiệu lực trả ErrInviteUnusable.
	ConsumeInvite(ctx context.Context, token string, now time.Time) (domain.InviteLink, error)

	// InsertAudit ghi nhật ký kiểm toán. actorID rỗng nghĩa là không có người thực hiện.
	InsertAudit(ctx context.Context, actorID, action, targetID string, detail map[string]any) error

	// SystemFeatureFlags đọc toàn bộ cờ tính năng cấp hệ thống.
	SystemFeatureFlags(ctx context.Context) (map[string]bool, error)
	// NodeFeatureFlags đọc cờ tính năng của một nút tổ chức.
	NodeFeatureFlags(ctx context.Context, nodeID int64) (map[string]domain.NodeFeatureFlag, error)
	// SetNodeFeatureFlag bật hoặc tắt cờ tính năng của nút. byAdmin phân biệt
	// thao tác của System Admin với thao tác của cấp quản lý.
	SetNodeFeatureFlag(ctx context.Context, nodeID int64, key string, byAdmin, enabled bool) error
	// SetSystemFeatureFlag bật hoặc tắt cờ tính năng cấp hệ thống.
	SetSystemFeatureFlag(ctx context.Context, key string, enabled bool, adminID string) error

	// LookupDirectoryEntry tra cứu nhân sự theo mã nhân viên. Chỉ trả thông tin
	// công khai trong tổ chức.
	LookupDirectoryEntry(ctx context.Context, employeeCode string) (domain.DirectoryEntry, error)

	// InsertOutbox ghi sự kiện vào outbox trong cùng transaction với nghiệp vụ (Transactional Outbox).
	InsertOutbox(ctx context.Context, ev OutboxEvent) error
}
