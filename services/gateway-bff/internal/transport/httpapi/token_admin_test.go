package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/gateway-bff/internal/domain"
	"github.com/golang-jwt/jwt/v5"
)

// phatTokenQuanTri tao access token cho tai khoan System Admin.
//
// Ham nay dung dung claim, issuer va audience cua IAM
// (`services/iam/internal/transport/httpapi/admin_token.go`) de test bat
// duoc truong hop Gateway lech quy uoc voi IAM.
func phatTokenQuanTri(t *testing.T, secret, subject string, ttl time.Duration) string {
	t.Helper()
	now := time.Now()
	claims := struct {
		jwt.RegisteredClaims
		Email         string `json:"email"`
		FullName      string `json:"full_name"`
		TokenVersion  int64  `json:"token_version"`
		IsSystemAdmin bool   `json:"is_system_admin"`
	}{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			Issuer:    adminTokenIssuer,
			Audience:  jwt.ClaimStrings{adminTokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		Email:         "admin@apex.test",
		FullName:      "Quản trị hệ thống",
		TokenVersion:  1,
		IsSystemAdmin: true,
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("ky token quan tri: %v", err)
	}
	return signed
}

// TestParseCallerNhanTokenQuanTri kiem tra Gateway xac minh duoc token System
// Admin va danh dau dung loai tai khoan.
func TestParseCallerNhanTokenQuanTri(t *testing.T) {
	verifier, err := NewTokenVerifier(testSecret, time.Now)
	if err != nil {
		t.Fatalf("tao verifier: %v", err)
	}
	token := phatTokenQuanTri(t, testSecret, userIDHopLe, time.Hour)

	caller, err := verifier.ParseCaller(token)
	if err != nil {
		t.Fatalf("ParseCaller loi: %v", err)
	}
	if !caller.Admin {
		t.Error("token quan tri phai duoc danh dau Admin")
	}
	if caller.UserID != userIDHopLe {
		t.Errorf("user_id = %q, mong doi %q", caller.UserID, userIDHopLe)
	}
	// Token quan tri nam ngoai cay to chuc, nen khong co cay, cap bac, bo phan.
	if caller.TreeID != 0 {
		t.Errorf("token quan tri khong duoc mang cay to chuc, nhan tree_id %d", caller.TreeID)
	}
	if caller.Portal != "" {
		t.Errorf("token quan tri khong duoc mang cong, nhan %q", caller.Portal)
	}
}

// TestParseCallerTuChoiTokenNghiepVuCaoIssuer kiem tra token nghiep vu khong
// duoc gia de co issuer cua quan tri.
//
// Neu Gateway chi kiem tra issuer ma khong kiem tra danh dau `is_system_admin`,
// khuong lo chong tan cong dua duoc token nghiep vao cho co issuer quan tri.
func TestParseCallerTuChoiTokenNghiepVuCaoIssuer(t *testing.T) {
	verifier, err := NewTokenVerifier(testSecret, time.Now)
	if err != nil {
		t.Fatalf("tao verifier: %v", err)
	}
	now := time.Now()
	claims := TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userIDHopLe,
			Issuer:    adminTokenIssuer,
			Audience:  jwt.ClaimStrings{adminTokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
		Level:              1,
		DepartmentFunction: "HR",
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("ky token: %v", err)
	}

	if _, err := verifier.ParseCaller(signed); err == nil {
		t.Fatal("token nghiep vu gia issuer quan tri phai bi tu choi")
	}
}

// TestParseCallerTuChoiIssuerLạ kiem tra issuer la bi tu choi.
func TestParseCallerTuChoiIssuerLa(t *testing.T) {
	verifier, err := NewTokenVerifier(testSecret, time.Now)
	if err != nil {
		t.Fatalf("tao verifier: %v", err)
	}
	now := time.Now()
	claims := TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userIDHopLe,
			Issuer:    "issuer-khong-ai-biet",
			Audience:  jwt.ClaimStrings{tokenAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("ky token: %v", err)
	}

	if _, err := verifier.ParseCaller(signed); err == nil {
		t.Fatal("issuer la phai bi tu choi")
	}
}

// TestRouteAdminTokenNghiepVuBiTuChoi kiem tra token cua nhan vien nghiep vu
// khong goi duoc route quan tri he thong.
//
// Day la lop bao ve thu hai, sau lop tach cong: token nghiep vu hop le, dung
// cong Admin, nhung van khong duoc goi route System Admin.
func TestRouteAdminTokenNghiepVuBiTuChoi(t *testing.T) {
	env := taoTruongDongVoiRouteAdmin(t)
	token := phatToken(t, testSecret, userIDHopLe, 1, "HR", time.Hour)

	resp := env.goi(t, http.MethodGet, "/api/v1/admin/me", token)
	if resp.Code != http.StatusForbidden {
		t.Errorf("token nghiep vu goi route quan tri phai tra 403, nhan %d", resp.Code)
	}
}

// TestRouteAdminTokenQuanTriDuocChoPhep kiem tra token quan tri goi duoc
// route quan tri.
func TestRouteAdminTokenQuanTriDuocChoPhep(t *testing.T) {
	env := taoTruongDongVoiRouteAdmin(t)
	token := phatTokenQuanTri(t, testSecret, userIDHopLe, time.Hour)

	resp := env.goi(t, http.MethodGet, "/api/v1/admin/me", token)
	if resp.Code != http.StatusOK {
		t.Errorf("token quan tri goi route quan tri phai duoc cho phep, nhan %d", resp.Code)
	}
}

// TestRouteNghiepVuTokenQuanTriBiTuChoi kiem tra token quan tri khong goi duoc
// route nghiep vu.
//
// System Admin nam ngoai cay to chuc, nen no khong co quyen nghiep vu nao.
func TestRouteNghiepVuTokenQuanTriBiTuChoi(t *testing.T) {
	env := taoTruongDongVoiRouteAdmin(t)
	token := phatTokenQuanTri(t, testSecret, userIDHopLe, time.Hour)

	resp := env.goi(t, http.MethodGet, "/api/v1/leads", token)
	if resp.Code != http.StatusForbidden {
		t.Errorf("token quan tri goi route nghiep vu phai tra 403, nhan %d", resp.Code)
	}
}

// moiTruongRouteAdmin la moi truong test rieng cho route quan tri.
type moiTruongRouteAdmin struct {
	handler http.Handler
}

// taoTruongDongVoiRouteAdmin dung Gateway voi ca route nghiep vu va route
// quan tri.
func taoTruongDongVoiRouteAdmin(t *testing.T) *moiTruongRouteAdmin {
	t.Helper()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, `{"path":%q}`, r.URL.Path)
	}))
	t.Cleanup(upstream.Close)

	routes := domain.BuildRoutes([]domain.RouteSpec{
		{Prefix: "/api/v1/leads", Service: "leads"},
		{Prefix: "/api/v1/admin/auth/login", Service: "leads", Public: true},
		{Prefix: "/api/v1/admin", Service: "leads", RequireAdmin: true},
	}, map[string]string{"leads": upstream.Listener.Addr().String()})

	router, err := domain.NewRouter(routes)
	if err != nil {
		t.Fatalf("tao router: %v", err)
	}
	verifier, err := NewTokenVerifier(testSecret, time.Now)
	if err != nil {
		t.Fatalf("tao verifier: %v", err)
	}
	h, err := NewHandler(router, verifier, nil, nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)), nil, false, "")
	if err != nil {
		t.Fatalf("tao handler: %v", err)
	}
	return &moiTruongRouteAdmin{handler: h}
}

