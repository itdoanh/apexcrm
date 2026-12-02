package httpapi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

// fakeClock là đồng hồ được inject để kiểm soát hạn token và link mời.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

// fakeVerifier thay Google ở ranh giới ngoài: mỗi id_token ánh xạ tới một hồ sơ Google đã xác minh.
// Mọi tầng bên trong (router, middleware, handler, service, repository, PostgreSQL) đều là code thật.
type fakeVerifier map[string]domain.GoogleProfile

func (f fakeVerifier) Verify(_ context.Context, raw string) (domain.GoogleProfile, error) {
	p, ok := f[raw]
	if !ok {
		return domain.GoogleProfile{}, httpapi.ErrTokenInvalid
	}
	return p, nil
}

// testJWTSecret là khóa ký JWT ngẫu nhiên, sinh mỗi lần chạy test, không lưu trong mã nguồn.
var testJWTSecret = mustRandomSecret()

func mustRandomSecret() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic("không sinh được khóa kiểm thử: " + err.Error())
	}
	return hex.EncodeToString(buf)
}

type env struct {
	server *httptest.Server
	svc    *service.Service
	clock  *fakeClock
	// pool là kết nối PostgreSQL của test, dùng để đọc dữ liệu mà API
	// không trả về (ví dụ token đặt mật khẩu nằm trong sự kiện outbox).
	pool *pgxpool.Pool
}

// newEnv dựng stack HTTP: router, middleware, handler, service và repository trên PostgreSQL test riêng.
func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	clock := &fakeClock{now: time.Date(2026, 11, 29, 3, 0, 0, 0, time.UTC)}
	svc, err := service.New(repository.NewStore(pool), clock)
	if err != nil {
		t.Fatalf("khởi tạo service: %v", err)
	}
	tokens, err := httpapi.NewTokenIssuer(testJWTSecret, clock)
	if err != nil {
		t.Fatalf("khởi tạo bộ phát token: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	verifier := fakeVerifier{
		"token-ceo": {Sub: "sub-ceo", Email: "ceo@apex.test", FullName: "Tổng Giám đốc", EmailVerified: true},
		"token-nv":  {Sub: "sub-nv", Email: "nv@apex.test", FullName: "Nhân viên", EmailVerified: true},
		"token-la":  {Sub: "sub-la", Email: "la@evil.test", FullName: "Người ngoài", EmailVerified: true},
	}
	h, err := httpapi.NewHandler(svc, verifier, tokens, logger)
	if err != nil {
		t.Fatalf("khởi tạo handler: %v", err)
	}
	ready := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	server := httptest.NewServer(httpapi.NewRouter(h, ready, logger, metrics.New()))
	t.Cleanup(server.Close)
	return &env{server: server, svc: svc, clock: clock, pool: pool}
}

// db trả về kết nối PostgreSQL của test.
func (e *env) db() *pgxpool.Pool { return e.pool }

// provisionCEO tạo cây và CEO đang hoạt động, trả về cây và hồ sơ CEO.
func (e *env) provisionCEO(t *testing.T) (domain.Tree, domain.User) {
	t.Helper()
	tree, ceo, err := e.svc.ProvisionTree(context.Background(), service.ProvisionTreeInput{
		Code: "APEX_HTTP",
		Name: "Apex HTTP",
		Root: service.RootUser{Email: "ceo@apex.test", GoogleSub: "sub-ceo", FullName: "Tổng Giám đốc"},
	})
	if err != nil {
		t.Fatalf("tạo cây và CEO: %v", err)
	}
	return tree, ceo
}

type response struct {
	status int
	header http.Header
	body   []byte
}

// call gửi request HTTP thật tới server test. body nil nghĩa là không có nội dung.
func (e *env) call(t *testing.T, method, path, bearer string, body any) response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("mã hóa body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("tạo request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("gọi %s %s: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("đọc phản hồi: %v", err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: raw}
}

func (r response) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("giải mã JSON %q: %v", r.body, err)
	}
}

func (r response) expectStatus(t *testing.T, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("mã HTTP: muốn %d, nhận %d, nội dung: %s", want, r.status, r.body)
	}
}

