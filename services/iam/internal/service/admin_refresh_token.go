package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// ErrAdminRefreshTokenInvalid báo refresh token của System Admin không dùng
// được: không tồn tại, đã hết hạn, đã dùng hoặc đã bị thu hồi.
//
// Mọi nguyên nhân dùng chung một mã lỗi: không lộ ra trạng thái token.
var ErrAdminRefreshTokenInvalid = errors.New("phiên đăng nhập quản trị không còn hiệu lực")

// CapAdminRefreshToken cấp refresh token cho tài khoản System Admin.
//
// Hạn lấy từ cấu hình `session_settings.admin_session_days`. Nhờ vậy System
// Admin không phải đăng nhập lại (mật khẩu + mã 2FA) sau mỗi 10 phút khi
// access token hết hạn.
//
// Token mới luôn tạo ra family riêng. Khi xoay vòng, family được giữ nguyên.
func (s *Service) CapAdminRefreshToken(
	ctx context.Context, admin domain.SystemAdmin, deviceID, userAgent, ip string,
) (string, error) {
	if deviceID == "" {
		return "", fmt.Errorf("cấp refresh token quản trị: %w", domain.ErrInvalidInput)
	}
	secret, hash, err := s.refreshTokens.Issue()
	if err != nil {
		return "", err
	}
	familyID, err := RandomID()
	if err != nil {
		return "", err
	}
	now := s.clock.Now().UTC()
	tok := domain.AdminRefreshToken{
		AdminID:      admin.ID,
		FamilyID:     familyID,
		DeviceID:     deviceID,
		TokenHash:    hash,
		TokenVersion: admin.TokenVersion,
		ExpiresAt:    now.Add(s.adminSessionTTL(ctx)),
		UserAgent:    userAgent,
		IPAddress:    ip,
		CreatedAt:    now,
	}
	if err := s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.InsertAdminRefreshToken(ctx, tok)
	}); err != nil {
		return "", fmt.Errorf("cấp refresh token quản trị: %w", err)
	}
	return secret, nil
}

// XoayVongAdminRefreshToken làm mới phiên System Admin.
//
// Cơ chế giống tài khoản nghiệp vụ: token cũ bị đánh dấu đã dùng, token mới
// thuộc cùng family. Khi phát hiện dùng lại, cả family bị thu hồi.
func (s *Service) XoayVongAdminRefreshToken(
	ctx context.Context, secret, deviceID, userAgent, ip string,
) (string, domain.SystemAdmin, error) {
	if secret == "" || deviceID == "" {
		return "", domain.SystemAdmin{}, fmt.Errorf("làm mới phiên quản trị: %w", domain.ErrInvalidInput)
	}
	hash := HashRefreshToken(secret)
	now := s.clock.Now().UTC()

	var newSecret string
	var admin domain.SystemAdmin
	var dungLai bool
	var familyID string

	err := s.repo.WithTx(ctx, func(tx Tx) error {
		existing, err := tx.GetAdminRefreshTokenByHash(ctx, hash, true)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("%w: %w", ErrAdminRefreshTokenInvalid, domain.ErrForbidden)
			}
			return err
		}
		familyID = existing.FamilyID

		// Token đã dùng: có thể là dùng lại (bị copy) hoặc client gửi lại
		// request cũ. Cả hai đều phải thu hồi cả family cho an toàn.
		if !existing.UsedAt.IsZero() {
			dungLai = true
			return fmt.Errorf("%w: %w", ErrAdminRefreshTokenInvalid, domain.ErrForbidden)
		}
		if !existing.ConHieuLuc(now) {
			return fmt.Errorf("%w: %w", ErrAdminRefreshTokenInvalid, domain.ErrForbidden)
		}
		if existing.DeviceID != deviceID {
			return fmt.Errorf("%w: %w", ErrAdminRefreshTokenInvalid, domain.ErrForbidden)
		}

		found, err := tx.GetSystemAdmin(ctx, existing.AdminID, false)
		if err != nil {
			return err
		}
		if !found.IsActive {
			return fmt.Errorf("%w: %w", ErrAdminRefreshTokenInvalid, domain.ErrForbidden)
		}
		if found.TokenVersion != existing.TokenVersion {
			return fmt.Errorf("%w: %w", ErrAdminRefreshTokenInvalid, domain.ErrForbidden)
		}

		newSecret, _, err = s.refreshTokens.Issue()
		if err != nil {
			return err
		}
		replacement := domain.AdminRefreshToken{
			AdminID:      existing.AdminID,
			FamilyID:     existing.FamilyID,
			DeviceID:     existing.DeviceID,
			TokenHash:    HashRefreshToken(newSecret),
			TokenVersion: existing.TokenVersion,
			ExpiresAt:    now.Add(s.adminSessionTTL(ctx)),
			UserAgent:    userAgent,
			IPAddress:    ip,
			CreatedAt:    now,
		}
		if err := tx.InsertAdminRefreshToken(ctx, replacement); err != nil {
			return err
		}
		if err := tx.MarkAdminRefreshTokenUsed(ctx, existing.ID, replacement.TokenHash, now); err != nil {
			return err
		}
		admin = found
		return nil
	})
	if err != nil {
		if dungLai && familyID != "" {
			// Thu hồi cả họ phiên trong transaction riêng: transaction trên
			// đã rollback, nên phải chạy lại từ đầu.
			if revErr := s.repo.WithTx(ctx, func(tx Tx) error {
				return tx.RevokeAdminRefreshTokenFamily(ctx, familyID, now)
			}); revErr != nil {
				s.logger.Error("không thu hồi được họ phiên refresh token quản trị khi phát hiện dùng lại",
					"family_id", familyID, "error", revErr)
			}
		}
		return "", domain.SystemAdmin{}, err
	}
	return newSecret, admin, nil
}

// ThuHoiAdminRefreshToken thu hồi mọi refresh token của một tài khoản quản trị.
func (s *Service) ThuHoiAdminRefreshToken(ctx context.Context, adminID string) error {
	now := s.clock.Now().UTC()
	if err := s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.RevokeAdminRefreshTokensByAdmin(ctx, adminID, now)
	}); err != nil {
		return fmt.Errorf("thu hồi refresh token quản trị: %w", err)
	}
	return nil
}
