package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/password"
	"github.com/apexfintech/crm/services/iam/internal/platform/secretbox"
	"github.com/apexfintech/crm/services/iam/internal/platform/totp"
)

// Issuer là tên hiển thị trong ứng dụng Authenticator của người dùng.
//
// Dùng chung cho cả hai cổng để người dùng không bị rối khi quét mã QR:
// ứng dụng Authenticator hiển thị nhóm theo issuer.
const totpIssuerName = "Apex Fintech"

const (
	// adminLoginMaxAttempts là số lần thử đăng nhập sai tối đa cho một tài
	// khoản trước khi tạm khoá.
	//
	// Khoá tài khoản là biện pháp chống dò mật khẩu. Nếu không có giới hạn,
	// kẻ tấn công có thể thử vô hạn lần mật khẩu của tài khoản quản trị.
	adminLoginMaxAttempts = 5
	// adminLoginLockDuration là thời gian tạm khoá sau khi vượt quá số lần
	// thử sai.
	adminLoginLockDuration = 15 * time.Minute
)

// AdminAuthenticator chứa khóa mã hóa bí mật TOTP của tài khoản quản trị.
//
// Gồm hai thành phần:
//   - Mã hóa/giải mã bí mật TOTP bằng AES-256-GCM.
//   - Đồng hồ dùng cho TOTP và nhật ký đăng nhập.
type AdminAuthenticator struct {
	// box mã hóa bí mật TOTP khi lưu trong database.
	box *secretbox.Box
	// clock cung cấp thời gian cho TOTP và nhật ký đăng nhập.
	clock Clock
}

// NewAdminAuthenticator tạo bộ xác thực quản trị.
//
// box phải khác nil: không có khóa mã hóa thì bí mật TOTP không thể lưu an
// toàn.
func NewAdminAuthenticator(box *secretbox.Box, clock Clock) (*AdminAuthenticator, error) {
	if box == nil {
		return nil, errors.New("thiếu khóa mã hóa bí mật TOTP")
	}
	if clock == nil {
		return nil, errors.New("thiếu đồng hồ")
	}
	return &AdminAuthenticator{box: box, clock: clock}, nil
}

// AdminLoginInput là dữ liệu đăng nhập của tài khoản quản trị.
type AdminLoginInput struct {
	Email    string
	Password string
	// TOTPCode là mã 6 chữ số. Rỗng ở bước một, điền ở bước hai.
	TOTPCode string
	// DeviceID định danh thiết bị, dùng để gắn refresh token.
	DeviceID string
	// UserAgent và IP phục vụ nhật ký đăng nhập.
	UserAgent string
	IP        string
}

