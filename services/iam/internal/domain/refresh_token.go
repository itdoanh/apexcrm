package domain

import "time"

// RefreshToken la mot refresh token dang cap cho mot thiet bi.
//
// Ban goc nam trong PostgreSQL, ban do client chi giu secret de dung mot lan.
type RefreshToken struct {
	// ID la dinh danh dong duy nhat.
	ID string
	// UserID la nguoi dung so huu phien.
	UserID string
	// FamilyID nhom cac dong doi cua nhau qua cac lan lam moi.
	//
	// Khi phat hien dung lai, ca family bi thu hoi.
	FamilyID string
	// DeviceID dinh danh thiet bi dang dang nhap.
	DeviceID string
	// TokenHash la hash SHA-256 cua secret.
	TokenHash string
	// TokenVersion la so thu tu phien luc cap refresh token.
	TokenVersion int64
	// ExpiresAt la thoi diem het han.
	ExpiresAt time.Time
	// UsedAt la thoi diem token da duoc dung de xoay vong.
	UsedAt time.Time
	// RevokedAt la thoi diem token bi thu hoi.
	RevokedAt time.Time
	// UserAgent va IP giup nhan biet thiet bi nao dang mo phien.
	UserAgent string
	IPAddress string
	// CreatedAt la thoi diem cap.
	CreatedAt time.Time
}

// DangHoatDong cho biet token con dung duoc khong.
func (t RefreshToken) DangHoatDong(now time.Time) bool {
	return t.RevokedAt.IsZero() && t.UsedAt.IsZero() && now.Before(t.ExpiresAt)
}