// expectProblem kiểm tra phản hồi lỗi đúng chuẩn RFC 9457 và mã lỗi có cấu trúc.
func (r response) expectProblem(t *testing.T, wantStatus int, wantCode string) {
	t.Helper()
	r.expectStatus(t, wantStatus)
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content-type lỗi phải là application/problem+json, nhận %q", ct)
	}
	var p struct {
		Type   string `json:"type"`
		Title  string `json:"title"`
		Status int    `json:"status"`
		Code   string `json:"code"`
	}
	r.decode(t, &p)
	if p.Status != wantStatus || p.Code != wantCode || p.Title == "" || p.Type == "" {
		t.Fatalf("problem sai: %+v, nội dung: %s", p, r.body)
	}
}

// loginToken đăng nhập bằng Google và trả access token của hồ sơ đang ACTIVE.
func (e *env) loginToken(t *testing.T, idToken string) string {
	t.Helper()
	resp := e.call(t, http.MethodPost, "/api/v1/auth/google", "", map[string]string{"id_token": idToken})
	resp.expectStatus(t, http.StatusOK)
	var out struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int    `json:"expires_in"`
	}
	resp.decode(t, &out)
	if out.TokenType != "Bearer" || out.ExpiresIn != 900 || out.AccessToken == "" {
		t.Fatalf("phản hồi đăng nhập sai: %+v", out)
	}
	return out.AccessToken
}

// createInvite tạo link mời qua HTTP và trả token link.
func (e *env) createInvite(t *testing.T, bearer string, nodeID int64, dept string, level int) string {
	t.Helper()
	resp := e.call(t, http.MethodPost, "/api/v1/invitations", bearer, map[string]any{
		"node_id": nodeID, "department_function": dept, "level": level, "ttl_hours": 24,
	})
	resp.expectStatus(t, http.StatusCreated)
	var out struct {
		Token string `json:"token"`
	}
	resp.decode(t, &out)
	if len(out.Token) < 16 {
		t.Fatalf("token link mời quá ngắn: %q", out.Token)
	}
	return out.Token
}

// accept đăng ký qua link mời và trả hồ sơ vừa tạo.
func (e *env) accept(t *testing.T, idToken, inviteToken string) httpapi.UserDTO {
	t.Helper()
	resp := e.call(t, http.MethodPost, "/api/v1/invitations/accept", "", map[string]string{
		"id_token": idToken, "invite_token": inviteToken,
	})
	resp.expectStatus(t, http.StatusCreated)
	var out struct {
		User httpapi.UserDTO `json:"user"`
	}
	resp.decode(t, &out)
	return out.User
}

func TestDangNhap_CEOActiveNhanToken(t *testing.T) {
	e := newEnv(t)
	_, ceo := e.provisionCEO(t)

	token := e.loginToken(t, "token-ceo")
	me := e.call(t, http.MethodGet, "/api/v1/me", token, nil)
	me.expectStatus(t, http.StatusOK)
	var dto httpapi.UserDTO
	me.decode(t, &dto)
	if dto.ID != ceo.ID || dto.Email != "ceo@apex.test" || dto.Status != "ACTIVE" {
		t.Fatalf("/me trả hồ sơ sai: %+v", dto)
	}
	if !strings.HasPrefix(dto.EmployeeCode, "APX-") {
		t.Fatalf("mã nhân viên sai: %q", dto.EmployeeCode)
	}
	if strings.Contains(string(me.body), "sub-ceo") {
		t.Fatalf("phản hồi không được lộ google_sub")
	}
}

func TestDangNhap_GoogleChuaGanHoSoBiTuChoi(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	e.call(t, http.MethodPost, "/api/v1/auth/google", "", map[string]string{"id_token": "token-la"}).
		expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")
}

func TestDangNhap_TokenGoogleSaiBiTuChoi(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	e.call(t, http.MethodPost, "/api/v1/auth/google", "", map[string]string{"id_token": "rac"}).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
}

func TestXacThuc_ThieuVaSaiTokenBiTuChoi(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)

	e.call(t, http.MethodGet, "/api/v1/me", "", nil).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
	e.call(t, http.MethodGet, "/api/v1/me", "chuoi-khong-phai-jwt", nil).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
}

