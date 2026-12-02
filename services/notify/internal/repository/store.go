// Package repository hiện thực các cổng của service Thông báo trên PostgreSQL bằng pgx.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/apexfintech/crm/services/notify/internal/platform/relay"
	"github.com/apexfintech/crm/services/notify/internal/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const pgUniqueViolation = "23505"

// Store là kho dữ liệu Trung tâm Thông báo trên PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore tạo kho dữ liệu từ connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Pool trả connection pool gốc.
//
// Hàm này dùng cho kiểm thử tích hợp cần truy vấn trực tiếp để kiểm chứng
// trạng thái thật trong database.
func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
}

// WithTx chạy fn trong một transaction. Lỗi từ fn sẽ rollback toàn bộ.
func (s *Store) WithTx(ctx context.Context, fn func(tx service.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("mở transaction: %w", err)
	}
	// Sau khi Commit thành công, Rollback trả lỗi ErrTxClosed và được bỏ qua có chủ đích.
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(&txStore{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

type txStore struct {
	tx pgx.Tx
}

// mapErr chuyển lỗi PostgreSQL thành lỗi nghiệp vụ.
func mapErr(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%s: %w", op, domain.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		return fmt.Errorf("%s: %w", op, domain.ErrConflict)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// notificationColumns là danh sách cột đọc thông báo cá nhân. Thứ tự phải khớp với scanNotification.
const notificationColumns = `id::text, recipient_user_id::text, category, event_code, priority,
	title, summary, payload_json, is_read, read_at, is_pinned, created_at`

// scanNotification đọc một dòng theo notificationColumns.
func scanNotification(row pgx.Row) (domain.Notification, error) {
	var n domain.Notification
	var payload []byte
	err := row.Scan(&n.ID, &n.RecipientUserID, &n.Category, &n.EventCode, &n.Priority,
		&n.Title, &n.Summary, &payload, &n.IsRead, &n.ReadAt, &n.IsPinned, &n.CreatedAt)
	if err != nil {
		return domain.Notification{}, err
	}
	if err := json.Unmarshal(payload, &n.Payload); err != nil {
		return domain.Notification{}, fmt.Errorf("giải mã payload thông báo %s: %w", n.ID, err)
	}
	if n.Payload == nil {
		n.Payload = map[string]any{}
	}
	return n, nil
}

// ListNotifications đọc thông báo cá nhân theo bộ lọc và keyset (created_at DESC, id DESC).
func (t *txStore) ListNotifications(ctx context.Context, q service.NotificationQuery) ([]domain.Notification, error) {
	args := []any{q.RecipientUserID}
	query := `SELECT ` + notificationColumns + ` FROM user_notifications WHERE recipient_user_id = $1::uuid`
	if len(q.Categories) > 0 {
		// `category = ANY(...)` dùng chung một tham số mảng, nên số phần tử
		// không phụ thuộc độ dài danh sách.
		args = append(args, q.Categories)
		query += fmt.Sprintf(` AND category = ANY($%d::text[])`, len(args))
	}
	if q.OnlyUnread {
		query += ` AND is_read = FALSE`
	}
	if q.Search != "" {
		args = append(args, "%"+q.Search+"%")
		query += fmt.Sprintf(` AND (title ILIKE $%d OR summary ILIKE $%d)`, len(args), len(args))
	}
	if q.After != nil {
		args = append(args, q.After.CreatedAt, q.After.ID)
		query += fmt.Sprintf(` AND (created_at, id) < ($%d, $%d::uuid)`, len(args)-1, len(args))
	}
	args = append(args, q.Limit)
	query += fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d`, len(args))

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách thông báo", err)
	}
	defer rows.Close()

	var out []domain.Notification
	for rows.Next() {
		n, err := scanNotification(rows)
		if err != nil {
			return nil, mapErr("quét thông báo", err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách thông báo", err)
	}
	return out, nil
}

// GetNotification đọc một thông báo cá nhân theo id.
func (t *txStore) GetNotification(ctx context.Context, id string) (domain.Notification, error) {
	n, err := scanNotification(t.tx.QueryRow(ctx,
		`SELECT `+notificationColumns+` FROM user_notifications WHERE id = $1::uuid`, id))
	return n, mapErr("đọc thông báo", err)
}

// MarkNotificationRead đánh dấu thông báo đã đọc hoặc chưa đọc.
//
// Bộ đếm chưa đọc được cập nhật trong cùng transaction, để bảng đếm không lệch
// với dữ liệu thật.
func (t *txStore) MarkNotificationRead(ctx context.Context, id string, read bool, now time.Time) (domain.Notification, error) {
	n, err := scanNotification(t.tx.QueryRow(ctx,
		`UPDATE user_notifications
		    SET is_read = $2, read_at = CASE WHEN $2 THEN $3::timestamptz ELSE NULL END
		  WHERE id = $1::uuid
		  RETURNING `+notificationColumns,
		id, read, now))
	if err != nil {
		return domain.Notification{}, mapErr("đánh dấu đã đọc", err)
	}
	if err := t.adjustUnreadCount(ctx, n, read); err != nil {
		return domain.Notification{}, err
	}
	return n, nil
}

// SetNotificationPinned ghim hoặc bỏ ghim thông báo.
func (t *txStore) SetNotificationPinned(ctx context.Context, id string, pinned bool) (domain.Notification, error) {
	n, err := scanNotification(t.tx.QueryRow(ctx,
		`UPDATE user_notifications SET is_pinned = $2 WHERE id = $1::uuid RETURNING `+notificationColumns,
		id, pinned))
	return n, mapErr("ghim thông báo", err)
}

// DeleteNotification xoá thông báo cá nhân.
func (t *txStore) DeleteNotification(ctx context.Context, id string) error {
	tag, err := t.tx.Exec(ctx, `DELETE FROM user_notifications WHERE id = $1::uuid`, id)
	if err != nil {
		return mapErr("xoá thông báo", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("xoá thông báo: %w", domain.ErrNotFound)
	}
	return nil
}

// UnreadCounts đọc số thông báo chưa đọc theo danh mục của người dùng.
//
// Bảng `user_notification_unread_counts` là bản sao được cập nhật trong cùng
// transaction khi thông báo được tạo hoặc đánh dấu đã đọc. Nếu bảng này lệch
// với dữ liệu thật (do dữ liệu cũ hoặc migration), hàm này đếm lại từ
// `user_notifications` để trả về con số đúng.
func (t *txStore) UnreadCounts(ctx context.Context, userID string) (domain.UnreadCounts, error) {
	var counts domain.UnreadCounts
	err := t.tx.QueryRow(ctx,
		`SELECT total_unread, data_unread, payroll_unread, system_unread, company_unread, hr_sla_unread
		   FROM user_notification_unread_counts WHERE user_id = $1::uuid`,
		userID,
	).Scan(&counts.Total, &counts.Data, &counts.Payroll, &counts.System, &counts.Company, &counts.HRSLA)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return domain.UnreadCounts{}, mapErr("đọc bộ đếm chưa đọc", err)
	}

	// Đếm lại từ nguồn sự thật để bảng đếm không bao giờ lệch.
	var thucTe domain.UnreadCounts
	err = t.tx.QueryRow(ctx,
		`SELECT COUNT(*),
		        COUNT(*) FILTER (WHERE category = 'DATA_DISTRIBUTION'),
		        COUNT(*) FILTER (WHERE category = 'PAYROLL_COMMISSION'),
		        COUNT(*) FILTER (WHERE category IN ('SYSTEM_GLOBAL', 'SYSTEM_MAINTENANCE')),
		        COUNT(*) FILTER (WHERE category = 'COMPANY_ANNOUNCEMENT'),
		        COUNT(*) FILTER (WHERE category IN ('HR_APPROVAL', 'SLA_COMPLIANCE'))
		   FROM user_notifications
		  WHERE recipient_user_id = $1::uuid AND is_read = FALSE`,
		userID,
	).Scan(&thucTe.Total, &thucTe.Data, &thucTe.Payroll, &thucTe.System, &thucTe.Company, &thucTe.HRSLA)
	if err != nil {
		return domain.UnreadCounts{}, mapErr("đếm thông báo chưa đọc", err)
	}
	return thucTe, nil
}

// adjustUnreadCount cập nhật bộ đếm chưa đọc sau khi đổi trạng thái đọc.
//
// Dùng `GREATEST(..., 0)` để bộ đếm không âm khi có sai lệch.
func (t *txStore) adjustUnreadCount(ctx context.Context, n domain.Notification, nowRead bool) error {
	delta := 1
	if nowRead {
		delta = -1
	}
	column := unreadColumnForCategory(n.Category)
	query := fmt.Sprintf(
		`INSERT INTO user_notification_unread_counts
		     (user_id, total_unread, %s)
		 VALUES ($1::uuid, GREATEST($2, 0), GREATEST($2, 0))
		 ON CONFLICT (user_id) DO UPDATE
		    SET total_unread = GREATEST(user_notification_unread_counts.total_unread + $2, 0),
		        %s = GREATEST(user_notification_unread_counts.%s + $2, 0),
		        updated_at = NOW()`,
		column, column, column)
	if _, err := t.tx.Exec(ctx, query, n.RecipientUserID, delta); err != nil {
		return mapErr("cập nhật bộ đếm chưa đọc", err)
	}
	return nil
}

// unreadColumnForCategory trả tên cột đếm chưa đọc ứng với danh mục.
//
// Tên cột được chọn từ danh sách hằng số, không nội suy từ dữ liệu người dùng.
func unreadColumnForCategory(category string) string {
	switch category {
	case domain.CategoryDataDistribution:
		return "data_unread"
	case domain.CategoryPayrollCommission:
		return "payroll_unread"
	case domain.CategoryCompanyAnnouncement:
		return "company_unread"
	case domain.CategoryHRApproval, domain.CategorySLACompliance:
		return "hr_sla_unread"
	default:
		return "system_unread"
	}
}

// broadcastColumns là danh sách cột đọc thông báo broadcast. Thứ tự phải khớp với scanBroadcast.
const broadcastColumns = `id::text, category, target_scope, COALESCE(target_org_path::text, ''),
	COALESCE(target_department_function, ''), title, body_markdown, attachments_json, priority,
	starts_at, expires_at, created_by_admin_id::text, created_at`

// scanBroadcast đọc một dòng theo broadcastColumns.
func scanBroadcast(row pgx.Row) (domain.Broadcast, error) {
	var b domain.Broadcast
	var attachments []byte
	err := row.Scan(&b.ID, &b.Category, &b.TargetScope, &b.TargetPath, &b.TargetDept,
		&b.Title, &b.BodyMarkdown, &attachments, &b.Priority,
		&b.StartsAt, &b.ExpiresAt, &b.CreatedBy, &b.CreatedAt)
	if err != nil {
		return domain.Broadcast{}, err
	}
	if err := json.Unmarshal(attachments, &b.Attachments); err != nil {
		return domain.Broadcast{}, fmt.Errorf("giải mã đính kèm thông báo %s: %w", b.ID, err)
	}
	if b.Attachments == nil {
		b.Attachments = map[string]any{}
	}
	return b, nil
}

// ListBroadcasts đọc các thông báo broadcast còn hiệu lực và phù hợp phạm vi người gọi.
//
// Thông báo broadcast dùng mô hình fan-out on read: chỉ lưu một bản ghi, đánh
// dấu đã đọc ghi vào bảng riêng khi người dùng thực sự bấm đọc.
func (t *txStore) ListBroadcasts(ctx context.Context, a domain.Actor) ([]domain.Broadcast, error) {
	query := `SELECT ` + broadcastColumns + `
	   FROM notification_broadcasts b
	  WHERE b.starts_at <= NOW()
	    AND (b.expires_at IS NULL OR b.expires_at > NOW())
	    AND (
	          b.target_scope IN ('GLOBAL', 'TREE')
	       OR (b.target_scope = 'ORG_SUBTREE' AND b.target_org_path <@ $1::text::ltree)
	       OR (b.target_scope = 'DEPT_FUNCTION' AND b.target_department_function = $2)
	    )
	  ORDER BY b.starts_at DESC, b.id DESC`

	rows, err := t.tx.Query(ctx, query, a.OrgPath, a.DepartmentFunction)
	if err != nil {
		return nil, mapErr("đọc danh sách thông báo broadcast", err)
	}
	defer rows.Close()

	var out []domain.Broadcast
	for rows.Next() {
		b, err := scanBroadcast(rows)
		if err != nil {
			rows.Close()
			return nil, mapErr("quét thông báo broadcast", err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, mapErr("duyệt danh sách thông báo broadcast", err)
	}
	rows.Close()

	// Cờ đã đọc lấy từ bảng đánh dấu đã đọc. Truy vấn này chạy sau khi đã
	// đóng con trỏ kết quả trước, vì một connection chỉ chạy được một câu lệnh
	// tại một thời điểm.
	for i := range out {
		var read bool
		err := t.tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM notification_broadcast_reads WHERE broadcast_id = $1::uuid AND user_id = $2::uuid)`,
			out[i].ID, a.UserID).Scan(&read)
		if err != nil {
			return nil, mapErr("kiểm tra thông báo đã đọc", err)
		}
		out[i].IsRead = read
	}
	return out, nil
}

// GetBroadcast đọc một thông báo broadcast theo id.
func (t *txStore) GetBroadcast(ctx context.Context, id string) (domain.Broadcast, error) {
	b, err := scanBroadcast(t.tx.QueryRow(ctx,
		`SELECT `+broadcastColumns+` FROM notification_broadcasts WHERE id = $1::uuid`, id))
	return b, mapErr("đọc thông báo broadcast", err)
}

// MarkBroadcastRead đánh dấu thông báo broadcast đã đọc cho người gọi.
func (t *txStore) MarkBroadcastRead(ctx context.Context, broadcastID, userID string, now time.Time) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO notification_broadcast_reads (broadcast_id, user_id, read_at)
		 VALUES ($1::uuid, $2::uuid, $3)
		 ON CONFLICT (broadcast_id, user_id) DO UPDATE SET read_at = EXCLUDED.read_at`,
		broadcastID, userID, now)
	return mapErr("đánh dấu đã đọc thông báo broadcast", err)
}

// InsertBroadcast ghi thông báo broadcast mới.
func (t *txStore) InsertBroadcast(ctx context.Context, b domain.Broadcast, now time.Time) (domain.Broadcast, error) {
	attachments, err := json.Marshal(b.Attachments)
	if err != nil {
		return domain.Broadcast{}, fmt.Errorf("mã hóa đính kèm: %w", err)
	}
	var expiresAt any
	if b.ExpiresAt != nil {
		expiresAt = *b.ExpiresAt
	}
	saved, err := scanBroadcast(t.tx.QueryRow(ctx,
		`INSERT INTO notification_broadcasts
		    (id, category, target_scope, target_org_path, target_department_function,
		     title, body_markdown, attachments_json, priority, starts_at, expires_at,
		     created_by_admin_id, created_at)
		 VALUES ($1::uuid, $2, $3, NULLIF($4, '')::text::ltree, NULLIF($5, ''),
		     $6, $7, $8::jsonb, $9, $10, $11::timestamptz, $12::uuid, $13)
		 RETURNING `+broadcastColumns,
		b.ID, b.Category, b.TargetScope, b.TargetPath, b.TargetDept,
		b.Title, b.BodyMarkdown, string(attachments), b.Priority,
		b.StartsAt, expiresAt, b.CreatedBy, now))
	if err != nil {
		return domain.Broadcast{}, mapErr("ghi thông báo broadcast", err)
	}
	return saved, nil
}

// DeleteBroadcast xoá thông báo broadcast.
func (t *txStore) DeleteBroadcast(ctx context.Context, id string) error {
	tag, err := t.tx.Exec(ctx, `DELETE FROM notification_broadcasts WHERE id = $1::uuid`, id)
	if err != nil {
		return mapErr("xoá thông báo broadcast", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("xoá thông báo broadcast: %w", domain.ErrNotFound)
	}
	return nil
}

// policyColumns là danh sách cột đọc chính sách. Thứ tự phải khớp với scanPolicy.
const policyColumns = `id, scope_type, event_code, defined_by_actor_id::text, defined_by_level,
	COALESCE(target_org_path::text, ''), COALESCE(target_user_id::text, ''),
	is_enabled, delivery_mode, channels, lock_subordinate_override,
	created_at, updated_at`

// scanPolicy đọc một dòng theo policyColumns.
func scanPolicy(row pgx.Row) (domain.Policy, error) {
	var p domain.Policy
	var channels []byte
	err := row.Scan(&p.ID, &p.ScopeType, &p.EventCode, &p.DefinedByID, &p.DefinedBy,
		&p.TargetPath, &p.TargetUser, &p.IsEnabled, &p.Delivery, &channels, &p.LockSubordinate,
		&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return domain.Policy{}, err
	}
	if err := json.Unmarshal(channels, &p.Channels); err != nil {
		return domain.Policy{}, fmt.Errorf("giải mã kênh chính sách %d: %w", p.ID, err)
	}
	return p, nil
}

// ListPolicies đọc chính sách thông báo theo bộ lọc.
//
// Với phạm vi `ORG_NODE_ANCESTOR`, targetPath là nhánh gốc của người gọi và
// truy vấn lấy mọi chính sách nằm trong nhánh đó, vì chính sách của cấp trên
// áp dụng cho cấp dưới trong nhánh.
func (t *txStore) ListPolicies(ctx context.Context, scope domain.ScopeType, eventCode, targetPath, targetUser string) ([]domain.Policy, error) {
	args := []any{}
	query := `SELECT ` + policyColumns + ` FROM notification_policies WHERE TRUE`
	if scope != "" {
		args = append(args, string(scope))
		query += fmt.Sprintf(` AND scope_type = $%d`, len(args))
	}
	if eventCode != "" {
		args = append(args, eventCode)
		query += fmt.Sprintf(` AND event_code = $%d`, len(args))
	}
	switch scope {
	case domain.ScopeOrgNodeAncestor:
		args = append(args, targetPath)
		query += fmt.Sprintf(` AND target_org_path <@ $%d::text::ltree`, len(args))
	case domain.ScopeUserPersonal:
		args = append(args, targetUser)
		query += fmt.Sprintf(` AND target_user_id = $%d::uuid`, len(args))
	case domain.ScopeGlobalAdmin:
		query += ` AND target_org_path IS NULL AND target_user_id IS NULL`
	}
	query += ` ORDER BY id`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách chính sách", err)
	}
	defer rows.Close()

	var out []domain.Policy
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			return nil, mapErr("quét chính sách", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách chính sách", err)
	}
	return out, nil
}

// GetPolicy đọc một chính sách theo id.
func (t *txStore) GetPolicy(ctx context.Context, id int64) (domain.Policy, error) {
	p, err := scanPolicy(t.tx.QueryRow(ctx,
		`SELECT `+policyColumns+` FROM notification_policies WHERE id = $1`, id))
	return p, mapErr("đọc chính sách", err)
}

// UpsertPolicy ghi chính sách, tạo mới nếu chưa có.
//
// Ràng buộc UNIQUE NULLS NOT DISTINCT của migration 0001 khớp với điều kiện
// ON CONFLICT, nên một phạm vi và một mã sự kiện chỉ có một dòng chính sách.
func (t *txStore) UpsertPolicy(ctx context.Context, p domain.Policy, now time.Time) (domain.Policy, error) {
	channels, err := json.Marshal(p.Channels)
	if err != nil {
		return domain.Policy{}, fmt.Errorf("mã hóa kênh chính sách: %w", err)
	}
	saved, err := scanPolicy(t.tx.QueryRow(ctx,
		`INSERT INTO notification_policies
		    (scope_type, event_code, defined_by_actor_id, defined_by_level,
		     target_org_path, target_user_id, is_enabled, delivery_mode, channels,
		     lock_subordinate_override, created_at, updated_at)
		 VALUES ($1, $2, $3::uuid, $4, NULLIF($5, '')::text::ltree, NULLIF($6, '')::uuid,
		         $7, $8, $9::jsonb, $10, $11, $11)
		 ON CONFLICT (scope_type, event_code, defined_by_actor_id, target_org_path, target_user_id)
		 DO UPDATE SET is_enabled = EXCLUDED.is_enabled,
		               delivery_mode = EXCLUDED.delivery_mode,
		               channels = EXCLUDED.channels,
		               lock_subordinate_override = EXCLUDED.lock_subordinate_override,
		               updated_at = EXCLUDED.updated_at
		 RETURNING `+policyColumns,
		string(p.ScopeType), p.EventCode, p.DefinedByID, p.DefinedBy,
		p.TargetPath, p.TargetUser, p.IsEnabled, string(p.Delivery), string(channels),
		p.LockSubordinate, now))
	if err != nil {
		return domain.Policy{}, mapErr("ghi chính sách", err)
	}
	return saved, nil
}

// DeletePolicy xoá chính sách.
func (t *txStore) DeletePolicy(ctx context.Context, id int64) error {
	tag, err := t.tx.Exec(ctx, `DELETE FROM notification_policies WHERE id = $1`, id)
	if err != nil {
		return mapErr("xoá chính sách", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("xoá chính sách: %w", domain.ErrNotFound)
	}
	return nil
}

// PolicyCandidates đọc các dòng chính sách có thể áp dụng cho một người dùng.
//
// Truy vấn lấy:
//   - Chính sách toàn hệ thống (`GLOBAL_ADMIN`).
//   - Chính sách của cấp trên: mọi chính sách mà nhánh tổ chức của người dùng nằm
//     trong (`target_org_path <@ org_path`).
//   - Chính sách cá nhân của chính người dùng.
//
// `nlevel(target_org_path)` được tính ở đây vì hàm đó chỉ có trong PostgreSQL.
// Chính sách sâu hơn (gần người dùng hơn) được ưu tiên.
func (t *txStore) PolicyCandidates(ctx context.Context, eventCode, userID, orgPath string) ([]domain.PolicyCandidate, error) {
	rows, err := t.tx.Query(ctx,
		`SELECT `+policyColumns+`, COALESCE(nlevel(target_org_path), 0)
		   FROM notification_policies
		  WHERE event_code = $1
		    AND (
		          scope_type = 'GLOBAL_ADMIN'
		       OR (scope_type = 'ORG_NODE_ANCESTOR' AND target_org_path <@ $3::text::ltree)
		       OR (scope_type = 'USER_PERSONAL' AND target_user_id = $2::uuid)
		    )
		  ORDER BY nlevel(target_org_path) DESC NULLS LAST, id`,
		eventCode, userID, orgPath)
	if err != nil {
		return nil, mapErr("đọc chính sách hiệu lực", err)
	}
	defer rows.Close()

	var out []domain.PolicyCandidate
	for rows.Next() {
		var p domain.Policy
		var channels []byte
		var depth int
		err := rows.Scan(&p.ID, &p.ScopeType, &p.EventCode, &p.DefinedByID, &p.DefinedBy,
			&p.TargetPath, &p.TargetUser, &p.IsEnabled, &p.Delivery, &channels, &p.LockSubordinate,
			&p.CreatedAt, &p.UpdatedAt, &depth)
		if err != nil {
			return nil, mapErr("quét chính sách hiệu lực", err)
		}
		if err := json.Unmarshal(channels, &p.Channels); err != nil {
			return nil, mapErr("giải mã kênh chính sách", err)
		}
		out = append(out, domain.PolicyCandidate{Policy: p, OrgDepth: depth})
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt chính sách hiệu lực", err)
	}
	return out, nil
}

// InsertOutbox ghi một sự kiện vào outbox_events trong cùng transaction với nghiệp vụ.
func (t *txStore) InsertOutbox(ctx context.Context, ev service.OutboxEvent) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO outbox_events (event_id, event_type, topic, partition_key, payload)
		 VALUES ($1::uuid, $2, $3, $4, $5::jsonb)
		 ON CONFLICT (event_id) DO NOTHING`,
		ev.EventID, ev.EventType, ev.Topic, ev.PartitionKey, string(ev.Payload))
	return mapErr("ghi outbox", err)
}

