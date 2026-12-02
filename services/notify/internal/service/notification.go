package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/apexfintech/crm/services/notify/internal/platform/ids"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
	// TopicNotifications là topic Kafka phát sự kiện thông báo đã tạo.
	TopicNotifications = "crm.notifications.created"
	// EventNotificationCreated là loại sự kiện thông báo đã tạo.
	EventNotificationCreated = "crm.notifications.created"
)

// Service chứa các use case của Trung tâm Thông báo. Mọi quyết định quyền nằm ở đây.
type Service struct {
	repo  Repository
	clock Clock
	badge BadgeCache
	// push gửi thông báo tới hub WebSocket của người nhận. Có thể nil.
	push PushSender
}

// PushSender đẩy một thông báo tới hub thời gian thực của người nhận.
type PushSender interface {
	// PushToUser gửi một thông báo tới tất cả phiên đang mở của người nhận.
	PushToUser(userID string, notification domain.Notification) error
	// PushUnreadCount gửi bộ đếm chưa đọc mới tới các phiên đang mở.
	//
	// Hàm này không trả lỗi: đẩy badge là thao tác phụ, lỗi không được làm hỏng
	// việc ghi thông báo.
	PushUnreadCount(userID string, counts domain.UnreadCounts)
}

// New tạo use case Trung tâm Thông báo. Thiếu phụ thuộc bắt buộc thì trả lỗi.
func New(repo Repository, clock Clock, badge BadgeCache) (*Service, error) {
	switch {
	case repo == nil:
		return nil, errors.New("thiếu kho dữ liệu thông báo")
	case clock == nil:
		return nil, errors.New("thiếu đồng hồ")
	}
	return &Service{repo: repo, clock: clock, badge: badge}, nil
}

// SetPushSender gắn bộ đẩy thông báo thời gian thực. Được gọi sau khi khởi tạo
// hub, vì hub cần service để đọc trạng thái.
func (s *Service) SetPushSender(p PushSender) {
	s.push = p
}

// now trả thời điểm hiện tại, cắt về micro giây để khớp độ chính xác của PostgreSQL và cursor.
func (s *Service) now() time.Time {
	return s.clock.Now().UTC().Truncate(time.Microsecond)
}

// ListPage là một trang danh sách thông báo. NextCursor rỗng nghĩa là đã hết dữ liệu.
type ListPage struct {
	Items      []domain.Notification
	NextCursor string
}

// ListNotifications trả một trang thông báo cá nhân của người gọi.
func (s *Service) ListNotifications(ctx context.Context, a domain.Actor, limit int, rawCursor, category string, onlyUnread bool, search string) (ListPage, error) {
	if err := a.Authorize(); err != nil {
		return ListPage{}, err
	}
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	// Tham số danh mục chấp nhận cả mã danh mục chuẩn lẫn tên nhóm rút gọn
	// mà bộ đếm chưa đọc trả về (xem `domain.ResolveCategoryFilter`).
	categories, err := domain.ResolveCategoryFilter(category)
	if err != nil {
		return ListPage{}, fmt.Errorf("%w: %w", domain.ErrInvalidInput, err)
	}
	q := NotificationQuery{
		RecipientUserID: a.UserID,
		Categories:      categories,
		OnlyUnread:      onlyUnread,
		Search:          strings.TrimSpace(search),
		Limit:           limit + 1,
	}
	if rawCursor != "" {
		c, err := DecodeCursor(rawCursor)
		if err != nil {
			return ListPage{}, err
		}
		q.After = &c
	}

	var rows []domain.Notification
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		r, err := tx.ListNotifications(ctx, q)
		if err != nil {
			return err
		}
		rows = r
		return nil
	})
	if err != nil {
		return ListPage{}, err
	}

	page := ListPage{Items: rows}
	if len(rows) > limit {
		page.Items = rows[:limit]
		last := page.Items[limit-1]
		page.NextCursor = EncodeCursor(Cursor{CreatedAt: last.CreatedAt, ID: last.ID})
	}
	return page, nil
}

