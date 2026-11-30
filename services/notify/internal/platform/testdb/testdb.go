// Package testdb tạo PostgreSQL riêng cho từng test tích hợp, đã áp dụng migration.
// Cần biến NOTIFY_TEST_ADMIN_URL trỏ tới PostgreSQL có quyền CREATE DATABASE.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/platform/db"
	"github.com/apexfintech/crm/services/notify/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

// New tạo database riêng, trả pool đã migrate. Database được xóa khi test kết thúc.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	adminURL := os.Getenv("NOTIFY_TEST_ADMIN_URL")
	if adminURL == "" {
		t.Skip("bỏ qua test tích hợp: chưa đặt NOTIFY_TEST_ADMIN_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("sinh tên database: %v", err)
	}
	dbName := "notify_test_" + hex.EncodeToString(buf)

	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatalf("kết nối admin: %v", err)
	}
	if _, err := admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", dbName)); err != nil {
		admin.Close()
		t.Fatalf("tạo database test: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", dbName))
		admin.Close()
	})

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("đọc URL admin: %v", err)
	}
	u.Path = "/" + dbName

	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatalf("kết nối database test: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migration: %v", err)
	}
	return pool
}
