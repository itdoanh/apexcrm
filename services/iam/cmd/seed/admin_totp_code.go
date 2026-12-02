package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/apexfintech/crm/services/iam/internal/platform/clock"
	"github.com/apexfintech/crm/services/iam/internal/platform/secretbox"
	"github.com/apexfintech/crm/services/iam/internal/repository"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

// runAdminTOTPCode in mã TOTP hiện tại của một tài khoản System Admin.
//
// Dùng cho kiểm chứng thủ công và cho script tự động: sau khi 2FA đã xác
// nhận, server KHÔNG trả về bí mật TOTP ở bước đăng nhập một (đúng nguyên
// tắc bảo mật: bí mật chỉ hiện một lần khi thiết lập). Người vận hành cần
// cách lấy mã hợp lệ mà không phải reset 2FA — reset sẽ thu hồi mọi phiên
// đang mở.
//
// Lệnh này chỉ đọc: không ghi gì vào database, không đổi bí mật, không ảnh
// hưởng phiên đang mở.
//
// Yêu cầu `IAM_ADMIN_TOTP_KEY` để giải mã bí mật, và
// `IAM_DATABASE_URL` để kết nối.
func runAdminTOTPCode(ctx context.Context, logger *slog.Logger, pool *pgxpool.Pool, email string) error {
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

	admin, err := findAdminByEmail(ctx, svc, email)
	if err != nil {
		return err
	}

	code, err := svc.AdminCurrentTOTPCode(ctx, admin.ID)
	if err != nil {
		return fmt.Errorf("sinh mã TOTP: %w", err)
	}

	fmt.Printf("%s\n", code)
	return nil
}
