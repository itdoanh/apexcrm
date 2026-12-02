package service

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
)

// Clock cung cấp thời gian. Được inject để kiểm thử.
type Clock interface {
	Now() time.Time
}

// Repository mở transaction và cung cấp các thao tác dữ liệu trong đó.
type Repository interface {
	WithTx(ctx context.Context, fn func(tx Tx) error) error
}

// Tx gom các thao tác dữ liệu chạy trong cùng một transaction.
type Tx interface {
	// ListNotifications đọc thông báo cá nhân theo bộ lọc và keyset phân trang.
	ListNotifications(ctx context.Context, q NotificationQuery) ([]domain.Notification, error)
	// GetNotification đọc một thông báo cá nhân theo id.
	GetNotification(ctx context.Context, id string) (domain.Notification, error)
	// MarkNotificationRead đánh dấu thông báo đã đọc hoặc chưa đọc.
	MarkNotificationRead(ctx context.Context, id string, read bool, now time.Time) (domain.Notification, error)
	// SetNotificationPinned ghim hoặc bỏ ghim thông báo.
	SetNotificationPinned(ctx context.Context, id string, pinned bool) (domain.Notification, error)
	// DeleteNotification xoá thông báo cá nhân.
	DeleteNotification(ctx context.Context, id string) error
	// UnreadCounts đọc số thông báo chưa đọc theo danh mục của người dùng.
	UnreadCounts(ctx context.Context, userID string) (domain.UnreadCounts, error)
	// ListBroadcasts đọc các thông báo broadcast còn hiệu lực, phù hợp phạm vi người gọi.
	ListBroadcasts(ctx context.Context, a domain.Actor) ([]domain.Broadcast, error)
	// GetBroadcast đọc một thông báo broadcast theo id.
	GetBroadcast(ctx context.Context, id string) (domain.Broadcast, error)
	// MarkBroadcastRead đánh dấu thông báo broadcast đã đọc cho người gọi.
	MarkBroadcastRead(ctx context.Context, broadcastID, userID string, now time.Time) error
	// InsertBroadcast ghi thông báo broadcast mới.
	InsertBroadcast(ctx context.Context, b domain.Broadcast, now time.Time) (domain.Broadcast, error)
	// DeleteBroadcast xoá thông báo broadcast.
	DeleteBroadcast(ctx context.Context, id string) error
	// ListPolicies đọc chính sách thông báo theo phạm vi và mã sự kiện.
	ListPolicies(ctx context.Context, scope domain.ScopeType, eventCode, targetPath, targetUser string) ([]domain.Policy, error)
	// GetPolicy đọc một chính sách theo id.
	GetPolicy(ctx context.Context, id int64) (domain.Policy, error)
	// UpsertPolicy ghi chính sách, tạo mới nếu chưa có, và trả bản ghi đã lưu.
	UpsertPolicy(ctx context.Context, p domain.Policy, now time.Time) (domain.Policy, error)
	// DeletePolicy xoá chính sách.
	DeletePolicy(ctx context.Context, id int64) error
	// PolicyCandidates đọc các dòng chính sách có thể áp dụng cho một người dùng.
	PolicyCandidates(ctx context.Context, eventCode, userID, orgPath string) ([]domain.PolicyCandidate, error)
	// TreePolicyCandidates đọc các dòng chính sách cấp cây áp dụng cho một cây.
	TreePolicyCandidates(ctx context.Context, eventCode string, treeID int64) ([]domain.TreePolicyCandidate, error)
	// ListTreePolicies đọc chính sách cấp cây theo bộ lọc cây và mã sự kiện.
	ListTreePolicies(ctx context.Context, treeID int64, eventCode string) ([]domain.TreePolicy, error)
	// GetTreePolicy đọc một chính sách cấp cây theo id.
	GetTreePolicy(ctx context.Context, id int64) (domain.TreePolicy, error)
	// UpsertTreePolicy ghi chính sách cấp cây, tạo mới nếu chưa có.
	UpsertTreePolicy(ctx context.Context, p domain.TreePolicy, now time.Time) (domain.TreePolicy, error)
	// DeleteTreePolicy xoá một chính sách cấp cây.
	DeleteTreePolicy(ctx context.Context, id int64) error
	// InsertOutbox ghi sự kiện vào outbox trong cùng transaction với nghiệp vụ.
	InsertOutbox(ctx context.Context, ev OutboxEvent) error

	// InsertDigestEvent ghi một sự kiện vào bảng đệm cho bộ gom tin.
	InsertDigestEvent(ctx context.Context, eventCode, userID, orgPath string, treeID int64, data map[string]any, now time.Time) error
	// PendingDigestGroups liệt kê các nhóm sự kiện chờ gom.
	//
	// Mỗi nhóm là một cặp (mã sự kiện, người nhận). Chỉ những sự kiện chưa
	// được gom và chưa bị bỏ qua mới được trả về.
	PendingDigestGroups(ctx context.Context, since time.Time, eventCode string) ([]DigestGroup, error)
	// DigestEvents đọc các sự kiện chờ gom của một nhóm trong khoảng thời gian.
	DigestEvents(ctx context.Context, group DigestGroup, since time.Time) ([]DigestEvent, error)
	// MarkDigestAggregated đánh dấu sự kiện đã được gom vào một thông báo.
	MarkDigestAggregated(ctx context.Context, group DigestGroup, notificationID string) error
	// MarkDigestDiscarded đánh dấu sự kiện bị bỏ qua vì chế độ giao là OFF.
	MarkDigestDiscarded(ctx context.Context, group DigestGroup) error
	// InsertNotification ghi một thông báo cá nhân mới và cập nhật bộ đếm chưa đọc.
	InsertNotification(ctx context.Context, n domain.Notification, now time.Time) error
}

