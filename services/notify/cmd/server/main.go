// Lệnh server Thông báo: đọc cấu hình, kết nối PostgreSQL và Valkey, áp dụng migration,
// chạy relay outbox sang Kafka, phục vụ API Trung tâm Thông báo và kênh WebSocket.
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

	"github.com/apexfintech/crm/services/notify/internal/platform/clock"
	"github.com/apexfintech/crm/services/notify/internal/platform/config"
	"github.com/apexfintech/crm/services/notify/internal/platform/db"
	"github.com/apexfintech/crm/services/notify/internal/platform/kafka"
	"github.com/apexfintech/crm/services/notify/internal/platform/metrics"
	"github.com/apexfintech/crm/services/notify/internal/platform/relay"
	"github.com/apexfintech/crm/services/notify/internal/platform/valkeycache"
	"github.com/apexfintech/crm/services/notify/internal/platform/wshub"
	"github.com/apexfintech/crm/services/notify/internal/repository"
	"github.com/apexfintech/crm/services/notify/internal/service"
	"github.com/apexfintech/crm/services/notify/internal/transport/httpapi"
	"github.com/apexfintech/crm/services/notify/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "notify")
	if err := run(logger); err != nil {
		logger.Error("dịch vụ Thông báo dừng lỗi", "error", err)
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

	cache, err := valkeycache.New(cfg.ValkeyAddr, cfg.ValkeyPassword, cfg.ValkeyDB, cfg.BadgeTTL)
	if err != nil {
		return fmt.Errorf("khởi tạo cache Valkey: %w", err)
	}
	defer func() {
		if cerr := cache.Close(); cerr != nil {
			logger.Error("đóng kết nối Valkey không thành công", "lỗi", cerr)
		}
	}()
	if err := cache.Ping(startCtx); err != nil {
		return fmt.Errorf("kết nối Valkey: %w", err)
	}
	logger.Info("Valkey đã sẵn sàng", "addr", cfg.ValkeyAddr)

	kpub, err := kafka.NewPublisher(cfg.KafkaBrokers)
	if err != nil {
		return fmt.Errorf("khởi tạo Kafka: %w", err)
	}
	defer kpub.Close()
	if err := kpub.Ping(startCtx); err != nil {
		return fmt.Errorf("kết nối Kafka: %w", err)
	}
	// Topic thông báo: 3 phân vùng, 1 bản sao vì môi trường phát triển chỉ có một broker.
	if err := kpub.EnsureTopics(startCtx, []string{service.TopicNotifications}, 3, 1); err != nil {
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
	svc, err := service.New(store, clk, cache)
	if err != nil {
		return fmt.Errorf("khởi tạo use case: %w", err)
	}
	hub := wshub.New(logger)
	// Hub đẩy thông báo tức thời tới phiên WebSocket của người nhận.
	svc.SetPushSender(hub)

	// Consumer Kafka nghe sự kiện nguồn: data mới tới hàng đợi, data được tự
	// động chia, cảnh báo SLA, data bị thu hồi về kho và yêu cầu đặt mật khẩu
	// của nhân sự. Trước đây phần này nằm ở crate Rust `apex-notify-rs`; nay
	// Phân hệ 7 gộp về 100% Go.
	//
	// Consumer chạy trong một vòng lặp giám sát: nếu nó dừng vì lỗi không lường
	// trước được (ví dụ broker đổi cấu hình, client hỏng), tiến trình phải tự
	// dựng lại consumer thay vì để thông báo im lặng mãi mãi.
	go func() {
		for {
			if ctx.Err() != nil {
				return
			}
			consumer, err := kafka.NewConsumer(cfg.KafkaBrokers, func(ctx context.Context, ev *kafka.SourceEvent) error {
				_, err := svc.HandleSourceEvent(ctx, service.SourceEvent{
					EventType:       ev.EventType,
					EventCode:       ev.EventCode,
					RecipientUserID: ev.RecipientUserID,
					OrgPath:         ev.OrgPath,
					TreeID:          ev.TreeID,
					Data:            ev.Data,
					ActionURL:       ev.ActionURL,
				})
				return err
			}, logger)
			if err != nil {
				logger.Error("khởi tạo consumer Kafka lỗi", "error", err)
				if !sleepCtx(ctx, 3*time.Second) {
					return
				}
				continue
			}
			if err := consumer.Ping(ctx); err != nil {
				logger.Error("kết nối Kafka consumer lỗi", "error", err)
				consumer.Close()
				if !sleepCtx(ctx, 3*time.Second) {
					return
				}
				continue
			}
			err = consumer.Run(ctx)
			consumer.Close()
			if ctx.Err() != nil {
				return
			}
			logger.Error("consumer thông báo dừng lỗi, sẽ khởi động lại", "error", err)
			if !sleepCtx(ctx, 3*time.Second) {
				return
			}
		}
	}()

	// Bộ gom tin chạy nền, gom sự kiện chờ gom thành thông báo tổng hợp.
	go func() {
		if err := svc.RunDigestAggregator(ctx, logger); err != nil {
			logger.Error("bộ gom tin dừng lỗi", "error", err)
		}
	}()
	logger.Info("bộ gom tin đã sẵn sàng", "chu_ky", service.DigestInterval)

	verifier, err := httpapi.NewTokenVerifier(cfg.JWTSecret, clk)
	if err != nil {
		return fmt.Errorf("khởi tạo bộ xác minh token: %w", err)
	}
	handler, err := httpapi.NewHandler(svc, verifier, logger)
	if err != nil {
		return fmt.Errorf("khởi tạo handler HTTP: %w", err)
	}
	// Credential nội bộ cho endpoint quản trị của System Admin.
	//
	// Rỗng nghĩa là các endpoint này trả 401 cho mọi request. Đó là trạng thái
	// an toàn: không có credential thì không có đường nào vào được tầng quản trị.
	handler.WithInternalToken(cfg.InternalToken)
	if cfg.InternalToken == "" {
		logger.Warn("chưa cấu hình NOTIFY_INTERNAL_TOKEN, endpoint quản trị của System Admin sẽ không dùng được")
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.NewRouter(handler, readyHandler(pool, cache, kpub), logger, hub, metrics.New()),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("Thông báo lắng nghe", "addr", cfg.HTTPAddr)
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
	logger.Info("Thông báo đã tắt")
	return nil
}

// sleepCtx chờ trong khoảng thời gian đã cho, hoặc tới khi ctx bị hủy.
//
// Trả về false nếu ctx bị hủy trong lúc chờ.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func readyHandler(pool *pgxpool.Pool, cache *valkeycache.Client, kpub *kafka.Publisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			http.Error(w, "PostgreSQL chưa sẵn sàng", http.StatusServiceUnavailable)
			return
		}
		if err := cache.Ping(ctx); err != nil {
			http.Error(w, "Valkey chưa sẵn sàng", http.StatusServiceUnavailable)
			return
		}
		if err := kpub.Ping(ctx); err != nil {
			http.Error(w, "Kafka chưa sẵn sàng", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}
