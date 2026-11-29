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

	"github.com/apexfintech/crm/services/iam/internal/platform/kafka"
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

func TestReadyHandler_PostgreSQLVaKafkaSanSang(t *testing.T) {
	adminURL := os.Getenv("IAM_TEST_ADMIN_URL")
	brokers := os.Getenv("IAM_TEST_KAFKA_BROKERS")
	if adminURL == "" || brokers == "" {
		t.Skip("bỏ qua test tích hợp: cần đặt IAM_TEST_ADMIN_URL và IAM_TEST_KAFKA_BROKERS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatalf("kết nối PostgreSQL: %v", err)
	}
	defer pool.Close()
	kpub, err := kafka.NewPublisher(brokers)
	if err != nil {
		t.Fatalf("khởi tạo Kafka: %v", err)
	}
	defer kpub.Close()

	handler := readyHandler(pool, kpub)

	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("PostgreSQL và Kafka đang chạy phải trả 200, nhận %d", rec.Code)
	}
}