// BadgeCache lưu bộ đếm chưa đọc trên Valkey để badge mở trong dưới 1 mili giây.
//
// Theo `yeucau.md` §8.3, key `notif:unread:{user_id}` lưu hash đếm theo danh mục,
// tránh `COUNT(*)` trên PostgreSQL mỗi lần mở trang.
type BadgeCache interface {
	// Get đọc bộ đếm chưa đọc đã lưu trong cache.
	Get(ctx context.Context, userID string) (domain.UnreadCounts, bool, error)
	// Set ghi bộ đếm chưa đọc vào cache.
	Set(ctx context.Context, userID string, counts domain.UnreadCounts) error
	// Invalidate xoá cache của một người dùng.
	Invalidate(ctx context.Context, userID string) error
}

// NotificationQuery mô tả phạm vi và phân trang của danh sách thông báo.
type NotificationQuery struct {
	// RecipientUserID là người nhận. Luôn bắt buộc.
	RecipientUserID string
	// Categories lọc theo danh mục. Rỗng nghĩa là không lọc.
	//
	// Dùng danh sách thay vì một chuỗi vì nhóm đếm gộp nhiều danh mục
	// (ví dụ `hr_sla` gộp `HR_APPROVAL` và `SLA_COMPLIANCE`).
	Categories []string
	// OnlyUnread chỉ lấy thông báo chưa đọc.
	OnlyUnread bool
	// Search lọc theo tiêu đề và tóm tắt.
	Search string
	// After là vị trí con trỏ của trang trước. Nil nghĩa là trang đầu.
	After *Cursor
	// Limit là số dòng tối đa cần lấy.
	Limit int
}

// Cursor là vị trí con trỏ cho keyset pagination.
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

// OutboxEvent là sự kiện được ghi vào outbox trong cùng transaction với nghiệp vụ.
type OutboxEvent struct {
	EventID      string
	EventType    string
	Topic        string
	PartitionKey string
	Payload      []byte
}

// DigestGroup là một nhóm sự kiện chờ gom, gồm một mã sự kiện và một người nhận.
type DigestGroup struct {
	// EventCode là mã sự kiện thông báo.
	EventCode string
	// RecipientUserID là người nhận.
	RecipientUserID string
	// OrgPath là đường dẫn tổ chức của người nhận, dùng để phân giải chính sách tầng 2.
	OrgPath string
	// TreeID là cây tổ chức của người nhận, dùng để phân giải chính sách tầng cây.
	//
	// Giá trị 0 nghĩa là sự kiện không xác định được cây (sự kiện cũ hơn
	// migration 0002): khi đó không có tầng cấu hình theo cây nào áp dụng.
	TreeID int64
}

// DigestEvent là một sự kiện đơn lẻ trong nhóm chờ gom.
type DigestEvent struct {
	// ID là khóa dòng trong bảng `notification_events`.
	ID int64
	// EventCode là mã sự kiện thông báo.
	EventCode string
	// RecipientUserID là người nhận.
	RecipientUserID string
	// OrgPath là đường dẫn tổ chức của người nhận.
	OrgPath string
	// Timestamp là thời điểm sự kiện xảy ra.
	Timestamp time.Time
	// Data là dữ liệu chi tiết của sự kiện.
	Data map[string]any
}
