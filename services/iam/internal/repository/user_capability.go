package repository

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// ListUserCapabilities đọc toàn bộ bản ghi cấp quyền gán cho một tài khoản.
//
// Đây là tầng đặc biệt biệt trong chuỗi phân quyền: quyền gán cho một
// người cụ thể thắng mọi quyền được cấp ở tầng nút hoặc tầng toàn cây.
//
// Ràng buộc phạm vi nằm ở tầng SQL: chỉ đọc bản ghi của đúng tài khoản được
// yêu cầu, nên không thể đọc cấp quyền của cây khác.
func (t *txStore) ListUserCapabilities(ctx context.Context, userID string) ([]domain.UserCapability, error) {
	rows, err := t.tx.Query(ctx, `
		SELECT user_id::text, capability, effect, COALESCE(granted_by_user_id::text, '')
		FROM user_capabilities
		WHERE user_id = $1::uuid
		ORDER BY capability`, userID)
	if err != nil {
		return nil, mapErr("đọc cấp quyền theo tài khoản", err)
	}
	defer rows.Close()

	var ketQua []domain.UserCapability
	for rows.Next() {
		var c domain.UserCapability
		if err := rows.Scan(&c.UserID, &c.Capability, &c.Effect, &c.GrantedByUserID); err != nil {
			return nil, mapErr("đọc cấp quyền theo tài khoản", err)
		}
		ketQua = append(ketQua, c)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("đọc cấp quyền theo tài khoản", err)
	}
	return ketQua, nil
}

// SetUserCapability ghi tác động của một quyền cho một tài khoản.
//
// Dùng `INSERT ... ON CONFLICT` để bật/tắt quyền không tạo bản ghi trùng.
// Ràng buộc UNIQUE là `(user_id, capability)`.
//
// `previousEffect` là tác động trước đó để ghi vào nhật ký kiểm toán.
// Trả về tác động mới sau khi ghi.
func (t *txStore) SetUserCapability(ctx context.Context, userID, capability, effect, grantedByUserID, actorUserID, actorAdminID string) (string, error) {
	var previous *string
	if err := t.tx.QueryRow(ctx,
		`SELECT effect FROM user_capabilities
		 WHERE user_id = $1::uuid AND capability = $2`, userID, capability,
	).Scan(&previous); err != nil {
		// Không có bản ghi trước đó là trường hợp bình thường (bật quyền mới).
		previous = nil
	}

	if _, err := t.tx.Exec(ctx, `
		INSERT INTO user_capabilities
			(user_id, capability, effect, granted_by_user_id)
		VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT (user_id, capability) DO UPDATE SET
			effect             = EXCLUDED.effect,
			granted_by_user_id = EXCLUDED.granted_by_user_id,
			updated_at         = NOW()`,
		userID, capability, effect, nullIfEmpty(grantedByUserID)); err != nil {
		return "", mapErr("ghi cấp quyền theo tài khoản", err)
	}

	// Nhật ký thay đổi quyền.
	var prevValue any
	if previous != nil {
		prevValue = *previous
	}
	if _, err := t.tx.Exec(ctx, `
		INSERT INTO user_capability_audit
			(user_id, capability, effect, previous_effect, actor_user_id, actor_admin_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6)`,
		userID, capability, effect, prevValue,
		nullIfEmpty(actorUserID), nullIfEmpty(actorAdminID)); err != nil {
		return "", mapErr("ghi nhật ký cấp quyền", err)
	}

	return effect, nil
}

// ClearUserCapability xoá bản ghi cấp quyền của một quyền cho một tài khoản.
//
// Xoá bản ghi (thay vì ghi DENY) nghĩa là tài khoản trở về trạng thái
// "không tự quyết định": quyền được kế thừa từ nút tổ chức.
func (t *txStore) ClearUserCapability(ctx context.Context, userID, capability string) error {
	tag, err := t.tx.Exec(ctx,
		`DELETE FROM user_capabilities WHERE user_id = $1::uuid AND capability = $2`,
		userID, capability)
	if err != nil {
		return mapErr("xoá cấp quyền theo tài khoản", err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}

	if _, err := t.tx.Exec(ctx, `
		INSERT INTO user_capability_audit
			(user_id, capability, effect, previous_effect, actor_user_id, actor_admin_id)
		VALUES ($1::uuid, $2, 'DENY', NULL, NULL, NULL)`,
		userID, capability); err != nil {
		return mapErr("ghi nhật ký cấp quyền", err)
	}
	return nil
}

// ListUsersByCapabilityScope đọc danh sách tài khoản thuộc một phạm vi cấp
// quyền, dùng cho thao tác gán quyền hàng loạt.
//
// scopePath rỗng nghĩa là toàn cây. Khi có giá trị thì chỉ lấy tài khoản
// nằm trong nhánh đó. Ràng buộc nằm ở tầng SQL (toán tử `<@` của ltree).
//
// Lưu ý hướng của toán tử ltree: `A @> B` nghĩa là A là TỔ TIÊN của B. Muốn
// lấy tài khoản nằm DƯỚI nhánh đã chọn thì phải dùng `org_path <@ nhánh`,
// tức `nhánh @> org_path`. Dùng nhầm chiều sẽ lấy ra các nút tổ chức ở
// trên nhánh đã chọn — tức là các tài khoản ngoài phạm vi cần quản lý.
func (t *txStore) ListUsersByCapabilityScope(ctx context.Context, treeID int64, scopePath string) ([]domain.User, error) {
	query := `SELECT ` + userColumns + ` FROM users
		WHERE tree_id = $1 AND status = 'ACTIVE'`
	args := []any{treeID}
	if scopePath != "" {
		query += ` AND $2::text::ltree @> org_path`
		args = append(args, scopePath)
	}
	query += ` ORDER BY level, employee_code`

	rows, err := t.tx.Query(ctx, query, args...)
	if err != nil {
		return nil, mapErr("đọc danh sách tài khoản theo phạm vi", err)
	}
	defer rows.Close()

	var result []domain.User
	for rows.Next() {
		var u domain.User
		var status string
		var activated, deactivated, reactivated, passwordSetAt *time.Time
		if err := rows.Scan(
			&u.ID, &u.Email, &u.GoogleSub, &u.FullName, &u.EmployeeCode,
			&u.TreeID, &u.OrgNodeID, &u.OrgPath, &u.Level, &u.LevelCode,
			&u.DepartmentFunction, &status, &activated, &deactivated, &reactivated,
			&u.TokenVersion, &u.PasswordHash, &passwordSetAt, &u.GoogleBound,
		); err != nil {
			return nil, mapErr("quét dòng danh sách tài khoản theo phạm vi", err)
		}
		u.Status = domain.Status(status)
		if activated != nil {
			u.ActivatedAt = *activated
		}
		if deactivated != nil {
			u.DeactivatedAt = *deactivated
		}
		if reactivated != nil {
			u.ReactivatedAt = *reactivated
		}
		if passwordSetAt != nil {
			u.PasswordSetAt = *passwordSetAt
		}
		result = append(result, u)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách tài khoản theo phạm vi", err)
	}
	return result, nil
}