// AdminLogin xác thực tài khoản quản trị hệ thống.
//
// Đăng nhập gồm hai bước:
//  1. Kiểm tra mật khẩu. Nếu đúng, trả kết quả `AdminLoginStagePassword` và
//     yêu cầu mã TOTP.
//  2. Kiểm tra mã TOTP. Nếu đúng, trả kết quả `AdminLoginStageComplete`.
//
// Tài khoản chưa bật 2FA thì bước hai bị bỏ qua, nhưng lần đăng nhập đó
// phải trả về bí mật TOTP và URI để người dùng thiết lập. Không có 2FA thì
// tài khoản chưa dùng được cho các thao tác quản trị.
//
// Mọi lần thử — thành công hay thất bại — đều được ghi vào nhật ký đăng
// nhập, kể cả khi không tìm thấy tài khoản, để phát hiện dò mật khẩu.
func (s *Service) AdminLogin(ctx context.Context, in AdminLoginInput) (domain.AdminLoginResult, error) {
	if s.adminAuth == nil {
		return domain.AdminLoginResult{}, fmt.Errorf("luồng xác thực quản trị chưa được bật: %w", domain.ErrForbidden)
	}
	email := normalizeEmail(in.Email)
	if email == "" || in.Password == "" {
		return domain.AdminLoginResult{}, fmt.Errorf("đăng nhập quản trị: %w", domain.ErrInvalidInput)
	}

	var result domain.AdminLoginResult
	var admin domain.SystemAdmin
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		found, err := tx.GetSystemAdminByEmail(ctx, email)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				// Ghi nhật ký rồi trả lỗi chung, không phân biệt "sai email"
				// với "sai mật khẩu": nếu phân biệt, kẻ tấn công dò được
				// email quản trị nào tồn tại.
				s.ghiNhatKyDangNhapThatBai(ctx, "", email, domain.AdminLoginOutcomeInvalidPassword, in)
				return fmt.Errorf("thông tin đăng nhập không đúng: %w", domain.ErrForbidden)
			}
			return err
		}
		admin = found

		if !found.IsActive {
			s.ghiNhatKyDangNhapThatBai(ctx, found.ID, email, domain.AdminLoginOutcomeAccountDisabled, in)
			return fmt.Errorf("tài khoản đã bị khóa: %w", domain.ErrForbidden)
		}

		ok, err := password.Verify(in.Password, found.PasswordHash)
		if err != nil {
			// Chuỗi hash hỏng: coi như đăng nhập sai, nhưng vẫn ghi nhật ký
			// để vận hành biết có dữ liệu lỗi.
			s.ghiNhatKyDangNhapThatBai(ctx, found.ID, email, domain.AdminLoginOutcomeInvalidPassword, in)
			return fmt.Errorf("thông tin đăng nhập không đúng: %w", domain.ErrForbidden)
		}
		if !ok {
			s.ghiNhatKyDangNhapThatBai(ctx, found.ID, email, domain.AdminLoginOutcomeInvalidPassword, in)
			return fmt.Errorf("thông tin đăng nhập không đúng: %w", domain.ErrForbidden)
		}

		// Mật khẩu đúng.
		if !found.TOTPEnabled {
			// Tài khoản chưa bật 2FA: sinh bí mật và bật 2FA, rồi trả bí mật
			// để người dùng quét mã QR.
			//
			// Bí mật chỉ được sinh MỘT LẦN. Nếu sinh lại ở mỗi lần đăng
			// nhập, thì mã TOTP người dùng vừa quét sẽ không còn khớp với
			// bí mật đang lưu, và không bao giờ xác nhận được.
			secret, uri, err := s.setupTOTP(ctx, tx, found)
			if err != nil {
				return err
			}
			result = domain.AdminLoginResult{
				Stage:           domain.AdminLoginStagePassword,
				Admin:           found,
				TOTPSecret:      secret,
				ProvisioningURI: uri,
			}
			return nil
		}

		// 2FA đã bật nhưng chưa được xác nhận: người dùng phải nhập mã TOTP
		// để hoàn tất thiết lập. Nếu chưa nhập mã, trả bí mật hiện có để
		// quét lại.
		if found.TOTPConfirmedAt.IsZero() && in.TOTPCode == "" {
			secret, uri, err := s.ensureTOTPSecret(ctx, tx, found)
			if err != nil {
				return err
			}
			result = domain.AdminLoginResult{
				Stage:           domain.AdminLoginStagePassword,
				Admin:           found,
				TOTPSecret:      secret,
				ProvisioningURI: uri,
			}
			return nil
		}

		if in.TOTPCode == "" {
			if logErr := tx.RecordAdminLogin(ctx, found.ID, email, domain.AdminLoginOutcomeTOTPRequired, in.IP, in.UserAgent, in.DeviceID); logErr != nil {
				return logErr
			}
			result = domain.AdminLoginResult{Stage: domain.AdminLoginStagePassword, Admin: found}
			return nil
		}

		// Bước hai: kiểm tra mã TOTP.
		if err := s.verifyTOTP(found, in.TOTPCode); err != nil {
			s.ghiNhatKyDangNhapThatBai(ctx, found.ID, email, domain.AdminLoginOutcomeInvalidTOTP, in)
			return err
		}

		// Lần đầu xác nhận mã TOTP: lưu mốc xác nhận trong cùng transaction
		// để hoàn tất thiết lập 2FA.
		if found.TOTPConfirmedAt.IsZero() {
			if err := tx.ConfirmSystemAdminTOTP(ctx, found.ID, s.clock.Now().UTC()); err != nil {
				return err
			}
			found.TOTPConfirmedAt = s.clock.Now().UTC()
			if err := tx.InsertAudit(ctx, "", "ADMIN_TOTP_CONFIRMED", found.ID, map[string]any{
				"email": found.Email,
			}); err != nil {
				return err
			}
		}

		now := s.clock.Now().UTC()
		if err := tx.UpdateSystemAdminLastLogin(ctx, found.ID, in.IP, now); err != nil {
			return err
		}
		if logErr := tx.RecordAdminLogin(ctx, found.ID, email, domain.AdminLoginOutcomeSuccess, in.IP, in.UserAgent, in.DeviceID); logErr != nil {
			return logErr
		}
		found.LastLoginAt = now
		result = domain.AdminLoginResult{Stage: domain.AdminLoginStageComplete, Admin: found}
		return nil
	})
	if err != nil {
		return domain.AdminLoginResult{}, err
	}
	_ = admin
	return result, nil
}

