package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/password"
)

const (
	// passwordSetupTokenBytes là độ dài ngẫu nhiên của secret đặt mật khẩu.
	//
	// 32 byte = 256 bit: đủ mạnh để không đoán được, dùng làm tham số trong
	// link thông báo.
	passwordSetupTokenBytes = 32
	// passwordSetupTokenTTL là thời gian hiệu lực của link đặt mật khẩu.
	//
	// Link nằm trong thông báo nên người dùng có thể đọc muộn. 7 ngày đủ dài
	// để họ làm việc tới khi mở được, nhưng ngắn để link không sống mãi.
	passwordSetupTokenTTL = 7 * 24 * time.Hour
)

// ErrPasswordNotSet báo tài khoản chưa đặt mật khẩu.
//
// Tài khoản chỉ đăng nhập bằng Google sẽ trả lỗi này khi thử đăng nhập bằng
// mật khẩu. Thông báo cho người dùng biết cần đặt mật khẩu trước.
var ErrPasswordNotSet = errors.New("tài khoản chưa đặt mật khẩu")

// ErrPasswordSetupTokenInvalid báo token đặt mật khẩu không dùng được:
// không tồn tại, đã hết hạn, đã dùng hoặc đã bị thu hồi.
//
// Mọi nguyên nhân dùng chung một mã lỗi, không lộ ra trạng thái token.
var ErrPasswordSetupTokenInvalid = errors.New("link đặt mật khẩu không còn hiệu lực")

// SessionSettings đọc cấu hình thời gian lưu trữ đăng nhập.
//
// Cấu hình là thuộc tính của toàn hệ thống nên ai cũng đọc được, nhưng chỉ
// System Admin mới được sửa (xem `CapNhatSessionSettings`).
func (s *Service) SessionSettings(ctx context.Context) (domain.SessionSettings, error) {
	var settings domain.SessionSettings
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		found, err := tx.GetSessionSettings(ctx)
		if err != nil {
			return err
		}
		settings = found
		return nil
	})
	if err != nil {
		return domain.DefaultSessionSettings(), fmt.Errorf("đọc cấu hình phiên: %w", err)
	}
	return settings, nil
}

// SessionSettingsActor là người thực hiện thay đổi cấu hình phiên.
//
// Cấu hình phiên có hai loại người sửa, mỗi loại nằm ở bảng khác nhau:
//   - Tài khoản nghiệp vụ (CEO, HR) nằm trong bảng `users`.
//   - System Admin nằm trong bảng `system_admins`, ngoài cây tổ chức.
//
// Cột `audit_events.actor_id` có ràng buộc khoá ngoại tới `users(id)`, nên
// thao tác của System Admin phải ghi `actor_id` rỗng và lưu mã tài khoản
// trong phần `detail` của nhật ký. Nhờ vậy nhật ký vẫn truy vết được ai đã
// đổi hạn phiên.
type SessionSettingsActor struct {
	// UserID là mã tài khoản nghiệp vụ. Rỗng với System Admin.
	UserID string
	// AdminID là mã System Admin. Rỗng với tài khoản nghiệp vụ.
	AdminID string
	// Email là email của người thực hiện, ghi vào nhật ký.
	Email string
}

// CapNhatSessionSettings ghi cấu hình thời gian lưu trữ đăng nhập.
//
// `updatedBy` là mã người thực hiện, ghi vào cột `updated_by` để truy vết.
//
// Hàm này KHÔNG thu hồi các phiên đang chạy: đổi hạn chỉ có tác dụng với
// các refresh token được cấp mới. Muốn thu hồi phiên đang chạy thì dùng cơ
// chế `token_version` (đăng xuất, khoá tài khoản, đổi mật khẩu).
func (s *Service) CapNhatSessionSettings(
	ctx context.Context, settings domain.SessionSettings, actor SessionSettingsActor,
) (domain.SessionSettings, error) {
	if err := settings.Validate(); err != nil {
		return domain.SessionSettings{}, err
	}
	updatedBy := actor.UserID
	if updatedBy == "" {
		updatedBy = actor.AdminID
	}
	var saved domain.SessionSettings
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		if err := tx.SaveSessionSettings(ctx, settings, updatedBy); err != nil {
			return err
		}
		found, err := tx.GetSessionSettings(ctx)
		if err != nil {
			return err
		}
		saved = found
		detail := map[string]any{
			"staff_session_days": found.StaffSessionDays,
			"admin_session_days": found.AdminSessionDays,
		}
		if actor.Email != "" {
			detail["email"] = actor.Email
		}
		if actor.AdminID != "" {
			detail["admin_id"] = actor.AdminID
		}
		// Chỉ tài khoản nghiệp vụ mới điền được `actor_id`: cột này có
		// ràng buộc khoá ngoại tới `users(id)`, còn System Admin nằm ở bảng
		// `system_admins`.
		auditActor := actor.UserID
		return tx.InsertAudit(ctx, auditActor, "SESSION_SETTINGS_UPDATED", "global", detail)
	})
	if err != nil {
		return domain.SessionSettings{}, fmt.Errorf("lưu cấu hình phiên: %w", err)
	}
	return saved, nil
}

