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
	"github.com/apexfintech/crm/services/iam/internal/platform/devauth"
	"github.com/apexfintech/crm/services/iam/internal/platform/kafka"
	"github.com/apexfintech/crm/services/iam/internal/platform/leadclient"
	"github.com/apexfintech/crm/services/iam/internal/platform/metrics"
	"github.com/apexfintech/crm/services/iam/internal/platform/notifyclient"
	"github.com/apexfintech/crm/services/iam/internal/platform/relay"
	"github.com/apexfintech/crm/services/iam/internal/platform/secretbox"
	"github.com/apexfintech/crm/services/iam/internal/platform/valkeycache"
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
	tokens, err := httpapi.NewTokenIssuer(cfg.JWTSecret, clk)
	if err != nil {
		return fmt.Errorf("khởi tạo bộ phát token: %w", err)
	}

	// Valkey là tùy chọn. Khi có cấu hình thì IAM ghi bản sao số thứ tự phiên
	// để Gateway/BFF thu hồi phiên tức thì khi nhân sự nghỉ việc
	// (`yeucau.md` §5.4). Khi không có, IAM vẫn chạy bình thường.
	var tokenVersions service.TokenVersionStore
	var capabilityStore service.CapabilityStore
	if cfg.ValkeyAddr != "" {
		cache, err := valkeycache.New(cfg.ValkeyAddr, cfg.ValkeyPassword, cfg.ValkeyDB, cfg.TokenVersionTTL)
		if err != nil {
			return fmt.Errorf("khởi tại cache Valkey: %w", err)
		}
		defer func() {
			if cerr := cache.Close(); cerr != nil {
				logger.Error("đóng kết nối Valkey không thành công", "error", cerr)
			}
		}()
		if err := cache.Ping(startCtx); err != nil {
			return fmt.Errorf("kết nối Valkey: %w", err)
		}
		logger.Info("Valkey đã sẵn sàng", "addr", cfg.ValkeyAddr, "db", cfg.ValkeyDB)
		tokenVersions = cache
		// Bản sao quyền trên Valkey: Gateway/BFF đọc để chặn API theo quyền
		// mà không phải gọi IAM ở mỗi request. Khi quyền thay đổi, IAM ghi
		// lại bản sao mới để việc thu quyền có hiệu lực tức thì.
		capabilityStore = cache
	} else {
		logger.Warn("không cấu hình IAM_VALKEY_ADDR, Gateway sẽ không thu hồi phiên tức thì")
	}

	svc, err := service.NewWithTokenVersions(store, clk, tokenVersions, logger)
	if err != nil {
		return fmt.Errorf("khởi tạo use case: %w", err)
	}
	if capabilityStore != nil {
		svc.SetCapabilityStore(capabilityStore)
	}

	// Cầu nối đọc dữ liệu lead xuyên cây cho System Admin (phiên 38).
	//
	// IAM gọi thẳng vào service Lead qua mạng nội bộ, xác thực bằng credential
	// dùng chung. Cầu nối là tuỳ chọn: thiếu thì các endpoint đọc dữ liệu lead
	// trả lỗi rõ ràng, còn phần còn lại của IAM vẫn chạy bình thường.
	if cfg.LeadsURL != "" && cfg.LeadsInternalToken != "" {
		leadClient, err := leadclient.New(cfg.LeadsURL, cfg.LeadsInternalToken, cfg.LeadsTimeout)
		if err != nil {
			return fmt.Errorf("khởi tạo cầu nối tới dịch vụ Lead: %w", err)
		}
		svc.SetLeadDataReader(leadclient.NewAdapter(leadClient))
		logger.Info("đã gắn cầu nối đọc dữ liệu lead của service Lead", "url", cfg.LeadsURL)
	} else {
		logger.Warn("chưa cấu hình IAM_LEADS_URL và IAM_LEADS_INTERNAL_TOKEN, endpoint đọc dữ liệu lead của System Admin sẽ không dùng được")
	}

	// Cầu nối cấu hình thông báo theo cây cho System Admin (phiên 38).
	//
	// Cùng nguyên tắc với cầu nối tới service Lead: IAM làm cầu nối, service
	// Thông báo giữ quyền sở hữu bảng chính sách.
	if cfg.NotifyURL != "" && cfg.NotifyInternalToken != "" {
		notifyClient, err := notifyclient.New(cfg.NotifyURL, cfg.NotifyInternalToken, cfg.NotifyTimeout)
		if err != nil {
			return fmt.Errorf("khởi tạo cầu nối tới dịch vụ Thông báo: %w", err)
		}
		svc.SetNotifyPolicyReader(notifyclient.NewAdapter(notifyClient))
		logger.Info("đã gắn cầu nối cấu hình thông báo của service Thông báo", "url", cfg.NotifyURL)
	} else {
		logger.Warn("chưa cấu hình IAM_NOTIFY_URL và IAM_NOTIFY_INTERNAL_TOKEN, endpoint cấu hình thông báo của System Admin sẽ không dùng được")
	}
	// Thời gian sống refresh token xoay vòng (`yeucau.md` §5.4).
	if cfg.RefreshTokenTTL > 0 {
		svc.SetRefreshTokenTTL(cfg.RefreshTokenTTL)
	}

	// Đồng bộ bản sao số thứ tự phiên lúc khởi động. Bản ghi Valkey có thời
	// gian sống giới hạn nên có thể đã biến mất trong lúc IAM không chạy.
	if tokenVersions != nil {
		written, failed, err := svc.SyncTokenVersions(startCtx, cfg.TokenVersionSyncLimit)
		if err != nil {
			// Không chặn khởi động: PostgreSQL vẫn là nguồn sự thật.
			logger.Warn("không đồng bộ được token_version lúc khởi động", "error", err)
		} else {
			logger.Info("đã đồng bộ token_version lên Valkey", "written", written, "failed", failed)
		}
	}

	// System Admin: khóa mã hóa bí mật TOTP và bộ phát token riêng.
	//
	// `docs/02` §1.1 yêu cầu JWT issuer của System Admin khác hoàn toàn với
	// tài khoản nghiệp vụ. Khi không bật luồng quản trị, endpoint trả 404.
	var adminTokens *httpapi.AdminTokenIssuer
	if cfg.AdminAuthEnabled {
		box, err := secretbox.New(cfg.AdminTOTPKey)
		if err != nil {
			return fmt.Errorf("khởi tạo khóa mã hóa TOTP: %w", err)
		}
		authenticator, err := service.NewAdminAuthenticator(box, clk)
		if err != nil {
			return fmt.Errorf("khởi tạo xác thực quản trị: %w", err)
		}
		svc.SetAdminAuthenticator(authenticator)
		adminTokens, err = httpapi.NewAdminTokenIssuer(cfg.JWTSecret, clk)
		if err != nil {
			return fmt.Errorf("khởi tạo bộ phát token quản trị: %w", err)
		}
	}

	handler, err := httpapi.NewHandlerWithSession(
		svc, httpapi.NewGoogleVerifier(cfg.GoogleClientID), tokens, logger,
		cfg.DevLoginEnabled, cfg.TrustedProxyHeader,
		cfg.RefreshCookieName, cfg.RefreshCookieSecure,
	)
	if err != nil {
		return fmt.Errorf("khởi tạo handler HTTP: %w", err)
	}
	if adminTokens != nil {
		if err := handler.EnableAdmin(adminTokens, clk); err != nil {
			return fmt.Errorf("bật luồng System Admin: %w", err)
		}
		handler.SetAdminRefreshCookieName(cfg.AdminRefreshCookieName)
		logger.Info("luồng xác thực System Admin đã sẵn sàng")
	}
	if cfg.DevLoginEnabled {
		devauth.Warn(os.Stderr)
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