// InsertDigestEvent ghi một sự kiện vào bảng đệm cho bộ gom tin.
//
// `treeID` lưu cây của sự kiện, để bộ gom tin phân giải được tầng cấu hình theo
// cây khi gom. Giá trị 0 nghĩa là không xác định được cây.
func (t *txStore) InsertDigestEvent(ctx context.Context, eventCode, userID, orgPath string, treeID int64, data map[string]any, now time.Time) error {
	body, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("mã hóa dữ liệu sự kiện: %w", err)
	}
	_, err = t.tx.Exec(ctx,
		`INSERT INTO notification_events
		    (event_code, user_id, org_path, tree_id, event_data, event_timestamp)
		 VALUES ($1, $2::uuid, NULLIF($3, '')::text::ltree, NULLIF($4, 0), $5::jsonb, $6)`,
		eventCode, userID, orgPath, treeID, string(body), now)
	return mapErr("ghi sự kiện chờ gom", err)
}

// PendingDigestGroups liệt kê các nhóm sự kiện chờ gom.
//
// Chỉ trả về nhóm có ít nhất một sự kiện chưa gom và chưa bị bỏ qua. Tham số
// `eventCode` rỗng nghĩa là không lọc theo mã sự kiện.
func (t *txStore) PendingDigestGroups(ctx context.Context, since time.Time, eventCode string) ([]service.DigestGroup, error) {
	args := []any{since}
	query := `SELECT DISTINCT event_code, user_id::text, COALESCE(org_path::text, ''),
	                   COALESCE(tree_id, 0)
	            FROM notification_events
	           WHERE aggregated_into_notification_id IS NULL
	             AND discarded_at IS NULL
	             AND event_timestamp >= $1`
	if eventCode != "" {
		args = append(args, eventCode)
		query += fmt.Sprintf(` AND event_code = $%d`, len(args))
	}
	query += ` ORDER BY event_code, user_id`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc nhóm sự kiện chờ gom", err)
	}
	defer rows.Close()

	var out []service.DigestGroup
	for rows.Next() {
		var g service.DigestGroup
		if err := rows.Scan(&g.EventCode, &g.RecipientUserID, &g.OrgPath, &g.TreeID); err != nil {
			return nil, mapErr("quét nhóm sự kiện chờ gom", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt nhóm sự kiện chờ gom", err)
	}
	return out, nil
}

// DigestEvents đọc các sự kiện chờ gom của một nhóm trong khoảng thời gian.
func (t *txStore) DigestEvents(ctx context.Context, group service.DigestGroup, since time.Time) ([]service.DigestEvent, error) {
	rows, err := t.tx.Query(ctx,
		`SELECT id, event_code, user_id::text, COALESCE(org_path::text, ''), event_timestamp, event_data
		   FROM notification_events
		  WHERE user_id = $1::uuid
		    AND event_code = $2
		    AND aggregated_into_notification_id IS NULL
		    AND discarded_at IS NULL
		    AND event_timestamp >= $3
		  ORDER BY event_timestamp, id`,
		group.RecipientUserID, group.EventCode, since)
	if err != nil {
		return nil, mapErr("đọc sự kiện chờ gom", err)
	}
	defer rows.Close()

	var out []service.DigestEvent
	for rows.Next() {
		var e service.DigestEvent
		var data []byte
		if err := rows.Scan(&e.ID, &e.EventCode, &e.RecipientUserID, &e.OrgPath, &e.Timestamp, &data); err != nil {
			return nil, mapErr("quét sự kiện chờ gom", err)
		}
		if err := json.Unmarshal(data, &e.Data); err != nil {
			return nil, mapErr("giải mã dữ liệu sự kiện chờ gom", err)
		}
		if e.Data == nil {
			e.Data = map[string]any{}
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt sự kiện chờ gom", err)
	}
	return out, nil
}

// MarkDigestAggregated đánh dấu sự kiện đã được gom vào một thông báo.
func (t *txStore) MarkDigestAggregated(ctx context.Context, group service.DigestGroup, notificationID string) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE notification_events
		    SET aggregated_into_notification_id = $3::uuid
		  WHERE user_id = $1::uuid
		    AND event_code = $2
		    AND aggregated_into_notification_id IS NULL
		    AND discarded_at IS NULL`,
		group.RecipientUserID, group.EventCode, notificationID)
	return mapErr("đánh dấu sự kiện đã gom", err)
}

// MarkDigestDiscarded đánh dấu sự kiện bị bỏ qua vì chế độ giao là OFF.
//
// Đánh dấu này tránh cho bộ quét quét lại vô hạn sự kiện đó.
func (t *txStore) MarkDigestDiscarded(ctx context.Context, group service.DigestGroup) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE notification_events
		    SET discarded_at = NOW()
		  WHERE user_id = $1::uuid
		    AND event_code = $2
		    AND aggregated_into_notification_id IS NULL
		    AND discarded_at IS NULL`,
		group.RecipientUserID, group.EventCode)
	return mapErr("đánh dấu sự kiện bị bỏ qua", err)
}

