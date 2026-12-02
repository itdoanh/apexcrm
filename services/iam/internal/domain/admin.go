package domain

import (
	"errors"
	"strings"
	"time"
)

// SystemAdmin là tài khoản quản trị hệ thống.
//
// Tài khoản này nằm hoàn toàn ngoài cây tổ chức kinh doanh
// (`yeucau.md` §2.1, `docs/02` §1.1): không có `tree_id`, không có
// `org_path`, không ôm lead, không nhận hoa hồng.
//
// Vì nằm ngoài cây, `Actor` của người dùng nghiệp vụ không dùng để mô tả
// System Admin. Actor của System Admin là riêng, xem `AdminActor`.
type SystemAdmin struct {
	ID       string
	Email    string
	FullName string
	// PasswordHash là chuỗi PHC argon2id.
	//
	// Không bao giờ trả chuỗi này ra ngoài tầng service.
	PasswordHash string
	// TOTPSecret là bí mật TOTP đã giải mã, chỉ tồn tại trong thời gian
	// kiểm tra mã.
	//
	// Trong database, bí mật này được mã hóa AES-256-GCM.
	TOTPSecret string
	// TOTPEnabled cho biết tài khoản đã bật 2FA.
	TOTPEnabled bool
	// TOTPConfirmedAt là thời điểm xác nhận mã TOTP đầu tiên.
	//
	// Giá trị zero nghĩa là chưa xác nhận: tài khoản mới tạo phải quét
	// mã QR và nhập mã một lần trước khi dùng được.
	TOTPConfirmedAt time.Time
	// IsActive cho biết tài khoản còn được phép đăng nhập.
	IsActive bool
	// TokenVersion là số thứ tự phiên.
	//
	// Tăng giá trị này khiến mọi access token đã cấp mất hiệu lực.
	TokenVersion int64
	// LastLoginAt là thời điểm đăng nhập thành công gần nhất.
	LastLoginAt time.Time
}

// AdminActor là người thực hiện thao tác trong phạm vi System Admin.
//
// Khác với `Actor` của tài khoản nghiệp vụ, AdminActor không có cây và
// nhánh tổ chức. Quyền của System Admin là quyền hệ thống, không phụ thuộc
// vị trí trong cây.
type AdminActor struct {
	// AdminID là mã tài khoản quản trị.
	AdminID string
	// Email là email đăng nhập, dùng cho nhật ký kiểm toán.
	Email string
}

// Authorize kiểm tra actor có dùng được không.
func (a AdminActor) Authorize() error {
	if strings.TrimSpace(a.AdminID) == "" {
		return ErrForbidden
	}
	return nil
}

// Kết quả đăng nhập của System Admin.
//
// Đăng nhập System Admin gồm hai bước: mật khẩu rồi mã TOTP. Khi tài
// khoản chưa bật 2FA hoặc chưa xác nhận mã, bước hai được bỏ qua nhưng bước
// đó vẫn phải được làm trước khi dùng được tài khoản.
const (
	// AdminLoginStagePassword là kết quả bước một: mật khẩu đúng, còn
	// phải nhập mã TOTP.
	AdminLoginStagePassword = "PASSWORD_OK"
	// AdminLoginStageComplete là kết quả cuối: đã xác thực trọn vẹn.
	AdminLoginStageComplete = "COMPLETE"
)

// AdminLoginResult là kết quả một lần đăng nhập System Admin.
type AdminLoginResult struct {
	// Stage cho biết đã qua bước nào.
	Stage string
	// Admin là hồ sơ tài khoản khi đăng nhập thành công trọn vẹn.
	Admin SystemAdmin
	// TOTPSecret là bí mật TOTP dạng rõ, trả về khi tài khoản chưa bật
	// 2FA để người dùng thiết lập.
	//
	// Chỉ trả về trong chính lần đăng nhập mà tài khoản chưa bật 2FA.
	TOTPSecret string
	// ProvisioningURI là URI `otpauth://` để đưa vào mã QR.
	//
	// Chỉ trả về trong chính lần đăng nhập mà tài khoản chưa bật 2FA.
	ProvisioningURI string
}

// NeedsTOTPSetup cho biết tài khoản còn phải thiết lập 2FA.
//
// Tài khoản chưa bật 2FA, hoặc đã bật nhưng chưa xác nhận mã lần đầu, thì
// còn phải thiết lập. Theo `yeucau.md` §2.1, 2FA là bắt buộc cho System
// Admin.
func (a SystemAdmin) NeedsTOTPSetup() bool {
	return !a.TOTPEnabled || a.TOTPConfirmedAt.IsZero()
}

// AdminLoginOutcome là kết quả ghi trong nhật ký đăng nhập System Admin.
type AdminLoginOutcome string

const (
	AdminLoginOutcomeSuccess         AdminLoginOutcome = "SUCCESS"
	AdminLoginOutcomeInvalidPassword AdminLoginOutcome = "INVALID_PASSWORD"
	AdminLoginOutcomeInvalidTOTP     AdminLoginOutcome = "INVALID_TOTP"
	AdminLoginOutcomeTOTPRequired    AdminLoginOutcome = "TOTP_REQUIRED"
	AdminLoginOutcomeAccountDisabled AdminLoginOutcome = "ACCOUNT_DISABLED"
)

// ErrAdminTOTPRequired báo tài khoản đã đúng mật khẩu nhưng còn thiếu mã
// TOTP.
var ErrAdminTOTPRequired = errors.New("yêu cầu mã xác thực hai yếu tố")

// ErrAdminTOTPNotConfigured báo tài khoản chưa thiết lập 2FA.
var ErrAdminTOTPNotConfigured = errors.New("tài khoản chưa thiết lập xác thực hai yếu tố")