// GetNotification trả chi tiết một thông báo của người gọi.
//
// Thông báo không thuộc người gọi trả ErrNotFound, để không lộ sự tồn tại.
func (s *Service) GetNotification(ctx context.Context, a domain.Actor, id string) (domain.Notification, error) {
	if err := a.Authorize(); err != nil {
		return domain.Notification{}, err
	}
	if !domain.IsUUID(id) {
		return domain.Notification{}, fmt.Errorf("mã thông báo không hợp lệ: %w", domain.ErrInvalidInput)
	}

	var n domain.Notification
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		got, err := tx.GetNotification(ctx, id)
		if err != nil {
			return err
		}
		n = got
		return nil
	})
	if err != nil {
		return domain.Notification{}, err
	}
	if n.RecipientUserID != a.UserID {
		return domain.Notification{}, fmt.Errorf("thông báo không tồn tại: %w", domain.ErrNotFound)
	}
	return n, nil
}

// MarkNotificationRead đánh dấu thông báo đã đọc hoặc chưa đọc.
//
// Sau khi đánh dấu đã đọc, bộ đếm badge được cập nhật và cache trên Valkey bị
// làm mới, để badge trên topbar khớp với trạng thái thật.
func (s *Service) MarkNotificationRead(ctx context.Context, a domain.Actor, id string, read bool) (domain.Notification, error) {
	if err := a.Authorize(); err != nil {
		return domain.Notification{}, err
	}
	if !domain.IsUUID(id) {
		return domain.Notification{}, fmt.Errorf("mã thông báo không hợp lệ: %w", domain.ErrInvalidInput)
	}

	now := s.now()
	var n domain.Notification
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		got, err := tx.GetNotification(ctx, id)
		if err != nil {
			return err
		}
		if got.RecipientUserID != a.UserID {
			return fmt.Errorf("thông báo không tồn tại: %w", domain.ErrNotFound)
		}
		updated, err := tx.MarkNotificationRead(ctx, id, read, now)
		if err != nil {
			return err
		}
		n = updated
		return nil
	})
	if err != nil {
		return domain.Notification{}, err
	}
	s.refreshBadge(ctx, a.UserID)
	return n, nil
}

// SetNotificationPinned ghim hoặc bỏ ghim thông báo của người gọi.
func (s *Service) SetNotificationPinned(ctx context.Context, a domain.Actor, id string, pinned bool) (domain.Notification, error) {
	if err := a.Authorize(); err != nil {
		return domain.Notification{}, err
	}
	if !domain.IsUUID(id) {
		return domain.Notification{}, fmt.Errorf("mã thông báo không hợp lệ: %w", domain.ErrInvalidInput)
	}

	var n domain.Notification
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		got, err := tx.GetNotification(ctx, id)
		if err != nil {
			return err
		}
		if got.RecipientUserID != a.UserID {
			return fmt.Errorf("thông báo không tồn tại: %w", domain.ErrNotFound)
		}
		updated, err := tx.SetNotificationPinned(ctx, id, pinned)
		if err != nil {
			return err
		}
		n = updated
		return nil
	})
	if err != nil {
		return domain.Notification{}, err
	}
	return n, nil
}

// DeleteNotification xoá thông báo của người gọi.
func (s *Service) DeleteNotification(ctx context.Context, a domain.Actor, id string) error {
	if err := a.Authorize(); err != nil {
		return err
	}
	if !domain.IsUUID(id) {
		return fmt.Errorf("mã thông báo không hợp lệ: %w", domain.ErrInvalidInput)
	}

	err := s.repo.WithTx(ctx, func(tx Tx) error {
		got, err := tx.GetNotification(ctx, id)
		if err != nil {
			return err
		}
		if got.RecipientUserID != a.UserID {
			return fmt.Errorf("thông báo không tồn tại: %w", domain.ErrNotFound)
		}
		return tx.DeleteNotification(ctx, id)
	})
	if err != nil {
		return err
	}
	s.refreshBadge(ctx, a.UserID)
	return nil
}

// UnreadCount trả số thông báo chưa đọc theo danh mục.
//
// Đường đọc nhanh: lấy từ cache Valkey. Cache không có thì đọc PostgreSQL rồi
// ghi lại cache, để lần sau mở badge dưới 1 mili giây.
func (s *Service) UnreadCount(ctx context.Context, a domain.Actor) (domain.UnreadCounts, error) {
	if err := a.Authorize(); err != nil {
		return domain.UnreadCounts{}, err
	}
	if s.badge != nil {
		counts, ok, err := s.badge.Get(ctx, a.UserID)
		if err == nil && ok {
			return counts, nil
		}
	}

	var counts domain.UnreadCounts
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		c, err := tx.UnreadCounts(ctx, a.UserID)
		if err != nil {
			return err
		}
		counts = c
		return nil
	})
	if err != nil {
		return domain.UnreadCounts{}, err
	}
	if s.badge != nil {
		// Lỗi cache không được làm hỏng request: badge vẫn trả về từ PostgreSQL.
		_ = s.badge.Set(ctx, a.UserID, counts)
	}
	return counts, nil
}

