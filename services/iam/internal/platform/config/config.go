// Package config đọc và kiểm tra cấu hình IAM từ biến môi trường khi khởi động.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/platform/devauth"
	"github.com/apexfintech/crm/services/iam/internal/platform/secretbox"
)

const (
	defaultHTTPAddr    = "127.0.0.1:8081"
	minJWTSecretLength = 32
	// defaultTokenVersionTTL là thời gian sống của bản ghi số thứ tự phiên
	// trên Valkey.
	//
	// Access token sống 15 phút. TTL dài hơn hạn token một chút để bản ghi
	// không biến mất giữa chừng, nhưng đủ ngắn để Valkey không phình to.
	defaultTokenVersionTTL = 30 * time.Minute
	// defaultTokenVersionSyncLimit là số bản ghi tối đa đồng bộ lên Valkey
	// lúc khởi động.
	defaultTokenVersionSyncLimit = 10000
)

// Config là cấu hình bắt buộc và tùy chọn của dịch vụ IAM.
type Config struct {
	DatabaseURL    string
	HTTPAddr       string
	GoogleClientID string
	JWTSecret      string
	// KafkaBrokers là danh sách host:port cách nhau bằng dấu phẩy.
	KafkaBrokers string

	// ValkeyAddr là địa chỉ Valkey dùng để lưu bản sao số thứ tự phiên.
	//
	// Rỗng nghĩa là không dùng Valkey. IAM vẫn chạy bình thường, chỉ là
	// Gateway không biết để thu hồi phiên tức thì khi nhân sự nghỉ việc.
	ValkeyAddr string
	// ValkeyPassword là mật khẩu Valkey. Rỗng nghĩa là không cần mật khẩu.
	ValkeyPassword string
	// ValkeyDB là chỉ số database Valkey.
	//
	// Phải trùng với `GATEWAY_VALKEY_DB` của Gateway/BFF, vì hai service cùng
	// đọc/ghi một key `gw:tv:<user_id>`.
	ValkeyDB int
	// TokenVersionTTL là thời gian sống của bản ghi số thứ tự phiên.
	TokenVersionTTL time.Duration
	// TokenVersionSyncLimit là số bản ghi tối đa đồng bộ lên Valkey lúc khởi động.
	TokenVersionSyncLimit int
	// RefreshTokenTTL là thời gian sống của refresh token.
	//
	// Rỗng thì dùng giá trị mặc định 7 ngày. Refresh token xoay vòng nên
	// client phải làm mới định kỳ; hạn quá dài làm tăng rủi ro khi token bị
	// lộ, hạn quá ngắn làm phiền người dùng.
	RefreshTokenTTL time.Duration
	// TrustedProxyHeader là header chứa IP client thật khi IAM nằm sau
	// reverse proxy tin cậy (Nginx). Rỗng thì lấy IP từ RemoteAddr.
	TrustedProxyHeader string
	// RefreshCookieName là tên cookie chứa refresh token.
	//
	// Mặc định `__Host-apex_refresh`: tiền tố `__Host-` buộc cookie phải
	// có `Secure`, `Path=/` và đúng domain, nên cookie không bị rò ra qua
	// đường dẫn con hay qua kết nối không mã hoá.
	//
	// Môi trường phát triển chạy HTTP (không TLS) phải đổi tên cookie và tắt
	// `Secure`, vì trình duyệt bỏ qua cookie `Secure` trên kết nối thường.
	RefreshCookieName string
	// RefreshCookieSecure cho biết cookie refresh token có thuộc tính
	// `Secure` hay không.
	//
	// Mặc định bật. Tắt chỉ dùng ở môi trường phát triển chạy HTTP.
	RefreshCookieSecure bool
	// AdminRefreshCookieName là tên cookie chứa refresh token của System Admin.
	//
	// Tách riêng cookie của tài khoản nghiệp vụ: hai cổng dùng hai cơ chế
	// phiên khác nhau, trộn lẫn sẽ khiến một cổng đăng xuất nhầm cổng kia.
	//
	// Rỗng thì dùng tên mặc định `__Host-apex_admin_refresh`. Khi môi trường
	// phát triển chạy HTTP phải đổi tên (và tắt `Secure`) giống cookie của
	// tài khoản nghiệp vụ.
	AdminRefreshCookieName string
	// DevLoginEnabled bật endpoint đăng nhập phát triển.
	//
	// Chỉ dùng ở môi trường phát triển, nơi không có Google OAuth client id
	// thật. Môi trường thật phải để tắt.
	DevLoginEnabled bool

	// AdminAuthEnabled bật luồng đăng nhập System Admin.
	//
	// Khi tắt, IAM không khởi tạo khóa mã hóa TOTP và mọi endpoint quản trị
	// trả 404. Để mặc định tắt để những bản cài đặt chỉ dùng cổng Business
	// không bắt buộc phải có khóa TOTP.
	AdminAuthEnabled bool
	// AdminTOTPKey là khóa AES-256-GCM (base64, đúng 32 byte sau giải mã)
	// dùng để mã hóa bí mật TOTP của tài khoản System Admin.
	//
	// Bắt buộc khi AdminAuthEnabled = true. Không được đặt khóa cố định
	// trong mã nguồn.
	AdminTOTPKey []byte

	// LeadsURL là gốc địa chỉ của service Lead, dùng cho cầu nối nội bộ phục
	// vụ tầng quản trị xuyên cây (phiên 38).
	//
	// Rỗng nghĩa là không có cầu nối: các endpoint đọc dữ liệu lead trả lỗi rõ
	// ràng, còn phần còn lại của IAM vẫn chạy bình thường.
	LeadsURL string
	// LeadsInternalToken là credential dùng chung giữa IAM và service Lead,
	// dùng để xác thực các endpoint quản trị nội bộ.
	//
	// Rỗng nghĩa là không có cầu nối: không có credential thì không có đường nào
	// vào được tầng quản trị.
	LeadsInternalToken string
	// LeadsTimeout là thời gian chờ tối đa cho một lời gọi tới service Lead.
	//
	// Rỗng nghĩa là dùng giá trị mặc định.
	LeadsTimeout time.Duration
	// NotifyURL là gốc địa chỉ của service Thông báo, dùng cho cầu nối nội bộ
	// phục vụ tầng quản trị (phiên 38).
	//
	// Rỗng nghĩa là không có cầu nối: các endpoint cấu hình thông báo theo cây
	// trả lỗi rõ ràng, còn phần còn lại của IAM vẫn chạy bình thường.
	NotifyURL string
	// NotifyInternalToken là credential dùng chung giữa IAM và service Thông
	// báo, dùng để xác thực các endpoint quản trị nội bộ.
	//
	// Rỗng nghĩa là không có cầu nối: không có credential thì không có đường nào
	// vào được tầng quản trị.
	NotifyInternalToken string
	// NotifyTimeout là thời gian chờ tối đa cho một lời gọi tới service Thông báo.
	//
	// Rỗng nghĩa là dùng giá trị mặc định.
	NotifyTimeout time.Duration
}

