// Package config đọc và kiểm tra cấu hình Gateway/BFF từ biến môi trường khi khởi động.
//
// Gateway/BFF là tầng edge của hệ thống (`yeucau.md` §7.1 dòng 1). Nó làm
// đúng 6 việc được ghi ở `docs/06` §1.2 Phân hệ 1: xác thực token, giới hạn
// tần suất, định tuyến tới service đúng, tách cổng Admin/Business, ghi tầng 1
// audit telemetry, và phục vụ số đo Prometheus.
//
// Cấu hình không chứa bí mật thật: khóa ký token dùng chung với IAM nằm trong
// biến môi trường, không ghi vào file cấu hình.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	// defaultHTTPAddr là địa chỉ lắng nghe khi không cấu hình.
	defaultHTTPAddr = "127.0.0.1:8080"
	// minJWTSecretLength là độ dài tối thiểu của khóa ký token.
	//
	// Khóa dùng chung với IAM (HS256). Thư viện JWT không có giới hạn cứng nhưng
	// khóa ngắn thì brute force được trong thời gian thực tế.
	minJWTSecretLength = 32
	// defaultRateLimitPerMinute là ngưỡng mặc định cho mỗi người dùng mỗi phút.
	defaultRateLimitPerMinute = 120
	// defaultRateLimitBurst là số request cho phép dồn lại trong một lần.
	defaultRateLimitBurst = 30
	// defaultUpstreamTimeout là thời gian chờ tối đa cho một request tới service phía sau.
	defaultUpstreamTimeout = 30 * time.Second
	// defaultTokenVersionTTL là thời gian sống của bản ghi token_version trong Valkey.
	//
	// Token đăng nhập sống 15 phút. TTL dài hơn hạn token một chút để bản ghi
	// không biến mất giữa chừng, nhưng đủ ngắn để Valkey không phình to.
	defaultTokenVersionTTL = 30 * time.Minute
)

// Upstream là một service phía sau mà Gateway/BFF chuyển tiếp request.
type Upstream struct {
	// Name là tên gọi trong nhật ký và số đo Prometheus.
	Name string
	// Address là địa chỉ `host:port` của service.
	Address string
}

// Config là cấu hình của Gateway/BFF.
type Config struct {
	// HTTPAddr là địa chỉ lắng nghe HTTP.
	HTTPAddr string

	// JWTSecret là khóa dùng chung với IAM để xác minh access token (HS256).
	JWTSecret string

	// ValkeyAddr là địa chỉ Valkey (host:port) dùng cho rate limit và
	// danh sách token bị thu hồi.
	ValkeyAddr string
	// ValkeyPassword là mật khẩu Valkey. Rỗng nghĩa là không cần mật khẩu.
	ValkeyPassword string
	// ValkeyDB là chỉ số database của Valkey.
	//
	// Ghi chú: dùng chung database với Notify có thể gây va chạm tên key.
	// Gateway dùng tiền tố key `gw:` nên không đụng, nhưng tách database vẫn
	// là lựa chọn an toàn hơn cho môi trường thật.
	ValkeyDB int

	// RateLimitPerMinute là ngưỡng request mỗi phút cho mỗi người dùng.
	//
	// 0 nghĩa là tắt giới hạn tần suất.
	RateLimitPerMinute int
	// RateLimitBurst là số request cho phép dồn lại.
	RateLimitBurst int

	// Upstreams là danh sách service phía sau, theo thứ tự ưu tiên khớp tiền tố.
	Upstreams []Upstream
	// UpstreamTimeout là thời gian chờ tối đa cho một request tới service phía sau.
	UpstreamTimeout time.Duration

	// TokenVersionTTL là thời gian sống của bản ghi token_version trong Valkey.
	TokenVersionTTL time.Duration

	// TrustedProxyHeader cho biết header nào chứa IP client thật.
	//
	// Rỗng nghĩa là lấy từ `RemoteAddr`. Chỉ bật khi Gateway nằm sau reverse
	// proxy tin cậy (Nginx trong compose hiện tại).
	TrustedProxyHeader string

	// RequireTokenVersion bật kiểm tra token_version trong Valkey.
	//
	// Cơ chế này cho phép đăng xuất lập tức khi HR chuyển nhân sự sang
	// INACTIVE (`yeucau.md` §5.4).
	RequireTokenVersion bool
}

