package repository

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// GetSessionSettings đọc cấu hình thời gian lưu trữ đăng nhập.
//
// Bảng `session_settings` chỉ có một dòng (`id = 1`). Nếu dòng đó chưa tồn
// tại (môi trường dựng mới mà migration chưa chạy xong) thì trả về cấu hình
// mặc định thay vì lỗi: hệ thống phải chạy được với hạn hợp lý.
func (t *txStore) GetSessionSettings(ctx context.Context) (domain.SessionSettings, error) {
	var s domain.SessionSettings
	err := t.tx.QueryRow(ctx,
		`SELECT staff_session_days, admin_session_days, updated_at
		   FROM session_settings WHERE id = 1`,
	).Scan(&s.StaffSessionDays, &s.AdminSessionDays, &s.UpdatedAt)
	if err != nil {
		return domain.DefaultSessionSettings(), mapErr("đọc cấu hình phiên", err)
	}
	return s, nil
}

// SaveSessionSettings ghi cấu hình thời gian lưu trữ đăng nhập.
//
// Dùng `INSERT ... ON CONFLICT (id) DO UPDATE` để một câu lệnh loại cả
// trường hợp chưa có dòng lẫn trường hợp cập nhật dòng sẵn có.
func (t *txStore) SaveSessionSettings(ctx context.Context, s domain.SessionSettings, updatedBy string) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO session_settings (id, staff_session_days, admin_session_days, updated_by, updated_at)
		 VALUES (1, $1, $2, NULLIF($3, ''), NOW())
		 ON CONFLICT (id) DO UPDATE
		    SET staff_session_days = EXCLUDED.staff_session_days,
		        admin_session_days  = EXCLUDED.admin_session_days,
		        updated_by         = EXCLUDED.updated_by,
		        updated_at         = NOW()`,
		s.StaffSessionDays, s.AdminSessionDays, updatedBy,
	)
	return mapErr("lưu cấu hình phiên", err)
}

// SetUserPasswordHash ghi mật khẩu của một tài khoản nhân sự.
//
// Hàm này **không** tăng `token_version`. Việc tăng do `BumpTokenVersion`
// thực hiện trong cùng transaction, để việc đổi mật khẩu và thu hồi phiên
// không bị lệch nhau.
func (t *txStore) SetUserPasswordHash(ctx context.Context, id, passwordHash string, now time.Time) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE users
		    SET password_hash = $2, password_set_at = $3, updated_at = NOW()
		  WHERE id = $1::uuid`,
		id, passwordHash, now,
	)
	return mapErr("cập nhật mật khẩu nhân sự", err)
}

// UpdateUserProfile cập nhật thông tin hồ sơ của một tài khoản nhân sự.
//
// Chỉ cập nhật những trường người quản lý được sửa: họ tên, cấp bậc, khối
// chức năng và nút tổ chức. Không đụng vào email, mã nhân viên hay trạng thái
// vòng đời — những thứ đó đi qua quy trình riêng.
func (t *txStore) UpdateUserProfile(ctx context.Context, u domain.User) error {
	var orgPath *string
	if u.OrgPath != "" {
		orgPath = &u.OrgPath
	}
	_, err := t.tx.Exec(ctx,
		`UPDATE users
		    SET full_name = $2, level = $3, level_code = $4,
		        department_function = $5, org_node_id = $6, org_path = $7::text::ltree,
		        updated_at = NOW()
		  WHERE id = $1::uuid`,
		u.ID, u.FullName, u.Level, u.LevelCode,
		u.DepartmentFunction, u.OrgNodeID, orgPath,
	)
	return mapErr("cập nhật hồ sơ nhân sự", err)
}

// InsertPasswordSetupToken lưu token đặt mật khẩu mới.
func (t *txStore) InsertPasswordSetupToken(ctx context.Context, tok domain.PasswordSetupToken) error {
	_, err := t.tx.Exec(ctx,
		`INSERT INTO password_setup_tokens (user_id, token_hash, expires_at, created_at)
		 VALUES ($1::uuid, $2, $3, $4)`,
		tok.UserID, tok.TokenHash, tok.ExpiresAt, tok.CreatedAt,
	)
	return mapErr("lưu token đặt mật khẩu", err)
}

// GetPasswordSetupToken đọc token đặt mật khẩu theo hash.
//
// Khi lock = true, dòng bị khóa đến hết transaction. Khoá là bắt buộc cho
// thao tác dùng token: hai request đặt mật khẩu cùng lúc không được cùng
// được dùng một token.
func (t *txStore) GetPasswordSetupToken(ctx context.Context, hash string, lock bool) (domain.PasswordSetupToken, error) {
	query := `SELECT id::text, user_id::text, token_hash, expires_at, used_at, created_at
	            FROM password_setup_tokens WHERE token_hash = $1`
	if lock {
		query += ` FOR UPDATE`
	}
	var tok domain.PasswordSetupToken
	var usedAt *time.Time
	err := t.tx.QueryRow(ctx, query, hash).Scan(
		&tok.ID, &tok.UserID, &tok.TokenHash, &tok.ExpiresAt, &usedAt, &tok.CreatedAt,
	)
	if err != nil {
		return tok, mapErr("đọc token đặt mật khẩu", err)
	}
	if usedAt != nil {
		tok.UsedAt = *usedAt
	}
	return tok, nil
}

// MarkPasswordSetupTokenUsed đánh dấu token đặt mật khẩu đã dùng.
//
// Điều kiện `used_at IS NULL` nằm trong câu lệnh SQL để tránh tranh chấp khi
// hai request dùng cùng một token.
func (t *txStore) MarkPasswordSetupTokenUsed(ctx context.Context, id string, now time.Time) error {
	tag, err := t.tx.Exec(ctx,
		`UPDATE password_setup_tokens SET used_at = $2
		  WHERE id = $1::uuid AND used_at IS NULL`,
		id, now,
	)
	if err != nil {
		return mapErr("đánh dấu token đặt mật khẩu đã dùng", err)
	}
	if tag.RowsAffected() == 0 {
		return mapErr("đánh dấu token đặt mật khẩu đã dùng", domain.ErrConflict)
	}
	return nil
}

// RevokePasswordSetupTokensByUser thu hồi mọi token đặt mật khẩu còn hiệu lực
// của một hồ sơ.
//
// Dùng khi hồ sơ bị vô hiệu hoá hoặc khi quản lý đặt lại mật khẩu: link cũ
// trong thông báo không được tiếp tục dùng được.
func (t *txStore) RevokePasswordSetupTokensByUser(ctx context.Context, userID string, now time.Time) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE password_setup_tokens SET used_at = $2
		  WHERE user_id = $1::uuid AND used_at IS NULL`,
		userID, now,
	)
	return mapErr("thu hồi token đặt mật khẩu", err)
}
