package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
)

// ListOrphanHolds đọc danh sách lead đang ở trạng thái treo trong phạm vi cây
// của người gọi.
//
// Phạm vi lọc ở tầng SQL: `owner_org_path <@ org_path` nghĩa là lead treo neo
// tại nhánh của người gọi (nhánh cha bao gồm mọi nhánh con). Nhân viên cấp 6
// không có quyền xem danh sách này — quyền đó kiểm tra ở tầng use case.
func (t *txStore) ListOrphanHolds(ctx context.Context, q service.OrphanHoldQuery) ([]domain.OrphanHold, error) {
	args := []any{q.TreeID}
	query := `SELECT l.id::text, l.tree_id, l.orphan_hold_user_id::text,
	                 l.owner_org_node_id, l.owner_org_path::text, l.alias_name, l.phone_masked,
	                 l.source_code, l.status, l.orphan_hold_at, l.created_at
	          FROM leads l
	          WHERE l.tree_id = $1 AND l.is_orphan_hold = TRUE`

	if q.OrgPath != "" {
		args = append(args, q.OrgPath)
		query += fmt.Sprintf(` AND l.owner_org_path <@ $%d::text::ltree`, len(args))
	}
	if q.OrphanUserID != "" {
		args = append(args, q.OrphanUserID)
		query += fmt.Sprintf(` AND l.orphan_hold_user_id = $%d::uuid`, len(args))
	}
	if q.After != nil {
		args = append(args, q.After.CreatedAt, q.After.ID)
		query += fmt.Sprintf(` AND (l.orphan_hold_at, l.id) < ($%d, $%d::uuid)`, len(args)-1, len(args))
	}
	args = append(args, q.Limit)
	query += fmt.Sprintf(` ORDER BY l.orphan_hold_at DESC, l.id DESC LIMIT $%d`, len(args))

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách data treo", err)
	}
	defer rows.Close()

	var out []domain.OrphanHold
	for rows.Next() {
		var h domain.OrphanHold
		if err := rows.Scan(&h.LeadID, &h.TreeID, &h.OrphanUserID,
			&h.OwnerOrgNodeID, &h.OwnerOrgPath, &h.AliasName, &h.PhoneMasked,
			&h.SourceCode, &h.Status, &h.OrphanHoldAt, &h.LeadCreatedAt); err != nil {
			return nil, mapErr("quét data treo", err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách data treo", err)
	}
	return out, nil
}

// CountOrphanHolds đếm số lead treo trong phạm vi, dùng cho phân trang.
func (t *txStore) CountOrphanHolds(ctx context.Context, q service.OrphanHoldQuery) (int, error) {
	args := []any{q.TreeID}
	query := `SELECT count(*) FROM leads l WHERE l.tree_id = $1 AND l.is_orphan_hold = TRUE`
	if q.OrgPath != "" {
		args = append(args, q.OrgPath)
		query += fmt.Sprintf(` AND l.owner_org_path <@ $%d::text::ltree`, len(args))
	}
	if q.OrphanUserID != "" {
		args = append(args, q.OrphanUserID)
		query += fmt.Sprintf(` AND l.orphan_hold_user_id = $%d::uuid`, len(args))
	}
	var n int
	if err := t.tx.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		return 0, mapErr("đếm data treo", err)
	}
	return n, nil
}

// InsertOrphanTransfer ghi một dòng nhật ký bàn giao data treo.
func (t *txStore) InsertOrphanTransfer(ctx context.Context, tr domain.OrphanTransfer) error {
	detail, err := json.Marshal(tr.Detail)
	if err != nil {
		return fmt.Errorf("mã hóa chi tiết bàn giao: %w", err)
	}
	_, err = t.tx.Exec(ctx,
		`INSERT INTO orphan_hold_transfers
		   (tree_id, orphan_user_id, lead_id, transfer_type, to_user_id, to_org_node_id,
		    to_org_path, pool_org_path, actor_user_id, detail, created_at)
		 VALUES ($1, $2::uuid, $3::uuid, $4, NULLIF($5, '')::uuid, NULLIF($6, 0),
		         NULLIF($7, '')::text::ltree, NULLIF($8, '')::text::ltree, $9::uuid, $10::jsonb, $11)`,
		tr.TreeID, tr.OrphanUserID, tr.LeadID, tr.TransferType,
		tr.ToUserID, tr.ToOrgNodeID, tr.ToOrgPath, tr.PoolOrgPath,
		tr.ActorUserID, string(detail), tr.CreatedAt,
	)
	return mapErr("ghi nhật ký bàn giao data treo", err)
}