// ghiNhatKyDangNhapThatBai ghi một lần đăng nhập thất bại vào nhật ký.
//
// Lý do cần transaction RIÊNG: các lần thử sai mật khẩu / sai mã TOTP xảy
// ra bên trong transaction đăng nhập, và transaction đó luôn rollback khi
// trả lỗi. Nếu ghi nhật ký trong cùng transaction thì dòng ghi sẽ bị
// rollback theo — tức là nhật ký đăng nhập **không bao giờ ghi được lần
// thử sai**, dù tài liệu nghiệp vụ yêu cầu ghi lại mọi lần thử để phát
// hiện dò mật khẩu.
//
// Vì vậy lần thử thất bại được ghi bằng transaction riêng, độc lập với
// transaction đăng nhập: nó commit được dù transaction đăng nhập có rollback
// hay không.
//
// Lỗi ghi nhật ký không làm hỏng luồng đăng nhập: người dùng vẫn nhận được
// thông báo lỗi đúng, còn việc ghi nhật ký hỏng được ghi log cảnh báo.
func (s *Service) ghiNhatKyDangNhapThatBai(ctx context.Context, adminID, email string, outcome domain.AdminLoginOutcome, in AdminLoginInput) {
	if s.repo == nil {
		return
	}
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.RecordAdminLogin(ctx, adminID, email, outcome, in.IP, in.UserAgent, in.DeviceID)
	})
	if err != nil {
		s.logger.WarnContext(ctx, "không ghi được nhật ký đăng nhập quản trị",
			"email", email, "outcome", string(outcome), "error", err)
	}
}

// ensureTOTPSecret trả về bí mật TOTP đang dùng của tài khoản, sinh mới
// chỉ khi tài khoản chưa có bí mật.
//
// Hàm này bảo đảm bí mật chỉ được sinh một lần cho mỗi vòng đời thiết lập.
// Nếu sinh lại ở mỗi lần đăng nhập, mã người dùng quét từ mã QR cũ sẽ
// không khớp với bí mật đang lưu.
func (s *Service) ensureTOTPSecret(ctx context.Context, tx Tx, admin domain.SystemAdmin) (string, string, error) {
	if admin.TOTPEnabled && admin.TOTPSecret != "" {
		secret, err := s.decryptTOTPSecret(admin)
		if err != nil {
			return "", "", err
		}
		return secret, totp.ProvisioningURI(totpIssuerName, admin.Email, secret), nil
	}
	return s.setupTOTP(ctx, tx, admin)
}

// setupTOTP sinh bí mật TOTP mới, mã hóa và lưu lại, rồi trả về bí mật dạng
// rõ cùng URI cấu hình.
//
// Hàm này phải chạy trong transaction để việc bật 2FA và việc ghi nhật ký
// đăng nhập xảy ra cùng nhau.
func (s *Service) setupTOTP(ctx context.Context, tx Tx, admin domain.SystemAdmin) (string, string, error) {
	secret, err := totp.GenerateSecret()
	if err != nil {
		return "", "", fmt.Errorf("thiết lập 2FA: %w", err)
	}
	encrypted, err := s.adminAuth.box.Encrypt([]byte(secret))
	if err != nil {
		return "", "", fmt.Errorf("mã hóa bí mật TOTP: %w", err)
	}
	if err := tx.SetSystemAdminTOTPSecret(ctx, admin.ID, encrypted); err != nil {
		return "", "", fmt.Errorf("lưu bí mật TOTP: %w", err)
	}
	uri := totp.ProvisioningURI(totpIssuerName, admin.Email, secret)
	return secret, uri, nil
}

// verifyTOTP giải mã bí mật TOTP và kiểm tra mã người dùng nhập.
func (s *Service) verifyTOTP(admin domain.SystemAdmin, code string) error {
	secret, err := s.decryptTOTPSecret(admin)
	if err != nil {
		return err
	}
	ok, err := totp.Verify(secret, code, s.clock.Now())
	if err != nil {
		return fmt.Errorf("kiểm tra mã 2FA: %w", err)
	}
	if !ok {
		return fmt.Errorf("mã xác thực hai yếu tố không đúng: %w", domain.ErrForbidden)
	}
	return nil
}