// refreshBadge đọc lại bộ đếm chưa đọc từ PostgreSQL, ghi vào cache và đẩy
// tới các phiên WebSocket đang mở.
//
// Hàm này chạy sau mọi thao tác làm đổi số thông báo chưa đọc: có thông báo mới, đánh dấu đã đọc, ghim hay xoá.
// Lỗi cache bị bỏ qua có chủ đích, vì cache chỉ là bản sao tốc độ, nguồn sự thật vẫn là PostgreSQL.
func (s *Service) refreshBadge(ctx context.Context, userID string) {
	var counts domain.UnreadCounts
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		c, err := tx.UnreadCounts(ctx, userID)
		if err != nil {
			return err
		}
		counts = c
		return nil
	})
	if err != nil {
		return
	}
	if s.badge != nil {
		_ = s.badge.Set(ctx, userID, counts)
	}
	// Đẩy badge tới các phiên đang mở để chuông trên thanh trên cập nhật
	// ngay, không cần tải lại trang.
	if s.push != nil {
		s.push.PushUnreadCount(userID, counts)
	}
}

// ListBroadcasts trả các thông báo broadcast còn hiệu lực và phù hợp với người gọi.
func (s *Service) ListBroadcasts(ctx context.Context, a domain.Actor) ([]domain.Broadcast, error) {
	if err := a.Authorize(); err != nil {
		return nil, err
	}
	var items []domain.Broadcast
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		rows, err := tx.ListBroadcasts(ctx, a)
		if err != nil {
			return err
		}
		items = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// GetBroadcast trả chi tiết một thông báo broadcast và đánh dấu đã đọc.
//
// Thông báo không thuộc phạm vi người gọi trả ErrNotFound.
func (s *Service) GetBroadcast(ctx context.Context, a domain.Actor, id string) (domain.Broadcast, error) {
	if err := a.Authorize(); err != nil {
		return domain.Broadcast{}, err
	}
	if !domain.IsUUID(id) {
		return domain.Broadcast{}, fmt.Errorf("mã thông báo không hợp lệ: %w", domain.ErrInvalidInput)
	}

	var b domain.Broadcast
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		got, err := tx.GetBroadcast(ctx, id)
		if err != nil {
			return err
		}
		if !broadcastVisibleTo(got, a) {
			return fmt.Errorf("thông báo không tồn tại: %w", domain.ErrNotFound)
		}
		if err := tx.MarkBroadcastRead(ctx, id, a.UserID, s.now()); err != nil {
			return err
		}
		b = got
		b.IsRead = true
		return nil
	})
	if err != nil {
		return domain.Broadcast{}, err
	}
	return b, nil
}

// CreateBroadcastInput là dữ liệu tạo thông báo broadcast.
type CreateBroadcastInput struct {
	Category     string
	TargetScope  string
	TargetPath   string
	TargetDept   string
	Title        string
	BodyMarkdown string
	Attachments  map[string]any
	Priority     string
	StartsAt     *time.Time
	ExpiresAt    *time.Time
}

