// Package config đọc và kiểm tra cấu hình Trung tâm Thông báo từ biến môi trường khi khởi động.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHTTPAddr    = "127.0.0.1:8083"
	minJWTSecretLength = 32
	// defaultBadgeTTL là thời gian sống của bộ đếm chưa đọc trong Valkey.
	// Cache tự hết hạn để tránh phải xoá thủ công khi người dùng bị khoá.
	defaultBadgeTTL = 30 * time.Minute
)

// Config là cấu hình của dịch vụ Thông báo.
type Config struct {
	// DatabaseURL trỏ tới database riêng `apexcrm_notify`.
	DatabaseURL string
	HTTPAddr    string
	// JWTSecret là khóa dùng chung với IAM để xác minh access token (HS256).
	JWTSecret string
	// ValkeyAddr là địa chỉ Valkey/Redis cho cache badge và pub/sub hub.
	ValkeyAddr string
	// KafkaBrokers là danh sách broker Kafka, cách nhau bằng dấu phẩy.
	KafkaBrokers string
	// ValkeyPassword là mật khẩu của Valkey, có thể rỗng.
	ValkeyPassword string
	// ValkeyDB là số database logic của Valkey.
	ValkeyDB int
	// BadgeTTL là thời gian sống của bộ đếm chưa đọc trong cache.
	BadgeTTL time.Duration
	// InternalToken là credential dùng chung giữa IAM và service Thông báo, dùng
	// để xác thực các endpoint quản trị nội bộ.
	//
	// Rỗng nghĩa là các endpoint nội bộ trả 401 cho mọi request: không cấu hình
	// credential thì không có đường nào vào được tầng quản trị.
	InternalToken string
}

// Load đọc cấu hình qua hàm lookup (thường là os.Getenv).
// Thiếu biến bắt buộc hoặc sai định dạng thì trả lỗi tiếng Việt.
func Load(lookup func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL:    strings.TrimSpace(lookup("NOTIFY_DATABASE_URL")),
		HTTPAddr:       strings.TrimSpace(lookup("NOTIFY_HTTP_ADDR")),
		JWTSecret:      lookup("NOTIFY_JWT_SECRET"),
		ValkeyAddr:     strings.TrimSpace(lookup("NOTIFY_VALKEY_ADDR")),
		KafkaBrokers:   strings.TrimSpace(lookup("NOTIFY_KAFKA_BROKERS")),
		ValkeyPassword: lookup("NOTIFY_VALKEY_PASSWORD"),
		BadgeTTL:       defaultBadgeTTL,
		InternalToken:  strings.TrimSpace(lookup("NOTIFY_INTERNAL_TOKEN")),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("thiếu biến môi trường NOTIFY_DATABASE_URL")
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = defaultHTTPAddr
	}
	if len(cfg.JWTSecret) < minJWTSecretLength {
		return Config{}, fmt.Errorf("NOTIFY_JWT_SECRET phải có ít nhất %d ký tự", minJWTSecretLength)
	}
	if cfg.ValkeyAddr == "" {
		return Config{}, errors.New("thiếu biến môi trường NOTIFY_VALKEY_ADDR")
	}
	if cfg.KafkaBrokers == "" {
		return Config{}, errors.New("thiếu biến môi trường NOTIFY_KAFKA_BROKERS")
	}

	db, err := parseNonNegative("NOTIFY_VALKEY_DB", lookup("NOTIFY_VALKEY_DB"))
	if err != nil {
		return Config{}, err
	}
	cfg.ValkeyDB = db

	if raw := strings.TrimSpace(lookup("NOTIFY_BADGE_TTL_SECONDS")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return Config{}, errors.New("NOTIFY_BADGE_TTL_SECONDS phải là số nguyên dương")
		}
		cfg.BadgeTTL = time.Duration(n) * time.Second
	}
	return cfg, nil
}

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