// decryptTOTPSecret giải mã bí mật TOTP của tài khoản.
func (s *Service) decryptTOTPSecret(admin domain.SystemAdmin) (string, error) {
	if admin.TOTPSecret == "" {
		return "", fmt.Errorf("%w: %w", domain.ErrAdminTOTPNotConfigured, domain.ErrForbidden)
	}
	plain, err := s.adminAuth.box.Decrypt([]byte(admin.TOTPSecret))
	if err != nil {
		return "", fmt.Errorf("giải mã bí mật TOTP: %w", err)
	}
	return string(plain), nil
}

// AdminCurrentTOTPCode sinh mã TOTP hiện tại của một tài khoản System Admin.
//
// Dùng cho kiểm chứng thủ công và cho script tự động. Sau khi 2FA đã được
// xác nhận, server không trả về bí mật TOTP ở bước đăng nhập một (đúng
// nguyên tắc bảo mật: bí mật chỉ hiện một lần khi thiết lập). Người vận
// hành cần cách lấy mã hợp lệ mà không phải reset 2FA — reset sẽ thu hồi
// mọi phiên đang mở.
//
// Hàm này chỉ đọc: không ghi gì vào database, không ảnh hưởng phiên.
func (s *Service) AdminCurrentTOTPCode(ctx context.Context, adminID string) (string, error) {
	if s.adminAuth == nil {
		return "", fmt.Errorf("luồng xác thực quản trị chưa được bật: %w", domain.ErrForbidden)
	}
	var code string
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		admin, err := tx.GetSystemAdmin(ctx, adminID, false)
		if err != nil {
			return err
		}
		secret, err := s.decryptTOTPSecret(admin)
		if err != nil {
			return err
		}
		code, err = totp.Code(secret, s.clock.Now())
		if err != nil {
			return fmt.Errorf("sinh mã TOTP: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

// AdminResetTOTP sinh lại bí mật TOTP, buộc người dùng thiết lập lại.
//
// Dùng khi người dùng mất thiết bị Authenticator. Tài khoản tạm thời không
// đăng nhập được cho tới khi xác nhận mã mới, và mọi phiên đang mở bị thu
// hồi bằng cách tăng số thứ tự phiên.
func (s *Service) AdminResetTOTP(ctx context.Context, adminID string) (string, string, error) {
	if s.adminAuth == nil {
		return "", "", fmt.Errorf("luồng xác thực quản trị chưa được bật: %w", domain.ErrForbidden)
	}
	var secret, uri string
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		admin, err := tx.GetSystemAdmin(ctx, adminID, true)
		if err != nil {
			return err
		}
		newSecret, newURI, err := s.setupTOTP(ctx, tx, admin)
		if err != nil {
			return err
		}
		if _, err := tx.BumpAdminTokenVersion(ctx, admin.ID); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, "", "ADMIN_TOTP_RESET", admin.ID, map[string]any{
			"email": admin.Email,
		}); err != nil {
			return err
		}
		secret, uri = newSecret, newURI
		return nil
	})
	if err != nil {
		return "", "", err
	}
	return secret, uri, nil
}

// AdminLogout thu hồi phiên hiện tại của tài khoản quản trị.
//
// Cơ chế giống đăng xuất của tài khoản nghiệp vụ: tăng `token_version` thêm 1
// thì mọi access token đang cầm trở nên không hợp lệ.
//
// Khác với tài khoản nghiệp vụ, tài khoản quản trị KHÔNG dùng refresh token:
// luồng đăng nhập 2 bước cấp access token có hạn 10 phút, và client tự đăng nhập
// lại khi hết hạn. Vì vậy không có cookie refresh token để xoá ở đây.
//
// Hành động này không đảo ngược được bằng cách dùng lại token cũ.
func (s *Service) AdminLogout(ctx context.Context, adminID string) error {
	if adminID == "" {
		return fmt.Errorf("đăng xuất quản trị: %w", domain.ErrInvalidInput)
	}
	return s.repo.WithTx(ctx, func(tx Tx) error {
		admin, err := tx.GetSystemAdmin(ctx, adminID, true)
		if err != nil {
			return err
		}
		if _, err := tx.BumpAdminTokenVersion(ctx, admin.ID); err != nil {
			return err
		}
		return tx.InsertAudit(ctx, "", "ADMIN_LOGOUT", admin.ID, map[string]any{
			"email": admin.Email,
		})
	})
}

