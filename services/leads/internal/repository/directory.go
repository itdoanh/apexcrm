package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/service"
)

// customerListColumns là các cột đọc khách hàng cho danh sách.
//
// Khác với `customerColumns`, bản này không đọc `phone_encrypted` và `phone_hash`:
// danh sách chỉ cần SĐT đã che, không cần dữ liệu mã hoá. Không đọc cột không
// cần thiết giúp bộ nhớ của PostgreSQL nhẹ hơn khi danh sách dài.
const customerListColumns = `id::text, tree_id, COALESCE(origin_lead_id::text, ''), customer_code,
	full_name, phone_masked,
	COALESCE(mxv_account_code, ''), COALESCE(cqg_account_code, ''),
	COALESCE(primary_sales_user_id::text, ''), COALESCE(marketing_owner_id::text, ''),
	total_course_revenue::text, total_margin_deposited::text, total_lots_traded::text,
	customer_tier, converted_at, created_at, updated_at`

// scanCustomerList đọc một dòng theo customerListColumns.
//
// `row` là interface vì cùng một hàm đọc được cả `pgx.Row` (một dòng) và
// `pgx.Rows` (quét nhiều dòng).
func scanCustomerList(row interface{ Scan(dest ...any) error }) (domain.Customer, error) {
	var c domain.Customer
	err := row.Scan(&c.ID, &c.TreeID, &c.OriginLeadID, &c.CustomerCode, &c.FullName,
		&c.PhoneMasked,
		&c.MXVAccountCode, &c.CQGAccountCode,
		&c.PrimarySalesUserID, &c.MarketingOwnerID,
		&c.TotalCourseRevenue, &c.TotalMarginDeposited, &c.TotalLotsTraded,
		&c.CustomerTier, &c.ConvertedAt, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return domain.Customer{}, err
	}
	return c, nil
}

// ListCustomers đọc danh sách khách hàng trong cây, phân trang bằng keyset.
//
// Phạm vi đọc áp dụng BOLA guard giống lead:
//   - Nhân viên cấp 6 chỉ thấy khách hàng mình phục vụ hoặc mình giới thiệu.
//   - Cấp quản lý thấy khách hàng có `owner_org_path` nằm trong nhánh của mình.
//
// Ràng buộc nằm ở tầng SQL (toán tử `<@` của ltree), không phải kiểm tra ở tầng
// ứng dụng rồi mới lọc.
func (t *txStore) ListCustomers(ctx context.Context, q service.CustomerQuery) ([]domain.Customer, error) {
	args := []any{q.TreeID}
	query := `SELECT ` + customerListColumns + ` FROM customers WHERE tree_id = $1`

	if q.StaffOnly {
		// Nhân viên: khách hàng mình phục vụ hoặc khách hàng do mình giới thiệu.
		args = append(args, q.UserID)
		query += fmt.Sprintf(
			` AND (primary_sales_user_id = $%d::uuid OR marketing_owner_id = $%d::uuid)`,
			len(args), len(args))
	} else {
		// Cấp quản lý: khách hàng của nhánh mình.
		args = append(args, q.OrgPath)
		query += fmt.Sprintf(
			` AND owner_org_path IS NOT NULL AND owner_org_path <@ $%d::text::ltree`, len(args))
	}
	if q.After != nil {
		args = append(args, q.After.CreatedAt, q.After.ID)
		query += fmt.Sprintf(` AND (converted_at, id) < ($%d, $%d::uuid)`, len(args)-1, len(args))
	}
	args = append(args, q.Limit)
	query += fmt.Sprintf(` ORDER BY converted_at DESC, id DESC LIMIT $%d`, len(args))

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách khách hàng", err)
	}
	defer rows.Close()

	var out []domain.Customer
	for rows.Next() {
		c, err := scanCustomerList(rows)
		if err != nil {
			return nil, mapErr("quét khách hàng", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách khách hàng", err)
	}
	return out, nil
}

// ListActivities đọc lịch sử thao tác của một lead, mới nhất trước.
//
// Bảng `lead_activities` là append-only, nên lịch sử không bao giờ bị sửa hay
// xoá. `detail` là JSONB và không bao giờ chứa SĐT thô.
func (t *txStore) ListActivities(ctx context.Context, leadID string, limit int) ([]domain.Activity, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := t.tx.Query(ctx,
		`SELECT lead_id::text, COALESCE(actor_user_id::text, ''), action, detail, created_at
		 FROM lead_activities
		 WHERE lead_id = $1::uuid
		 ORDER BY created_at DESC, id DESC
		 LIMIT $2`, leadID, limit)
	if err != nil {
		return nil, mapErr("đọc lịch sử lead", err)
	}
	defer rows.Close()

	var out []domain.Activity
	for rows.Next() {
		var a domain.Activity
		var detail []byte
		if err := rows.Scan(&a.LeadID, &a.ActorUserID, &a.Action, &detail, &a.CreatedAt); err != nil {
			return nil, mapErr("quét lịch sử lead", err)
		}
		if err := json.Unmarshal(detail, &a.Detail); err != nil {
			return nil, mapErr("giải mã chi tiết lịch sử lead", err)
		}
		if a.Detail == nil {
			a.Detail = map[string]any{}
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt lịch sử lead", err)
	}
	return out, nil
}
