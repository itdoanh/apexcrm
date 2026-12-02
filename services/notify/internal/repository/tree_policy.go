package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/jackc/pgx/v5"
)

// treePolicyColumns là danh sách cột đọc chính sách cấp cây.
//
// Thứ tự phải khớp với scanTreePolicy.
const treePolicyColumns = `id, tree_id, event_code, defined_by_admin_id::text,
	is_enabled, delivery_mode, channels, lock_subordinate_override,
	created_at, updated_at`

// scanTreePolicy đọc một dòng theo treePolicyColumns.
func scanTreePolicy(row pgx.Row) (domain.TreePolicy, error) {
	var p domain.TreePolicy
	var channels []byte
	err := row.Scan(&p.ID, &p.TreeID, &p.EventCode, &p.DefinedByAdminID,
		&p.IsEnabled, &p.Delivery, &channels, &p.LockSubordinate,
		&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return domain.TreePolicy{}, err
	}
	if err := json.Unmarshal(channels, &p.Channels); err != nil {
		return domain.TreePolicy{}, fmt.Errorf("giải mã kênh chính sách cây: %w", err)
	}
	return p, nil
}

// ListTreePolicies đọc chính sách cấp cây theo bộ lọc.
//
// `treeID` bằng 0 nghĩa là đọc mọi cây. `eventCode` rỗng nghĩa là đọc mọi mã
// sự kiện.
func (t *txStore) ListTreePolicies(ctx context.Context, treeID int64, eventCode string) ([]domain.TreePolicy, error) {
	args := []any{}
	query := `SELECT ` + treePolicyColumns + ` FROM notification_tree_policies WHERE TRUE`
	if treeID > 0 {
		args = append(args, treeID)
		query += fmt.Sprintf(` AND tree_id = $%d`, len(args))
	}
	if eventCode != "" {
		args = append(args, eventCode)
		query += fmt.Sprintf(` AND event_code = $%d`, len(args))
	}
	query += ` ORDER BY tree_id, event_code`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách chính sách cây", err)
	}
	defer rows.Close()

	var out []domain.TreePolicy
	for rows.Next() {
		p, err := scanTreePolicy(rows)
		if err != nil {
			return nil, mapErr("quét chính sách cây", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách chính sách cây", err)
	}
	return out, nil
}

// GetTreePolicy đọc một chính sách cấp cây theo id.
func (t *txStore) GetTreePolicy(ctx context.Context, id int64) (domain.TreePolicy, error) {
	p, err := scanTreePolicy(t.tx.QueryRow(ctx,
		`SELECT `+treePolicyColumns+` FROM notification_tree_policies WHERE id = $1`, id))
	return p, mapErr("đọc chính sách cây", err)
}

// UpsertTreePolicy ghi chính sách cấp cây, tạo mới nếu chưa có.
//
// Ràng buộc UNIQUE (tree_id, event_code) khớp với điều kiện ON CONFLICT, nên
// một cây chỉ có một dòng chính sách cho một mã sự kiện.
func (t *txStore) UpsertTreePolicy(ctx context.Context, p domain.TreePolicy, now time.Time) (domain.TreePolicy, error) {
	channels, err := json.Marshal(p.Channels)
	if err != nil {
		return domain.TreePolicy{}, fmt.Errorf("mã hóa kênh chính sách cây: %w", err)
	}
	saved, err := scanTreePolicy(t.tx.QueryRow(ctx,
		`INSERT INTO notification_tree_policies
		    (tree_id, event_code, defined_by_admin_id, is_enabled, delivery_mode,
		     channels, lock_subordinate_override, created_at, updated_at)
		 VALUES ($1, $2, $3::uuid, $4, $5, $6::jsonb, $7, $8, $8)
		 ON CONFLICT (tree_id, event_code)
		 DO UPDATE SET is_enabled = EXCLUDED.is_enabled,
		               delivery_mode = EXCLUDED.delivery_mode,
		               channels = EXCLUDED.channels,
		               lock_subordinate_override = EXCLUDED.lock_subordinate_override,
		               defined_by_admin_id = EXCLUDED.defined_by_admin_id,
		               updated_at = EXCLUDED.updated_at
		 RETURNING `+treePolicyColumns,
		p.TreeID, p.EventCode, p.DefinedByAdminID, p.IsEnabled, string(p.Delivery),
		string(channels), p.LockSubordinate, now))
	if err != nil {
		return domain.TreePolicy{}, mapErr("ghi chính sách cây", err)
	}
	return saved, nil
}

// DeleteTreePolicy xoá một chính sách cấp cây.
func (t *txStore) DeleteTreePolicy(ctx context.Context, id int64) error {
	tag, err := t.tx.Exec(ctx, `DELETE FROM notification_tree_policies WHERE id = $1`, id)
	if err != nil {
		return mapErr("xoá chính sách cây", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("xoá chính sách cây: %w", domain.ErrNotFound)
	}
	return nil
}

// TreePolicyCandidates đọc các dòng chính sách cấp cây áp dụng cho một cây.
//
// Truy vấn lấy mọi dòng có cùng mã sự kiện và cùng `tree_id`. Hàm này được
// gọi khi phân giải chính sách hiệu lực cho một người dùng, nên người dùng
// nhận được tầng cây của chính cây mình thuộc về.
func (t *txStore) TreePolicyCandidates(ctx context.Context, eventCode string, treeID int64) ([]domain.TreePolicyCandidate, error) {
	rows, err := t.tx.Query(ctx,
		`SELECT `+treePolicyColumns+`
		   FROM notification_tree_policies
		  WHERE event_code = $1 AND tree_id = $2`,
		eventCode, treeID)
	if err != nil {
		return nil, mapErr("đọc chính sách cây hiệu lực", err)
	}
	defer rows.Close()

	var out []domain.TreePolicyCandidate
	for rows.Next() {
		p, err := scanTreePolicy(rows)
		if err != nil {
			return nil, mapErr("quét chính sách cây hiệu lực", err)
		}
		out = append(out, domain.TreePolicyCandidate{TreePolicy: p})
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt chính sách cây hiệu lực", err)
	}
	return out, nil
}
