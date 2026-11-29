package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRun_ThieuIAMDatabaseURLBiTuChoi(t *testing.T) {
	t.Setenv("IAM_DATABASE_URL", "")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	err := run(logger)
	if err == nil || !strings.Contains(err.Error(), "IAM_DATABASE_URL") {
		t.Fatalf("phải báo thiếu IAM_DATABASE_URL, nhận lỗi: %v", err)
	}
}

func TestReadyHandler_PostgreSQLSanSang(t *testing.T) {
	adminURL := os.Getenv("IAM_TEST_ADMIN_URL")
	if adminURL == "" {
		t.Skip("bỏ qua test tích hợp: chưa đặt IAM_TEST_ADMIN_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatalf("kết nối PostgreSQL: %v", err)
	}

	handler := readyHandler(pool)

	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("PostgreSQL đang chạy phải trả 200, nhận %d", rec.Code)
	}

	pool.Close()
	rec = httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("pool đã đóng phải trả 503, nhận %d", rec.Code)
	}
}
