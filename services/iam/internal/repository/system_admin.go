package repository

import (
	"context"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// adminColumns là danh sách cột của bảng `system_admins` dùng khi quét.
const adminColumns = `id::text, email, full_name, password_hash,
	COALESCE(totp_secret_encrypted, ''), totp_enabled, totp_confirmed_at,
	is_active, token_version, last_login_at`

// GetSystemAdmin đọc tài khoản quản trị hệ thống theo id.
//
// Khi lock = true, dòng bị khóa đến hết transaction. Khóa là bắt buộc cho
// thao tác xác nhận 2FA: hai request xác nhận cùng lúc không được cùng
// được đặt lại bí mật TOTP.
func (t *txStore) GetSystemAdmin(ctx context.Context, id string, lock bool) (domain.SystemAdmin, error) {
	query := `SELECT ` + adminColumns + ` FROM system_admins WHERE id = $1::uuid`
	if lock {
		query += ` FOR UPDATE`
	}
	return t.queryAdmin(ctx, query, id)
}

// GetSystemAdminByEmail đọc tài khoản quản trị hệ thống theo email.
//
// Email được chuẩn hoá về chữ thường trước khi lưu, nên tra cứu cũng
// chuẩn hoá theo.
func (t *txStore) GetSystemAdminByEmail(ctx context.Context, email string) (domain.SystemAdmin, error) {
	return t.queryAdmin(ctx,
		`SELECT `+adminColumns+` FROM system_admins WHERE email = $1`, email)
}

// InsertSystemAdmin tạo tài khoản quản trị hệ thống mới.
func (t *txStore) InsertSystemAdmin(ctx context.Context, a domain.SystemAdmin) (string, error) {
	var id string
	var totpSecret []byte
	if a.TOTPSecret != "" {
		totpSecret = []byte(a.TOTPSecret)
	}
	err := t.tx.QueryRow(ctx,
		`INSERT INTO system_admins (email, full_name, password_hash, totp_secret_encrypted,
		                            totp_enabled, totp_confirmed_at, is_active)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id::text`,
		a.Email, a.FullName, a.PasswordHash, totpSecret,
		a.TOTPEnabled, nullableTime(a.TOTPConfirmedAt), a.IsActive,
	).Scan(&id)
	return id, mapErr("thêm tài khoản quản trị", err)
}

// UpdateSystemAdminPassword đổi mật khẩu của tài khoản quản trị.
//
// Hàm này **không** tăng `token_version`. Việc tăng do `BumpAdminTokenVersion`
// thực hiện, để việc đổi mật khẩu và thu hồi phiên không bị lệch nhau.
func (t *txStore) UpdateSystemAdminPassword(ctx context.Context, id, passwordHash string) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE system_admins SET password_hash = $2, updated_at = NOW() WHERE id = $1::uuid`,
		id, passwordHash,
	)
	return mapErr("cập nhật mật khẩu quản trị", err)
}

// SetSystemAdminTOTPSecret lưu bí mật TOTP đã mã hóa và bật 2FA.
//
// Hàm này dùng cho cả hai trường hợp:
//   - Tài khoản mới tạo: sinh bí mật và bật 2FA.
//   - Reset 2FA: sinh bí mật mới, `totp_confirmed_at` bị xoá để bắt buộc
//     người dùng xác nhận mã mới.
func (t *txStore) SetSystemAdminTOTPSecret(ctx context.Context, id string, encrypted []byte) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE system_admins
		 SET totp_secret_encrypted = $2, totp_enabled = TRUE,
		     totp_confirmed_at = NULL, updated_at = NOW()
		 WHERE id = $1::uuid`,
		id, encrypted,
	)
	return mapErr("lưu bí mật TOTP", err)
}

// ConfirmSystemAdminTOTP đánh dấu tài khoản đã xác nhận mã TOTP.
//
// Chỉ đánh dấu khi `totp_enabled` đang bật. Điều kiện nằm trong câu lệnh
// SQL để tránh tranh chấp khi hai request xác nhận cùng lúc.
func (t *txStore) ConfirmSystemAdminTOTP(ctx context.Context, id string, now time.Time) error {
	tag, err := t.tx.Exec(ctx,
		`UPDATE system_admins SET totp_confirmed_at = $2, updated_at = NOW()
		 WHERE id = $1::uuid AND totp_enabled`,
		id, now,
	)
	if err != nil {
		return mapErr("xác nhận TOTP", err)
	}
	if tag.RowsAffected() == 0 {
		return mapErr("xác nhận TOTP", domain.ErrConflict)
	}
	return nil
}

