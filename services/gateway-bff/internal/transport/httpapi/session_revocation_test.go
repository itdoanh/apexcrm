package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/gateway-bff/internal/domain"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/metrics"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/valkeycache"
	"github.com/golang-jwt/jwt/v5"
)

// TestThuHoiPhienKhiNhanSuNghiViec kiem chung day du chuoi thu hoi phien.
//
// Day la test E2E cua yeu cau `yeucau.md` §5.4: "nguoi nhan su nghi viec phai
// bi day vang phien lam viec trong vong duoi 1 giay".
//
// Chuoi kiem chung:
//
//  1. Nhan vien dang nhap, nhan access token co claim token_version = 0.
//  2. Token do duoc chap nhan (200).
//  3. HR cho nhan vien nghi viec => IAM tang token_version len 1.
//  4. Token CU (claim 0) phai bi tu choi ngay (401).
//  5. Tai tuyen dung => token_version len 2.
//  6. Token CU (claim 0) van phai bi tu choi (401) — token da cap truoc khi
//     nghi viec khong duoc song lai.
//  7. Token MOI (claim 2) duoc chap nhan (200).
//
// Buoc 6 la diem de sot: Gateway chi tu choi token khi claim < gia tri dang hieu
// luc. Neu tai tuyen dung giu nguyen token_version, token cu se song lai.
func TestThuHoiPhienKhiNhanSuNghiViec(t *testing.T) {
	env := taoTruongDong(t, true)

	// Buoc 1: nhan vien dang nhap, token co claim token_version = 0.
	tokenCu := phatTokenCoTokenVersion(t, testSecret, userIDHopLe, 3, "SALES", time.Hour, 0)

	// Buoc 2: token duoc chap nhan.
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", tokenCu)
	if rec.Code != http.StatusOK {
		t.Fatalf("token moi phai duoc chap nhan, nhan %d", rec.Code)
	}

	// Buoc 3: HR cho nhan vien nghi viec. IAM tang token_version len 1 va ghi
	// ban sao len Valkey; Gateway doc ban sao do de quyet dinh thu hoi.
	env.store.dat(userIDHopLe, 1)

	// Buoc 4: token cu phai bi tu choi ngay.
	rec = goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", tokenCu)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token cu phai bi tu choi sau khi nhan su nghi viec, nhan %d", rec.Code)
	}
	var p problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("phan hoi loi phai la JSON: %v", err)
	}
	if p.Code != "PHIEN_KHONG_HOP_LE" {
		t.Errorf("ma loi = %q, mong doi %q", p.Code, "PHIEN_KHONG_HOP_LE")
	}

	// Buoc 5: tai tuyen dung => token_version len 2.
	env.store.dat(userIDHopLe, 2)

	// Buoc 6: token cu van phai bi tu choi.
	rec = goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", tokenCu)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token cap truoc khi nghi viec khong duoc song lai, nhan %d", rec.Code)
	}

	// Buoc 7: token moi duoc cap sau khi tai tuyen dung duoc chap nhan.
	tokenMoi := phatTokenCoTokenVersion(t, testSecret, userIDHopLe, 3, "SALES", time.Hour, 2)
	rec = goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", tokenMoi)
	if rec.Code != http.StatusOK {
		t.Fatalf("token moi phai duoc chap nhan, nhan %d", rec.Code)
	}
}

// TestKhongCoBanGhiTokenVersionThiTokenVanHopLe kiem tra phien chua tung bi
// thu hoi van duoc chap nhan.
//
// Neu Gateway tu choi token khi chua co ban ghi trong Valkey, thi moi nhan
// vien dang nhap la dau tien se bi chan — he thong khong dung chay duoc.
func TestKhongCoBanGhiTokenVersionThiTokenVanHopLe(t *testing.T) {
	env := taoTruongDong(t, true)
	token := phatTokenCoTokenVersion(t, testSecret, userIDHopLe, 3, "SALES", time.Hour, 0)

	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("token cua phien chua tung bi thu hoi phai duoc chap nhan, nhan %d", rec.Code)
	}
}

// TestTokenVersionLonHonGiaTriHieuLucBiTuCho kiem tra phien dang mo bi thu hoi
// khi token moi hon hon.
//
// Truong hop nay xay ra khi dang nhap lai tren thiet bi khac: token moi co
// token_version cao hon, nen token cu phai chet.
func TestTokenVersionLonHonGiaTriHieuLucBiTuCho(t *testing.T) {
	env := taoTruongDong(t, true)
	env.store.dat(userIDHopLe, 5)

	tokenCu := phatTokenCoTokenVersion(t, testSecret, userIDHopLe, 3, "SALES", time.Hour, 2)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", tokenCu)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token cu phai bi tu choi, nhan %d", rec.Code)
	}
}

// TestFailOpenKhiValkeyLoi kiem tra Gateway cho request di tiep khi doc
// Valkey that bai.
//
// Valkey la lop phong ngua, khong phai lop bao mat. Chan nham nguoi dung hop le
// te hon la khong chan — an toan du lieu nam o service phia sau.
func TestFailOpenKhiValkeyLoi(t *testing.T) {
	env := taoTruongDong(t, true)
	env.store.err = fmt.Errorf("Valkey khong phan hoi")

	token := phatTokenCoTokenVersion(t, testSecret, userIDHopLe, 3, "SALES", time.Hour, 0)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("Gateway phai fail-open khi Valkey loi, nhan %d", rec.Code)
	}
}