// StaffSessionTTL trả thời gian sống của refresh token tài khoản nhân sự theo
// cấu hình hiện tại.
//
// Tầng HTTP dùng hàm này để đặt `Max-Age` của cookie refresh token. Giá trị
// phải khớp với hạn lưu trong database, nếu không cookie sống lâu hơn token
// (client tưởng còn phiên) hoặc ngắn hơn (phiên bị đứt oan).
func (s *Service) StaffSessionTTL(ctx context.Context) time.Duration {
	return s.staffSessionTTL(ctx)
}

// AdminSessionTTL trả thời gian sống của refresh token System Admin theo
// cấu hình hiện tại.
func (s *Service) AdminSessionTTL(ctx context.Context) time.Duration {
	return s.adminSessionTTL(ctx)
}

// staffSessionTTL trả thời gian sống của refresh token tài khoản nhân sự.
//
// Hàm này đọc cấu hình từ database mỗi lần cấp token. Đọc mỗi lần có chi
// phí một truy vấn, nhưng nhờ vậy thay đổi cấu hình có hiệu lực ngay với các
// phiên mới mà không cần khởi động lại service.
//
// Lỗi đọc cấu hình không chặn đăng nhập: dùng hạn mặc định và ghi cảnh báo.
func (s *Service) staffSessionTTL(ctx context.Context) time.Duration {
	settings, err := s.SessionSettings(ctx)
	if err != nil {
		s.logger.Warn("không đọc được cấu hình phiên, dùng giá trị mặc định", "error", err)
		return domain.DefaultSessionSettings().StaffTTL()
	}
	return settings.StaffTTL()
}

// adminSessionTTL trả thời gian sống của refresh token System Admin.
func (s *Service) adminSessionTTL(ctx context.Context) time.Duration {
	settings, err := s.SessionSettings(ctx)
	if err != nil {
		s.logger.Warn("không đọc được cấu hình phiên quản trị, dùng giá trị mặc định", "error", err)
		return domain.DefaultSessionSettings().AdminTTL()
	}
	return settings.AdminTTL()
}

// LoginWithPassword đăng nhập bằng email và mật khẩu.
//
// Luồng này bổ sung cho đăng nhập bằng Google: sau khi hồ sơ được phê duyệt
// và người dùng đặt mật khẩu, họ có thể chọn đăng nhập bằng cách nào cũng
// được.
//
// Vì tài khoản có thể đăng nhập bằng hai cách, thông báo lỗi không phân biệt
// "sai email" với "sai mật khẩu" và không phân biệt "chưa đặt mật khẩu" với
// "hồ sơ không tồn tại": nếu phân biệt, kẻ tấn công dò được nhân sự nào
// đã đặt mật khẩu.
func (s *Service) LoginWithPassword(ctx context.Context, email, plaintext string) (domain.User, error) {
	email = normalizeEmail(email)
	if email == "" || plaintext == "" {
		return domain.User{}, fmt.Errorf("đăng nhập bằng mật khẩu: %w", domain.ErrInvalidInput)
	}

	var user domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		found, err := tx.GetUserByEmail(ctx, email)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("thông tin đăng nhập không đúng: %w", domain.ErrForbidden)
			}
			return err
		}
		// Chỉ hồ sơ ACTIVE mới được đăng nhập.
		if found.Status != domain.StatusActive {
			return fmt.Errorf("thông tin đăng nhập không đúng: %w", domain.ErrForbidden)
		}
		// Hồ sơ chưa đặt mật khẩu: trả lỗi riêng để tầng transport báo rõ
		// cho người dùng biết cần đặt mật khẩu (đây không phải thông tin
		// nhạy cảm: người dùng đã biết email của chính mình).
		if found.PasswordHash == "" {
			return fmt.Errorf("%w: %w", ErrPasswordNotSet, domain.ErrForbidden)
		}
		ok, err := password.Verify(plaintext, found.PasswordHash)
		if err != nil {
			// Chuỗi hash hỏng: coi như đăng nhập sai.
			return fmt.Errorf("thông tin đăng nhập không đúng: %w", domain.ErrForbidden)
		}
		if !ok {
			return fmt.Errorf("thông tin đăng nhập không đúng: %w", domain.ErrForbidden)
		}
		user = found
		return nil
	})
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

