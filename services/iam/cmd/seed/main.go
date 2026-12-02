package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/clock"
	"github.com/apexfintech/crm/services/iam/internal/platform/db"
	"github.com/apexfintech/crm/services/iam/internal/repository"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/apexfintech/crm/services/iam/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Lệnh seed: tạo cây tổ chức và tài khoản mẫu để thử hệ thống.
//
// Lệnh này dùng đúng service layer và đúng transaction của hệ thống, nên
// dữ liệu sinh ra giống hệt dữ liệu tạo qua API. Không chèn thẳng SQL.
//
// Lệnh là idempotent: chạy lại trên cùng database sẽ không tạo trùng, mà báo
// các bản ghi đã tồn tại.
func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil)).With("service", "iam-seed")

	// Lệnh phụ `seed-admin` tạo tài khoản System Admin, tách khỏi lệnh seed
	// cây tổ chức vì tài khoản quản trị nằm ngoài cây tổ chức.
	//
	// Lệnh phụ `reset-admin-totp` sinh lại bí mật TOTP khi người dùng mất
	// thiết bị xác thực.
	switch {
	case len(os.Args) > 1 && os.Args[1] == "seed-admin":
		if err := runAdmin(logger); err != nil {
			logger.Error("seed quản trị dừng lỗi", "error", err)
			os.Exit(1)
		}
		return
	case len(os.Args) > 1 && os.Args[1] == "reset-admin-totp":
		if err := runResetAdminTOTPCommand(logger); err != nil {
			logger.Error("reset 2FA dừng lỗi", "error", err)
			os.Exit(1)
		}
		return
	case len(os.Args) > 1 && os.Args[1] == "admin-totp-code":
		if err := runAdminTOTPCodeCommand(logger); err != nil {
			logger.Error("sinh mã TOTP dừng lỗi", "error", err)
			os.Exit(1)
		}
		return
	}

	if err := run(logger); err != nil {
		logger.Error("seed dừng lỗi", "error", err)
		os.Exit(1)
	}
}

// runAdmin tạo tài khoản System Admin từ biến môi trường.
//
// Thông tin tài khoản đọc từ biến môi trường, không nhận trên dòng lệnh:
// mật khẩu truyền bằng tham số sẽ nằm trong lịch sử shell và trong danh sách
// tiến trình.
func runAdmin(logger *slog.Logger) error {
	dbURL := strings.TrimSpace(os.Getenv("IAM_DATABASE_URL"))
	if dbURL == "" {
		return errors.New("thiếu biến môi trường IAM_DATABASE_URL")
	}
	email := strings.TrimSpace(os.Getenv("IAM_ADMIN_EMAIL"))
	if email == "" {
		return errors.New("thiếu biến môi trường IAM_ADMIN_EMAIL")
	}
	fullName := strings.TrimSpace(os.Getenv("IAM_ADMIN_FULL_NAME"))
	if fullName == "" {
		fullName = "Quản trị hệ thống"
	}
	password := os.Getenv("IAM_ADMIN_PASSWORD")
	if password == "" {
		return errors.New("thiếu biến môi trường IAM_ADMIN_PASSWORD")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("tạo pool PostgreSQL: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("kết nối PostgreSQL: %w", err)
	}
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		return fmt.Errorf("migration: %w", err)
	}

	return runSeedAdmin(ctx, logger, pool, email, fullName, password)
}

// runResetAdminTOTP sinh lại bí mật TOTP cho một tài khoản System Admin.
//
// Dùng khi người dùng mất điện thoại hoặc mất ứng dụng Authenticator.
func runResetAdminTOTPCommand(logger *slog.Logger) error {
	dbURL := strings.TrimSpace(os.Getenv("IAM_DATABASE_URL"))
	if dbURL == "" {
		return errors.New("thiếu biến môi trường IAM_DATABASE_URL")
	}
	email := strings.TrimSpace(os.Getenv("IAM_ADMIN_EMAIL"))
	if email == "" {
		return errors.New("thiếu biến môi trường IAM_ADMIN_EMAIL")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("tạo pool PostgreSQL: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("kết nối PostgreSQL: %w", err)
	}
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		return fmt.Errorf("migration: %w", err)
	}

	return runResetAdminTOTP(ctx, logger, pool, email)
}