// AdminChangePassword đổi mật khẩu của tài khoản quản trị.
//
// Mật khẩu mới được băm bằng argon2id. Số thứ tự phiên được tăng để thu hồi
// mọi phiên đang mở, kể cả phiên hiện tại.
func (s *Service) AdminChangePassword(ctx context.Context, adminID, newPassword string) error {
	if adminID == "" {
		return fmt.Errorf("đổi mật khẩu quản trị: %w", domain.ErrInvalidInput)
	}
	hash, err := password.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("đổi mật khẩu quản trị: %w", err)
	}
	return s.repo.WithTx(ctx, func(tx Tx) error {
		admin, err := tx.GetSystemAdmin(ctx, adminID, true)
		if err != nil {
			return err
		}
		if err := tx.UpdateSystemAdminPassword(ctx, admin.ID, hash); err != nil {
			return err
		}
		if _, err := tx.BumpAdminTokenVersion(ctx, admin.ID); err != nil {
			return err
		}
		return tx.InsertAudit(ctx, "", "ADMIN_PASSWORD_CHANGED", admin.ID, map[string]any{
			"email": admin.Email,
		})
	})
}

// AdminSetActive bật hoặc khóa tài khoản quản trị.
//
// Khóa tài khoản phải thu hồi phiên: số thứ tự phiên được tăng, nên mọi
// access token đã cấp mất hiệu lực ngay.
func (s *Service) AdminSetActive(ctx context.Context, adminID string, active bool) error {
	if adminID == "" {
		return fmt.Errorf("khóa tài khoản quản trị: %w", domain.ErrInvalidInput)
	}
	return s.repo.WithTx(ctx, func(tx Tx) error {
		admin, err := tx.GetSystemAdmin(ctx, adminID, true)
		if err != nil {
			return err
		}
		if err := tx.SetSystemAdminActive(ctx, admin.ID, active); err != nil {
			return err
		}
		if !active {
			if _, err := tx.BumpAdminTokenVersion(ctx, admin.ID); err != nil {
				return err
			}
		}
		action := "ADMIN_ACTIVATED"
		if !active {
			action = "ADMIN_DEACTIVATED"
		}
		return tx.InsertAudit(ctx, "", action, admin.ID, map[string]any{
			"email": admin.Email,
		})
	})
}

// ListSystemAdmins đọc danh sách tài khoản quản trị hệ thống.
func (s *Service) ListSystemAdmins(ctx context.Context) ([]domain.SystemAdmin, error) {
	var result []domain.SystemAdmin
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListSystemAdmins(ctx)
		if err != nil {
			return err
		}
		result = list
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách tài khoản quản trị: %w", err)
	}
	return result, nil
}

// AdminVerifyPassword kiểm tra mật khẩu của tài khoản quản trị.
//
// Dùng khi người dùng muốn đổi mật khẩu: phải chứng minh biết mật khẩu cũ.
func (s *Service) AdminVerifyPassword(ctx context.Context, adminID, plaintext string) (bool, error) {
	var admin domain.SystemAdmin
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		found, err := tx.GetSystemAdmin(ctx, adminID, false)
		if err != nil {
			return err
		}
		admin = found
		return nil
	})
	if err != nil {
		return false, err
	}
	return password.Verify(plaintext, admin.PasswordHash)
}

// AuthenticateAdmin đọc hồ sơ tài khoản quản trị và xác nhận nó còn hoạt
// động.
//
// Được gọi ở mỗi request có xác thực, nên phiên bị thu hồi ngay khi tài
// khoản bị khóa.
func (s *Service) AuthenticateAdmin(ctx context.Context, adminID string) (domain.SystemAdmin, error) {
	var admin domain.SystemAdmin
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		found, err := tx.GetSystemAdmin(ctx, adminID, false)
		if err != nil {
			return err
		}
		if !found.IsActive {
			return fmt.Errorf("tài khoản quản trị không còn hoạt động: %w", domain.ErrForbidden)
		}
		admin = found
		return nil
	})
	if err != nil {
		return domain.SystemAdmin{}, fmt.Errorf("xác thực tài khoản quản trị: %w", err)
	}
	return admin, nil
}

// AdminCreateInput là dữ liệu để tạo tài khoản quản trị hệ thống mới.
type AdminCreateInput struct {
	Email    string
	FullName string
	Password string
}