// SetSystemAdminActive bật hoặc tắt tài khoản quản trị.
func (t *txStore) SetSystemAdminActive(ctx context.Context, id string, active bool) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE system_admins SET is_active = $2, updated_at = NOW() WHERE id = $1::uuid`,
		id, active,
	)
	return mapErr("cập nhật trạng thái tài khoản quản trị", err)
}

// BumpAdminTokenVersion tăng số thứ tự phiên của tài khoản quản trị thêm 1.
//
// Dùng `UPDATE ... SET token_version = token_version + 1` nên không phụ thuộc
// vào giá trị đã đọc, tránh ghi đè nhầm khi hai luồng cập nhật cùng lúc.
func (t *txStore) BumpAdminTokenVersion(ctx context.Context, id string) (int64, error) {
	var version int64
	err := t.tx.QueryRow(ctx,
		`UPDATE system_admins SET token_version = token_version + 1, updated_at = NOW()
		 WHERE id = $1::uuid
		 RETURNING token_version`, id,
	).Scan(&version)
	return version, mapErr("tăng số thứ tự phiên quản trị", err)
}

// RecordAdminLogin ghi một dòng vào nhật ký đăng nhập System Admin.
//
// `adminID` rỗng nghĩa là không xác định được tài khoản (ví dụ sai mật
// khẩu): nhật ký vẫn ghi lại email và kết quả để phát hiện dò mật khẩu.
func (t *txStore) RecordAdminLogin(ctx context.Context, adminID, email string, outcome domain.AdminLoginOutcome, ip, userAgent, deviceID string) error {
	var admin *string
	if adminID != "" {
		admin = &adminID
	}
	_, err := t.tx.Exec(ctx,
		`INSERT INTO system_admin_login_logs (admin_id, email, outcome, ip_address, user_agent, device_id)
		 VALUES ($1::uuid, $2, $3, $4, $5, $6)`,
		admin, email, string(outcome), ip, userAgent, deviceID,
	)
	return mapErr("ghi nhật ký đăng nhập quản trị", err)
}

// UpdateSystemAdminLastLogin ghi thời điểm và IP đăng nhập thành công.
func (t *txStore) UpdateSystemAdminLastLogin(ctx context.Context, id, ip string, now time.Time) error {
	_, err := t.tx.Exec(ctx,
		`UPDATE system_admins SET last_login_at = $2, last_login_ip = $3, updated_at = NOW()
		 WHERE id = $1::uuid`,
		id, now, ip,
	)
	return mapErr("cập nhật lần đăng nhập gần nhất", err)
}

// ListSystemAdmins đọc danh sách tài khoản quản trị hệ thống.
func (t *txStore) ListSystemAdmins(ctx context.Context) ([]domain.SystemAdmin, error) {
	rows, err := t.tx.Query(ctx,
		`SELECT `+adminColumns+` FROM system_admins ORDER BY email`,
	)
	if err != nil {
		return nil, mapErr("đọc danh sách tài khoản quản trị", err)
	}
	defer rows.Close()

	var result []domain.SystemAdmin
	for rows.Next() {
		a, err := scanAdmin(rows)
		if err != nil {
			return nil, mapErr("đọc danh sách tài khoản quản trị", err)
		}
		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr("duyệt danh sách tài khoản quản trị", err)
	}
	return result, nil
}

// queryAdmin chạy một câu truy vấn trả về đúng một tài khoản quản trị.
func (t *txStore) queryAdmin(ctx context.Context, query, arg string) (domain.SystemAdmin, error) {
	row := t.tx.QueryRow(ctx, query, arg)
	a, err := scanAdmin(row)
	if err != nil {
		return a, mapErr("đọc tài khoản quản trị", err)
	}
	return a, nil
}

// scanner là interface chung cho `pgx.Row` và `pgx.Rows`.
type scanner interface {
	Scan(dest ...any) error
}

// scanAdmin quét một dòng tài khoản quản trị vào struct domain.
//
// Bí mật TOTP được giải mã ở tầng service, không phải ở đây: repository
// chỉ lo cơ sở dữ liệu.
func scanAdmin(s scanner) (domain.SystemAdmin, error) {
	var a domain.SystemAdmin
	var totpSecret []byte
	var confirmedAt *time.Time
	var lastLogin *time.Time
	err := s.Scan(
		&a.ID, &a.Email, &a.FullName, &a.PasswordHash,
		&totpSecret, &a.TOTPEnabled, &confirmedAt,
		&a.IsActive, &a.TokenVersion, &lastLogin,
	)
	if err != nil {
		return a, err
	}
	a.TOTPSecret = string(totpSecret)
	if confirmedAt != nil {
		a.TOTPConfirmedAt = *confirmedAt
	}
	if lastLogin != nil {
		a.LastLoginAt = *lastLogin
	}
	return a, nil
}

// nullableTime trả về con trỏ thời gian hoặc nil nếu thời gian là giá trị
// zero.
//
// Dùng để ghi NULL cho cột timestamp khi chưa có giá trị.
func nullableTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
