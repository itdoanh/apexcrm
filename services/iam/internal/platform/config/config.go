// Package config đọc và kiểm tra cấu hình IAM từ biến môi trường khi khởi động.
package config

import (
	"errors"
	"fmt"
	"strings"
)

const (
	defaultHTTPAddr    = "127.0.0.1:8081"
	minJWTSecretLength = 32
)

// Config là cấu hình bắt buộc và tùy chọn của dịch vụ IAM.
type Config struct {
	DatabaseURL    string
	HTTPAddr       string
	GoogleClientID string
	JWTSecret      string
	// KafkaBrokers là danh sách host:port cách nhau bằng dấu phẩy.
	KafkaBrokers string
}

// Load đọc cấu hình qua hàm lookup (thường là os.Getenv). Thiếu biến bắt buộc thì trả lỗi tiếng Việt.
func Load(lookup func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL:    strings.TrimSpace(lookup("IAM_DATABASE_URL")),
		HTTPAddr:       strings.TrimSpace(lookup("IAM_HTTP_ADDR")),
		GoogleClientID: strings.TrimSpace(lookup("IAM_GOOGLE_CLIENT_ID")),
		JWTSecret:      lookup("IAM_JWT_SECRET"),
		KafkaBrokers:   strings.TrimSpace(lookup("IAM_KAFKA_BROKERS")),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("thiếu biến môi trường IAM_DATABASE_URL")
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = defaultHTTPAddr
	}
	if cfg.GoogleClientID == "" {
		return Config{}, errors.New("thiếu biến môi trường IAM_GOOGLE_CLIENT_ID")
	}
	if len(cfg.JWTSecret) < minJWTSecretLength {
		return Config{}, fmt.Errorf("IAM_JWT_SECRET phải có ít nhất %d ký tự", minJWTSecretLength)
	}
	if cfg.KafkaBrokers == "" {
		return Config{}, errors.New("thiếu biến môi trường IAM_KAFKA_BROKERS")
	}
	return cfg, nil
}