func TestXacThuc_TokenSaiKhoaBiTuChoi(t *testing.T) {
	e := newEnv(t)
	_, ceo := e.provisionCEO(t)
	other, err := httpapi.NewTokenIssuer("mot-khoa-khac-hoan-toan-khong-trung-khop-999", e.clock)
	if err != nil {
		t.Fatalf("khởi tạo bộ phát token khác: %v", err)
	}
	forged, err := other.Issue(ceo)
	if err != nil {
		t.Fatalf("phát token giả: %v", err)
	}
	e.call(t, http.MethodGet, "/api/v1/me", forged, nil).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
}

func TestXacThuc_TokenHetHanBiTuChoi(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	token := e.loginToken(t, "token-ceo")

	e.clock.now = e.clock.now.Add(16 * time.Minute)
	e.call(t, http.MethodGet, "/api/v1/me", token, nil).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
}

func TestMoVaDangKy_LinkHetHanBiTuChoi(t *testing.T) {
	e := newEnv(t)
	tree, _ := e.provisionCEO(t)
	node, err := e.svc.CreateNode(context.Background(), tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút: %v", err)
	}
	ceoToken := e.loginToken(t, "token-ceo")
	inviteToken := e.createInvite(t, ceoToken, node.ID, domain.DepartmentSales, 6)

	e.clock.now = e.clock.now.Add(48 * time.Hour)
	e.call(t, http.MethodPost, "/api/v1/invitations/accept", "", map[string]string{
		"id_token": "token-nv", "invite_token": inviteToken,
	}).expectProblem(t, http.StatusGone, "LINK_MOI_KHONG_HIEU_LUC")
}

func TestMoVaDangKy_NguoiDangKyChoDuyetVaChuaDangNhapDuoc(t *testing.T) {
	e := newEnv(t)
	tree, _ := e.provisionCEO(t)
	node, err := e.svc.CreateNode(context.Background(), tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút: %v", err)
	}
	ceoToken := e.loginToken(t, "token-ceo")
	inviteToken := e.createInvite(t, ceoToken, node.ID, domain.DepartmentSales, 6)

	nv := e.accept(t, "token-nv", inviteToken)
	if nv.Status != string(domain.StatusPendingDeptApproval) || nv.OrgPath != "t1.d2" {
		t.Fatalf("người đăng ký phải chờ duyệt đúng nút: %+v", nv)
	}
	e.call(t, http.MethodPost, "/api/v1/auth/google", "", map[string]string{"id_token": "token-nv"}).
		expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")
}

func TestMoLink_NhanVienCapSauKhongDuocMoi(t *testing.T) {
	e := newEnv(t)
	tree, _ := e.provisionCEO(t)
	node, err := e.svc.CreateNode(context.Background(), tree.ID, "t1.d2", "Khối KD", domain.DepartmentSales)
	if err != nil {
		t.Fatalf("tạo nút: %v", err)
	}
	ceoToken := e.loginToken(t, "token-ceo")
	inviteToken := e.createInvite(t, ceoToken, node.ID, domain.DepartmentSales, 6)

	nv := e.accept(t, "token-nv", inviteToken)
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/approve-step1", ceoToken, map[string]any{
		"level": 6, "activate_directly": true,
	}).expectStatus(t, http.StatusOK)

	nvToken := e.loginToken(t, "token-nv")
	e.call(t, http.MethodPost, "/api/v1/invitations", nvToken, map[string]any{
		"node_id": node.ID, "department_function": domain.DepartmentSales, "level": 6,
	}).expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")
}