// runAdminTOTPCodeCommand in mã TOTP hiện tại của tài khoản System Admin.
//
// Lệnh chỉ đọc, dùng cho kiểm chứng. Xem `admin_totp_code.go`.
func runAdminTOTPCodeCommand(logger *slog.Logger) error {
	dbURL := strings.TrimSpace(os.Getenv("IAM_DATABASE_URL"))
	if dbURL == "" {
		return errors.New("thiếu biến môi trường IAM_DATABASE_URL")
	}
	email := strings.TrimSpace(os.Getenv("IAM_ADMIN_EMAIL"))
	if email == "" {
		return errors.New("thiếu biến môi trường IAM_ADMIN_EMAIL")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("tạo pool PostgreSQL: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("kết nối PostgreSQL: %w", err)
	}

	return runAdminTOTPCode(ctx, logger, pool, email)
}

func run(logger *slog.Logger) error {
	dbURL := strings.TrimSpace(os.Getenv("IAM_DATABASE_URL"))
	if dbURL == "" {
		return errors.New("thiếu biến môi trường IAM_DATABASE_URL")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("tạo pool PostgreSQL: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("kết nối PostgreSQL: %w", err)
	}
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		return fmt.Errorf("migration: %w", err)
	}

	store := repository.NewStore(pool)
	svc, err := service.New(store, clock.System{})
	if err != nil {
		return fmt.Errorf("khởi tạo service: %w", err)
	}

	plan := demoPlan()
	created, skipped, err := seed(ctx, svc, plan, logger)
	if err != nil {
		return err
	}

	fmt.Printf("\n=== KET QUA SEED ===\n")
	fmt.Printf("Da tao: %d | Da co san: %d\n", created, skipped)
	plan.printAccounts()
	fmt.Printf("\nDang nhap: POST /api/v1/auth/dev {\"email\":\"<email>\"}\n")
	fmt.Printf("Chi hoat dong khi IAM_DEV_LOGIN_ENABLED=true.\n")
	return nil
}

// seed chạy kế hoạch tạo cây và tài khoản.
//
// Trả về số bản ghi đã tạo và số bản ghi đã tồn tại sẵn.
func seed(ctx context.Context, svc *service.Service, plan seedPlan, logger *slog.Logger) (created, skipped int, err error) {
	for _, tree := range plan {
		treeID, ceoID, n, s, err := seedTree(ctx, svc, tree, logger)
		if err != nil {
			return created, skipped, err
		}
		created += n
		skipped += s
		if treeID == 0 {
			continue
		}
		_ = ceoID
	}
	return created, skipped, nil
}

// seedTree tạo một cây và các tài khoản bên trong.
//
// Nếu mã cây đã tồn tại thì bỏ qua cây đó, không tạo trùng.
func seedTree(ctx context.Context, svc *service.Service, tree treeSeed, logger *slog.Logger) (treeID int64, ceoID string, created, skipped int, err error) {
	code := strings.ToUpper(strings.TrimSpace(tree.Code))

	existing, err := svc.GetTreeByCode(ctx, code)
	if err == nil {
		logger.Info("cây đã tồn tại, bỏ qua", "code", code, "tree_id", existing.ID)
		return existing.ID, "", 0, 0, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return 0, "", 0, 0, fmt.Errorf("đọc cây %s: %w", code, err)
	}

	treeObj, ceo, err := svc.ProvisionTree(ctx, service.ProvisionTreeInput{
		Code: code,
		Name: tree.Name,
		Root: service.RootUser{
			Email:    tree.CEO.Email,
			FullName: tree.CEO.FullName,
		},
	})
	if err != nil {
		return 0, "", 0, 0, fmt.Errorf("tạo cây %s: %w", code, err)
	}
	logger.Info("đã tạo cây", "code", code, "tree_id", treeObj.ID)
	created++

	// Tạo các nút tổ chức.
	for _, node := range tree.Nodes {
		path := node.Path
		if path == "" {
			path = "t1"
		}
		if _, err := svc.CreateNode(ctx, treeObj.ID, path, node.Name, node.Department); err != nil {
			return treeObj.ID, ceo.ID, created, skipped, fmt.Errorf("tạo nút %s: %w", path, err)
		}
		logger.Info("đã tạo nút", "path", path, "name", node.Name)
		created++
	}

	// Tạo tài khoản còn lại.
	for _, acc := range tree.Accounts {
		id, err := svc.CreateAccount(ctx, service.CreateAccountInput{
			ActorID:          ceo.ID,
			Email:            acc.Email,
			FullName:         acc.FullName,
			Level:            acc.Level,
			Department:       acc.Department,
			OrgPath:          acc.OrgPath,
			ActivateDirectly: true,
		})
		if err != nil {
			if errors.Is(err, domain.ErrConflict) {
				logger.Info("tài khoản đã tồn tại, bỏ qua", "email", acc.Email)
				skipped++
				continue
			}
			return treeObj.ID, ceo.ID, created, skipped, fmt.Errorf("tạo tài khoản %s: %w", acc.Email, err)
		}
		logger.Info("đã tạo tài khoản", "email", acc.Email, "user_id", id.ID, "level", acc.Level)
		created++
	}

	return treeObj.ID, ceo.ID, created, skipped, nil
}
