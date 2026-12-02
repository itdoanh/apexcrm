package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
	"github.com/jackc/pgx/v5"
)

// InsertLeadHold ghi một lead vào hộp thư chờ chia thủ công.
//
// Lead đã có trong hộp thư thì trả ErrConflict: một data chỉ được nằm trong
// một hộp thư tại một thời điểm, nếu không thì quản lý có thể chia trùng.
func (t *txStore) InsertLeadHold(ctx context.Context, h domain.LeadHold) error {
	var sourceID any
	if h.SourceID != nil {
		sourceID = *h.SourceID
	}
	_, err := t.tx.Exec(ctx,
		`INSERT INTO lead_holds
		   (tree_id, lead_id, holder_org_node_id, holder_org_path, source_id, source_code,
		    status, original_status, created_at)
		 VALUES ($1, $2::uuid, $3, $4::text::ltree, $5, $6, $7, $8, $9)`,
		h.TreeID, h.LeadID, h.HolderOrgNodeID, h.HolderOrgPath, sourceID,
		h.SourceCode, h.Status, h.OriginalStatus, h.CreatedAt,
	)
	return mapErr("ghi lead vào hộp thư", err)
}

// holdColumns là danh sách cột đọc mục hộp thư. Thứ tự phải khớp với scanLeadHold.
//
// `lead_holds` JOIN với `leads` để lấy tên gợi nhớ, SĐT đã che và trạng thái
// hiện tại của lead. SĐT thô không có trong bảng này: cột `phone_encrypted` của
// `leads` không được chọn.
const holdColumns = `h.id, h.tree_id, h.lead_id::text, h.holder_org_node_id,
	h.holder_org_path::text, h.source_id, h.source_code, h.status, h.original_status,
	h.created_at, h.assigned_at,
	COALESCE(h.assigned_to_user_id::text, ''), COALESCE(h.assigned_to_org_node_id, 0),
	COALESCE(h.assigned_to_org_path::text, ''), COALESCE(h.actor_user_id::text, ''),
	l.status, l.alias_name, l.phone_masked`

// scanLeadHold đọc một dòng theo holdColumns.
func scanLeadHold(row pgx.Row) (domain.LeadHold, error) {
	var h domain.LeadHold
	err := row.Scan(&h.ID, &h.TreeID, &h.LeadID, &h.HolderOrgNodeID, &h.HolderOrgPath,
		&h.SourceID, &h.SourceCode, &h.Status, &h.OriginalStatus, &h.CreatedAt,
		&h.AssignedAt, &h.AssignedToUserID, &h.AssignedToOrgNodeID, &h.AssignedToOrgPath,
		&h.ActorUserID, &h.LeadStatus, &h.AliasName, &h.PhoneMasked)
	if err != nil {
		return domain.LeadHold{}, err
	}
	return h, nil
}