// Load đọc cấu hình qua hàm lookup (thường là os.Getenv). Thiếu biến bắt buộc thì trả lỗi tiếng Việt.
func Load(lookup func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL:            strings.TrimSpace(lookup("IAM_DATABASE_URL")),
		HTTPAddr:               strings.TrimSpace(lookup("IAM_HTTP_ADDR")),
		GoogleClientID:         strings.TrimSpace(lookup("IAM_GOOGLE_CLIENT_ID")),
		JWTSecret:              lookup("IAM_JWT_SECRET"),
		KafkaBrokers:           strings.TrimSpace(lookup("IAM_KAFKA_BROKERS")),
		ValkeyAddr:             strings.TrimSpace(lookup("IAM_VALKEY_ADDR")),
		ValkeyPassword:         lookup("IAM_VALKEY_PASSWORD"),
		TrustedProxyHeader:     strings.TrimSpace(lookup("IAM_TRUSTED_PROXY_HEADER")),
		AdminRefreshCookieName: strings.TrimSpace(lookup("IAM_ADMIN_REFRESH_COOKIE_NAME")),
		RefreshCookieName:      strings.TrimSpace(lookup("IAM_REFRESH_COOKIE_NAME")),
		RefreshCookieSecure:    !devauth.InsecureCookie(lookup),
		DevLoginEnabled:        devauth.Enabled(lookup),
		AdminAuthEnabled:       parseBool(lookup("IAM_ADMIN_AUTH_ENABLED")),
		LeadsURL:               strings.TrimSpace(lookup("IAM_LEADS_URL")),
		LeadsInternalToken:     strings.TrimSpace(lookup("IAM_LEADS_INTERNAL_TOKEN")),
		NotifyURL:              strings.TrimSpace(lookup("IAM_NOTIFY_URL")),
		NotifyInternalToken:    strings.TrimSpace(lookup("IAM_NOTIFY_INTERNAL_TOKEN")),
	}
	// Cookie refresh token mac dinh dung tien to `__Host-`, rang buoc phai
	// co `Secure`. Nen khi nguoi dung doi ten cookie, `Secure` cung phai
	// duoc tat neu khong trinh duyet se bo qua cookie.
	if cfg.RefreshCookieName == "" {
		cfg.RefreshCookieName = "__Host-apex_refresh"
	}
	if cfg.AdminRefreshCookieName == "" {
		cfg.AdminRefreshCookieName = "__Host-apex_admin_refresh"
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

	// Valkey là tùy chọn. Chỉ phân tích các biến liên quan khi địa chỉ có mặt.
	if cfg.ValkeyAddr != "" {
		db, err := parseNonNegative("IAM_VALKEY_DB", lookup("IAM_VALKEY_DB"))
		if err != nil {
			return Config{}, err
		}
		cfg.ValkeyDB = db

		ttlSeconds, err := parsePositive("IAM_TOKEN_VERSION_TTL_SECONDS", lookup("IAM_TOKEN_VERSION_TTL_SECONDS"))
		if err != nil {
			return Config{}, err
		}
		if ttlSeconds == 0 {
			cfg.TokenVersionTTL = defaultTokenVersionTTL
		} else {
			cfg.TokenVersionTTL = time.Duration(ttlSeconds) * time.Second
		}

		syncLimit, err := parsePositive("IAM_TOKEN_VERSION_SYNC_LIMIT", lookup("IAM_TOKEN_VERSION_SYNC_LIMIT"))
		if err != nil {
			return Config{}, err
		}
		if syncLimit == 0 {
			cfg.TokenVersionSyncLimit = defaultTokenVersionSyncLimit
		} else {
			cfg.TokenVersionSyncLimit = syncLimit
		}
	}

	// Refresh token TTL là tuỳ chọn, không phụ thuộc Valkey.
	refreshTTL, err := parsePositive("IAM_REFRESH_TOKEN_TTL_SECONDS", lookup("IAM_REFRESH_TOKEN_TTL_SECONDS"))
	if err != nil {
		return Config{}, err
	}
	if refreshTTL > 0 {
		cfg.RefreshTokenTTL = time.Duration(refreshTTL) * time.Second
	}

	// Thời gian chờ cho cầu nối tới service Lead. Tuỳ chọn.
	leadsTimeout, err := parsePositive("IAM_LEADS_TIMEOUT_SECONDS", lookup("IAM_LEADS_TIMEOUT_SECONDS"))
	if err != nil {
		return Config{}, err
	}
	if leadsTimeout > 0 {
		cfg.LeadsTimeout = time.Duration(leadsTimeout) * time.Second
	}

	// Thời gian chờ cho cầu nối tới service Thông báo. Tuỳ chọn.
	notifyTimeout, err := parsePositive("IAM_NOTIFY_TIMEOUT_SECONDS", lookup("IAM_NOTIFY_TIMEOUT_SECONDS"))
	if err != nil {
		return Config{}, err
	}
	if notifyTimeout > 0 {
		cfg.NotifyTimeout = time.Duration(notifyTimeout) * time.Second
	}

	// Khóa mã hóa bí mật TOTP của System Admin. Bắt buộc khi bật luồng
	// xác thực quản trị.
	if cfg.AdminAuthEnabled {
		raw := strings.TrimSpace(lookup("IAM_ADMIN_TOTP_KEY"))
		if raw == "" {
			return Config{}, errors.New("thiếu biến môi trường IAM_ADMIN_TOTP_KEY khi bật IAM_ADMIN_AUTH_ENABLED")
		}
		key, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return Config{}, fmt.Errorf("IAM_ADMIN_TOTP_KEY phải là chuỗi base64: %w", err)
		}
		if len(key) != secretbox.KeySize {
			return Config{}, fmt.Errorf("IAM_ADMIN_TOTP_KEY phải giải mã ra đúng %d byte", secretbox.KeySize)
		}
		cfg.AdminTOTPKey = key
	}

	return cfg, nil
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

// parseBool đọc biến boolean. Chuỗi rỗng trả false.
//
// Chỉ chấp nhận "true"/"1" là đúng, "false"/"0" là sai. Giá trị khác bị coi
// như sai thay vì báo lỗi, để biến cấu hình sai không làm sập dịch vụ.
func parseBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "on":
		return true
	default:
		return false
	}
}
