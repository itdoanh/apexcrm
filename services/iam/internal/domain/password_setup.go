package domain

import "time"

// PasswordSetupToken là token một lần dùng cho trang "đặt mật khẩu".
//
// Token được sinh khi hồ sơ nhân sự được phê duyệt kích hoạt, rồi gửi tới
// người dùng qua thông báo. Người dùng bấm vào link, đặt mật khẩu, và từ đó
// đăng nhập được bằng Google hoặc bằng email + mật khẩu.
//
// Bản gốc nằm trong PostgreSQL, bản client chỉ giữ secret để dùng một lần.
// Server lưu hash SHA-256 của secret nên bị lộ database cũng không dùng lại
// được token.
type PasswordSetupToken struct {
	// ID là định danh dòng duy nhất.
	ID string
	// UserID là hồ sơ cần đặt mật khẩu.
	UserID string
	// TokenHash là hash SHA-256 của secret.
	TokenHash string
	// ExpiresAt là mốc hết hạn.
	ExpiresAt time.Time
	// UsedAt là thời điểm token đã được dùng.
	UsedAt time.Time
	// CreatedAt là thời điểm cấp.
	CreatedAt time.Time
}

// ConHieuLuc cho biết token còn dùng được không.
func (t PasswordSetupToken) ConHieuLuc(now time.Time) bool {
	return t.UsedAt.IsZero() && now.Before(t.ExpiresAt)
}

// AdminRefreshToken là refresh token của tài khoản System Admin.
//
// Cùng cơ chế xoay vòng và phát hiện dùng lại với tài khoản nghiệp vụ
// (xem `refresh_tokens`, migration 0009), nhưng nằm ở bảng riêng vì System
// Admin nằm ngoài cây tổ chức kinh doanh (`yeucau.md` §2.1).
type AdminRefreshToken struct {
	// ID là định danh dòng duy nhất.
	ID string
	// AdminID là tài khoản quản trị sở hữu phiên.
	AdminID string
	// FamilyID nhóm các dòng đời của nhau qua các lần làm mới.
	FamilyID string
	// DeviceID định danh thiết bị đang đăng nhập.
	DeviceID string
	// TokenHash là hash SHA-256 của secret.
	TokenHash string
	// TokenVersion là số thứ tự phiên lúc cấp.
	TokenVersion int64
	// ExpiresAt là thời điểm hết hạn.
	ExpiresAt time.Time
	// UsedAt là thời điểm token đã dùng để xoay vòng.
	UsedAt time.Time
	// RevokedAt là thời điểm token bị thu hồi.
	RevokedAt time.Time
	// UserAgent và IP giúp nhận biết thiết bị nào đang mở phiên.
	UserAgent string
	IPAddress string
	// CreatedAt là thời điểm cấp.
	CreatedAt time.Time
}

// ConHieuLuc cho biết token còn dùng được không.
func (t AdminRefreshToken) ConHieuLuc(now time.Time) bool {
	return t.RevokedAt.IsZero() && t.UsedAt.IsZero() && now.Before(t.ExpiresAt)
}
