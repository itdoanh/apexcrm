package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/metrics"
	"github.com/apexfintech/crm/services/iam/internal/platform/secretbox"
	"github.com/apexfintech/crm/services/iam/internal/platform/testdb"
	"github.com/apexfintech/crm/services/iam/internal/platform/totp"
	"github.com/apexfintech/crm/services/iam/internal/repository"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/apexfintech/crm/services/iam/internal/transport/httpapi"
)

// envAdmin là môi trường test tích hợp cho luồng System Admin.
type envAdmin struct {
	server *httptest.Server
	svc    *service.Service
	clock  *fakeClock
	secret string
}

func newEnvAdmin(t *testing.T) *envAdmin {
	t.Helper()
	pool := testdb.New(t)
	clock := &fakeClock{now: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	svc, err := service.New(repository.NewStore(pool), clock)
	if err != nil {
		t.Fatalf("khoi tao service: %v", err)
	}
	box, err := secretbox.New(make([]byte, secretbox.KeySize))
	if err != nil {
		t.Fatalf("khoi tao secretbox: %v", err)
	}
	auth, err := service.NewAdminAuthenticator(box, clock)
	if err != nil {
		t.Fatalf("khoi tao xac thuc quan tri: %v", err)
	}
	svc.SetAdminAuthenticator(auth)

	tokens, err := httpapi.NewTokenIssuer(testJWTSecret, clock)
	if err != nil {
		t.Fatalf("khoi tao bo phat token: %v", err)
	}
	adminTokens, err := httpapi.NewAdminTokenIssuer(testJWTSecret, clock)
	if err != nil {
		t.Fatalf("khoi tao bo phat token quan tri: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, err := httpapi.NewHandlerWithSession(svc, fakeVerifier{}, tokens, logger, false, "", "", false)
	if err != nil {
		t.Fatalf("khoi tao handler: %v", err)
	}
	if err := h.EnableAdmin(adminTokens, clock); err != nil {
		t.Fatalf("bat luong quan tri: %v", err)
	}

	ready := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	server := httptest.NewServer(httpapi.NewRouter(h, ready, logger, metrics.New()))
	t.Cleanup(server.Close)

	return &envAdmin{server: server, svc: svc, clock: clock}
}

// callAdmin gui request toi endpoint quan tri.
func (e *envAdmin) callAdmin(t *testing.T, method, path, bearer string, body any) (int, map[string]any) {
	t.Helper()
	reader := io.Reader(nil)
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("ma hoa body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("tao request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("goi %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("doc phan hoi: %v", err)
	}
	var out map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return resp.StatusCode, out
}

// taoAdmin tao tai khoan quan tri de test.
func (e *envAdmin) taoAdmin(t *testing.T, email, password string) string {
	t.Helper()
	admin, err := e.svc.AdminCreate(t.Context(), service.AdminCreateInput{
		Email:    email,
		FullName: "Quản trị hệ thống",
		Password: password,
	})
	if err != nil {
		t.Fatalf("tao admin: %v", err)
	}
	return admin.ID
}

// TestDangNhapAdmin_HaiBuoc kiem tra luong dang nhap 2 buoc: mat khau
// dung thi tra secret TOTP, nhap ma TOTP dung thi tra access token.
func TestDangNhapAdmin_HaiBuoc(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)

	// Buoc 1: mat khau dung, chua co ma TOTP.
	status, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau,
	})
	if status != http.StatusOK {
		t.Fatalf("buoc 1 tra status %d: %v", status, out)
	}
	if out["stage"] != "PASSWORD_OK" {
		t.Errorf("buoc 1 phai tra stage PASSWORD_OK, nhan %v", out["stage"])
	}
	secret, ok := out["totp_secret"].(string)
	if !ok || secret == "" {
		t.Fatalf("buoc 1 phai tra bí mật TOTP để thiết lập, nhan %v", out["totp_secret"])
	}
	if uri, _ := out["totp_provisioning_uri"].(string); uri == "" {
		t.Error("buoc 1 phai tra URI otpauth de quet ma QR")
	}

	// Buoc 2: nhap ma TOTP tu secret vua tra.
	code, err := totp.Code(secret, e.clock.Now())
	if err != nil {
		t.Fatalf("sinh ma TOTP: %v", err)
	}
	status, out = e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau, "totp_code": code,
	})
	if status != http.StatusOK {
		t.Fatalf("buoc 2 tra status %d: %v", status, out)
	}
	if out["stage"] != "COMPLETE" {
		t.Errorf("buoc 2 phai tra stage COMPLETE, nhan %v", out["stage"])
	}
	accessToken, ok := out["access_token"].(string)
	if !ok || accessToken == "" {
		t.Fatalf("buoc 2 phai tra access token, nhan %v", out["access_token"])
	}

	// Token phai duoc dung de goi endpoint quan tri.
	status, out = e.callAdmin(t, http.MethodGet, "/api/v1/admin/me", accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("GET /admin/me tra status %d: %v", status, out)
	}
	if out["email"] != email {
		t.Errorf("email tra ve = %v, mong doi %s", out["email"], email)
	}
}

