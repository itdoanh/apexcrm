// Lệnh server IAM: đọc cấu hình, kết nối PostgreSQL, áp dụng migration, phục vụ API và /healthz, /readyz.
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

	"github.com/apexfintech/crm/services/iam/internal/platform/clock"
	"github.com/apexfintech/crm/services/iam/internal/platform/config"
	"github.com/apexfintech/crm/services/iam/internal/platform/db"
	"github.com/apexfintech/crm/services/iam/internal/platform/kafka"
	"github.com/apexfintech/crm/services/iam/internal/platform/metrics"
	"github.com/apexfintech/crm/services/iam/internal/platform/relay"
	"github.com/apexfintech/crm/services/iam/internal/repository"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/apexfintech/crm/services/iam/internal/transport/httpapi"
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
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(startCtx, cfg.DatabaseURL)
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

	kpub, err := kafka.NewPublisher(cfg.KafkaBrokers)
	if err != nil {
		return fmt.Errorf("khởi tạo Kafka: %w", err)
	}
	defer kpub.Close()
	if err := kpub.Ping(startCtx); err != nil {
		return err
	}
	// Ba topic IAM, 3 phân vùng, 1 bản sao vì môi trường phát triển chỉ có một broker.
	if err := kpub.EnsureTopics(startCtx, service.EventTopics(), 3, 1); err != nil {
		return fmt.Errorf("tạo topic Kafka: %w", err)
	}
	logger.Info("Kafka đã sẵn sàng", "brokers", cfg.KafkaBrokers)

	store := repository.NewStore(pool)
	go func() {
		err := relay.Run(ctx, store, kpub.Publish, relay.Config{BatchSize: 100, Interval: time.Second}, logger)
		if err != nil {
			logger.Error("relay outbox dừng lỗi", "error", err)
		}
	}()

	clk := clock.System{}
	svc, err := service.New(store, clk)
	if err != nil {
		return fmt.Errorf("khởi tạo use case: %w", err)
	}
	tokens, err := httpapi.NewTokenIssuer(cfg.JWTSecret, clk)
	if err != nil {
		return fmt.Errorf("khởi tạo bộ phát token: %w", err)
	}
	handler, err := httpapi.NewHandler(svc, httpapi.NewGoogleVerifier(cfg.GoogleClientID), tokens, logger)
	if err != nil {
		return fmt.Errorf("khởi tạo handler HTTP: %w", err)
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.NewRouter(handler, readyHandler(pool, kpub), logger, metrics.New()),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("IAM lắng nghe", "addr", cfg.HTTPAddr)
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

func readyHandler(pool *pgxpool.Pool, kpub *kafka.Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			http.Error(w, "PostgreSQL chưa sẵn sàng", http.StatusServiceUnavailable)
			return
		}
		if err := kpub.Ping(ctx); err != nil {
			http.Error(w, "Kafka chưa sẵn sàng", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}
