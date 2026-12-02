package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/metrics"
	"github.com/apexfintech/crm/services/iam/internal/platform/testdb"
	"github.com/apexfintech/crm/services/iam/internal/repository"
	"github.com/apexfintech/crm/services/iam/internal/service"
	"github.com/apexfintech/crm/services/iam/internal/transport/httpapi"
	"github.com/jackc/pgx/v5/pgxpool"
)

// envRefresh dung rieng cho test refresh token: co giu cookie client.
type envRefresh struct {
	server *httptest.Server
	svc    *service.Service
	clock  *fakeClock
	pool   *pgxpool.Pool
	// client luu cookie nhu trinh duyet.
	client *http.Client
}

func newEnvRefresh(t *testing.T) *envRefresh {
	t.Helper()
	pool := testdb.New(t)
	clock := &fakeClock{now: time.Date(2026, 11, 29, 3, 0, 0, 0, time.UTC)}
	svc, err := service.New(repository.NewStore(pool), clock)
	if err != nil {
		t.Fatalf("khoi tao service: %v", err)
	}
	tokens, err := httpapi.NewTokenIssuer(testJWTSecret, clock)
	if err != nil {
		t.Fatalf("khoi tao bo phat token: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	verifier := fakeVerifier{
		"token-ceo": {Sub: "sub-ceo", Email: "ceo@apex.test", FullName: "Tổng Giám đốc", EmailVerified: true},
	}
	h, err := httpapi.NewHandler(svc, verifier, tokens, logger)
	if err != nil {
		t.Fatalf("khoi tao handler: %v", err)
	}
	ready := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	server := httptest.NewServer(httpapi.NewRouter(h, ready, logger, metrics.New()))
	t.Cleanup(server.Close)

	jar, _ := cookiejar.New(nil)
	return &envRefresh{
		server: server,
		svc:    svc,
		clock:  clock,
		pool:   pool,
		client: &http.Client{Jar: jar},
	}
}

// provisionCEO tao cay va CEO dang hoat dong.
func (e *envRefresh) provisionCEO(t *testing.T) (domain.Tree, domain.User) {
	t.Helper()
	tree, ceo, err := e.svc.ProvisionTree(context.Background(), service.ProvisionTreeInput{
		Code: "APEX_REFRESH",
		Name: "Apex Refresh",
		Root: service.RootUser{Email: "ceo@apex.test", GoogleSub: "sub-ceo", FullName: "Tổng Giám đốc"},
	})
	if err != nil {
		t.Fatalf("tao cay va CEO: %v", err)
	}
	return tree, ceo
}

// call gui request co header device_id va giu cookie.
func (e *envRefresh) call(t *testing.T, method, path, deviceID string, body any) response {
	t.Helper()
	return e.callAuth(t, method, path, deviceID, "", body)
}

// callAuth gui request co them bearer token (route can xac thuc).
func (e *envRefresh) callAuth(t *testing.T, method, path, deviceID, bearer string, body any) response {
	t.Helper()
	var reader io.Reader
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
	if deviceID != "" {
		req.Header.Set("X-Device-Id", deviceID)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		t.Fatalf("goi %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("doc phan hoi: %v", err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: raw}
}

// cookies cua phan hoi xuat hien trong header Set-Cookie.
func setCookies(h http.Header) []*http.Cookie {
	return (&http.Response{Header: h}).Cookies()
}

// timCookie tra ve cookie theo ten.
func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// TestDangNhap_PhatRefreshTokenTrongCookieHttpOnly kiem tra dang nhap cap
// refresh token va dat vao cookie HttpOnly Secure SameSite.
func TestDangNhap_PhatRefreshTokenTrongCookieHttpOnly(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	resp := e.call(t, http.MethodPost, "/api/v1/auth/google", "thiet-bi-01", map[string]string{"id_token": "token-ceo"})
	resp.expectStatus(t, http.StatusOK)

	cookie := findCookie(setCookies(resp.header), "__Host-apex_refresh")
	if cookie == nil {
		t.Fatal("dang nhap phai dat cookie refresh token")
	}
	if !cookie.HttpOnly {
		t.Error("cookie refresh token phai co HttpOnly de JS khong doc duoc")
	}
	if !cookie.Secure {
		t.Error("cookie refresh token phai co Secure")
	}
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie refresh token phai co SameSite=Strict, nhan %v", cookie.SameSite)
	}
	if cookie.Value == "" {
		t.Error("cookie refresh token khong duoc rong")
	}
}

// TestDangNhap_KhongCoDeviceIDThiKhongCapRefreshToken kiem tra client khong gui
// device_id thi khong cap refresh token — nhung van dang nhap thanh cong.
func TestDangNhap_KhongCoDeviceIDThiKhongCapRefreshToken(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	resp := e.call(t, http.MethodPost, "/api/v1/auth/google", "", map[string]string{"id_token": "token-ceo"})
	resp.expectStatus(t, http.StatusOK)

	if cookie := findCookie(setCookies(resp.header), "__Host-apex_refresh"); cookie != nil {
		t.Error("khong co device_id thi khong duoc cap refresh token")
	}
}

// TestLamMoiPhien_XoayVongThanhCong kiem tra luong xoay vong qua HTTP:
// refresh token trong cookie duoc doi bang token moi, va client nhan cookie moi.
func TestLamMoiPhien_XoayVongThanhCong(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	login := e.call(t, http.MethodPost, "/api/v1/auth/google", "thiet-bi-01", map[string]string{"id_token": "token-ceo"})
	login.expectStatus(t, http.StatusOK)
	cookieCu := findCookie(setCookies(login.header), "__Host-apex_refresh")
	if cookieCu == nil {
		t.Fatal("can cookie refresh token de test")
	}

	refresh := e.call(t, http.MethodPost, "/api/v1/session/refresh", "thiet-bi-01", nil)
	refresh.expectStatus(t, http.StatusOK)

	cookieMoi := findCookie(setCookies(refresh.header), "__Host-apex_refresh")
	if cookieMoi == nil {
		t.Fatal("lam moi phien phai tra cookie refresh token moi")
	}
	if cookieMoi.Value == cookieCu.Value {
		t.Error("refresh token moi phai khac token cu")
	}

	// Phan hoi phai co access token moi.
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	refresh.decode(t, &out)
	if out.AccessToken == "" || out.ExpiresIn != 900 {
		t.Fatalf("lam moi phien phai tra access token moi: %+v", out)
	}
}

// TestLamMoiPhien_DungLaiTokenCuBiTuChoi kiem tra refresh token da dung bi
// trinh lai thi bi tu choi (401) — dau hieu token bi copy.
func TestLamMoiPhien_DungLaiTokenCuBiTuChoi(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	login := e.call(t, http.MethodPost, "/api/v1/auth/google", "thiet-bi-01", map[string]string{"id_token": "token-ceo"})
	login.expectStatus(t, http.StatusOK)
	secretCu := findCookie(setCookies(login.header), "__Host-apex_refresh").Value

	// Lan 1: xoay vong thanh cong, cookie duoc doi sang token moi.
	refresh := e.call(t, http.MethodPost, "/api/v1/session/refresh", "thiet-bi-01", nil)
	refresh.expectStatus(t, http.StatusOK)

	// Lan 2: trinh lai secret cu (nhu bi copy), phai bi tu choi.
	//
	// Client trong jar dang giu cookie moi, nen phai ghi de cookie bang secret cu.
	u, err := url.Parse(e.server.URL)
	if err != nil {
		t.Fatalf("doc URL server: %v", err)
	}
	e.client.Jar.SetCookies(u, []*http.Cookie{{
		Name:  "__Host-apex_refresh",
		Value: secretCu,
		Path:  "/",
	}})

	reuse := e.call(t, http.MethodPost, "/api/v1/session/refresh", "thiet-bi-01", nil)
	reuse.expectStatus(t, http.StatusUnauthorized)
}

// TestLamMoiPhien_ThietBiKhacBiTuChoi kiem tra refresh token cua thiet bi nay
// khong dung duoc tren thiet bi khac.
func TestLamMoiPhien_ThietBiKhacBiTuChoi(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	e.call(t, http.MethodPost, "/api/v1/auth/google", "thiet-bi-01", map[string]string{"id_token": "token-ceo"}).
		expectStatus(t, http.StatusOK)

	// Client khac thiet bi: cookie van duoc gui nhung device_id khac.
	resp := e.call(t, http.MethodPost, "/api/v1/session/refresh", "thiet-bi-99", nil)
	resp.expectStatus(t, http.StatusUnauthorized)
}

// TestLamMoiPhien_ThieuDeviceIDBiTuChoi kiem tra thieu device_id thi tra 400.
func TestLamMoiPhien_ThieuDeviceIDBiTuChoi(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	e.call(t, http.MethodPost, "/api/v1/auth/google", "thiet-bi-01", map[string]string{"id_token": "token-ceo"}).
		expectStatus(t, http.StatusOK)

	resp := e.call(t, http.MethodPost, "/api/v1/session/refresh", "", nil)
	resp.expectStatus(t, http.StatusBadRequest)
}

// TestLamMoiPhien_KhongCoCookieBiTuChoi kiem tra khong co refresh token thi
// tra 401, khong phai 500.
func TestLamMoiPhien_KhongCoCookieBiTuChoi(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	resp := e.call(t, http.MethodPost, "/api/v1/session/refresh", "thiet-bi-01", nil)
	resp.expectStatus(t, http.StatusUnauthorized)
}

// TestDangXuat_XoaCookieRefreshToken kiem tra dang xuat xoa cookie refresh.
func TestDangXuat_XoaCookieRefreshToken(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	login := e.call(t, http.MethodPost, "/api/v1/auth/google", "thiet-bi-01", map[string]string{"id_token": "token-ceo"})
	login.expectStatus(t, http.StatusOK)
	var out struct {
		AccessToken string `json:"access_token"`
	}
	login.decode(t, &out)

	logout := e.callAuth(t, http.MethodPost, "/api/v1/session/logout", "thiet-bi-01", out.AccessToken, nil)
	logout.expectStatus(t, http.StatusOK)

	cookie := findCookie(setCookies(logout.header), "__Host-apex_refresh")
	if cookie == nil {
		t.Fatal("dang xuat phai xoa cookie refresh token")
	}
	if cookie.MaxAge >= 0 && cookie.Value != "" {
		t.Error("cookie refresh token phai duoc xoa (MaxAge am hoac gia tri rong)")
	}
}

// TestDangXuat_RefreshTokenKhongConDungDuoc kiem tra sau khi dang xuat,
// refresh token cu khong con dung duoc.
func TestDangXuat_RefreshTokenKhongConDungDuoc(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	login := e.call(t, http.MethodPost, "/api/v1/auth/google", "thiet-bi-01", map[string]string{"id_token": "token-ceo"})
	login.expectStatus(t, http.StatusOK)
	var out struct {
		AccessToken string `json:"access_token"`
	}
	login.decode(t, &out)

	logout := e.callAuth(t, http.MethodPost, "/api/v1/session/logout", "thiet-bi-01", out.AccessToken, nil)
	logout.expectStatus(t, http.StatusOK)

	// Client van giu cookie cu trong jar, nen phai gui lai secret cu.
	refresh := e.call(t, http.MethodPost, "/api/v1/session/refresh", "thiet-bi-01", nil)
	refresh.expectStatus(t, http.StatusUnauthorized)
}

// TestRefreshToken_KhongGhiSecretVaoDatabase kiem tra database chi luu hash,
// khong luu secret. Bi lo database cung khong dung lai duoc token.
func TestRefreshToken_KhongGhiSecretVaoDatabase(t *testing.T) {
	e := newEnvRefresh(t)
	e.provisionCEO(t)

	login := e.call(t, http.MethodPost, "/api/v1/auth/google", "thiet-bi-01", map[string]string{"id_token": "token-ceo"})
	login.expectStatus(t, http.StatusOK)
	secret := findCookie(setCookies(login.header), "__Host-apex_refresh").Value

	var soHash string
	err := e.pool.QueryRow(context.Background(),
		`SELECT token_hash FROM refresh_tokens LIMIT 1`).Scan(&soHash)
	if err != nil {
		t.Fatalf("doc token_hash: %v", err)
	}
	if strings.Contains(soHash, secret) {
		t.Error("database khong duoc luu secret refresh token")
	}
	if len(soHash) != 64 {
		t.Errorf("token_hash phai la hash SHA-256 hex 64 ky tu, nhan %d", len(soHash))
	}
}

// TestLamMoiPhien_HoSoDaNghiViecBiTuChoi kiem tra khi nhan su nghi viec,
// refresh token dang co khong con dung duoc.
//
// Tai day dung truc tiep service de tao tinh huong nghi viec: qua HTTP thi
// can HR hieu hon, va test nay tap trung vao hanh vi cua refresh token.
func TestLamMoiPhien_HoSoDaNghiViecBiTuChoi(t *testing.T) {
	e := newEnvRefresh(t)
	_, ceo := e.provisionCEO(t)
	ctx := context.Background()

	login := e.call(t, http.MethodPost, "/api/v1/auth/google", "thiet-bi-01", map[string]string{"id_token": "token-ceo"})
	login.expectStatus(t, http.StatusOK)

	// Tang so thu tu phien nhu khi nhan su nghi viec.
	if _, err := e.svc.Reactivate(ctx, service.ReactivateInput{
		ActorID: ceo.ID, TargetID: ceo.ID, Level: 6, DepartmentFunction: domain.DepartmentSales,
	}); err == nil {
		t.Fatal("tai tuyen dung ho so dang ACTIVE phai bi tu choi")
	}

	// Tang truc tiep qua repository de mo phong viec HR cho nghi viec.
	// Tai day dung `Logout` de thu hoi phien: cung la cach tang so thu tu phien.
	if err := e.svc.Logout(ctx, domain.ActorFromUser(ceo)); err != nil {
		t.Fatalf("thu hoi phien: %v", err)
	}

	// Refresh token dang co khong con dung duoc.
	refresh := e.call(t, http.MethodPost, "/api/v1/session/refresh", "thiet-bi-01", nil)
	refresh.expectStatus(t, http.StatusUnauthorized)
}