// TestDangNhapAdmin_SaiMatKhau kiem tra mat khau sai bi tu choi va khong
// cap access token.
func TestDangNhapAdmin_SaiMatKhau(t *testing.T) {
	e := newEnvAdmin(t)
	e.taoAdmin(t, "admin@apex.test", "mat-khau-quan-tri-12")

	status, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": "admin@apex.test", "password": "mat-khau-sai-12",
	})
	if status != http.StatusForbidden {
		t.Errorf("sai mat khau phai tra 403, nhan %d: %v", status, out)
	}
	if _, ok := out["access_token"]; ok {
		t.Error("sai mat khau khong duoc cap access token")
	}
}

// TestDangNhapAdmin_SaiMaTOTP kiem tra ma TOTP sai bi tu choi.
func TestDangNhapAdmin_SaiMaTOTP(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)

	// Buoc 1: thiet lap TOTP.
	_, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau,
	})
	secret, ok := out["totp_secret"].(string)
	if !ok || secret == "" {
		t.Fatalf("khong nhan duoc secret TOTP: %v", out)
	}
	valid, err := totp.Code(secret, e.clock.Now())
	if err != nil {
		t.Fatalf("sinh ma TOTP: %v", err)
	}
	wrong := "000000"
	if valid == wrong {
		wrong = "999999"
	}

	status, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau, "totp_code": wrong,
	})
	if status != http.StatusForbidden {
		t.Errorf("sai ma TOTP phai tra 403, nhan %d: %v", status, out)
	}
	if _, ok := out["access_token"]; ok {
		t.Error("sai ma TOTP khong duoc cap access token")
	}
}

// TestDangNhapAdmin_KhongChapNhanTokenNghiepVu kiem tra token cua tai khoan
// nghiep vu khong goi duoc endpoint quan tri.
//
// Day la yeu cau "Strict Identity Separation" (yeucau.md §2.1): hai loai
// tai khoan phai tach biet hoan toan, ke ca o muc token.
func TestDangNhapAdmin_KhongChapNhanTokenNghiepVu(t *testing.T) {
	e := newEnvAdmin(t)
	tokens, err := httpapi.NewTokenIssuer(testJWTSecret, e.clock)
	if err != nil {
		t.Fatalf("khoi tao bo phat token: %v", err)
	}
	userToken, err := tokens.Issue(domain.User{
		ID:    "01a22b72-1111-2222-3333-444455556666",
		Email: "nhan-vien@apex.test",
	})
	if err != nil {
		t.Fatalf("phat token nghiep vu: %v", err)
	}

	status, _ := e.callAdmin(t, http.MethodGet, "/api/v1/admin/me", userToken, nil)
	if status != http.StatusUnauthorized {
		t.Errorf("token nghiep vu khong duoc goi endpoint quan tri, nhan status %d", status)
	}
}

