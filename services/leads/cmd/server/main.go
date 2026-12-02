// Lệnh server Lead: đọc cấu hình, kết nối PostgreSQL, áp dụng migration, chạy relay outbox sang Kafka,
// phục vụ API /api/v1/leads và /healthz, /readyz.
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

	"github.com/apexfintech/crm/services/leads/internal/crypto"
	"github.com/apexfintech/crm/services/leads/internal/platform/clock"
	"github.com/apexfintech/crm/services/leads/internal/platform/config"
	"github.com/apexfintech/crm/services/leads/internal/platform/db"
	"github.com/apexfintech/crm/services/leads/internal/platform/kafka"
	"github.com/apexfintech/crm/services/leads/internal/platform/metrics"
	// Đặt tên khác `pool` vì biến `pool` trong hàm run đã là pool PostgreSQL.
	poolgrpc "github.com/apexfintech/crm/services/leads/internal/platform/pool"
	"github.com/apexfintech/crm/services/leads/internal/platform/relay"
	"github.com/apexfintech/crm/services/leads/internal/repository"
	"github.com/apexfintech/crm/services/leads/internal/service"
	"github.com/apexfintech/crm/services/leads/internal/transport/httpapi"
	"github.com/apexfintech/crm/services/leads/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "leads")
	if err := run(logger); err != nil {
		logger.Error("dịch vụ Lead dừng lỗi", "error", err)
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
		return fmt.Errorf("kết nối Kafka: %w", err)
	}
	// Topic Lead: 3 phân vùng, 1 bản sao vì môi trường phát triển chỉ có một broker.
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
	// Nhật ký kiểm toán KHÔNG đi qua Kafka. Bảng `outbox_audit_events` được đọc
	// trực tiếp bởi crate Rust `apex-audit-rs` (đường ống PostgreSQL → ClickHouse
	// không có chặng trung gian). Xem `docs/11-audit-pipeline.md`.

	clk := clock.System{}
	cipher, err := crypto.NewCipher(cfg.PhoneEncKey)
	if err != nil {
		return fmt.Errorf("khởi tạo bộ mã hóa SĐT: %w", err)
	}
	indexer, err := crypto.NewBlindIndexer(cfg.PhoneHMACKey)
	if err != nil {
		return fmt.Errorf("khởi tạo chỉ mục SĐT: %w", err)
	}
	masker, err := crypto.NewMasker(cfg.PhoneMaskPrefix, cfg.PhoneMaskSuffix, cfg.PhoneMask)
	if err != nil {
		return fmt.Errorf("khởi tạo bộ che SĐT: %w", err)
	}
	svc, err := service.New(store, clk, cipher, indexer, masker)
	if err != nil {
		return fmt.Errorf("khởi tạo use case: %w", err)
	}

	// Consumer nghe sự kiện nhân sự nghỉ việc của IAM.
	//
	// Khi nhân sự nghỉ việc, data của họ không bị xoá cũng không bị đẩy ngay về
	// kho số. Data chuyển sang trạng thái treo ORPHAN_HOLD, vẫn neo tại nhánh
	// của nhân sự đó, để cấp trên quyết định bàn giao (`yeucau.md` §2.4.4).
	//
	// Consumer chạy trong tiến trình của service Lead, không phải tiến trình
	// riêng, vì nó dùng chung kết nối PostgreSQL với phần CRUD.
	orphanConsumer, err := kafka.NewConsumer(cfg.KafkaBrokers,
		func(ctx context.Context, ev *kafka.DeactivationEvent) error {
			n, err := svc.MarkOrphanHold(ctx, ev.TreeID, ev.UserID, ev.OrgPath)
			if err != nil {
				return err
			}
			if n > 0 {
				logger.Info("đã treo data của nhân sự nghỉ việc",
					"user_id", ev.UserID, "so_lead", n)
			}
			return nil
		}, logger)
	if err != nil {
		return fmt.Errorf("khởi tạo consumer nghỉ việc: %w", err)
	}
	defer orphanConsumer.Close()
	go func() {
		if err := orphanConsumer.Run(ctx); err != nil {
			logger.Error("consumer nghỉ việc dừng lỗi", "error", err)
		}
	}()
	logger.Info("consumer nghỉ việc đã sẵn sàng", "topic", kafka.TopicIAMUserDeactivated)
	// Chèn danh mục trạng thái và luật SLA mặc định.
	//
	// `yeucau.md` §3.4.B và §3.4.C yêu cầu danh mục trạng thái và luật SLA phải có
	// sẵn. Không có bước này thì bảng `statuses` rỗng, và công cụ SLA không JOIN
	// được nên không hẹn giờ được cho lead nào.
	soTrangThai, soLuat, err := svc.Bootstrap(startCtx)
	if err != nil {
		return fmt.Errorf("chèn dữ liệu danh mục mặc định: %w", err)
	}
	if soTrangThai > 0 || soLuat > 0 {
		logger.Info("đã chèn dữ liệu danh mục mặc định", "trang_thai", soTrangThai, "luat_sla", soLuat)
	}
	verifier, err := httpapi.NewTokenVerifier(cfg.JWTSecret, clk)
	if err != nil {
		return fmt.Errorf("khởi tạo bộ xác minh token: %w", err)
	}
	handler, err := httpapi.NewHandler(svc, verifier, logger)
	if err != nil {
		return fmt.Errorf("khởi tạo handler HTTP: %w", err)
	}
	// Credential nội bộ cho endpoint quản trị (đọc dữ liệu cây cho System Admin).
	//
	// Không bắt buộc: thiếu thì các endpoint nội bộ trả 401, phần còn lại của
	// dịch vụ vẫn chạy bình thường.
	if cfg.InternalToken != "" {
		handler.WithInternalToken(cfg.InternalToken)
		logger.Info("đã gắn credential nội bộ cho endpoint quản trị")
	} else {
		logger.Warn("chưa cấu hình LEADS_INTERNAL_TOKEN, endpoint quản trị nội bộ sẽ không dùng được")
	}

	// Cầu nối tới động cơ kho số Rust.
	//
	// Động cơ kho số là phụ thuộc tuỳ chọn: nếu chưa cấu hình thì service Lead
	// vẫn phục vụ CRUD lead, trạng thái, SLA và khách hàng bình thường, còn
	// các endpoint kho số trả lỗi rõ ràng.
	if cfg.PoolGRPCAddr != "" {
		poolClient, err := poolgrpc.New(cfg.PoolGRPCAddr, 5*time.Second)
		if err != nil {
			return fmt.Errorf("khởi tạo cầu nối động cơ kho số: %w", err)
		}
		defer poolClient.Close()
		handler.WithPool(poolClient)
		logger.Info("đã gắn cầu nối động cơ kho số", "addr", cfg.PoolGRPCAddr)
	} else {
		logger.Warn("chưa cấu hình LEADS_POOL_GRPC_ADDR, các endpoint kho số sẽ không dùng được")
	}

	// Động cơ tra cứu nhật ký kiểm toán trên ClickHouse.
	//
	// Cũng là phụ thuộc tuỳ chọn: nếu chưa cấu hình thì Trình khám phá Nhật ký
	// trả lỗi rõ ràng, còn phần còn lại của dịch vụ vẫn chạy bình thường.
	if cfg.ClickHouseURL != "" {
		auditReader, err := repository.NewAuditReader(
			cfg.ClickHouseURL,
			cfg.ClickHouseUser,
			cfg.ClickHousePassword,
			cfg.ClickHouseDatabase,
		)
		if err != nil {
			return fmt.Errorf("khởi tạo động cơ tra cứu nhật ký kiểm toán: %w", err)
		}
		svc.WithAuditReader(auditReader)
		logger.Info("đã gắn động cơ tra cứu nhật ký kiểm toán",
			"url", cfg.ClickHouseURL, "database", cfg.ClickHouseDatabase)
	} else {
		logger.Warn("chưa cấu hình AUDIT_CLICKHOUSE_URL, Trình khám phá Nhật ký sẽ không dùng được")
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.NewRouter(handler, readyHandler(pool, kpub), logger, store, metrics.New()),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("Lead lắng nghe", "addr", cfg.HTTPAddr)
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
	logger.Info("Lead đã tắt")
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
