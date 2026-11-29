// Lệnh server IAM: kết nối PostgreSQL, áp dụng migration, phục vụ /healthz và /readyz.
// Endpoint nghiệp vụ chưa mở vì lớp xác thực (Google OAuth, JWT) chưa hoàn thành.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/platform/db"
	"github.com/apexfintech/crm/services/iam/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "iam")
	if err := run(logger); err != nil {
		logger.Error("dịch vụ IAM dừng lỗi", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	dbURL := os.Getenv("IAM_DATABASE_URL")
	if dbURL == "" {
		return errors.New("thiếu biến môi trường IAM_DATABASE_URL")
	}
	addr := os.Getenv("IAM_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(startCtx, dbURL)
	if err != nil {
		return fmt.Errorf("tạo pool PostgreSQL: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(startCtx); err != nil {
		return fmt.Errorf("kết nối PostgreSQL: %w", err)
	}
	if err := db.Migrate(startCtx, pool, migrations.FS); err != nil {
		return fmt.Errorf("migration: %w", err)
	}
	logger.Info("migration đã áp dụng xong")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", readyHandler(pool))

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("IAM lắng nghe", "addr", addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("máy chủ HTTP: %w", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelShutdown()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("tắt máy chủ HTTP: %w", err)
		}
	}
	logger.Info("IAM đã tắt")
	return nil
}

func readyHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			http.Error(w, "PostgreSQL chưa sẵn sàng", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}