// TestDangXuatAdmin_ThuHoiToken kiem tra dang xuat thu hoi access token ngay.
//
// Co che giong dang xuat cua tai khoan nghiep vu: so thu tu phien tang, nen
// moi access token dang cam deu mat hieu luc. Hanh dong nay khong the hoan tac
// bang cach dung lai token cu.
func TestDangXuatAdmin_ThuHoiToken(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)

	// Dang nhap hai buoc de lay access token.
	_, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau,
	})
	secret, ok := out["totp_secret"].(string)
	if !ok || secret == "" {
		t.Fatalf("khong nhan duoc secret TOTP: %v", out)
	}
	code, err := totp.Code(secret, e.clock.Now())
	if err != nil {
		t.Fatalf("sinh ma TOTP: %v", err)
	}
	_, out = e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau, "totp_code": code,
	})
	accessToken, ok := out["access_token"].(string)
	if !ok || accessToken == "" {
		t.Fatalf("khong nhan duoc access token: %v", out)
	}

	// Token con hieu luc truoc khi dang xuat.
	status, _ := e.callAdmin(t, http.MethodGet, "/api/v1/admin/me", accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("truoc khi dang xuat, /admin/me phai tra 200, nhan %d", status)
	}

	// Dang xuat.
	status, out = e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/logout", accessToken, nil)
	if status != http.StatusOK {
		t.Fatalf("dang xuat tra status %d: %v", status, out)
	}

	// Token phai bi thu hoi ngay lap tuc.
	status, _ = e.callAdmin(t, http.MethodGet, "/api/v1/admin/me", accessToken, nil)
	if status != http.StatusUnauthorized {
		t.Errorf("token sau khi dang xuat phai bi tu choi, nhan status %d", status)
	}
}

// TestDangXuatAdmin_ThieuToken kiem tra dang xuat khong co token bi tu choi.
func TestDangXuatAdmin_ThieuToken(t *testing.T) {
	e := newEnvAdmin(t)
	status, _ := e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/logout", "", nil)
	if status != http.StatusUnauthorized {
		t.Errorf("dang xuat khong co token phai tra 401, nhan %d", status)
	}
}

// TestAdmin_DoiCauHinhPhien_ChoCaHai kiem tra System Admin doi duoc ca han
// nhan su lan han quan tri.
//
// Hoi quy: `audit_events.actor_id` co rang buoc khoa ngoai toi `users(id)`,
// trong khi System Admin nam o bang `system_admins`. Neu ghi `actor_id` bang
// ma tai khoan quan tri, PostgreSQL tra loi vi pham rang buoc va toan bo thao
// tac tra ve 500. Test nay khoa lại hành vi đúng.
func TestAdmin_DoiCauHinhPhien_ChoCaHai(t *testing.T) {
	e := newEnvAdmin(t)
	const email = "admin@apex.test"
	const matKhau = "mat-khau-quan-tri-12"
	e.taoAdmin(t, email, matKhau)

	// Dang nhap hai buoc de lay access token.
	_, out := e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau,
	})
	secret, ok := out["totp_secret"].(string)
	if !ok || secret == "" {
		t.Fatalf("khong nhan duoc secret TOTP: %v", out)
	}
	code, err := totp.Code(secret, e.clock.Now())
	if err != nil {
		t.Fatalf("sinh ma TOTP: %v", err)
	}
	_, out = e.callAdmin(t, http.MethodPost, "/api/v1/admin/auth/login", "", map[string]string{
		"email": email, "password": matKhau, "totp_code": code,
	})
	accessToken, ok := out["access_token"].(string)
	if !ok || accessToken == "" {
		t.Fatalf("khong nhan duoc access token: %v", out)
	}

	// System Admin doi ca hai han.
	status, out := e.callAdmin(t, http.MethodPut, "/api/v1/admin/session-settings", accessToken, map[string]int{
		"staff_session_days": 360,
		"admin_session_days": 360,
	})
	if status != http.StatusOK {
		t.Fatalf("doi cau hinh phien tra status %d: %v", status, out)
	}
	if got, _ := out["staff_session_days"].(float64); int(got) != 360 {
		t.Errorf("han nhan su phai la 360, nhan %v", out["staff_session_days"])
	}
	if got, _ := out["admin_session_days"].(float64); int(got) != 360 {
		t.Errorf("han quan tri phai la 360, nhan %v", out["admin_session_days"])
	}

	// Gia tri ngoai khoang 1..360 bi tu choi.
	status, out = e.callAdmin(t, http.MethodPut, "/api/v1/admin/session-settings", accessToken, map[string]int{
		"staff_session_days": 361,
		"admin_session_days": 7,
	})
	if status != http.StatusBadRequest {
		t.Errorf("han 361 ngay phai bi tu choi, nhan status %d: %v", status, out)
	}
	if out["code"] != "SO_NGAY_KHONG_HOP_LE" {
		t.Errorf("ma loi phai la SO_NGAY_KHONG_HOP_LE, nhan %v", out["code"])
	}
}