// AdminCreate tạo tài khoản quản trị hệ thống mới.
//
// Tài khoản được tạo ở trạng thái chưa bật 2FA. Lần đăng nhập đầu tiên sẽ
// sinh bí mật TOTP và trả về để người dùng thiết lập.
func (s *Service) AdminCreate(ctx context.Context, in AdminCreateInput) (domain.SystemAdmin, error) {
	email := normalizeEmail(in.Email)
	fullName := strings.TrimSpace(in.FullName)
	if !validEmail(email) || fullName == "" {
		return domain.SystemAdmin{}, fmt.Errorf("tạo tài khoản quản trị: %w", domain.ErrInvalidInput)
	}
	hash, err := password.Hash(in.Password)
	if err != nil {
		return domain.SystemAdmin{}, fmt.Errorf("tạo tài khoản quản trị: %w", err)
	}

	var created domain.SystemAdmin
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		id, err := tx.InsertSystemAdmin(ctx, domain.SystemAdmin{
			Email:        email,
			FullName:     fullName,
			PasswordHash: hash,
			IsActive:     true,
		})
		if err != nil {
			return fmt.Errorf("tạo tài khoản quản trị: %w", err)
		}
		admin, err := tx.GetSystemAdmin(ctx, id, false)
		if err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, "", "ADMIN_CREATED", id, map[string]any{
			"email":     email,
			"full_name": fullName,
		}); err != nil {
			return err
		}
		created = admin
		return nil
	})
	if err != nil {
		return domain.SystemAdmin{}, err
	}
	return created, nil
}

// AdminAuditActor dựng actor quản trị từ hồ sơ đang hoạt động.
func AdminAuditActor(a domain.SystemAdmin) domain.AdminActor {
	return domain.AdminActor{AdminID: a.ID, Email: a.Email}
}

// RecordAdminAction ghi nhật ký cho một thao tác của System Admin.
//
// `audit_events.actor_id` có ràng buộc khoá ngoại tới `users(id)`, còn
// System Admin nằm ở bảng `system_admins`. Vì vậy cột `actor_id` để rỗng và
// mã tài khoản quản trị được ghi vào phần chi tiết JSON.
//
// `yeucau.md` §2.4: "Mọi hoạt động, sự kiện của mọi tài khoản phải được log
// hết lại không bỏ sót phần nào".
func (s *Service) RecordAdminAction(
	ctx context.Context, adminID, action, targetID string, detail map[string]any,
) error {
	if strings.TrimSpace(adminID) == "" || strings.TrimSpace(action) == "" {
		return fmt.Errorf("ghi nhật ký quản trị: %w", domain.ErrInvalidInput)
	}
	if detail == nil {
		detail = map[string]any{}
	}
	detail["admin_id"] = adminID
	return s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.InsertAudit(ctx, "", action, targetID, detail)
	})
}

// SetRootUserPassword đặt mật khẩu khởi tạo cho tài khoản Tổng Giám Đốc
// do System Admin tạo kèm cây tổ chức.
//
// Hàm này không thu hồi phiên: tài khoản vừa được tạo nên chưa có phiên nào
// đang mở. Số thứ tự phiên vẫn được tăng cho chắc, phòng khi tài khoản đã
// tồn tại và đang đăng nhập.
func (s *Service) SetRootUserPassword(ctx context.Context, userID, newPassword string) error {
	if strings.TrimSpace(userID) == "" {
		return fmt.Errorf("đặt mật khẩu Tổng Giám Đốc: %w", domain.ErrInvalidInput)
	}
	if len(newPassword) < password.MinPasswordLength {
		return fmt.Errorf("mật khẩu tối thiểu %d ký tự: %w",
			password.MinPasswordLength, domain.ErrInvalidInput)
	}
	if len(newPassword) > password.MaxPasswordLength {
		return fmt.Errorf("mật khẩu tối đa %d ký tự: %w",
			password.MaxPasswordLength, domain.ErrInvalidInput)
	}

	hash, err := password.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("băm mật khẩu: %w", err)
	}
	now := s.clock.Now().UTC()

	return s.repo.WithTx(ctx, func(tx Tx) error {
		target, err := tx.GetUser(ctx, userID, true)
		if err != nil {
			return err
		}
		if err := tx.SetUserPasswordHash(ctx, target.ID, hash, now); err != nil {
			return err
		}
		if _, err := tx.BumpTokenVersion(ctx, target.ID); err != nil {
			return err
		}
		// Thu hồi link đặt mật khẩu đã gửi: mật khẩu đã có, link cũ không
		// còn cần thiết.
		if err := tx.RevokePasswordSetupTokensByUser(ctx, target.ID, now); err != nil {
			return err
		}
		return tx.InsertAudit(ctx, "", "ROOT_PASSWORD_SET", target.ID, map[string]any{
			"email":         target.Email,
			"employee_code": target.EmployeeCode,
		})
	})
}
