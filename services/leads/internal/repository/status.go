package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/jackc/pgx/v5"
)

// statusColumns là danh sách cột đọc trạng thái. Thứ tự phải khớp với scanStatus.
const statusColumns = `id, tree_id, status_code, status_name, status_group, display_order, display_color,
	is_conversion_status, is_counter_status, max_counter, min_interval_minutes, is_active,
	created_by_admin_id::text, created_at, updated_at`

// scanStatus đọc một dòng theo statusColumns.
func scanStatus(row pgx.Row) (domain.Status, error) {
	var st domain.Status
	err := row.Scan(
		&st.ID, &st.TreeID, &st.Code, &st.Name, &st.Group, &st.DisplayOrder, &st.DisplayColor,
		&st.IsConversionStatus, &st.IsCounterStatus, &st.MaxCounter, &st.MinIntervalMinutes,
		&st.IsActive, &st.CreatedByAdminID, &st.CreatedAt, &st.UpdatedAt,
	)
	if err != nil {
		return domain.Status{}, err
	}
	return st, nil
}

// ListStatuses đọc danh mục trạng thái động của một cây, sắp theo thứ tự hiển thị.
//
// treeID là cây sở hữu danh mục. Mỗi cây có bộ trạng thái riêng (migration
// 0015), nên truy vấn luôn khoá theo cây.
func (t *txStore) ListStatuses(ctx context.Context, treeID int64, includeInactive bool) ([]domain.Status, error) {
	query := `SELECT ` + statusColumns + ` FROM statuses WHERE tree_id = $1`
	if !includeInactive {
		query += ` AND is_active = TRUE`
	}
	query += ` ORDER BY display_order, id`

	rows, err := t.tx.Query(ctx, query, treeID)
	if err != nil {
		return nil, mapErr("đọc danh mục trạng thái", err)
	}
	defer rows.Close()

	var out []domain.Status
	for rows.Next() {
		st, err := scanStatus(rows)
		if err != nil {
			return nil, mapErr("quét trạng thái", err)
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh mục trạng thái", err)
	}
	return out, nil
}

// GetStatusByCode đọc một trạng thái theo mã trong một cây.
// Khi lock = true, dòng bị khóa đến hết transaction.
func (t *txStore) GetStatusByCode(ctx context.Context, treeID int64, code string, lock bool) (domain.Status, error) {
	query := `SELECT ` + statusColumns + ` FROM statuses WHERE tree_id = $1 AND status_code = $2`
	if lock {
		query += ` FOR UPDATE`
	}
	st, err := scanStatus(t.tx.QueryRow(ctx, query, treeID, code))
	if err != nil {
		return domain.Status{}, mapErr("đọc trạng thái", err)
	}
	return st, nil
}

// InsertStatus ghi trạng thái mới. Trùng mã trong cùng cây thì trả ErrConflict.
func (t *txStore) InsertStatus(ctx context.Context, st domain.Status) (domain.Status, error) {
	query := `
		INSERT INTO statuses (tree_id, status_code, status_name, status_group, display_order, display_color,
		                     is_conversion_status, is_counter_status, max_counter, min_interval_minutes,
		                     is_active, created_by_admin_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::uuid, $13, $14)
		RETURNING ` + statusColumns
	row := t.tx.QueryRow(ctx, query,
		st.TreeID, st.Code, st.Name, st.Group, st.DisplayOrder, st.DisplayColor,
		st.IsConversionStatus, st.IsCounterStatus, st.MaxCounter, st.MinIntervalMinutes,
		st.IsActive, st.CreatedByAdminID, st.CreatedAt, st.UpdatedAt,
	)
	saved, err := scanStatus(row)
	if err != nil {
		return domain.Status{}, mapErr("thêm trạng thái", err)
	}
	return saved, nil
}

// UpdateStatus ghi lại trạng thái sau khi sửa.
func (t *txStore) UpdateStatus(ctx context.Context, st domain.Status) (domain.Status, error) {
	query := `
		UPDATE statuses
		SET status_name = $3, status_group = $4, display_order = $5, display_color = $6,
		    is_conversion_status = $7, is_counter_status = $8, max_counter = $9,
		    min_interval_minutes = $10, is_active = $11, updated_at = $12
		WHERE id = $1 AND tree_id = $2
		RETURNING ` + statusColumns
	row := t.tx.QueryRow(ctx, query,
		st.ID, st.TreeID, st.Name, st.Group, st.DisplayOrder, st.DisplayColor,
		st.IsConversionStatus, st.IsCounterStatus, st.MaxCounter, st.MinIntervalMinutes,
		st.IsActive, st.UpdatedAt,
	)
	saved, err := scanStatus(row)
	if err != nil {
		return domain.Status{}, mapErr("cập nhật trạng thái", err)
	}
	return saved, nil
}

// InsertOwnershipHistory ghi một dòng lịch sử sở hữu của lead.
func (t *txStore) InsertOwnershipHistory(ctx context.Context, h domain.OwnershipHistory) error {
	detail, err := json.Marshal(h.Detail)
	if err != nil {
		return fmt.Errorf("mã hóa chi tiết lịch sử sở hữu: %w", err)
	}
	_, err = t.tx.Exec(ctx,
		`INSERT INTO lead_ownership_history (lead_id, from_user_id, to_user_id, to_org_node_id,
		    to_org_path, change_type, counter_at_change, actor_user_id, detail, occurred_at)
		 VALUES ($1::uuid, NULLIF($2, '')::uuid, NULLIF($3, '')::uuid, NULLIF($4, 0),
		         NULLIF($5, '')::text::ltree, $6, $7, NULLIF($8, '')::uuid, $9::jsonb, $10)`,
		h.LeadID, h.FromUserID, h.ToUserID, h.ToOrgNodeID, h.ToOrgPath,
		h.ChangeType, h.CounterAtChange, h.ActorUserID, string(detail), h.OccurredAt,
	)
	return mapErr("ghi lịch sử sở hữu", err)
}

// ListOwnershipHistory đọc lịch sử sở hữu của một lead, mới nhất trước.
func (t *txStore) ListOwnershipHistory(ctx context.Context, leadID string) ([]domain.OwnershipHistory, error) {
	rows, err := t.tx.Query(ctx,
		`SELECT lead_id::text, COALESCE(from_user_id::text, ''), COALESCE(to_user_id::text, ''),
		        COALESCE(to_org_node_id, 0), COALESCE(to_org_path::text, ''), change_type,
		        counter_at_change, COALESCE(actor_user_id::text, ''), detail, occurred_at
		 FROM lead_ownership_history
		 WHERE lead_id = $1::uuid
		 ORDER BY id DESC`, leadID)
	if err != nil {
		return nil, mapErr("đọc lịch sử sở hữu", err)
	}
	defer rows.Close()

	var out []domain.OwnershipHistory
	for rows.Next() {
		var h domain.OwnershipHistory
		var detail []byte
		if err := rows.Scan(&h.LeadID, &h.FromUserID, &h.ToUserID, &h.ToOrgNodeID, &h.ToOrgPath,
			&h.ChangeType, &h.CounterAtChange, &h.ActorUserID, &detail, &h.OccurredAt); err != nil {
			return nil, mapErr("quét lịch sử sở hữu", err)
		}
		if err := json.Unmarshal(detail, &h.Detail); err != nil {
			return nil, fmt.Errorf("giải mã chi tiết lịch sử sở hữu: %w", err)
		}
		if h.Detail == nil {
			h.Detail = map[string]any{}
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt lịch sử sở hữu", err)
	}
	return out, nil
}