// goi gui request toi Gateway.
func (m *moiTruongRouteAdmin) goi(t *testing.T, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	m.handler.ServeHTTP(rec, req)
	return rec
}

// TestDangNhapQuanTriKhongCanToken kiem tra route dang nhap quan tri cong khai.
//
// Nguoi dung chua co token khi dang nhap, nen route nay phai chay duoc.
func TestDangNhapQuanTriKhongCanToken(t *testing.T) {
	env := taoTruongDongVoiRouteAdmin(t)

	resp := env.goi(t, http.MethodPost, "/api/v1/admin/auth/login", "")
	if resp.Code == http.StatusUnauthorized {
		t.Error("route dang nhap quan tri phai cong khai, khong duoc yeu cau token")
	}
}

// TestDuLieuPhanHoiCoProblem bao ve dinh dang loi chuan cua Gateway.
//
// Khi bi tu choi, Gateway tra ve problem JSON, khong phai loi bac HTML.
func TestDuLieuPhanHoiCoProblem(t *testing.T) {
	env := taoTruongDongVoiRouteAdmin(t)
	token := phatToken(t, testSecret, userIDHopLe, 1, "HR", time.Hour)

	resp := env.goi(t, http.MethodGet, "/api/v1/admin/me", token)
	var problem map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &problem); err != nil {
		t.Fatalf("phan hoi loi phai la JSON: %v", err)
	}
	if problem["type"] == nil {
		t.Errorf("problem phai co truong type, nhan %v", problem)
	}
}
