package config

import (
	"testing"
	"time"
)

// bien tạo hàm lookup giả với các biến cho trước.
func bien(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// giaTriHopLe là bộ biến môi trường tối thiểu hợp lệ.
func giaTriHopLe() map[string]string {
	return map[string]string{
		"IAM_DATABASE_URL":     "postgres://apex:secret@postgres:5432/apexcrm_iam",
		"IAM_GOOGLE_CLIENT_ID": "abc.apps.googleusercontent.com",
		"IAM_JWT_SECRET":       "mot-khoa-bi-mat-dai-toi-thieu-32-ky-tu-0123456789",
		"IAM_KAFKA_BROKERS":    "kafka:19092",
	}
}

// TestLoad_ThieuBienBatBuocBaoLoi cuối cùng kiểm tra mọi biến bắt buộc đều
// được kiểm tra khi khởi động, để lỗi lộ ra sớm thay vì lúc có request.
func TestLoad_ThieuBienBatBuocBaoLoi(t *testing.T) {
	truongHop := []struct {
		ten     string
		canBo   string
		kyTuDat string
	}{
		{"thiếu IAM_DATABASE_URL", "IAM_DATABASE_URL", ""},
		{"thiếu IAM_GOOGLE_CLIENT_ID", "IAM_GOOGLE_CLIENT_ID", ""},
		{"thiếu IAM_KAFKA_BROKERS", "IAM_KAFKA_BROKERS", ""},
		{"IAM_JWT_SECRET quá ngắn", "IAM_JWT_SECRET", "ngắn"},
	}
	for _, tc := range truongHop {
		values := giaTriHopLe()
		values[tc.canBo] = tc.kyTuDat
		if _, err := Load(bien(values)); err == nil {
			t.Errorf("%s phải báo lỗi", tc.ten)
		}
	}
}

// TestLoad_ValkeyLaTuyChon kiểm tra IAM vẫn khởi động được khi không có Valkey.
//
// Valkey chỉ chứa bản sao; PostgreSQL mới là nguồn sự thật. Không có Valkey
// thì Gateway không thu hồi phiên tức thì được, nhưng hệ thống vẫn chạy.
func TestLoad_ValkeyLaTuyChon(t *testing.T) {
	cfg, err := Load(bien(giaTriHopLe()))
	if err != nil {
		t.Fatalf("không có Valkey vẫn phải khởi động được: %v", err)
	}
	if cfg.ValkeyAddr != "" {
		t.Errorf("ValkeyAddr phải rỗng, nhận %q", cfg.ValkeyAddr)
	}
	if cfg.TokenVersionTTL != 0 {
		t.Errorf("TokenVersionTTL phải bằng 0 khi không dùng Valkey, nhận %v", cfg.TokenVersionTTL)
	}
	if cfg.TokenVersionSyncLimit != 0 {
		t.Errorf("TokenVersionSyncLimit phải bằng 0 khi không dùng Valkey, nhận %d", cfg.TokenVersionSyncLimit)
	}
}

// TestLoad_ValkeyDungGiaTriMacDinh kiểm tra giá trị mặc định khi có Valkey
// nhưng không cấu hình TTL và giới hạn đồng bộ.
func TestLoad_ValkeyDungGiaTriMacDinh(t *testing.T) {
	values := giaTriHopLe()
	values["IAM_VALKEY_ADDR"] = "valkey:6379"

	cfg, err := Load(bien(values))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	if cfg.TokenVersionTTL != defaultTokenVersionTTL {
		t.Errorf("TokenVersionTTL = %v, mong đợi %v", cfg.TokenVersionTTL, defaultTokenVersionTTL)
	}
	if cfg.TokenVersionSyncLimit != defaultTokenVersionSyncLimit {
		t.Errorf("TokenVersionSyncLimit = %d, mong đợi %d", cfg.TokenVersionSyncLimit, defaultTokenVersionSyncLimit)
	}
	if cfg.ValkeyDB != 0 {
		t.Errorf("ValkeyDB phải mặc định 0, nhận %d", cfg.ValkeyDB)
	}
}

// TestLoad_ValkeyDocBienTuyChon kiểm tra đọc các biến Valkey do người dùng đặt.
func TestLoad_ValkeyDocBienTuyChon(t *testing.T) {
	values := giaTriHopLe()
	values["IAM_VALKEY_ADDR"] = "valkey:6379"
	values["IAM_VALKEY_PASSWORD"] = "mat-khau"
	values["IAM_VALKEY_DB"] = "1"
	values["IAM_TOKEN_VERSION_TTL_SECONDS"] = "3600"
	values["IAM_TOKEN_VERSION_SYNC_LIMIT"] = "500"

	cfg, err := Load(bien(values))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	if cfg.ValkeyAddr != "valkey:6379" {
		t.Errorf("ValkeyAddr = %q", cfg.ValkeyAddr)
	}
	if cfg.ValkeyPassword != "mat-khau" {
		t.Errorf("ValkeyPassword sai")
	}
	if cfg.ValkeyDB != 1 {
		t.Errorf("ValkeyDB = %d, mong đợi 1", cfg.ValkeyDB)
	}
	if cfg.TokenVersionTTL != time.Hour {
		t.Errorf("TokenVersionTTL = %v, mong đợi 1h", cfg.TokenVersionTTL)
	}
	if cfg.TokenVersionSyncLimit != 500 {
		t.Errorf("TokenVersionSyncLimit = %d, mong đợi 500", cfg.TokenVersionSyncLimit)
	}
}

// TestLoad_ValkeySaiDinhDangBaoLoi kiểm tra biến Valkey sai định dạng thì báo
// lỗi khi khởi động.
func TestLoad_ValkeySaiDinhDangBaoLoi(t *testing.T) {
	truongHop := []struct {
		ten    string
		bien   string
		giaTri string
	}{
		{"DB âm", "IAM_VALKEY_DB", "-1"},
		{"DB không phải số", "IAM_VALKEY_DB", "abc"},
		{"TTL bằng 0", "IAM_TOKEN_VERSION_TTL_SECONDS", "0"},
		{"TTL âm", "IAM_TOKEN_VERSION_TTL_SECONDS", "-10"},
		{"giới hạn đồng bộ âm", "IAM_TOKEN_VERSION_SYNC_LIMIT", "-5"},
	}
	for _, tc := range truongHop {
		values := giaTriHopLe()
		values["IAM_VALKEY_ADDR"] = "valkey:6379"
		values[tc.bien] = tc.giaTri
		if _, err := Load(bien(values)); err == nil {
			t.Errorf("%s phải báo lỗi", tc.ten)
		}
	}
}

// TestLoad_CookieMacDinh kiem tra cookie refresh token mac dinh dung chuan
// `__Host-` va co thuoc tinh `Secure`.
func TestLoad_CookieMacDinh(t *testing.T) {
	cfg, err := Load(bien(giaTriHopLe()))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	if cfg.RefreshCookieName != "__Host-apex_refresh" {
		t.Errorf("RefreshCookieName = %q, mong đợi __Host-apex_refresh", cfg.RefreshCookieName)
	}
	if !cfg.RefreshCookieSecure {
		t.Error("RefreshCookieSecure phải bật mặc định")
	}
}

// TestLoad_CookieKhongSecureChiKhiDuocBat kiem tra thuoc tinh `Secure` chi
// bi tat khi bien moi truong cho phep.
//
// Day la hang bao ve: trinh duyet bo qua cookie `Secure` tren ket noi khong
// ma hoa, nen bat tuy chon o moi truong that se lam phien dang nhap lai.
func TestLoad_CookieKhongSecureChiKhiDuocBat(t *testing.T) {
	values := giaTriHopLe()
	values["IAM_REFRESH_COOKIE_INSECURE"] = "true"
	values["IAM_REFRESH_COOKIE_NAME"] = "apex_refresh"

	cfg, err := Load(bien(values))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	if cfg.RefreshCookieSecure {
		t.Error("RefreshCookieSecure phải tắt khi IAM_REFRESH_COOKIE_INSECURE=true")
	}
	if cfg.RefreshCookieName != "apex_refresh" {
		t.Errorf("RefreshCookieName = %q, mong đợi apex_refresh", cfg.RefreshCookieName)
	}
}

// TestLoad_CookieTenRongDungMacDinh kiem tra ten cookie rong thi dung lai
// ten mac dinh.
func TestLoad_CookieTenRongDungMacDinh(t *testing.T) {
	values := giaTriHopLe()
	values["IAM_REFRESH_COOKIE_NAME"] = "   "

	cfg, err := Load(bien(values))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	if cfg.RefreshCookieName != "__Host-apex_refresh" {
		t.Errorf("RefreshCookieName = %q, mong đợi __Host-apex_refresh", cfg.RefreshCookieName)
	}
}