// DatMatKhau cho một tài khoản nhân sự đặt mật khẩu bằng token.
//
// `secret` là token do người dùng nhận từ link trong thông báo. Token được
// kiểm tra, đánh dấu đã dùng và mật khẩu được băm rồi ghi vào hồ sơ — tất
// cả trong cùng một transaction.
//
// Sau khi đặt mật khẩu, số thứ tự phiên KHÔNG tăng: người dùng chưa từng
// đăng nhập được bằng mật khẩu nên không có phiên nào cần thu hồi.
func (s *Service) DatMatKhau(ctx context.Context, secret, newPassword string) (domain.User, error) {
	if strings.TrimSpace(secret) == "" || newPassword == "" {
		return domain.User{}, fmt.Errorf("đặt mật khẩu: %w", domain.ErrInvalidInput)
	}
	// Kiểm tra độ dài trước khi băm: `password.Hash` cũng kiểm tra, nhưng
	// kiểm tra ở đây giúp trả lỗi rõ ràng mà không tốn 64 MiB bộ nhớ.
	if len(newPassword) < password.MinPasswordLength {
		return domain.User{}, fmt.Errorf("mật khẩu tối thiểu %d ký tự: %w",
			password.MinPasswordLength, domain.ErrInvalidInput)
	}
	if len(newPassword) > password.MaxPasswordLength {
		return domain.User{}, fmt.Errorf("mật khẩu tối đa %d ký tự: %w",
			password.MaxPasswordLength, domain.ErrInvalidInput)
	}

	hash, err := password.Hash(newPassword)
	if err != nil {
		return domain.User{}, fmt.Errorf("băm mật khẩu: %w", err)
	}

	hashToken := HashRefreshToken(secret)
	now := s.clock.Now().UTC()

	var user domain.User
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		tok, err := tx.GetPasswordSetupToken(ctx, hashToken, true)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("%w: %w", ErrPasswordSetupTokenInvalid, domain.ErrForbidden)
			}
			return err
		}
		if !tok.ConHieuLuc(now) {
			return fmt.Errorf("%w: %w", ErrPasswordSetupTokenInvalid, domain.ErrForbidden)
		}
		target, err := tx.GetUser(ctx, tok.UserID, true)
		if err != nil {
			return err
		}
		if target.Status != domain.StatusActive {
			return fmt.Errorf("hồ sơ không còn hoạt động: %w", domain.ErrForbidden)
		}
		if err := tx.SetUserPasswordHash(ctx, target.ID, hash, now); err != nil {
			return err
		}
		if err := tx.MarkPasswordSetupTokenUsed(ctx, tok.ID, now); err != nil {
			return err
		}
		if err := tx.InsertAudit(ctx, target.ID, "PASSWORD_SETUP_COMPLETED", target.ID, map[string]any{
			"email": target.Email,
		}); err != nil {
			return fmt.Errorf("ghi nhật ký: %w", err)
		}
		target.PasswordHash = hash
		target.PasswordSetAt = now
		user = target
		return nil
	})
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

