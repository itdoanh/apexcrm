package repository

import (
	"context"
	"fmt"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// ListDistributionPolicies đọc các chính sách phân bổ của một cây.
//
// `scopePath` rỗng nghĩa là đọc toàn bộ cây. Khi có giá trị thì chỉ đọc các
// chính sách có nút phạm vi nằm trong nhánh đó.
func (t *txStore) ListDistributionPolicies(ctx context.Context, treeID int64, scopePath string) ([]domain.DistributionPolicy, error) {
	query := `
		SELECT p.id, p.tree_id, p.scope_org_node_id, p.scope_org_path::text, p.source_id,
		       p.defined_by_user_id::text, p.defined_by_level, p.routing_mode, p.target_level,
		       p.locked_levels, p.allow_subordinate_auto_mode, p.is_active
		FROM distribution_policies p
		WHERE p.tree_id = $1`
	args := []any{treeID}
	if scopePath != "" {
		query += ` AND p.scope_org_path <@ $2::text::ltree`
		args = append(args, scopePath)
	}
	query += ` ORDER BY nlevel(p.scope_org_path) DESC, p.scope_org_node_id, p.source_id`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc chính sách phân bổ", err)
	}
	defer rows.Close()

	var ketQua []domain.DistributionPolicy
	for rows.Next() {
		var p domain.DistributionPolicy
		var mode string
		if err := rows.Scan(
			&p.ID, &p.TreeID, &p.ScopeOrgNodeID, &p.ScopeOrgPath, &p.SourceID,
			&p.DefinedByUserID, &p.DefinedByLevel, &mode, &p.TargetLevel,
			&p.LockedLevels, &p.AllowSubordinateAutoMode, &p.IsActive,
		); err != nil {
			return nil, mapErr("đọc chính sách phân bổ", err)
		}
		p.RoutingMode = domain.RoutingMode(mode)
		ketQua = append(ketQua, p)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("đọc chính sách phân bổ", err)
	}

	// Nạp trọng số nút đích cho các chính sách dùng AUTO_WEIGHTED.
	if len(ketQua) > 0 {
		if err := t.napTrongSoChinhSach(ctx, ketQua); err != nil {
			return nil, err
		}
	}
	return ketQua, nil
}