// Load đọc cấu hình qua hàm lookup (thường là os.Getenv).
//
// Thiếu biến bắt buộc hoặc sai định dạng thì trả lỗi tiếng Việt, để lỗi hiện
// ra lúc khởi động chứ không phải lúc có request.
func Load(lookup func(string) string) (Config, error) {
	cfg := Config{
		HTTPAddr:           strings.TrimSpace(lookup("GATEWAY_HTTP_ADDR")),
		JWTSecret:          lookup("GATEWAY_JWT_SECRET"),
		ValkeyAddr:         strings.TrimSpace(lookup("GATEWAY_VALKEY_ADDR")),
		ValkeyPassword:     lookup("GATEWAY_VALKEY_PASSWORD"),
		TrustedProxyHeader: strings.TrimSpace(lookup("GATEWAY_TRUSTED_PROXY_HEADER")),
	}

	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = defaultHTTPAddr
	}
	if len(cfg.JWTSecret) < minJWTSecretLength {
		return Config{}, fmt.Errorf("GATEWAY_JWT_SECRET phải có ít nhất %d ký tự", minJWTSecretLength)
	}
	if cfg.ValkeyAddr == "" {
		return Config{}, errors.New("thiếu biến môi trường GATEWAY_VALKEY_ADDR")
	}

	db, err := parseNonNegative("GATEWAY_VALKEY_DB", lookup("GATEWAY_VALKEY_DB"))
	if err != nil {
		return Config{}, err
	}
	cfg.ValkeyDB = db

	perMinute, err := parseNonNegative("GATEWAY_RATE_LIMIT_PER_MINUTE", lookup("GATEWAY_RATE_LIMIT_PER_MINUTE"))
	if err != nil {
		return Config{}, err
	}
	if perMinute == 0 {
		perMinute = defaultRateLimitPerMinute
	}
	cfg.RateLimitPerMinute = perMinute

	burst, err := parseNonNegative("GATEWAY_RATE_LIMIT_BURST", lookup("GATEWAY_RATE_LIMIT_BURST"))
	if err != nil {
		return Config{}, err
	}
	if burst == 0 {
		burst = defaultRateLimitBurst
	}
	cfg.RateLimitBurst = burst

	timeoutMS, err := parsePositive("GATEWAY_UPSTREAM_TIMEOUT_MS", lookup("GATEWAY_UPSTREAM_TIMEOUT_MS"))
	if err != nil {
		return Config{}, err
	}
	if timeoutMS == 0 {
		cfg.UpstreamTimeout = defaultUpstreamTimeout
	} else {
		cfg.UpstreamTimeout = time.Duration(timeoutMS) * time.Millisecond
	}

	versionTTL, err := parsePositive("GATEWAY_TOKEN_VERSION_TTL_SECONDS", lookup("GATEWAY_TOKEN_VERSION_TTL_SECONDS"))
	if err != nil {
		return Config{}, err
	}
	if versionTTL == 0 {
		cfg.TokenVersionTTL = defaultTokenVersionTTL
	} else {
		cfg.TokenVersionTTL = time.Duration(versionTTL) * time.Second
	}

	requireVersion, err := parseBool("GATEWAY_REQUIRE_TOKEN_VERSION", lookup("GATEWAY_REQUIRE_TOKEN_VERSION"))
	if err != nil {
		return Config{}, err
	}
	cfg.RequireTokenVersion = requireVersion

	upstreams, err := loadUpstreams(lookup)
	if err != nil {
		return Config{}, err
	}
	cfg.Upstreams = upstreams

	return cfg, nil
}

// loadUpstreams đọc địa chỉ của các service phía sau từ biến môi trường.
//
// Bảng định tuyến (đường dẫn nào tới service nào) là quy tắc nghiệp vụ nằm
// cố định trong mã, xem `internal/domain/route.go`. Biến môi trường chỉ cung
// cấp *địa chỉ*, để có thể đổi host/cổng theo môi trường mà không sửa code.
//
// Định dạng: `GATEWAY_UPSTREAM_IAM`, `GATEWAY_UPSTREAM_LEADS`,
// `GATEWAY_UPSTREAM_NOTIFY` chứa `host:port`. Danh sách service không bắt buộc
// phải đầy đủ: thiếu dịch vụ nào thì route tới dịch vụ đó trả lỗi 503 rõ ràng
// thay vì âm thầm chuyển tiếp sai nơi.
func loadUpstreams(lookup func(string) string) ([]Upstream, error) {
	var result []Upstream
	for _, spec := range []struct {
		name string
		env  string
	}{
		{"iam", "GATEWAY_UPSTREAM_IAM"},
		{"leads", "GATEWAY_UPSTREAM_LEADS"},
		{"notify", "GATEWAY_UPSTREAM_NOTIFY"},
	} {
		address := strings.TrimSpace(lookup(spec.env))
		if address == "" {
			continue
		}
		result = append(result, Upstream{Name: spec.name, Address: address})
	}
	if len(result) == 0 {
		return nil, errors.New("thiếu địa chỉ service phía sau: cần ít nhất GATEWAY_UPSTREAM_IAM, GATEWAY_UPSTREAM_LEADS hoặc GATEWAY_UPSTREAM_NOTIFY")
	}
	return result, nil
}

// parseNonNegative đọc số nguyên không âm. Chuỗi rỗng trả 0.
func parseNonNegative(name, raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s phải là số nguyên không âm", name)
	}
	return n, nil
}

// parsePositive đọc số nguyên dương. Chuỗi rỗng trả 0.
func parsePositive(name, raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s phải là số nguyên dương", name)
	}
	return n, nil
}

// parseBool đọc giá trị boolean. Giá trị được chấp nhận: "1", "true", "yes", "on".
func parseBool(name, raw string) (bool, error) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	switch raw {
	case "":
		return false, nil
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("%s phải là giá trị boolean (1/0, true/false, yes/no, on/off)", name)
	}
}
