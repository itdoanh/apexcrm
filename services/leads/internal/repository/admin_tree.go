package repository

import (
	"context"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
	"github.com/jackc/pgx/v5"
)

// Đọc dữ liệu cây cho System Admin.
//
// Các truy vấn ở đây **không lọc theo nhánh cây** và **không lọc theo chủ sở
// hữu**: đây là phạm vi xuyên cây của System Admin, khác hẳn `ListLeads` của
// cấp quản lý (lọc `owner_org_path <@ ...`).
//
// SĐT chỉ được đọc ở cột `phone_masked` — cột đã che sẵn trong DB. Cột
// `phone_encrypted` và `phone_hash` **không** nằm trong danh sách cột đọc, nên
// không có đường nào trả SĐT thô cho tầng quản trị.

// adminLeadColumns là danh sách cột đọc lead cho tầng quản trị.
//
// Cột `phone_encrypted` và `phone_hash` cố ý không có trong danh sách này: tầng
// quản trị chỉ cần SĐT đã che.
const adminLeadColumns = `id::text, tree_id, phone_masked, alias_name, source_code, source_id,
	status, COALESCE(owner_user_id::text, ''), COALESCE(owner_org_path::text, ''),
	is_in_pool, COALESCE(pool_org_path::text, ''), is_converted_customer,
	is_orphan_hold, COALESCE(orphan_hold_user_id::text, ''), created_at, updated_at`

// scanAdminLead đọc một dòng theo adminLeadColumns.
func scanAdminLead(row pgx.Row) (domain.Lead, error) {
	var l domain.Lead
	err := row.Scan(&l.ID, &l.TreeID, &l.PhoneMasked, &l.AliasName, &l.SourceCode, &l.SourceID,
		&l.Status, &l.OwnerUserID, &l.OwnerOrgPath,
		&l.IsInPool, &l.PoolOrgPath, &l.IsConvertedCustomer,
		&l.IsOrphanHold, &l.OrphanHoldUserID, &l.CreatedAt, &l.UpdatedAt)
	if err != nil {
		return domain.Lead{}, err
	}
	return l, nil
}

// ListAdminTreeLeads đọc danh sách lead của một cây theo keyset (created_at DESC, id DESC).
func (t *txStore) ListAdminTreeLeads(
	ctx context.Context, treeID int64, status string, sourceID int64, after *service.Cursor, limit int,
) ([]domain.Lead, error) {
	args := []any{treeID}
	query := `SELECT ` + adminLeadColumns + ` FROM leads WHERE tree_id = $1`
	if status != "" {
		args = append(args, status)
		query += fmt.Sprintf(` AND status = $%d`, len(args))
	}
	if sourceID > 0 {
		args = append(args, sourceID)
		query += fmt.Sprintf(` AND source_id = $%d`, len(args))
	}
	if after != nil {
		args = append(args, after.CreatedAt, after.ID)
		query += fmt.Sprintf(` AND (created_at, id) < ($%d, $%d::uuid)`, len(args)-1, len(args))
	}
	args = append(args, limit)
	query += fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d`, len(args))

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách lead của cây", err)
	}
	defer rows.Close()

	var out []domain.Lead
	for rows.Next() {
		l, err := scanAdminLead(rows)
		if err != nil {
			return nil, mapErr("quét lead của cây", err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách lead của cây", err)
	}
	return out, nil
}

// CountAdminTreeLeads đếm số lead của một cây theo bộ lọc trạng thái và nguồn.
func (t *txStore) CountAdminTreeLeads(ctx context.Context, treeID int64, status string, sourceID int64) (int, error) {
	args := []any{treeID}
	query := `SELECT count(*) FROM leads WHERE tree_id = $1`
	if status != "" {
		args = append(args, status)
		query += fmt.Sprintf(` AND status = $%d`, len(args))
	}
	if sourceID > 0 {
		args = append(args, sourceID)
		query += fmt.Sprintf(` AND source_id = $%d`, len(args))
	}

	var count int
	if err := t.tx.QueryRow(ctx, query, args...).Scan(&count); err != nil {
		return 0, mapErr("đếm lead của cây", err)
	}
	return count, nil
}
