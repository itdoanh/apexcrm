package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/clock"
	"github.com/apexfintech/crm/services/iam/internal/platform/secretbox"
	"github.com/apexfintech/crm/services/iam/internal/repository"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

// runResetAdminTOTP sinh lại bí mật TOTP cho tài khoản System Admin.
//
// Dùng khi người dùng mất điện thoại hoặc mất ứng dụng Authenticator, không
// còn cách nào lấy mã TOTP cũ.
//
// Mọi phiên đang mở của tài khoản bị thu hồi ngay (số thứ tự phiên tăng),
// và người dùng phải quét mã QR mới ở lần đăng nhập kế tiếp.
//
// Lệnh này cần quyền truy cập database trực tiếp, nên chỉ người vận hành
// hệ thống mới chạy được.
func runResetAdminTOTP(ctx context.Context, logger *slog.Logger, pool *pgxpool.Pool, email string) error {
	key, err := adminTOTPKey()
	if err != nil {
		return err
	}
	box, err := secretbox.New(key)
	if err != nil {
		return fmt.Errorf("khởi tạo khóa mã hóa TOTP: %w", err)
	}

	svc, err := service.New(repository.NewStore(pool), clock.System{})
	if err != nil {
		return fmt.Errorf("khởi tạo service: %w", err)
	}
	auth, err := service.NewAdminAuthenticator(box, clock.System{})
	if err != nil {
		return fmt.Errorf("khởi tại xác thực quản trị: %w", err)
	}
	svc.SetAdminAuthenticator(auth)

	admin, err := findAdminByEmail(ctx, svc, email)
	if err != nil {
		return err
	}

	secret, uri, err := svc.AdminResetTOTP(ctx, admin.ID)
	if err != nil {
		return fmt.Errorf("reset 2FA: %w", err)
	}

	logger.Info("đã reset 2FA cho tài khoản quản trị", "admin_id", admin.ID, "email", admin.Email)
	fmt.Printf("\n=== 2FA DA RESET ===\n")
	fmt.Printf("Email: %s\n", admin.Email)
	fmt.Printf("Admin ID: %s\n", admin.ID)
	fmt.Printf("\nBí mật TOTP mới: %s\n", secret)
	fmt.Printf("URI cấu hình: %s\n", uri)
	fmt.Printf("\nMọi phiên dang mo da bi thu hoi. Lan dang nhap sau se yeu cau quet ma QR moi.\n")
	return nil
}

// findAdminByEmail tìm tài khoản quản trị theo email.
func findAdminByEmail(ctx context.Context, svc *service.Service, email string) (domain.SystemAdmin, error) {
	list, err := svc.ListSystemAdmins(ctx)
	if err != nil {
		return domain.SystemAdmin{}, err
	}
	normalized := strings.ToLower(strings.TrimSpace(email))
	for _, a := range list {
		if strings.ToLower(a.Email) == normalized {
			return a, nil
		}
	}
	return domain.SystemAdmin{}, fmt.Errorf("không tìm thấy tài khoản quản trị %q: %w", email, domain.ErrNotFound)
}

// adminTOTPKey đọc khóa mã hóa bí mật TOTP từ biến môi trường.
//
// Khóa bắt buộc phải có khi tạo tài khoản quản trị: không có khóa thì bí
// mật TOTP không mã hóa được mà phải lưu dạng rõ.
func adminTOTPKey() ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv("IAM_ADMIN_TOTP_KEY"))
	if raw == "" {
		return nil, errors.New("thiếu biến môi trường IAM_ADMIN_TOTP_KEY")
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("IAM_ADMIN_TOTP_KEY phải là chuỗi base64: %w", err)
	}
	if len(key) != secretbox.KeySize {
		return nil, fmt.Errorf("IAM_ADMIN_TOTP_KEY phải giải mã ra đúng %d byte", secretbox.KeySize)
	}
	return key, nil
}
