package repository

import (
	"context"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/jackc/pgx/v5"
)

// slaRuleColumns là danh sách cột đọc luật SLA. Thứ tự phải khớp với scanSlaRule.
const slaRuleColumns = `id, tree_id, status_code, counter_step, duration_minutes, business_hours_only,
	timezone, action_type, COALESCE(return_pool_scope, ''), hidden_score_delta, priority,
	is_active, created_by_admin_id::text, created_at, updated_at`

// scanSlaRule đọc một dòng theo slaRuleColumns.
func scanSlaRule(row pgx.Row) (domain.SlaRule, error) {
	var r domain.SlaRule
	err := row.Scan(&r.ID, &r.TreeID, &r.StatusCode, &r.CounterStep, &r.DurationMinutes,
		&r.BusinessHoursOnly, &r.Timezone, &r.ActionType, &r.ReturnPoolScope,
		&r.HiddenScoreDelta, &r.Priority, &r.IsActive, &r.CreatedByAdminID,
		&r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return domain.SlaRule{}, err
	}
	return r, nil
}

// ListSlaRules đọc danh sách luật SLA của một cây.
//
// Khi statusCode khác rỗng thì chỉ trả luật của trạng thái đó. Luật đã ẩn chỉ
// trả về khi includeInactive = true, dùng cho màn hình quản trị.
//
// treeID khoá theo cây: mỗi cây có bộ luật SLA riêng (migration 0015).
func (t *txStore) ListSlaRules(ctx context.Context, treeID int64, statusCode string, includeInactive bool) ([]domain.SlaRule, error) {
	query := `SELECT ` + slaRuleColumns + ` FROM status_sla_rules WHERE tree_id = $1`
	args := []any{treeID}
	if statusCode != "" {
		args = append(args, statusCode)
		query += ` AND status_code = $2`
	}
	if !includeInactive {
		query += ` AND is_active = TRUE`
	}
	query += ` ORDER BY priority, id`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách luật SLA", err)
	}
	defer rows.Close()

	var out []domain.SlaRule
	for rows.Next() {
		r, err := scanSlaRule(rows)
		if err != nil {
			return nil, mapErr("quét luật SLA", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách luật SLA", err)
	}
	return out, nil
}

// GetSlaRule đọc một luật SLA theo id. Khi lock = true, dòng bị khóa đến hết transaction.
func (t *txStore) GetSlaRule(ctx context.Context, id int64, lock bool) (domain.SlaRule, error) {
	query := `SELECT ` + slaRuleColumns + ` FROM status_sla_rules WHERE id = $1`
	if lock {
		query += ` FOR UPDATE`
	}
	r, err := scanSlaRule(t.tx.QueryRow(ctx, query, id))
	if err != nil {
		return domain.SlaRule{}, mapErr("đọc luật SLA", err)
	}
	return r, nil
}

// InsertSlaRule ghi luật SLA mới và trả bản ghi đã lưu.
func (t *txStore) InsertSlaRule(ctx context.Context, r domain.SlaRule) (domain.SlaRule, error) {
	query := `
		INSERT INTO status_sla_rules (tree_id, status_code, counter_step, duration_minutes,
		    business_hours_only, timezone, action_type, return_pool_scope,
		    hidden_score_delta, priority, is_active, created_by_admin_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9, $10, $11, $12::uuid, $13, $13)
		RETURNING ` + slaRuleColumns
	row := t.tx.QueryRow(ctx, query,
		r.TreeID, r.StatusCode, r.CounterStep, r.DurationMinutes, r.BusinessHoursOnly,
		r.Timezone, r.ActionType, r.ReturnPoolScope, r.HiddenScoreDelta,
		r.Priority, r.IsActive, r.CreatedByAdminID, r.CreatedAt,
	)
	saved, err := scanSlaRule(row)
	if err != nil {
		return domain.SlaRule{}, mapErr("thêm luật SLA", err)
	}
	return saved, nil
}

// UpdateSlaRule ghi lại luật SLA sau khi sửa.
func (t *txStore) UpdateSlaRule(ctx context.Context, r domain.SlaRule) (domain.SlaRule, error) {
	query := `
		UPDATE status_sla_rules
		SET status_code = $3, counter_step = $4, duration_minutes = $5,
		    business_hours_only = $6, timezone = $7, action_type = $8,
		    return_pool_scope = NULLIF($9, ''), hidden_score_delta = $10,
		    priority = $11, is_active = $12, updated_at = $13
		WHERE id = $1 AND tree_id = $2
		RETURNING ` + slaRuleColumns
	row := t.tx.QueryRow(ctx, query,
		r.ID, r.TreeID, r.StatusCode, r.CounterStep, r.DurationMinutes, r.BusinessHoursOnly,
		r.Timezone, r.ActionType, r.ReturnPoolScope, r.HiddenScoreDelta,
		r.Priority, r.IsActive, r.UpdatedAt,
	)
	saved, err := scanSlaRule(row)
	if err != nil {
		return domain.SlaRule{}, mapErr("cập nhật luật SLA", err)
	}
	return saved, nil
}
