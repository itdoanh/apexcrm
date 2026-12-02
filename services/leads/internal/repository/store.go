// Package repository hiện thực các cổng của service Lead trên PostgreSQL bằng pgx.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/relay"
	"github.com/apexfintech/crm/services/leads/internal/service"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pgUniqueViolation = "23505"
	// phoneUniqueConstraint là tên ràng buộc UNIQUE(tree_id, phone_hash) trong migration 0001.
	phoneUniqueConstraint = "uq_leads_phone_per_tree"
)

// Store là kho dữ liệu Lead trên PostgreSQL.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore tạo kho dữ liệu từ connection pool.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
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
		if pgErr.ConstraintName == phoneUniqueConstraint {
			return fmt.Errorf("%s: %w", op, domain.ErrDuplicatePhone)
		}
		return fmt.Errorf("%s: %w", op, domain.ErrConflict)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// leadColumns là danh sách cột đọc lead. Thứ tự phải khớp với scanLead.
//
// Ba cột chủ sở hữu được đọc dạng nullable vì lead nằm trong kho số không có chủ
// sở hữu (migration 0008 cho phép NULL). Dùng `COALESCE` để chuyển NULL thành
// chuỗi rỗng và số 0, vì các giá trị này đã mang ý nghĩa "không có chủ" trong
// nghiệp vụ và giữ nguyên kiểu Go không phải đổi.
const leadColumns = `id::text, tree_id, phone_encrypted, phone_hash, phone_masked, alias_name,
	info, source_code, source_id, status, status_version, no_answer_count, last_counter_at,
	COALESCE(owner_user_id::text, ''), COALESCE(owner_org_node_id, 0), COALESCE(owner_org_path::text, ''),
	created_by_user_id::text, version, created_at, updated_at,
	is_in_pool, COALESCE(pool_org_path::text, ''), pool_priority_rank, entered_pool_at,
	is_converted_customer, COALESCE(customer_id::text, ''),
	is_orphan_hold, COALESCE(orphan_hold_user_id::text, ''), orphan_hold_at`

// scanLead đọc một dòng theo leadColumns.
func scanLead(row pgx.Row) (domain.Lead, error) {
	var l domain.Lead
	var info []byte
	err := row.Scan(&l.ID, &l.TreeID, &l.PhoneEncrypted, &l.PhoneHash, &l.PhoneMasked, &l.AliasName,
		&info, &l.SourceCode, &l.SourceID, &l.Status, &l.StatusVersion, &l.NoAnswerCount,
		&l.LastCounterAt, &l.OwnerUserID, &l.OwnerOrgNodeID, &l.OwnerOrgPath,
		&l.CreatedByUserID, &l.Version, &l.CreatedAt, &l.UpdatedAt,
		&l.IsInPool, &l.PoolOrgPath, &l.PoolPriorityRank, &l.EnteredPoolAt,
		&l.IsConvertedCustomer, &l.CustomerID,
		&l.IsOrphanHold, &l.OrphanHoldUserID, &l.OrphanHoldAt)
	if err != nil {
		return domain.Lead{}, err
	}
	if err := json.Unmarshal(info, &l.Info); err != nil {
		return domain.Lead{}, fmt.Errorf("giải mã info của lead %s: %w", l.ID, err)
	}
	if l.Info == nil {
		l.Info = map[string]any{}
	}
	return l, nil
}

// InsertLead ghi lead mới. Trùng SĐT trong cây trả ErrDuplicatePhone.
func (t *txStore) InsertLead(ctx context.Context, l domain.Lead) error {
	info, err := json.Marshal(l.Info)
	if err != nil {
		return fmt.Errorf("mã hóa info: %w", err)
	}
	_, err = t.tx.Exec(ctx,
		`INSERT INTO leads (id, tree_id, phone_encrypted, phone_hash, phone_masked, alias_name, info,
		                    source_code, source_id, status, owner_user_id, owner_org_node_id, owner_org_path,
		                    created_by_user_id, version, created_at, updated_at)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::jsonb, $8, $9, $10, $11::uuid, $12, $13::text::ltree,
		         $14::uuid, $15, $16, $17)`,
		l.ID, l.TreeID, l.PhoneEncrypted, l.PhoneHash, l.PhoneMasked, l.AliasName, string(info),
		l.SourceCode, l.SourceID, l.Status, l.OwnerUserID, l.OwnerOrgNodeID, l.OwnerOrgPath,
		l.CreatedByUserID, l.Version, l.CreatedAt, l.UpdatedAt,
	)
	return mapErr("thêm lead", err)
}

// GetLead đọc lead theo id trong cây. Khi lock = true, dòng bị khóa đến hết transaction.
func (t *txStore) GetLead(ctx context.Context, treeID int64, id string, lock bool) (domain.Lead, error) {
	query := `SELECT ` + leadColumns + ` FROM leads WHERE id = $1::uuid AND tree_id = $2`
	if lock {
		query += ` FOR UPDATE`
	}
	l, err := scanLead(t.tx.QueryRow(ctx, query, id, treeID))
	return l, mapErr("đọc lead", err)
}