// InsertNotification ghi một thông báo cá nhân mới và cập nhật bộ đếm chưa đọc.
//
// Hai thao tác nằm trong cùng transaction nên bộ đếm không bao giờ lệch với
// dữ liệu thật.
func (t *txStore) InsertNotification(ctx context.Context, n domain.Notification, now time.Time) error {
	payload, err := json.Marshal(n.Payload)
	if err != nil {
		return fmt.Errorf("mã hóa payload thông báo: %w", err)
	}
	_, err = t.tx.Exec(ctx,
		`INSERT INTO user_notifications
		    (id, recipient_user_id, category, event_code, priority, title, summary,
		     payload_json, is_read, read_at, is_pinned, created_at)
		 VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8::jsonb, FALSE, NULL, $9, $10)`,
		n.ID, n.RecipientUserID, n.Category, n.EventCode, n.Priority, n.Title, n.Summary,
		string(payload), n.IsPinned, now)
	if err != nil {
		return mapErr("ghi thông báo", err)
	}
	return t.adjustUnreadCount(ctx, n, false)
}

// ProcessBatch lấy tối đa limit sự kiện chưa gửi, gửi qua publish rồi cập nhật trạng thái.
//
// Toàn bộ thao tác nằm trong một transaction: FOR UPDATE SKIP LOCKED cho phép nhiều
// relay chạy song song mà không gửi trùng.
func (s *Store) ProcessBatch(ctx context.Context, limit int, publish relay.PublishFunc) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("mở transaction outbox: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		`SELECT id, topic, partition_key, payload FROM outbox_events
		 WHERE published_at IS NULL
		 ORDER BY id
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, fmt.Errorf("đọc outbox: %w", err)
	}
	var batch []relay.Record
	for rows.Next() {
		var r relay.Record
		if err := rows.Scan(&r.ID, &r.Topic, &r.PartitionKey, &r.Payload); err != nil {
			rows.Close()
			return 0, fmt.Errorf("quét dòng outbox: %w", err)
		}
		batch = append(batch, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("duyệt outbox: %w", err)
	}
	rows.Close()
	if len(batch) == 0 {
		return 0, nil
	}

	failed, err := publish(ctx, batch)
	if err != nil {
		return 0, fmt.Errorf("gửi lô outbox: %w", err)
	}

	for _, r := range batch {
		if perr, bad := failed[r.ID]; bad {
			_, err = tx.Exec(ctx,
				`UPDATE outbox_events SET attempts = attempts + 1, last_error = $2 WHERE id = $1`,
				r.ID, perr.Error())
		} else {
			_, err = tx.Exec(ctx,
				`UPDATE outbox_events SET published_at = NOW(), attempts = attempts + 1, last_error = '' WHERE id = $1`,
				r.ID)
		}
		if err != nil {
			return 0, fmt.Errorf("cập nhật trạng thái outbox %d: %w", r.ID, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit lô outbox: %w", err)
	}
	return len(batch), nil
}