// DoiMatKhauNhanSu đổi mật khẩu của một tài khoản nhân sự bởi quản lý.
//
// Hàm này dùng cho thao tác của Admin/HR trên trang Quản lý Tài khoản:
// "Admin có thể xem mọi thông tin về mọi nhân sự và có thể đổi thông tin,
// mật khẩu của mọi tài khoản nhân sự".
//
// Số thứ tự phiên được tăng để thu hồi mọi phiên đang mở của tài khoản đó,
// kể cả phiên đăng nhập bằng Google. Nhờ vậy khi quản lý đặt lại mật khẩu,
// người dùng cũ không giữ được quyền truy cập.
func (s *Service) DoiMatKhauNhanSu(
	ctx context.Context, actorID, targetID, newPassword string,
) error {
	if strings.TrimSpace(actorID) == "" || strings.TrimSpace(targetID) == "" {
		return fmt.Errorf("đổi mật khẩu nhân sự: %w", domain.ErrInvalidInput)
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
	var newVersion int64
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		actor, err := requireManager(ctx, tx, actorID)
		if err != nil {
			return err
		}
		target, err := tx.GetUser(ctx, targetID, true)
		if err != nil {
			return err
		}
		// Quản lý chỉ được quản lý trong nhánh của mình; HR và CEO thấy
		// toàn cây. Quản lý không được tự đổi mật khẩu của chính mình qua
		// đường này (dùng luồng đổi mật khẩu cá nhân).
		if actor.ID != target.ID {
			if target.TreeID != actor.TreeID {
				return fmt.Errorf("hồ sơ thuộc cây khác: %w", domain.ErrForbidden)
			}
			actorScope := domain.ActorFromUser(actor)
			if !actorScope.CanSeeWholeTree() &&
				!domain.IsAncestorPath(actor.OrgPath, target.OrgPath) {
				return fmt.Errorf("hồ sơ nằm ngoài nhánh quản lý: %w", domain.ErrForbidden)
			}
		}
		if err := tx.SetUserPasswordHash(ctx, target.ID, hash, now); err != nil {
			return err
		}
		// Thu hồi mọi phiên đang mở của tài khoản bị đổi mật khẩu.
		version, err := tx.BumpTokenVersion(ctx, target.ID)
		if err != nil {
			return err
		}
		newVersion = version
		// Thu hồi token đặt mật khẩu cũ: link trong thông báo cũ không được
		// dùng được nữa.
		if err := tx.RevokePasswordSetupTokensByUser(ctx, target.ID, now); err != nil {
			return err
		}
		return tx.InsertAudit(ctx, actor.ID, "USER_PASSWORD_RESET_BY_MANAGER", target.ID, map[string]any{
			"email":         target.Email,
			"token_version": version,
		})
	})
	if err != nil {
		return fmt.Errorf("đổi mật khẩu nhân sự: %w", err)
	}
	s.syncTokenVersion(ctx, targetID, newVersion)
	// Thu hồi refresh token để cookie cũ trong trình duyệt không còn dùng
	// được nữa.
	if err := s.ThuHoiRefreshTokenTheoUser(ctx, targetID); err != nil {
		s.logger.Warn("không thu hồi được refresh token khi đổi mật khẩu nhân sự",
			"user_id", targetID, "error", err)
	}
	return nil
}

// CapTokenDatMatKhau sinh token đặt mật khẩu cho một hồ sơ và trả về secret.
//
// Secret chỉ được trả về một lần, cho người gọi đưa vào sự kiện outbox.
// Server chỉ lưu hash SHA-256 của nó.
//
// Hàm này phải chạy trong transaction của nghiệp vụ kích hoạt hồ sơ, để
// việc tạo token và việc ghi sự kiện thông báo xảy ra cùng nhau: nếu hồ sơ
// đã kích hoạt mà không có thông báo, người dùng sẽ không biết đặt mật khẩu
// ở đâu.
func (s *Service) capTokenDatMatKhau(ctx context.Context, tx Tx, userID string) (string, error) {
	buf := make([]byte, passwordSetupTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("sinh token đặt mật khẩu: %w", err)
	}
	secret := base64.RawURLEncoding.EncodeToString(buf)
	now := s.clock.Now().UTC()
	tok := domain.PasswordSetupToken{
		UserID:    userID,
		TokenHash: HashRefreshToken(secret),
		ExpiresAt: now.Add(passwordSetupTokenTTL),
		CreatedAt: now,
	}
	if err := tx.InsertPasswordSetupToken(ctx, tok); err != nil {
		return "", fmt.Errorf("lưu token đặt mật khẩu: %w", err)
	}
	return secret, nil
}