// ListLeads đọc lead theo phạm vi và keyset (created_at DESC, id DESC).
// Dùng row-value so sánh để trang sâu vẫn nhanh như trang đầu nhờ chỉ mục.
func (t *txStore) ListLeads(ctx context.Context, q service.LeadQuery) ([]domain.Lead, error) {
	args := []any{q.TreeID}
	query := `SELECT ` + leadColumns + ` FROM leads WHERE tree_id = $1`
	if q.StaffOnly {
		args = append(args, q.UserID)
		query += fmt.Sprintf(` AND owner_user_id = $%d::uuid`, len(args))
	} else {
		args = append(args, q.OrgPath)
		query += fmt.Sprintf(` AND owner_org_path <@ $%d::text::ltree`, len(args))
	}
	if q.After != nil {
		args = append(args, q.After.CreatedAt, q.After.ID)
		query += fmt.Sprintf(` AND (created_at, id) < ($%d, $%d::uuid)`, len(args)-1, len(args))
	}
	args = append(args, q.Limit)
	query += fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d`, len(args))

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách lead", err)
	}
	defer rows.Close()

	var out []domain.Lead
	for rows.Next() {
		l, err := scanLead(rows)
		if err != nil {
			return nil, mapErr("quét lead", err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách lead", err)
	}
	return out, nil
}

// UpdateLead ghi lại các cột có thể sửa khi version trong DB còn bằng expectedVersion.
// Không dòng nào khớp nghĩa là có người khác đã sửa trước, trả ErrStaleVersion.
//
// Cột chủ sở hữu (`owner_*`) cũng được ghi lại vì chuyển nhân sự đi qua cùng hàm này.
//
// Chuỗi rỗng ở `OwnerUserID` được ghi thành NULL, vì lead trả về kho số thì không
// còn chủ sở hữu (migration 0008 cho phép NULL ở ba cột này). `NULLIF` giữ cho
// câu lệnh không phụ thuộc việc chuỗi rỗng có hợp lệ với kiểu uuid hay không.
//
// Bốn cột kho số (`is_in_pool`, `pool_org_path`, `pool_priority_rank`,
// `entered_pool_at`) cũng được ghi lại vì thao tác trả lead về kho đi qua cùng
// hàm này. Ràng buộc `chk_leads_pool_path` của migration 0004 bắt buộc lead nằm
// kho thì phải có `pool_org_path`, và lead không nằm kho thì phải không có.
//
// Ba cột trạng thái treo (`is_orphan_hold`, `orphan_hold_user_id`,
// `orphan_hold_at`) cũng được ghi lại vì thao tác đánh dấu treo và bàn giao
// data treo đi qua cùng hàm này. Ràng buộc `chk_leads_orphan_hold` của
// migration 0013 bắt buộc lead treo thì phải biết nhân sự nghỉ việc và thời
// điểm treo, còn lead không treo thì không được có hai trường đó.
func (t *txStore) UpdateLead(ctx context.Context, l domain.Lead, expectedVersion int) error {
	info, err := json.Marshal(l.Info)
	if err != nil {
		return fmt.Errorf("mã hóa info: %w", err)
	}
	tag, err := t.tx.Exec(ctx,
		`UPDATE leads
		 SET alias_name = $3, source_code = $4, status = $5, info = $6::jsonb,
		     status_version = $7, no_answer_count = $8, last_counter_at = $9,
		     owner_user_id = NULLIF($10, '')::uuid,
		     owner_org_node_id = NULLIF($11, 0),
		     owner_org_path = NULLIF($12, '')::text::ltree,
		     is_in_pool = $16,
		     pool_org_path = NULLIF($17, '')::text::ltree,
		     pool_priority_rank = $18,
		     entered_pool_at = $19,
		     version = $13, updated_at = $14,
		     is_orphan_hold = $20,
		     orphan_hold_user_id = NULLIF($21, '')::uuid,
		     orphan_hold_at = $22
		 WHERE id = $1::uuid AND tree_id = $2 AND version = $15`,
		l.ID, l.TreeID, l.AliasName, l.SourceCode, l.Status, string(info),
		l.StatusVersion, l.NoAnswerCount, l.LastCounterAt,
		l.OwnerUserID, l.OwnerOrgNodeID, l.OwnerOrgPath,
		l.Version, l.UpdatedAt, expectedVersion,
		l.IsInPool, l.PoolOrgPath, l.PoolPriorityRank, l.EnteredPoolAt,
		l.IsOrphanHold, l.OrphanHoldUserID, l.OrphanHoldAt,
	)
	if err != nil {
		return mapErr("cập nhật lead", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrStaleVersion
	}
	return nil
}

// InsertActivity ghi lịch sử thao tác của lead.
func (t *txStore) InsertActivity(ctx context.Context, a domain.Activity) error {
	detail, err := json.Marshal(a.Detail)
	if err != nil {
		return fmt.Errorf("mã hóa chi tiết thao tác: %w", err)
	}
	_, err = t.tx.Exec(ctx,
		`INSERT INTO lead_activities (lead_id, actor_user_id, action, detail, created_at)
		 VALUES (NULLIF($1, '')::uuid, $2::uuid, $3, $4::jsonb, $5)`,
		a.LeadID, a.ActorUserID, a.Action, string(detail), a.CreatedAt,
	)
	return mapErr("ghi lịch sử lead", err)
}

// InsertOutbox ghi một sự kiện vào outbox_events trong cùng transaction với nghiệp vụ.
func (t *txStore) InsertOutbox(ctx context.Context, ev service.OutboxEvent) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO outbox_events (event_id, event_type, topic, partition_key, payload)
		 VALUES ($1::uuid, $2, $3, $4, $5::jsonb)`,
		ev.EventID, ev.EventType, ev.Topic, ev.PartitionKey, string(ev.Payload),
	)
	return mapErr("ghi outbox", err)
}

// ProcessBatch lấy tối đa limit sự kiện chưa gửi, gửi qua publish rồi cập nhật trạng thái.
// Toàn bộ thao tác nằm trong một transaction: FOR UPDATE SKIP LOCKED cho phép nhiều relay chạy song song
// mà không gửi trùng. Sự kiện thất bại tăng attempts và ghi last_error, sẽ được thử lại ở lô sau.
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