// ListOrphanTransfers đọc lịch sử bàn giao data treo của một nhân sự nghỉ việc.
func (t *txStore) ListOrphanTransfers(ctx context.Context, treeID int64, orphanUserID string, limit int) ([]domain.OrphanTransfer, error) {
	rows, err := t.tx.Query(ctx,
		`SELECT id, tree_id, orphan_user_id::text, lead_id::text, transfer_type,
		        COALESCE(to_user_id::text, ''), COALESCE(to_org_node_id, 0),
		        COALESCE(to_org_path::text, ''), COALESCE(pool_org_path::text, ''),
		        actor_user_id::text, detail, created_at
		   FROM orphan_hold_transfers
		  WHERE tree_id = $1 AND orphan_user_id = $2::uuid
		  ORDER BY id DESC
		  LIMIT $3`,
		treeID, orphanUserID, limit)
	if err != nil {
		return nil, mapErr("đọc lịch sử bàn giao data treo", err)
	}
	defer rows.Close()

	var out []domain.OrphanTransfer
	for rows.Next() {
		var tr domain.OrphanTransfer
		var detail []byte
		if err := rows.Scan(&tr.ID, &tr.TreeID, &tr.OrphanUserID, &tr.LeadID, &tr.TransferType,
			&tr.ToUserID, &tr.ToOrgNodeID, &tr.ToOrgPath, &tr.PoolOrgPath,
			&tr.ActorUserID, &detail, &tr.CreatedAt); err != nil {
			return nil, mapErr("quét lịch sử bàn giao", err)
		}
		if len(detail) > 0 {
			if err := json.Unmarshal(detail, &tr.Detail); err != nil {
				return nil, fmt.Errorf("giải mã chi tiết bàn giao %d: %w", tr.ID, err)
			}
		}
		if tr.Detail == nil {
			tr.Detail = map[string]any{}
		}
		out = append(out, tr)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt lịch sử bàn giao", err)
	}
	return out, nil
}

// MarkLeadsOrphanHold đánh dấu một loạt lead của một nhân sự nghỉ việc là
// đang treo.
//
// Lọc theo `owner_user_id` và `owner_org_path` của nhân sự: chỉ lead mà nhân sự
// đó đang sở hữu mới được treo. Lead đã nằm kho số thì không có chủ sở hữu nên
// không bị đụng tới. Lead đã chuyển đổi thành khách hàng cũng không bị treo, vì
// lịch sử giao dịch phải giữ nguyên bất biến.
//
// Trả về danh sách mã lead đã đánh dấu, để tầng use case ghi nhật ký cho từng
// lead trong cùng transaction.
func (t *txStore) MarkLeadsOrphanHold(ctx context.Context, treeID int64, orphanUserID, orgPath string, at time.Time) ([]string, error) {
	rows, err := t.tx.Query(ctx,
		`UPDATE leads
		    SET is_orphan_hold = TRUE,
		        orphan_hold_user_id = $3::uuid,
		        orphan_hold_at = $4,
		        version = version + 1,
		        updated_at = NOW()
		  WHERE tree_id = $1
		    AND owner_user_id = $3::uuid
		    AND owner_org_path <@ $2::text::ltree
		    AND is_in_pool = FALSE
		    AND is_orphan_hold = FALSE
		    AND is_converted_customer = FALSE
		  RETURNING id::text`,
		treeID, orgPath, orphanUserID, at)
	if err != nil {
		return nil, mapErr("đánh dấu data treo", err)
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, mapErr("quét data treo", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt data treo", err)
	}
	return out, nil
}
