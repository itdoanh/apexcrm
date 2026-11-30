// Package db chứa hạ tầng kết nối PostgreSQL dùng chung cho service Thông báo.
package db

import (
	"context"
	"fmt"
	"io/fs"
	"sort"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Migrate áp dụng các file *.sql chưa chạy, theo thứ tự tên file.
// Toàn bộ quá trình nằm trong một transaction và có advisory lock,
// nên nhiều instance khởi động cùng lúc không chạy trùng migration.
func Migrate(ctx context.Context, pool *pgxpool.Pool, files fs.FS) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("mở transaction migration: %w", err)
	}
	// Sau khi Commit thành công, Rollback trả lỗi ErrTxClosed và được bỏ qua có chủ đích.
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('apexcrm_notify_migrate'))`); err != nil {
		return fmt.Errorf("lấy khóa migration: %w", err)
	}
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`); err != nil {
		return fmt.Errorf("tạo bảng schema_migrations: %w", err)
	}

	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return fmt.Errorf("liệt kê file migration: %w", err)
	}
	sort.Strings(names)

	for _, name := range names {
		var applied bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name,
		).Scan(&applied); err != nil {
			return fmt.Errorf("kiểm tra migration %s: %w", name, err)
		}
		if applied {
			continue
		}

		body, err := fs.ReadFile(files, name)
		if err != nil {
			return fmt.Errorf("đọc migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("chạy migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			return fmt.Errorf("ghi nhận migration %s: %w", name, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migration: %w", err)
	}
	return nil
}
