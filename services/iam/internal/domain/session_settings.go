package domain

import (
	"errors"
	"fmt"
	"time"
)

// Giới hạn số ngày lưu trữ đăng nhập.
//
// Yêu cầu người dùng: "Admin có phần cài cho tất cả các tài khoản nhân
// viên (bao gồm giám đốc và ở phần riêng là admin) lưu trạng thái đăng nhập
// trong bao nhiêu ngày (Tối đa 360 ngày)."
const (
	// MinSessionDays là số ngày nhỏ nhất được phép cấu hình.
	//
	// Một ngày là mức sàn hợp lý: nhỏ hơn thì refresh token sống ngắn hơn
	// access token, khiến người dùng phải đăng nhập lại liên tục.
	MinSessionDays = 1
	// MaxSessionDays là số ngày lớn nhất được phép cấu hình (360 ngày).
	MaxSessionDays = 360
	// DefaultStaffSessionDays là giá trị mặc định cho tài khoản nhân sự.
	DefaultStaffSessionDays = 30
	// DefaultAdminSessionDays là giá trị mặc định cho tài khoản quản trị.
	//
	// Mặc định ngắn hơn tài khoản nhân sự vì quyền của System Admin rộng
	// hơn nhiều (toàn quyen tren phan quang trinh).
	DefaultAdminSessionDays = 7
)

// ErrSessionDaysOutOfRange báo số ngày lưu trữ đăng nhập nằm ngoài khoảng
// cho phép.
var ErrSessionDaysOutOfRange = errors.New("số ngày lưu trữ đăng nhập không hợp lệ")

// SessionSettings là cấu hình thời gian lưu trữ đăng nhập của toàn hệ thống.
//
// Cấu hình này quyết định hạn của refresh token được cấp mới. Hạn của
// access token không đổi (luôn 15 phút với tài khoản nghiệp vụ, 10 phút với
// System Admin): đó là ranh giới bảo mật, không phải thứ người dùng cấu hình.
//
// Đổi cấu hình KHÔNG thu hồi các phiên đang chạy. Muốn thu hồi thì dùng cơ
// chế `token_version` (đăng xuất, khoá tài khoản, đổi mật khẩu).
type SessionSettings struct {
	// StaffSessionDays là số ngày lưu trữ đăng nhập cho tài khoản nhân sự,
	// gồm cả giám đốc và các cấp quản lý.
	StaffSessionDays int
	// AdminSessionDays là số ngây lưu trữ đăng nhập cho tài khoản System
	// Admin.
	AdminSessionDays int
	// UpdatedAt là thời điểm cấu hình được sửa lần cuối.
	UpdatedAt time.Time
}

// DefaultSessionSettings trả về cấu hình mặc định.
//
// Dùng khi bảng cấu hình chưa có dòng (ví dụ môi trường dựng mới mà
// migration chưa chạy xong) để hệ thống vẫn chạy được với hạn hợp lý.
func DefaultSessionSettings() SessionSettings {
	return SessionSettings{
		StaffSessionDays: DefaultStaffSessionDays,
		AdminSessionDays: DefaultAdminSessionDays,
	}
}

// Validate kiểm tra cấu hình có nằm trong khoảng cho phép không.
//
// Hàm này chuẩn hoá luôn: giá trị nằm ngoài khoảng thì trả lỗi, giá trị
// bằng 0 thì lấy mặc định.
func (s *SessionSettings) Validate() error {
	if s.StaffSessionDays == 0 {
		s.StaffSessionDays = DefaultStaffSessionDays
	}
	if s.AdminSessionDays == 0 {
		s.AdminSessionDays = DefaultAdminSessionDays
	}
	if s.StaffSessionDays < MinSessionDays || s.StaffSessionDays > MaxSessionDays {
		return fmt.Errorf("%w: số ngày tài khoản nhân sự phải trong khoảng %d..%d, nhận %d",
			ErrSessionDaysOutOfRange, MinSessionDays, MaxSessionDays, s.StaffSessionDays)
	}
	if s.AdminSessionDays < MinSessionDays || s.AdminSessionDays > MaxSessionDays {
		return fmt.Errorf("%w: số ngày tài khoản quản trị phải trong khoảng %d..%d, nhận %d",
			ErrSessionDaysOutOfRange, MinSessionDays, MaxSessionDays, s.AdminSessionDays)
	}
	return nil
}

// StaffTTL trả thời gian sống của refresh token tài khoản nhân sự.
func (s SessionSettings) StaffTTL() time.Duration {
	return time.Duration(s.StaffSessionDays) * 24 * time.Hour
}

// AdminTTL trả thời gian sống của refresh token tài khoản System Admin.
func (s SessionSettings) AdminTTL() time.Duration {
	return time.Duration(s.AdminSessionDays) * 24 * time.Hour
}