// napTrongSoChinhSach nạp danh sách nút đích kèm trọng số cho các chính sách.
//
// Trọng số gắn theo `node_id`, không theo thứ tự mảng: danh sách nút đích được
// sắp theo id còn cấu hình mang `node_id`. Gắn theo chỉ số sẽ gán sai nhánh
// khi một nút bị ẩn hoặc khóa.
func (t *txStore) napTrongSoChinhSach(ctx context.Context, policies []domain.DistributionPolicy) error {
	ids := make([]int64, 0, len(policies))
	for _, p := range policies {
		if p.RoutingMode == domain.RoutingAutoWeighted {
			ids = append(ids, p.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}

	rows, err := t.tx.Query(ctx,
		`SELECT policy_id, target_node_id, weight
		 FROM distribution_policy_targets
		 WHERE policy_id = ANY($1)
		 ORDER BY policy_id, target_node_id`, ids)
	if err != nil {
		return mapErr("đọc trọng số chính sách", err)
	}
	defer rows.Close()

	byID := make(map[int64]*domain.DistributionPolicy, len(policies))
	for i := range policies {
		byID[policies[i].ID] = &policies[i]
	}
	for rows.Next() {
		var policyID int64
		var target domain.PolicyTarget
		if err := rows.Scan(&policyID, &target.NodeID, &target.Weight); err != nil {
			return mapErr("đọc trọng số chính sách", err)
		}
		if p, ok := byID[policyID]; ok {
			p.Targets = append(p.Targets, target)
		}
	}
	return mapErr("đọc trọng số chính sách", rows.Err())
}

// GetDistributionPolicy đọc một chính sách theo id.
func (t *txStore) GetDistributionPolicy(ctx context.Context, id int64) (domain.DistributionPolicy, error) {
	var p domain.DistributionPolicy
	var mode string
	err := t.tx.QueryRow(ctx,
		`SELECT id, tree_id, scope_org_node_id, scope_org_path::text, source_id,
		        defined_by_user_id::text, defined_by_level, routing_mode, target_level,
		        locked_levels, allow_subordinate_auto_mode, is_active
		 FROM distribution_policies WHERE id = $1`, id,
	).Scan(
		&p.ID, &p.TreeID, &p.ScopeOrgNodeID, &p.ScopeOrgPath, &p.SourceID,
		&p.DefinedByUserID, &p.DefinedByLevel, &mode, &p.TargetLevel,
		&p.LockedLevels, &p.AllowSubordinateAutoMode, &p.IsActive,
	)
	if err != nil {
		return p, mapErr("đọc chính sách phân bổ", err)
	}
	p.RoutingMode = domain.RoutingMode(mode)

	list := []domain.DistributionPolicy{p}
	if err := t.napTrongSoChinhSach(ctx, list); err != nil {
		return p, err
	}
	p = list[0]
	return p, nil
}

// UpsertDistributionPolicy ghi chính sách cho một nút phạm vi và một nguồn.
//
// Dùng `INSERT ... ON CONFLICT` để thay đổi chính sách không tạo bản ghi
// trùng. Ràng buộc UNIQUE là `(scope_org_node_id, source_id)`.
func (t *txStore) UpsertDistributionPolicy(ctx context.Context, p domain.DistributionPolicy) (domain.DistributionPolicy, error) {
	var out domain.DistributionPolicy
	var mode string
	err := t.tx.QueryRow(ctx,
		`INSERT INTO distribution_policies
		   (tree_id, scope_org_node_id, scope_org_path, source_id, defined_by_user_id,
		    defined_by_level, routing_mode, target_level, locked_levels,
		    allow_subordinate_auto_mode, is_active)
		 VALUES ($1, $2, $3::text::ltree, $4, $5, $6, $7, $8, $9, $10, $11)
		 ON CONFLICT (scope_org_node_id, source_id) DO UPDATE SET
		    routing_mode                = EXCLUDED.routing_mode,
		    target_level                = EXCLUDED.target_level,
		    locked_levels               = EXCLUDED.locked_levels,
		    allow_subordinate_auto_mode = EXCLUDED.allow_subordinate_auto_mode,
		    is_active                   = EXCLUDED.is_active,
		    defined_by_user_id          = EXCLUDED.defined_by_user_id,
		    defined_by_level            = EXCLUDED.defined_by_level,
		    updated_at                  = NOW()
		 RETURNING id, tree_id, scope_org_node_id, scope_org_path::text, source_id,
		           defined_by_user_id::text, defined_by_level, routing_mode, target_level,
		           locked_levels, allow_subordinate_auto_mode, is_active`,
		p.TreeID, p.ScopeOrgNodeID, p.ScopeOrgPath, p.SourceID, p.DefinedByUserID,
		p.DefinedByLevel, string(p.RoutingMode), p.TargetLevel, p.LockedLevels,
		p.AllowSubordinateAutoMode, p.IsActive,
	).Scan(
		&out.ID, &out.TreeID, &out.ScopeOrgNodeID, &out.ScopeOrgPath, &out.SourceID,
		&out.DefinedByUserID, &out.DefinedByLevel, &mode, &out.TargetLevel,
		&out.LockedLevels, &out.AllowSubordinateAutoMode, &out.IsActive,
	)
	if err != nil {
		return out, mapErr("ghi chính sách phân bổ", err)
	}
	out.RoutingMode = domain.RoutingMode(mode)

	// Ghi lại danh sách nút đích kèm trọng số.
	if _, err := t.tx.Exec(ctx,
		`DELETE FROM distribution_policy_targets WHERE policy_id = $1`, out.ID); err != nil {
		return out, mapErr("ghi trọng số chính sách", err)
	}
	for _, target := range p.Targets {
		if _, err := t.tx.Exec(ctx,
			`INSERT INTO distribution_policy_targets (policy_id, target_node_id, weight)
			 VALUES ($1, $2, $3)`, out.ID, target.NodeID, target.Weight); err != nil {
			return out, mapErr("ghi trọng số chính sách", err)
		}
	}
	out.Targets = p.Targets
	return out, nil
}

// DeleteDistributionPolicy xoá một chính sách theo id.
func (t *txStore) DeleteDistributionPolicy(ctx context.Context, id int64) error {
	tag, err := t.tx.Exec(ctx, `DELETE FROM distribution_policies WHERE id = $1`, id)
	if err != nil {
		return mapErr("xoá chính sách phân bổ", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("xoá chính sách phân bổ: %w", domain.ErrNotFound)
	}
	return nil
}
