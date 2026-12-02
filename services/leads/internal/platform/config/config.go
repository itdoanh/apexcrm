// Package config đọc và kiểm tra cấu hình Lead từ biến môi trường khi khởi động.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/crypto"
)

const (
	defaultHTTPAddr     = "127.0.0.1:8082"
	minJWTSecretLength  = 32
	minPhoneHMACKeySize = 32
)

// Config là cấu hình của dịch vụ Lead.
type Config struct {
	DatabaseURL string
	HTTPAddr    string
	// JWTSecret là khóa dùng chung với IAM để xác minh access token (HS256).
	JWTSecret string
	// PhoneEncKey là khóa AES-256-GCM, đúng 32 byte sau khi giải mã base64.
	PhoneEncKey []byte
	// PhoneHMACKey là khóa HMAC-SHA256 cho chỉ mục trùng SĐT, ít nhất 32 byte.
	PhoneHMACKey    []byte
	PhoneMaskPrefix int
	PhoneMaskSuffix int
	PhoneMask       string
	KafkaBrokers    string
	// PoolGRPCAddr là địa chỉ của động cơ kho số Rust (`apex-pool-rs`).
	// Rỗng thì các endpoint kho số trả lỗi rõ ràng, còn phần còn lại của dịch
	// vụ Lead vẫn chạy bình thường.
	PoolGRPCAddr string
	// ClickHouseURL là địa chỉ ClickHouse để tra cứu nhật ký kiểm toán.
	// Rỗng thì Trình khám phá Nhật ký trả lỗi rõ ràng, còn phần còn lại của dịch
	// vụ Lead vẫn chạy bình thường.
	ClickHouseURL string
	// ClickHouseUser và ClickHousePassword là tài khoản đọc nhật ký.
	ClickHouseUser     string
	ClickHousePassword string
	// ClickHouseDatabase chứa bảng `audit_logs`.
	ClickHouseDatabase string
	// InternalToken là credential dùng chung với IAM để xác thực các endpoint
	// quản trị nội bộ (đọc dữ liệu lead/hoa hồng xuyên cây cho System Admin).
	//
	// Rỗng thì các endpoint nội bộ trả 401 cho mọi request: không cấu hình
	// credential thì không có đường nào vào được tầng quản trị.
	InternalToken string
}

// Load đọc cấu hình qua hàm lookup (thường là os.Getenv). Thiếu biến bắt buộc hoặc sai định dạng thì trả lỗi tiếng Việt.
func Load(lookup func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL:  strings.TrimSpace(lookup("LEADS_DATABASE_URL")),
		HTTPAddr:     strings.TrimSpace(lookup("LEADS_HTTP_ADDR")),
		JWTSecret:    lookup("LEADS_JWT_SECRET"),
		KafkaBrokers: strings.TrimSpace(lookup("LEADS_KAFKA_BROKERS")),
		PhoneMask:    lookup("LEADS_PHONE_MASK"),
		PoolGRPCAddr: strings.TrimSpace(lookup("LEADS_POOL_GRPC_ADDR")),
		// ClickHouse không phải phụ thuộc bắt buộc: dịch vụ Lead vẫn chạy đầy
		// đủ nghiệp vụ lead khi thiếu cấu hình này.
		ClickHouseURL:      strings.TrimSpace(lookup("AUDIT_CLICKHOUSE_URL")),
		ClickHouseUser:     strings.TrimSpace(lookup("AUDIT_CLICKHOUSE_USER")),
		ClickHousePassword: lookup("AUDIT_CLICKHOUSE_PASSWORD"),
		ClickHouseDatabase: strings.TrimSpace(lookup("AUDIT_CLICKHOUSE_DATABASE")),
		InternalToken:      strings.TrimSpace(lookup("LEADS_INTERNAL_TOKEN")),
	}
	if cfg.ClickHouseDatabase == "" {
		cfg.ClickHouseDatabase = "audit"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("thiếu biến môi trường LEADS_DATABASE_URL")
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = defaultHTTPAddr
	}
	if len(cfg.JWTSecret) < minJWTSecretLength {
		return Config{}, fmt.Errorf("LEADS_JWT_SECRET phải có ít nhất %d ký tự", minJWTSecretLength)
	}
	if cfg.KafkaBrokers == "" {
		return Config{}, errors.New("thiếu biến môi trường LEADS_KAFKA_BROKERS")
	}

	enc, err := decodeKey("LEADS_PHONE_ENC_KEY", lookup("LEADS_PHONE_ENC_KEY"))
	if err != nil {
		return Config{}, err
	}
	if len(enc) != crypto.KeySize {
		return Config{}, fmt.Errorf("LEADS_PHONE_ENC_KEY phải giải mã ra đúng %d byte", crypto.KeySize)
	}
	cfg.PhoneEncKey = enc

	hmacKey, err := decodeKey("LEADS_PHONE_HMAC_KEY", lookup("LEADS_PHONE_HMAC_KEY"))
	if err != nil {
		return Config{}, err
	}
	if len(hmacKey) < minPhoneHMACKeySize {
		return Config{}, fmt.Errorf("LEADS_PHONE_HMAC_KEY phải giải mã ra ít nhất %d byte", minPhoneHMACKeySize)
	}
	cfg.PhoneHMACKey = hmacKey

	if cfg.PhoneMaskPrefix, err = parseNonNegative("LEADS_PHONE_MASK_PREFIX", lookup("LEADS_PHONE_MASK_PREFIX")); err != nil {
		return Config{}, err
	}
	if cfg.PhoneMaskSuffix, err = parseNonNegative("LEADS_PHONE_MASK_SUFFIX", lookup("LEADS_PHONE_MASK_SUFFIX")); err != nil {
		return Config{}, err
	}
	if cfg.PhoneMask == "" {
		cfg.PhoneMask = crypto.DefaultMask
	}
	// Kiểm tra sớm cấu hình che số để lỗi hiện ra khi khởi động, không phải khi có request.
	if _, err := crypto.NewMasker(cfg.PhoneMaskPrefix, cfg.PhoneMaskSuffix, cfg.PhoneMask); err != nil {
		return Config{}, fmt.Errorf("cấu hình che SĐT: %w", err)
	}
	return cfg, nil
}

func decodeKey(name, raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("thiếu biến môi trường %s", name)
	}
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%s phải là chuỗi base64: %w", name, err)
	}
	return key, nil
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