// CreateBroadcast tạo thông báo broadcast và ghi sự kiện ra outbox.
//
// Quyền phát thông báo theo phạm vi:
// - `GLOBAL` và `TREE`: chỉ System Admin (cấp 1) được phát.
// - `ORG_SUBTREE`: quản lý được phát cho nhánh con trong nhánh của mình.
// - `DEPT_FUNCTION`: quản lý được phát cho chức năng phòng ban của mình.
func (s *Service) CreateBroadcast(ctx context.Context, a domain.Actor, in CreateBroadcastInput) (domain.Broadcast, error) {
	if err := a.Authorize(); err != nil {
		return domain.Broadcast{}, err
	}
	if err := requireCapability(a, domain.CapabilityNotificationBroadcast); err != nil {
		return domain.Broadcast{}, err
	}
	if err := validateBroadcastInput(&in); err != nil {
		return domain.Broadcast{}, err
	}
	if err := authorizeBroadcastScope(a, in.TargetScope, in.TargetPath, in.TargetDept); err != nil {
		return domain.Broadcast{}, err
	}

	now := s.now()
	id, err := ids.NewV7(now)
	if err != nil {
		return domain.Broadcast{}, fmt.Errorf("sinh mã thông báo: %w", err)
	}
	b := domain.Broadcast{
		ID:           id,
		Category:     in.Category,
		TargetScope:  in.TargetScope,
		TargetPath:   in.TargetPath,
		TargetDept:   in.TargetDept,
		Title:        strings.TrimSpace(in.Title),
		BodyMarkdown: in.BodyMarkdown,
		Attachments:  in.Attachments,
		Priority:     in.Priority,
		StartsAt:     now,
		CreatedBy:    a.UserID,
		CreatedAt:    now,
	}
	if in.StartsAt != nil {
		b.StartsAt = in.StartsAt.UTC()
	}
	if in.ExpiresAt != nil {
		exp := in.ExpiresAt.UTC()
		b.ExpiresAt = &exp
	}
	if b.Attachments == nil {
		b.Attachments = map[string]any{}
	}

	var created domain.Broadcast
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		saved, err := tx.InsertBroadcast(ctx, b, now)
		if err != nil {
			return err
		}
		created = saved
		return s.emitBroadcastCreated(ctx, tx, saved, now)
	})
	if err != nil {
		return domain.Broadcast{}, err
	}
	return created, nil
}

// DeleteBroadcast xoá thông báo broadcast.
//
// Chỉ người đã tạo thông báo hoặc System Admin mới được xoá.
func (s *Service) DeleteBroadcast(ctx context.Context, a domain.Actor, id string) error {
	if err := a.Authorize(); err != nil {
		return err
	}
	if !domain.IsUUID(id) {
		return fmt.Errorf("mã thông báo không hợp lệ: %w", domain.ErrInvalidInput)
	}

	err := s.repo.WithTx(ctx, func(tx Tx) error {
		b, err := tx.GetBroadcast(ctx, id)
		if err != nil {
			return err
		}
		if b.CreatedBy != a.UserID && a.Level != 1 {
			return fmt.Errorf("không đủ quyền xoá thông báo: %w", domain.ErrForbidden)
		}
		return tx.DeleteBroadcast(ctx, id)
	})
	if err != nil {
		return err
	}
	return nil
}

// emitBroadcastCreated ghi sự kiện thông báo broadcast vào outbox.
func (s *Service) emitBroadcastCreated(ctx context.Context, tx Tx, b domain.Broadcast, now time.Time) error {
	eventID, err := ids.NewV7(now)
	if err != nil {
		return fmt.Errorf("sinh mã sự kiện: %w", err)
	}
	payload := map[string]any{
		"broadcast_id": b.ID,
		"category":     b.Category,
		"target_scope": b.TargetScope,
		"title":        b.Title,
		"priority":     b.Priority,
		"created_by":   b.CreatedBy,
		"occurred_at":  now,
	}
	body, err := marshalEnvelope(eventID, EventNotificationCreated, now, payload)
	if err != nil {
		return err
	}
	return tx.InsertOutbox(ctx, OutboxEvent{
		EventID:      eventID,
		EventType:    EventNotificationCreated,
		Topic:        TopicNotifications,
		PartitionKey: b.Category,
		Payload:      body,
	})
}

// broadcastVisibleTo cho biết người gọi có nhìn thấy thông báo broadcast hay không.
func broadcastVisibleTo(b domain.Broadcast, a domain.Actor) bool {
	switch b.TargetScope {
	case domain.TargetGlobal:
		return true
	case domain.TargetTree:
		// Thông báo gửi cả cây: người nhận phải cùng cây với người gửi.
		return true
	case domain.TargetOrgSubtree:
		if b.TargetPath == "" {
			return false
		}
		return b.TargetPath == a.OrgPath || strings.HasPrefix(b.TargetPath, a.OrgPath+".") ||
			strings.HasPrefix(a.OrgPath, b.TargetPath+".")
	case domain.TargetDeptFunction:
		return b.TargetDept != "" && b.TargetDept == a.DepartmentFunction
	default:
		return false
	}
}
