// Lệnh server Gateway/BFF: đọc cấu hình, kết nối Valkey, phục vụ API và /healthz, /readyz.
//
// Gateway/BFF là tầng edge của hệ thống (`yeucau.md` §7.1 dòng 1). Nó nhận
// mọi request `/api/v1/` từ Web App qua Nginx, kiểm tra token, giới hạn tần
// suất, rồi chuyển tiếp tới service phía sau đúng theo bảng định tuyến.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/apexfintech/crm/services/gateway-bff/internal/domain"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/config"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/metrics"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/valkeycache"
	"github.com/apexfintech/crm/services/gateway-bff/internal/transport/httpapi"
)

func main() {
	// Cờ `-healthcheck` phục vụ healthcheck của Docker.
	//
	// Image chạy trên distroless nên không có `wget` hay `curl`. Cờ này cho
	// container tự kiểm tra endpoint `/healthz` của chính nó.
	//
	// `flag` phải được khai báo trước `flag.Parse()` và trước khi đọc cấu
	// hình, vì lệnh healthcheck không cần cấu hình đầy đủ.
	healthcheck := flag.Bool("healthcheck", false, "kiểm tra sức khoẻ dịch vụ rồi thoát")
	flag.Parse()

	if *healthcheck {
		if err := kiemTraSucKhoe(); err != nil {
			fmt.Fprintln(os.Stderr, "sức khoẻ: không tốt:", err)
			os.Exit(1)
		}
		fmt.Println("sức khoẻ: tốt")
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", "gateway")
	if err := run(logger); err != nil {
		logger.Error("dịch vụ Gateway dừng lỗi", "error", err)
		os.Exit(1)
	}
}

// kiemTraSucKhoe gọi endpoint `/healthz` của chính Gateway.
//
// Địa chỉ lấy từ biến môi trường `GATEWAY_HTTP_ADDR` nếu có, mặc định là
// `127.0.0.1:8080` vì lệnh healthcheck chạy bên trong container.
func kiemTraSucKhoe() error {
	addr := os.Getenv("GATEWAY_HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	// Địa chỉ trong biến môi trường có dạng `0.0.0.0:8080`. Khi tự kiểm tra
	// trong container thì phải gọi vào loopback, không gọi vào `0.0.0.0`.
	if host, port, ok := strings.Cut(addr, ":"); ok && (host == "0.0.0.0" || host == "") {
		addr = "127.0.0.1:" + port
	}

	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("mã trạng thái %d", resp.StatusCode)
	}
	return nil
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cache, err := valkeycache.New(cfg.ValkeyAddr, cfg.ValkeyPassword, cfg.ValkeyDB, cfg.TokenVersionTTL)
	if err != nil {
		return fmt.Errorf("khởi tạo client Valkey: %w", err)
	}
	defer func() { _ = cache.Close() }()
	if err := cache.Ping(startCtx); err != nil {
		return fmt.Errorf("kết nối Valkey: %w", err)
	}
	logger.Info("Valkey đã sẵn sàng", "addr", cfg.ValkeyAddr, "db", cfg.ValkeyDB)

	limiter, err := valkeycache.NewRateLimiter(cache, int64(cfg.RateLimitPerMinute), int64(cfg.RateLimitBurst), time.Minute)
	if err != nil {
		return fmt.Errorf("khởi tạo bộ giới hạn tần suất: %w", err)
	}

	addresses := make(map[string]string, len(cfg.Upstreams))
	for _, u := range cfg.Upstreams {
		addresses[u.Name] = u.Address
	}
	routes := domain.BuildRoutes(domain.RouteSpecs, addresses)
	router, err := domain.NewRouter(routes)
	if err != nil {
		return fmt.Errorf("khởi tạo bảng định tuyến: %w", err)
	}

	tokens, err := httpapi.NewTokenVerifier(cfg.JWTSecret, time.Now)
	if err != nil {
		return fmt.Errorf("khởi tạo bộ xác minh token: %w", err)
	}

	m := metrics.New()
	handler, err := httpapi.NewHandlerWithCapabilities(
		router,
		tokens,
		limiter,
		cache,
		cache,
		logger,
		m,
		cfg.RequireTokenVersion,
		cfg.TrustedProxyHeader,
	)
	if err != nil {
		return fmt.Errorf("khởi tạo handler HTTP: %w", err)
	}

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.NewRouter(
			handler,
			router,
			readyHandler(cache),
			logger,
			m,
			cfg.TrustedProxyHeader,
		),
		ReadHeaderTimeout: 5 * time.Second,
		// Timeout chuyển tiếp: Gateway không giữ kết nối mở vô hạn với service
		// phía sau. Giá trị này khớp với `GATEWAY_UPSTREAM_TIMEOUT_MS`.
		WriteTimeout: cfg.UpstreamTimeout + 10*time.Second,
		IdleTimeout:  120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("Gateway lắng nghe",
			"addr", cfg.HTTPAddr,
			"gioi_han_tan_suat", cfg.RateLimitPerMinute,
			"khoi_phong_toi_thu_hoi", cfg.RequireTokenVersion)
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
	logger.Info("Gateway đã tắt")
	return nil
}

// readyHandler kiểm tra các phụ thuộc mà Gateway cần để phục vụ request.
//
// Gateway không dùng PostgreSQL hay Kafka, nên chỉ kiểm tra Valkey: đó là
// phụ thuộc duy nhất mà Gateway dùng trong đường xử lý request.
func readyHandler(cache *valkeycache.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := cache.Ping(ctx); err != nil {
			http.Error(w, "Valkey chưa sẵn sàng", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}
