package config

import (
	"strings"
	"testing"
	"time"
)

// bien moi tao một hàm lookup giả lập trả về giá trị trong bản đồ.
func bien(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

// bienHopLe trả về bộ biến môi trường hợp lệ tối thiểu.
func bienHopLe() map[string]string {
	return map[string]string{
		"GATEWAY_JWT_SECRET":      "khoa-ky-thu-nghiem-cho-gateway-bff-1234567890",
		"GATEWAY_VALKEY_ADDR":     "valkey:6379",
		"GATEWAY_UPSTREAM_IAM":    "iam:8081",
		"GATEWAY_UPSTREAM_LEADS":  "leads:8082",
		"GATEWAY_UPSTREAM_NOTIFY": "notify:8083",
	}
}

func TestLoadGiaTriMacDinh(t *testing.T) {
	cfg, err := Load(bien(bienHopLe()))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}

	if cfg.HTTPAddr != defaultHTTPAddr {
		t.Errorf("HTTPAddr = %q, mong đợi %q", cfg.HTTPAddr, defaultHTTPAddr)
	}
	if cfg.RateLimitPerMinute != defaultRateLimitPerMinute {
		t.Errorf("RateLimitPerMinute = %d, mong đợi %d", cfg.RateLimitPerMinute, defaultRateLimitPerMinute)
	}
	if cfg.RateLimitBurst != defaultRateLimitBurst {
		t.Errorf("RateLimitBurst = %d, mong đợi %d", cfg.RateLimitBurst, defaultRateLimitBurst)
	}
	if cfg.UpstreamTimeout != defaultUpstreamTimeout {
		t.Errorf("UpstreamTimeout = %v, mong đợi %v", cfg.UpstreamTimeout, defaultUpstreamTimeout)
	}
	if cfg.TokenVersionTTL != defaultTokenVersionTTL {
		t.Errorf("TokenVersionTTL = %v, mong đợi %v", cfg.TokenVersionTTL, defaultTokenVersionTTL)
	}
	if cfg.RequireTokenVersion {
		t.Error("RequireTokenVersion phải mặc định tắt")
	}
	if len(cfg.Upstreams) != 3 {
		t.Fatalf("đọc %d upstream, mong đợi 3", len(cfg.Upstreams))
	}
}

func TestLoadTuChoiKhoaNgan(t *testing.T) {
	values := bienHopLe()
	values["GATEWAY_JWT_SECRET"] = "ngan"
	if _, err := Load(bien(values)); err == nil {
		t.Fatal("khóa ngắn phải bị từ chối")
	}
}

func TestLoadTuChoiThieuValkey(t *testing.T) {
	values := bienHopLe()
	delete(values, "GATEWAY_VALKEY_ADDR")
	if _, err := Load(bien(values)); err == nil {
		t.Fatal("thiếu GATEWAY_VALKEY_ADDR phải bị từ chối")
	}
}

func TestLoadTuChoiThieuDiaChiService(t *testing.T) {
	values := bienHopLe()
	delete(values, "GATEWAY_UPSTREAM_IAM")
	delete(values, "GATEWAY_UPSTREAM_LEADS")
	delete(values, "GATEWAY_UPSTREAM_NOTIFY")
	if _, err := Load(bien(values)); err == nil {
		t.Fatal("không có địa chỉ service nào phải bị từ chối")
	}
}

func TestLoadChoPhepThieuMotService(t *testing.T) {
	values := bienHopLe()
	delete(values, "GATEWAY_UPSTREAM_NOTIFY")
	cfg, err := Load(bien(values))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	if len(cfg.Upstreams) != 2 {
		t.Errorf("đọc %d upstream, mong đợi 2", len(cfg.Upstreams))
	}
}

func TestLoadTuChoiSoSai(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		{name: "rate limit âm", key: "GATEWAY_RATE_LIMIT_PER_MINUTE", value: "-1"},
		{name: "rate limit không phải số", key: "GATEWAY_RATE_LIMIT_PER_MINUTE", value: "abc"},
		{name: "timeout không phải số", key: "GATEWAY_UPSTREAM_TIMEOUT_MS", value: "xyz"},
		{name: "timeout âm", key: "GATEWAY_UPSTREAM_TIMEOUT_MS", value: "-5"},
		{name: "db âm", key: "GATEWAY_VALKEY_DB", value: "-1"},
		{name: "boolean sai", key: "GATEWAY_REQUIRE_TOKEN_VERSION", value: "maybe"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			values := bienHopLe()
			values[tc.key] = tc.value
			_, err := Load(bien(values))
			if err == nil {
				t.Fatalf("%s phải bị từ chối", tc.name)
			}
			if !strings.Contains(err.Error(), tc.key) {
				t.Errorf("lỗi phải nêu tên biến %q, nhận %q", tc.key, err.Error())
			}
		})
	}
}

func TestLoadBoolean(t *testing.T) {
	values := bienHopLe()
	values["GATEWAY_REQUIRE_TOKEN_VERSION"] = "true"
	cfg, err := Load(bien(values))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	if !cfg.RequireTokenVersion {
		t.Error("RequireTokenVersion phải bật")
	}

	values["GATEWAY_REQUIRE_TOKEN_VERSION"] = "0"
	cfg, err = Load(bien(values))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	if cfg.RequireTokenVersion {
		t.Error("RequireTokenVersion phải tắt")
	}
}

func TestLoadGiaTriSoTuBien(t *testing.T) {
	values := bienHopLe()
	values["GATEWAY_UPSTREAM_TIMEOUT_MS"] = "5000"
	values["GATEWAY_TOKEN_VERSION_TTL_SECONDS"] = "900"
	values["GATEWAY_VALKEY_DB"] = "3"
	values["GATEWAY_RATE_LIMIT_PER_MINUTE"] = "600"
	values["GATEWAY_RATE_LIMIT_BURST"] = "60"

	cfg, err := Load(bien(values))
	if err != nil {
		t.Fatalf("Load lỗi: %v", err)
	}
	if cfg.UpstreamTimeout != 5*time.Second {
		t.Errorf("UpstreamTimeout = %v, mong đợi 5s", cfg.UpstreamTimeout)
	}
	if cfg.TokenVersionTTL != 15*time.Minute {
		t.Errorf("TokenVersionTTL = %v, mong đợi 15m", cfg.TokenVersionTTL)
	}
	if cfg.ValkeyDB != 3 {
		t.Errorf("ValkeyDB = %d, mong đợi 3", cfg.ValkeyDB)
	}
	if cfg.RateLimitPerMinute != 600 {
		t.Errorf("RateLimitPerMinute = %d, mong đợi 600", cfg.RateLimitPerMinute)
	}
	if cfg.RateLimitBurst != 60 {
		t.Errorf("RateLimitBurst = %d, mong đợi 60", cfg.RateLimitBurst)
	}
}