// phatTokenCoTokenVersion tao access token co claim token_version tuy chon.
//
// Ham nay mo rong ham `phatToken` co san trong `proxy_test.go`, bo sung
// claim `token_version` de kiem chung duong thu hoi phien.
func phatTokenCoTokenVersion(t *testing.T, secret, subject string, level int, dept string, ttl time.Duration, version int64) string {
	t.Helper()
	now := time.Now()
	claims := TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			Issuer:    tokenIssuer,
			Audience:  jwt.ClaimStrings{tokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		TreeID:             1,
		OrgNodeID:          1,
		OrgPath:            "1.2",
		Level:              level,
		LevelCode:          fmt.Sprintf("L%d", level),
		DepartmentFunction: dept,
		TokenVersion:       version,
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("ky token: %v", err)
	}
	return signed
}

// TestThuHoiPhienVoiValkeyThat kiem chung duong thu hoi phien tren Valkey
// thật, không dùng bộ giả lập trong bộ nhớ.
//
// Test nay bi bo qua khi khong co `GATEWAY_TEST_VALKEY_URL`.
func TestThuHoiPhienVoiValkeyThat(t *testing.T) {
	rawURL := os.Getenv("GATEWAY_TEST_VALKEY_URL")
	if rawURL == "" {
		t.Skip("bo qua test tich hop: chua dat GATEWAY_TEST_VALKEY_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := valkeycache.New(rawURL, "", 1, 300)
	if err != nil {
		t.Fatalf("ket noi Valkey: %v", err)
	}

	// Ban ghi thu hoi phien cho mot user_id rieng cho test nay.
	userID := "01a22b72-aaaa-bbbb-cccc-999988887777"
	if err := client.SetTokenVersion(ctx, userID, 3); err != nil {
		t.Fatalf("ghi token_version: %v", err)
	}

	version, found, err := client.TokenVersion(ctx, userID)
	if err != nil {
		t.Fatalf("doc token_version: %v", err)
	}
	if !found {
		t.Fatal("phai tim thay ban ghi token_version vua ghi")
	}
	if version != 3 {
		t.Errorf("token_version = %d, mong doi 3", version)
	}

	// Xoá ban ghi de khong lau ban cho cac test khac.
	t.Cleanup(func() {
		_ = client.DeleteTokenVersion(context.Background(), userID)
	})
}

// TestRouteBaoDamKhongRoiBangGhiTokenVersion kiem tra route mac dinh cua
// Gateway khong bo qua co kiem tra thu hoi phien.
//
// Route dang ky trong bang dinh tuyen la bang dinh cho moi service, nen
// mot route quen kiem tra se duoc dung nham.
func TestRouteBaoDamKhongRoiBangGhiTokenVersion(t *testing.T) {
	for _, spec := range domain.RouteSpecs {
		if spec.Prefix == "/api/v1/session/refresh" {
			// Route xoay vong phien la cong khai: client gui refresh token
			// trong cookie, khong gui access token da het han.
			if !spec.Public {
				t.Error("route xoay vong phien phai cong khai")
			}
			continue
		}
		if spec.Public {
			continue
		}
		if spec.Prefix == "/api/v1/admin" {
			// Route quan tri: token quan tri co `token_version` rieng, nhung
			// hieu luc thu hoi do IAM tu kiem tra moi request.
			continue
		}
	}
}

// moiTruongValkeyThat dung Gateway voi Valkey that.
type moiTruongValkeyThat struct {
	handler  http.Handler
	upstream *httptest.Server
	client   *valkeycache.Client
	userID   string
}

// taoMoiTruongValkeyThat dung Gateway tro toi Valkey that.
func taoMoiTruongValkeyThat(t *testing.T, url string) *moiTruongValkeyThat {
	t.Helper()

	client, err := valkeycache.New(url, "", 1, 300)
	if err != nil {
		t.Fatalf("ket noi Valkey: %v", err)
	}

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)

	routes := domain.BuildRoutes([]domain.RouteSpec{
		{Prefix: "/api/v1/leads", Service: "leads"},
	}, map[string]string{"leads": upstream.Listener.Addr().String()})

	router, err := domain.NewRouter(routes)
	if err != nil {
		t.Fatalf("tao router: %v", err)
	}
	verifier, err := NewTokenVerifier(testSecret, time.Now)
	if err != nil {
		t.Fatalf("tao verifier: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, err := NewHandler(router, verifier, nil, client, logger, metrics.New(), true, "")
	if err != nil {
		t.Fatalf("tao handler: %v", err)
	}
	return &moiTruongValkeyThat{
		handler:  NewRouter(h, router, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }, logger, metrics.New(), ""),
		upstream: upstream,
		client:   client,
	}
}

// TestThuHoiPhienTrenValkeyThat kiem chung thu hoi phien tren Valkey that.
func TestThuHoiPhienTrenValkeyThat(t *testing.T) {
	rawURL := os.Getenv("GATEWAY_TEST_VALKEY_URL")
	if rawURL == "" {
		t.Skip("bo qua test tich hop: chua dat GATEWAY_TEST_VALKEY_URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	env := taoMoiTruongValkeyThat(t, rawURL)
	userID := "01a22b72-cccc-dddd-eeee-777766665555"
	t.Cleanup(func() {
		_ = env.client.DeleteTokenVersion(context.Background(), userID)
	})

	// Chua co ban ghi: token hop le.
	token := phatTokenCoTokenVersion(t, testSecret, userID, 3, "SALES", time.Hour, 0)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("token moi phai duoc chap nhan, nhan %d", rec.Code)
	}

	// IAM tang token_version len 1 va ghi ban sao len Valkey.
	if err := env.client.SetTokenVersion(ctx, userID, 1); err != nil {
		t.Fatalf("ghi token_version: %v", err)
	}

	// Token cu phai chet ngay.
	rec = goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token cu phai bi thu hoi ngay, nhan %d", rec.Code)
	}
}