// ListLeadHolds đọc danh sách mục hộp thư theo phạmvi cây và trạng thái.
//
// Phạmvi lọc ở tầng SQL: `holder_org_path <@ org_path` nghĩa là hộp thư neo tại
// nhánh của người gọi, bao gồm mọi nhánh con. Cấp quản lý vì vậy thấy hộp thư
// của các cấp dưới trong nhánh của mình.
func (t *txStore) ListLeadHolds(ctx context.Context, q service.LeadHoldQuery) ([]domain.LeadHold, error) {
	args := []any{q.TreeID}
	query := `SELECT ` + holdColumns + `
	          FROM lead_holds h
	          JOIN leads l ON l.id = h.lead_id
	          WHERE h.tree_id = $1`

	if q.OrgPath != "" {
		args = append(args, q.OrgPath)
		query += fmt.Sprintf(` AND h.holder_org_path <@ $%d::text::ltree`, len(args))
	}
	status := q.Status
	if status == "" {
		status = domain.LeadHoldPending
	}
	args = append(args, status)
	query += fmt.Sprintf(` AND h.status = $%d`, len(args))

	if q.SourceID > 0 {
		args = append(args, q.SourceID)
		query += fmt.Sprintf(` AND h.source_id = $%d`, len(args))
	}
	if q.After != nil {
		// Con trỏ dùng (created_at, lead_id). `uuid` có toán tử so sánh thứ tự
		// trong PostgreSQL, nên keyset phân trang vẫn đúng và ổn định.
		args = append(args, q.After.CreatedAt, q.After.ID)
		query += fmt.Sprintf(` AND (h.created_at, h.lead_id) < ($%d, $%d::uuid)`, len(args)-1, len(args))
	}
	args = append(args, q.Limit)
	query += fmt.Sprintf(` ORDER BY h.created_at DESC, h.id DESC LIMIT $%d`, len(args))

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc hộp thư chờ chia", err)
	}
	defer rows.Close()

	var out []domain.LeadHold
	for rows.Next() {
		h, err := scanLeadHold(rows)
		if err != nil {
			return nil, mapErr("quét hộp thư", err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt hộp thư", err)
	}
	return out, nil
}

// CountLeadHolds đếm số mục hộp thư trong phạmvi, dùng cho phân trang.
func (t *txStore) CountLeadHolds(ctx context.Context, q service.LeadHoldQuery) (int, error) {
	args := []any{q.TreeID}
	query := `SELECT count(*) FROM lead_holds h WHERE h.tree_id = $1`
	if q.OrgPath != "" {
		args = append(args, q.OrgPath)
		query += fmt.Sprintf(` AND h.holder_org_path <@ $%d::text::ltree`, len(args))
	}
	status := q.Status
	if status == "" {
		status = domain.LeadHoldPending
	}
	args = append(args, status)
	query += fmt.Sprintf(` AND h.status = $%d`, len(args))
	if q.SourceID > 0 {
		args = append(args, q.SourceID)
		query += fmt.Sprintf(` AND h.source_id = $%d`, len(args))
	}
	var n int
	if err := t.tx.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		return 0, mapErr("đếm hộp thư", err)
	}
	return n, nil
}

// GetLeadHold đọc một mục hộp thư theo mã lead.
//
// Khoá dòng khi lock = true để tránh hai quản lý chia cùng một data.
func (t *txStore) GetLeadHold(ctx context.Context, leadID string, lock bool) (domain.LeadHold, error) {
	query := `SELECT ` + holdColumns + `
	          FROM lead_holds h
	          JOIN leads l ON l.id = h.lead_id
	          WHERE h.lead_id = $1::uuid`
	if lock {
		query += ` FOR UPDATE OF h`
	}
	h, err := scanLeadHold(t.tx.QueryRow(ctx, query, leadID))
	if err != nil {
		return domain.LeadHold{}, mapErr("đọc mục hộp thư", err)
	}
	return h, nil
}

// AssignLeadHold đánh dấu một mục hộp thư đã chia cho người nhận.
//
// Chỉ mục đang `PENDING` mới được chuyển sang `ASSIGNED`: nếu đã chia rồi thì
// trả ErrConflict, nhờ vậy không có chuyện chia trùng khi hai quản lý bấm
// cùng lúc.
func (t *txStore) AssignLeadHold(ctx context.Context, leadID string, toUserID string, toOrgNodeID int64, toOrgPath string, actorUserID string, at time.Time) error {
	tag, err := t.tx.Exec(ctx,
		`UPDATE lead_holds
		    SET status = 'ASSIGNED',
		        assigned_at = $2,
		        assigned_to_user_id = $3::uuid,
		        assigned_to_org_node_id = $4,
		        assigned_to_org_path = $5::text::ltree,
		        actor_user_id = $6::uuid
		  WHERE lead_id = $1::uuid AND status = 'PENDING'`,
		leadID, at, toUserID, toOrgNodeID, toOrgPath, actorUserID,
	)
	if err != nil {
		return mapErr("đánh dấu đã chia hộp thư", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("mục hộp thư không còn ở trạng thái chờ: %w", domain.ErrConflict)
	}
	return nil
}
