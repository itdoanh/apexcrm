package repository

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// ListTreeOverviews đọc danh sách cây tổ chức kèm Tổng Giám Đốc và số
// nhân sự.
//
// System Admin nằm ngoài cây tổ chức (`yeucau.md` §2.1), nên đây là cách
// duy nhất để nhìn toàn hệ thống: mỗi cây là một công ty / khối kinh doanh
// độc lập do một Tổng Giám Đốc làm nút gốc.
//
// Tài khoản gốc được lấy theo điều kiện `level = 1` (cấp Tổng Giám Đốc),
// không theo đường dẫn `t1`: một cây chỉ có đúng một nút gốc, và điều kiện
// cấp bậc rõ nghĩa hơn khi dữ liệu được nhập tay.
func (t *txStore) ListTreeOverviews(ctx context.Context) ([]domain.TreeOverview, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT tr.id, tr.code, tr.name, tr.is_bootstrap_mode,
		       (SELECT count(*) FROM users u
		         WHERE u.tree_id = tr.id AND u.status = 'ACTIVE') AS headcount,
		       (SELECT count(*) FROM org_nodes n WHERE n.tree_id = tr.id) AS node_count,
		       COALESCE(root.id::text, ''),
		       COALESCE(root.full_name, ''),
		       COALESCE(root.email, ''),
		       COALESCE(root.employee_code, ''),
		       COALESCE(root.status, ''),
		       COALESCE(root.department_function, ''),
		       COALESCE(root.level, 0),
		       COALESCE(root.level_code, ''),
		       root.activated_at
		FROM org_trees tr
		LEFT JOIN LATERAL (
			SELECT u.id, u.full_name, u.email, u.employee_code, u.status,
			       u.department_function, u.level, u.level_code, u.activated_at
			FROM users u
			WHERE u.tree_id = tr.id AND u.level = 1
			ORDER BY u.created_at
			LIMIT 1
		) root ON TRUE
		ORDER BY tr.name`)
	if err != nil {
		return nil, mapErr("đọc danh sách cây tổ chức", err)
	}
	defer rows.Close()

	var result []domain.TreeOverview
	for rows.Next() {
		var o domain.TreeOverview
		var rootStatus string
		var activatedAt *time.Time
		if err := rows.Scan(
			&o.ID, &o.Code, &o.Name, &o.IsBootstrapMode,
			&o.Headcount, &o.NodeCount,
			&o.RootUser.ID, &o.RootUser.FullName, &o.RootUser.Email,
			&o.RootUser.EmployeeCode, &rootStatus, &o.RootUser.Department,
			&o.RootUser.Level, &o.RootUser.LevelCode, &activatedAt,
		); err != nil {
			return nil, mapErr("đọc danh sách cây tổ chức", err)
		}
		o.RootUser.Status = domain.Status(rootStatus)
		if activatedAt != nil {
			o.RootUser.ActivatedAt = *activatedAt
		}
		result = append(result, o)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách cây tổ chức", err)
	}
	return result, nil
}

// SystemOverviewCounts đếm số liệu toàn hệ thống cho bảng điều khiển
// System Admin.
//
// Số nhân sự và số cây đếm trong bảng `users`/`org_trees`; số tài khoản quản
// trị đếm trong bảng `system_admins`. Hai nhóm tài khoản hoàn toàn tách biệt
// (`yeucau.md` §2.1), nên hai phép đếm nằm chung một câu truy vấn nhưng tách
// bạch về mặt ý nghĩa.
func (t *txStore) SystemOverviewCounts(ctx context.Context) (domain.SystemOverviewCounts, error) {
	var c domain.SystemOverviewCounts
	err := t.tx.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM org_trees),
			(SELECT count(*) FROM users WHERE level = 1 AND status = 'ACTIVE'),
			(SELECT count(*) FROM users WHERE status = 'ACTIVE'),
			(SELECT count(*) FROM users WHERE status = 'INACTIVE'),
			(SELECT count(*) FROM system_admins),
			(SELECT count(*) FROM system_admins WHERE is_active),
			(SELECT count(*) FROM system_admins
			  WHERE totp_enabled = FALSE OR totp_confirmed_at IS NULL)`,
	).Scan(
		&c.TreeCount, &c.CEOActiveCount,
		&c.PersonnelCount, &c.PersonnelInactiveCount,
		&c.AdminCount, &c.AdminActiveCount, &c.AdminPendingTOTP,
	)
	return c, mapErr("đếm số liệu toàn hệ thống", err)
}
