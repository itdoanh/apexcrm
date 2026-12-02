package repository

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// ListNodes đọc toàn bộ nút tổ chức của một cây, kèm số nhân sự và quản lý.
//
// Sắp theo `org_path` để cây luôn hiện theo thứ tự từ gốc xuống.
//
// `scopePath` rỗng nghĩa là đọc toàn bộ cây. Khi có giá trị thì chỉ đọc các
// nút nằm trong nhánh đó (dùng cho BOLA: người gọi chỉ thấy nhánh của mình).
func (t *txStore) ListNodes(ctx context.Context, treeID int64, scopePath string) ([]domain.NodeWithHeadcount, error) {
	query := `
		SELECT n.id, n.tree_id, n.org_path::text, n.node_name, n.department_function,
		       (SELECT count(*) FROM users u
		         WHERE u.tree_id = n.tree_id
		           AND u.status = 'ACTIVE'
		           AND u.org_path IS NOT NULL
		           AND u.org_path <@ n.org_path) AS headcount,
		       COALESCE(m.id::text, ''), COALESCE(m.full_name, ''), COALESCE(m.employee_code, '')
		FROM org_nodes n
		LEFT JOIN users m ON m.id = n.manager_user_id
		WHERE n.tree_id = $1`
	args := []any{treeID}
	if scopePath != "" {
		query += ` AND n.org_path <@ $2::text::ltree`
		args = append(args, scopePath)
	}
	query += ` ORDER BY n.org_path`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc cây tổ chức", err)
	}
	defer rows.Close()

	var ketQua []domain.NodeWithHeadcount
	for rows.Next() {
		var n domain.NodeWithHeadcount
		if err := rows.Scan(
			&n.ID, &n.TreeID, &n.OrgPath, &n.NodeName, &n.DepartmentFunction,
			&n.Headcount, &n.ManagerUserID, &n.ManagerFullName, &n.ManagerEmployeeCode,
		); err != nil {
			return nil, mapErr("đọc cây tổ chức", err)
		}
		ketQua = append(ketQua, n)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("đọc cây tổ chức", err)
	}
	return ketQua, nil
}

// ListUsers đọc danh sách nhân sự của một cây.
//
// `scopePath` rỗng nghĩa là đọc toàn bộ cây. Khi có giá trị thì chỉ đọc nhân
// sự nằm trong nhánh đó (BOLA guard ở tầng SQL).
//
// `status` rỗng nghĩa là đọc mọi trạng thái.
func (t *txStore) ListUsers(ctx context.Context, treeID int64, scopePath, status string) ([]domain.User, error) {
	query := `
		SELECT id::text, email, COALESCE(google_sub, ''), full_name, COALESCE(employee_code, ''),
		       tree_id, org_node_id, COALESCE(org_path::text, ''), level, COALESCE(level_code, ''),
		       COALESCE(department_function, ''), status,
		       activated_at, deactivated_at, reactivated_at,
		       token_version,
		       COALESCE(password_hash, ''),
		       password_set_at,
		       google_sub IS NOT NULL
		FROM users
		WHERE tree_id = $1`
	args := []any{treeID}
	if scopePath != "" {
		query += ` AND org_path IS NOT NULL AND org_path <@ $2::text::ltree`
		args = append(args, scopePath)
	}
	if status != "" {
		query += ` AND status = $` + itoa(len(args)+1)
		args = append(args, status)
	}
	query += ` ORDER BY level, employee_code`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách nhân sự", err)
	}
	defer rows.Close()

	var ketQua []domain.User
	for rows.Next() {
		var u domain.User
		var activatedAt, deactivatedAt, reactivatedAt, passwordSetAt *time.Time
		if err := rows.Scan(
			&u.ID, &u.Email, &u.GoogleSub, &u.FullName, &u.EmployeeCode,
			&u.TreeID, &u.OrgNodeID, &u.OrgPath, &u.Level, &u.LevelCode,
			&u.DepartmentFunction, &u.Status,
			&activatedAt, &deactivatedAt, &reactivatedAt,
			&u.TokenVersion, &u.PasswordHash, &passwordSetAt, &u.GoogleBound,
		); err != nil {
			return nil, mapErr("đọc danh sách nhân sự", err)
		}
		// Các mốc thời gian có thể NULL (hồ sơ chưa kích hoạt, chưa từng
		// đặt mật khẩu). Chỉ gán khi có giá trị, để DTO bỏ qua trường rỗng.
		if activatedAt != nil {
			u.ActivatedAt = *activatedAt
		}
		if deactivatedAt != nil {
			u.DeactivatedAt = *deactivatedAt
		}
		if reactivatedAt != nil {
			u.ReactivatedAt = *reactivatedAt
		}
		if passwordSetAt != nil {
			u.PasswordSetAt = *passwordSetAt
		}
		ketQua = append(ketQua, u)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("đọc danh sách nhân sự", err)
	}
	return ketQua, nil
}

// itoa đổi số nguyên sang chuỗi, tránh phải import strconv chỉ để dựng số thứ tự
// tham số trong câu truy vấn.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