// TestVongDoiHoSo_HRDuyetKichHoatVoHieuHoaTaiTuyenDung đi qua toàn bộ vòng đời bằng HTTP:
// CEO bootstrap HR, HR duyệt bước 1 và kích hoạt nhân viên, HR vô hiệu hóa (token bị thu hồi ngay), rồi tái tuyển dụng.
func TestVongDoiHoSo_HRDuyetKichHoatVoHieuHoaTaiTuyenDung(t *testing.T) {
	e := newEnv(t)
	tree, _ := e.provisionCEO(t)
	ctx := context.Background()
	nodeHR, err := e.svc.CreateNode(ctx, tree.ID, "t1.n4", "Nhân sự", domain.DepartmentHR)
	if err != nil {
		t.Fatalf("tạo nút HR: %v", err)
	}
	ceoToken := e.loginToken(t, "token-ceo")

	// Bootstrap: CEO đăng ký và kích hoạt thẳng trưởng phòng HR. Sau đó cây tắt chế độ khởi tạo.
	hrInvite := e.createInvite(t, ceoToken, nodeHR.ID, domain.DepartmentHR, 4)
	hr := e.accept(t, "token-nv", hrInvite)
	e.call(t, http.MethodPost, "/api/v1/users/"+hr.ID+"/approve-step1", ceoToken, map[string]any{
		"level": 4, "activate_directly": true,
	}).expectStatus(t, http.StatusOK)
	hrToken := e.loginToken(t, "token-nv")

	// Nhân viên kinh doanh đăng ký vào nút HR để cùng nhánh với HR.
	nvInvite := e.createInvite(t, hrToken, nodeHR.ID, domain.DepartmentSales, 6)
	nv := e.accept(t, "token-la", nvInvite)

	// Hồ sơ sau bootstrap phải đi qua HR: bước 1 đưa về chờ HR, HR kích hoạt và cấp mã nhân viên.
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/approve-step1", hrToken, map[string]any{
		"level": 6, "activate_directly": false,
	}).expectStatus(t, http.StatusOK)
	act := e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/activate", hrToken, nil)
	act.expectStatus(t, http.StatusOK)
	var active httpapi.UserDTO
	act.decode(t, &active)
	if active.Status != "ACTIVE" || active.EmployeeCode == "" {
		t.Fatalf("sau HR kích hoạt phải ACTIVE và có mã nhân viên: %+v", active)
	}
	nvToken := e.loginToken(t, "token-la")

	// Vô hiệu hóa: HR cho nghỉ việc, token đang có của nhân viên phải mất hiệu lực ngay.
	e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/deactivate", hrToken, nil).expectStatus(t, http.StatusOK)
	e.call(t, http.MethodGet, "/api/v1/me", nvToken, nil).
		expectProblem(t, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE")
	e.call(t, http.MethodPost, "/api/v1/auth/google", "", map[string]string{"id_token": "token-la"}).
		expectProblem(t, http.StatusForbidden, "KHONG_DU_QUYEN")

	// Tái tuyển dụng: giữ nguyên user_id và mã nhân viên, quay lại ACTIVE.
	re := e.call(t, http.MethodPost, "/api/v1/users/"+nv.ID+"/reactivate", hrToken, map[string]any{
		"level": 6, "department_function": domain.DepartmentSales,
	})
	re.expectStatus(t, http.StatusOK)
	var dto httpapi.UserDTO
	re.decode(t, &dto)
	if dto.ID != nv.ID || dto.Status != "ACTIVE" || dto.Level != 6 {
		t.Fatalf("tái tuyển dụng sai: %+v", dto)
	}
	if dto.EmployeeCode != active.EmployeeCode {
		t.Fatalf("tái tuyển dụng phải giữ mã nhân viên, cũ %q mới %q", active.EmployeeCode, dto.EmployeeCode)
	}
	e.loginToken(t, "token-la")
}

func TestDuyet_SaiDinhDangVaJSONBiTuChoi(t *testing.T) {
	e := newEnv(t)
	e.provisionCEO(t)
	ceoToken := e.loginToken(t, "token-ceo")

	e.call(t, http.MethodPost, "/api/v1/users/khong-phai-uuid/activate", ceoToken, nil).
		expectProblem(t, http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE")

	// Trường lạ bị từ chối để không nuốt dữ liệu ngoài ý muốn.
	e.call(t, http.MethodPost, "/api/v1/invitations", ceoToken, map[string]any{
		"node_id": 1, "department_function": domain.DepartmentSales, "level": 6, "khong_co_truong": true,
	}).expectProblem(t, http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE")

	e.call(t, http.MethodPost, "/api/v1/auth/google", "", nil).
		expectProblem(t, http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE")
}

func TestHealthVaRequestID(t *testing.T) {
	e := newEnv(t)
	resp := e.call(t, http.MethodGet, "/healthz", "", nil)
	resp.expectStatus(t, http.StatusOK)
	if resp.header.Get("X-Request-Id") == "" {
		t.Fatalf("mọi phản hồi phải có X-Request-Id")
	}
	e.call(t, http.MethodGet, "/readyz", "", nil).expectStatus(t, http.StatusOK)
}
