package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/clock"
	"github.com/apexfintech/crm/services/iam/internal/platform/secretbox"
	"github.com/apexfintech/crm/services/iam/internal/repository"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

// runSeedAdmin tạo tài khoản System Admin hệ thống.
//
// Tài khoản quản trị nằm ngoài cây tổ chức, nên nó không được tạo qua
// `ProvisionTree` (lệnh seed cây) mà qua lệnh riêng này.
//
// Lệnh là idempotent: nếu email đã tồn tại thì báo và không tạo trùng.
func runSeedAdmin(ctx context.Context, logger *slog.Logger, pool *pgxpool.Pool, email, fullName, password string) error {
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
		return fmt.Errorf("khởi tạo xác thực quản trị: %w", err)
	}
	svc.SetAdminAuthenticator(auth)

	admin, err := svc.AdminCreate(ctx, service.AdminCreateInput{
		Email:    email,
		FullName: fullName,
		Password: password,
	})
	if err != nil {
		if errors.Is(err, domain.ErrConflict) {
			logger.Info("tài khoản quản trị đã tồn tại, bỏ qua", "email", email)
			return nil
		}
		return fmt.Errorf("tạo tài khoản quản trị: %w", err)
	}

	logger.Info("đã tạo tài khoản quản trị", "admin_id", admin.ID, "email", admin.Email)
	fmt.Printf("\n=== TAI KHOAN QUAN TRI DA TAO ===\n")
	fmt.Printf("Email: %s\n", admin.Email)
	fmt.Printf("Admin ID: %s\n", admin.ID)
	fmt.Printf("\n2FA chua duoc bat. Lan dang nhap dau tien se tra ma QR de quet.\n")
	fmt.Printf("Dang nhap: POST /api/v1/admin/auth/login {\"email\":\"%s\",\"password\":\"...\"}\n", admin.Email)
	return nil
}
