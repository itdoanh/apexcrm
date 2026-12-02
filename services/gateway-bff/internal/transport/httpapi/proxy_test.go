package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/gateway-bff/internal/domain"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/metrics"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/valkeycache"
	"github.com/golang-jwt/jwt/v5"
)

// Khóa ký dùng chung cho cả test Gateway và test IAM, nên Gateway xác minh
// được token do IAM phát hành.
const testSecret = "khoa-ky-thu-nghiem-cho-gateway-bff-1234567890"

// userIDHopLe là UUID hợp lệ, dùng làm `sub` trong token.
const userIDHopLe = "01a22b72-1111-2222-3333-444455556666"

// phatToken tạo access token giống hệt cách IAM phát hành.
//
// Hàm này cố tình dùng đúng các claim và đúng issuer/audience của IAM, để
// test bắt được trường hợp Gateway lệch quy ước với IAM.
func phatToken(t *testing.T, secret, subject string, level int, dept string, ttl time.Duration) string {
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
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("ký token: %v", err)
	}
	return signed
}

// storeGiaLap là bộ giả lập TokenVersionStore trong bộ nhớ.
type storeGiaLap struct {
	mu       sync.Mutex
	versions map[string]int64
	// err là lỗi trả về khi đọc bản ghi.
	//
	// Dùng để kiểm chứng hành vi fail-open của Gateway khi Valkey lỗi.
	err error
}

func newStoreGiaLap() *storeGiaLap {
	return &storeGiaLap{versions: map[string]int64{}}
}

func (s *storeGiaLap) TokenVersion(_ context.Context, userID string) (int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return 0, false, s.err
	}
	v, ok := s.versions[userID]
	return v, ok, nil
}

func (s *storeGiaLap) dat(userID string, version int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.versions[userID] = version
}

// limiterGiaLap là bộ giả lập RateLimiter trong bộ nhớ.
type limiterGiaLap struct {
	mu       sync.Mutex
	allowed  bool
	decision valkeycache.RateLimitDecision
	err      error
	calls    int
}

func (l *limiterGiaLap) Allow(_ context.Context, _ string) (valkeycache.RateLimitDecision, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls++
	if l.err != nil {
		return valkeycache.RateLimitDecision{}, l.err
	}
	return l.decision, nil
}

// moiTruongTest gom các phụ thuộc của một test tích hợp.
type moiTruongTest struct {
	handler  http.Handler
	upstream *httptest.Server
	limiter  *limiterGiaLap
	store    *storeGiaLap
}

// taoTruongDong gọi một service phía sau giả lập và dựng Gateway trỏ tới nó.
//
// Tham số `coDiaChi` cho biết có gán địa chỉ của service phía sau hay không.
// Khi false, route tới service đó sẽ trả 503, dùng để kiểm tra trường hợp
// thiếu cấu hình.
func taoTruongDong(t *testing.T, coDiaChi bool) *moiTruongTest {
	t.Helper()

	env := &moiTruongTest{
		limiter: &limiterGiaLap{allowed: true, decision: valkeycache.RateLimitDecision{Allowed: true, Remaining: 99}},
		store:   newStoreGiaLap(),
	}

	diaChiUpstream := ""
	if coDiaChi {
		env.upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintf(w, `{"upstream_path":%q,"auth":%q}`, r.URL.Path, r.Header.Get("Authorization"))
		}))
		t.Cleanup(env.upstream.Close)
		diaChiUpstream = env.upstream.Listener.Addr().String()
	}

	addresses := map[string]string{"leads": diaChiUpstream}
	routes := domain.BuildRoutes([]domain.RouteSpec{
		{Prefix: "/api/v1/leads", Service: "leads"},
		{Prefix: "/api/v1/users", Service: "iam", Portal: domain.PortalAdmin},
		{Prefix: "/api/v1/auth/google", Service: "iam", Public: true},
		{Prefix: "/api/v1/ws", Service: "notify", TokenInSubprotocol: true},
	}, addresses)

	router, err := domain.NewRouter(routes)
	if err != nil {
		t.Fatalf("tạo router: %v", err)
	}
	verifier, err := NewTokenVerifier(testSecret, time.Now)
	if err != nil {
		t.Fatalf("tạo bộ xác minh token: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, err := NewHandler(router, verifier, env.limiter, env.store, logger, metrics.New(), true, "")
	if err != nil {
		t.Fatalf("tạo handler: %v", err)
	}
	env.handler = NewRouter(h, router, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}, logger, metrics.New(), "")

	return env
}

// goiRequest gửi một request tới Gateway và trả về response.
func goiRequest(t *testing.T, h http.Handler, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestKhongCoTokenBiTuCho(t *testing.T) {
	env := taoTruongDong(t, false)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", "")

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("mã trạng thái = %d, mong đợi 401", rec.Code)
	}
	var p problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("phản hồi không phải JSON: %v", err)
	}
	if p.Code != "CHUA_XAC_THUC" {
		t.Errorf("mã lỗi = %q, mong đợi %q", p.Code, "CHUA_XAC_THUC")
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Errorf("kiểu nội dung = %q, mong đợi application/problem+json", ct)
	}
}

func TestTokenSaiChuKyBiTuCho(t *testing.T) {
	env := taoTruongDong(t, false)
	// Token ký bằng khoá khác hoàn toàn.
	token := phatToken(t, "mot-khoa-khac-hoan-toan-khong-trung-khop-999", userIDHopLe, 3, "SALES", time.Hour)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("mã trạng thái = %d, mong đợi 401", rec.Code)
	}
}

func TestTokenHetHanBiTuCho(t *testing.T) {
	env := taoTruongDong(t, false)
	token := phatToken(t, testSecret, userIDHopLe, 3, "SALES", -time.Minute)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("mã trạng thái = %d, mong đợi 401", rec.Code)
	}
}

func TestTokenHopLeDuocChuyenTiep(t *testing.T) {
	env := taoTruongDong(t, true)
	token := phatToken(t, testSecret, userIDHopLe, 3, "SALES", time.Hour)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads/abc", token)

	if rec.Code != http.StatusOK {
		t.Fatalf("mã trạng thái = %d, mong đợi 200. Nội dung: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"upstream_path":"/api/v1/leads/abc"`) {
		t.Errorf("phản hồi không chứa đường dẫn tới service phía sau: %s", rec.Body.String())
	}
}

// TestTokenDuocChuyenTiepNguyenBan là kiểm tra quan trọng: Gateway phải giữ
// nguyên header Authorization để service phía sau tự kiểm tra lại quyền.
func TestTokenDuocChuyenTiepNguyenBan(t *testing.T) {
	env := taoTruongDong(t, true)
	token := phatToken(t, testSecret, userIDHopLe, 3, "SALES", time.Hour)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)

	if rec.Code != http.StatusOK {
		t.Fatalf("mã trạng thái = %d, mong đợi 200", rec.Code)
	}
	var p struct {
		UpstreamPath string `json:"upstream_path"`
		Auth         string `json:"auth"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("phản hồi không phải JSON: %v", err)
	}
	if p.Auth != "Bearer "+token {
		t.Errorf("header Authorization tới service phía sau = %q, mong đợi giữ nguyên token", p.Auth)
	}
}

func TestRouteCongKhaiKhongCanToken(t *testing.T) {
	env := taoTruongDong(t, false)
	// Route công khai không có địa chỉ upstream nên trả 503, chứng tỏ nó đã
	// đi qua bước xác thực (không trả 401).
	rec := goiRequest(t, env.handler, http.MethodPost, "/api/v1/auth/google", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("mã trạng thái = %d, mong đợi 503 (thiếu cấu hình upstream) chứ không phải 401", rec.Code)
	}
}

// TestRouteCongKhaiCungBiGioiHanTanSuat kiểm tra route công khai cũng bị giới
// hạn tần suất, theo địa chỉ IP.
//
// Đăng nhập Google là nơi dễ bị thử mật khẩu hàng loạt, nên route công khai mà
// không giới hạn tần suất là lỗ hổng rõ ràng.
func TestRouteCongKhaiCungBiGioiHanTanSuat(t *testing.T) {
	env := taoTruongDong(t, false)
	env.limiter.decision = valkeycache.RateLimitDecision{Allowed: false, RetryAfter: 15 * time.Second}

	rec := goiRequest(t, env.handler, http.MethodPost, "/api/v1/auth/google", "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("mã trạng thái = %d, mong đợi 429 cho route công khai", rec.Code)
	}
}

func TestTachCongPortalChanCauBusiness(t *testing.T) {
	env := taoTruongDong(t, false)
	// Nhân viên nghiệp vụ (cấp 3, SALES) thuộc cổng Business.
	token := phatToken(t, testSecret, userIDHopLe, 3, "SALES", time.Hour)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/users", token)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("mã trạng thái = %d, mong đợi 403", rec.Code)
	}
	var p problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("phản hồi không phải JSON: %v", err)
	}
	if p.Code != "KHONG_DU_QUYEN" {
		t.Errorf("mã lỗi = %q, mong đợi %q", p.Code, "KHONG_DU_QUYEN")
	}
}

func TestTachCongPortalChoPhepCauAdmin(t *testing.T) {
	env := taoTruongDong(t, false)
	// HR thuộc cổng Admin.
	token := phatToken(t, testSecret, userIDHopLe, 4, "HR", time.Hour)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/users", token)

	// Route `/api/v1/users` trỏ tới service `iam` chưa cấu hình, nên đi qua
	// bước tách cổng thành công rồi mới dừng ở bước thiếu cấu hình.
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("mã trạng thái = %d, mong đợi 503 (thiếu cấu hình upstream)", rec.Code)
	}
}

func TestGioiHanTanSuatTra429(t *testing.T) {
	env := taoTruongDong(t, false)
	env.limiter.decision = valkeycache.RateLimitDecision{Allowed: false, RetryAfter: 30 * time.Second}

	token := phatToken(t, testSecret, userIDHopLe, 3, "SALES", time.Hour)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("mã trạng thái = %d, mong đợi 429", rec.Code)
	}
	if ra := rec.Header().Get("Retry-After"); ra != "30" {
		t.Errorf("header Retry-After = %q, mong đợi %q", ra, "30")
	}
}

// TestValkeyLoiKhongChanNguoiDungHopLe kiểm tra nguyên tắc "fail open" cho
// lớp phòng ngừa: Valkey lỗi thì không chặn người dùng hợp lệ, vì an toàn dữ
// liệu không phụ thuộc vào Gateway mà vào service phía sau.
func TestValkeyLoiKhongChanNguoiDungHopLe(t *testing.T) {
	env := taoTruongDong(t, false)
	env.limiter.err = fmt.Errorf("Valkey không phản hồi")

	token := phatToken(t, testSecret, userIDHopLe, 3, "SALES", time.Hour)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)

	if rec.Code == http.StatusTooManyRequests {
		t.Fatal("lỗi Valkey không được biến thành 429")
	}
	if rec.Code == http.StatusUnauthorized {
		t.Fatal("lỗi Valkey không được biến thành 401")
	}
}

// TestTokenDaThuHoiBiTuCho là kiểm tra cơ chế thu hồi phiên: token_version trong
// Valkey lớn hơn giá trị trong token thì token đó không còn hiệu lực.
func TestTokenDaThuHoiBiTuCho(t *testing.T) {
	env := taoTruongDong(t, false)
	env.store.dat(userIDHopLe, 5)

	token := phatToken(t, testSecret, userIDHopLe, 3, "SALES", time.Hour)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/leads", token)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("mã trạng thái = %d, mong đợi 401 (phiên đã bị thu hồi)", rec.Code)
	}
}

func TestDuongDanKhongTonTaiTra404(t *testing.T) {
	env := taoTruongDong(t, false)
	rec := goiRequest(t, env.handler, http.MethodGet, "/api/v1/khong-co-route", "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("mã trạng thái = %d, mong đợi 404", rec.Code)
	}
}

func TestHealthzVaMetrics(t *testing.T) {
	env := taoTruongDong(t, false)

	rec := goiRequest(t, env.handler, http.MethodGet, "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Errorf("/healthz trả %d, mong đợi 200", rec.Code)
	}

	rec = goiRequest(t, env.handler, http.MethodGet, "/metrics", "")
	if rec.Code != http.StatusOK {
		t.Errorf("/metrics trả %d, mong đợi 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "apex_gateway_http_requests_total") {
		t.Errorf("/metrics không chứa số đo của Gateway: %s", rec.Body.String())
	}
}

// TestTokenKhongNamTrongQueryString la test hoi quy bao ve khong ro ri token
// qua log cua reverse proxy.
//
// Kenh WebSocket truyen token trong header `Sec-WebSocket-Protocol`, khong
// phai trong query string `?token=`. Ly do: dong yeu cau (va ca query string)
// bi ghi vao log cua moi tang trung gian, ke ca `error_log` cua Nginx khi
// upstream loi — `access_log off` khong chan duoc `error_log`. Access token
// nam trong query string se bi luu tren dia.
//
// Test nay kiem tra gateway tu choi token trong query string va chap nhan
// token trong header.
func TestTokenKhongNamTrongQueryString(t *testing.T) {
	env := taoTruongDong(t, false)
	token := phatToken(t, testSecret, userIDHopLe, 3, "SALES", time.Hour)

	// Token trong query string phai bi tu choi.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ws/notify?token="+token, nil)
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("token trong query string phải bị từ chối, nhận %d", rec.Code)
	}

	// Token trong header `Sec-WebSocket-Protocol` phai duoc chap nhan.
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/ws/notify", nil)
	req2.Header.Set("Sec-WebSocket-Protocol", token)
	rec2 := httptest.NewRecorder()
	env.handler.ServeHTTP(rec2, req2)
	if rec2.Code == http.StatusUnauthorized {
		t.Error("token trong header Sec-WebSocket-Protocol phải được chấp nhận")
	}
}

func TestRequestIDDuocGanChoMoiRequest(t *testing.T) {
	env := taoTruongDong(t, false)

	rec := goiRequest(t, env.handler, http.MethodGet, "/healthz", "")
	id := rec.Header().Get("X-Request-Id")
	if id == "" {
		t.Fatal("thiếu header X-Request-Id")
	}

	rec2 := goiRequest(t, env.handler, http.MethodGet, "/healthz", "")
	if rec2.Header().Get("X-Request-Id") == id {
		t.Error("mỗi request phải có mã yêu cầu khác nhau")
	}
}

func TestNormalizePathGomThamSo(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/api/v1/leads/01a22b72-1111-2222-3333-444455556666", "/api/v1/leads/{id}"},
		{"/api/v1/leads", "/api/v1/leads"},
		{"/api/v1/leads/abc", "/api/v1/leads/abc"},
	}
	for _, tc := range cases {
		if got := normalizePath(tc.in); got != tc.want {
			t.Errorf("normalizePath(%q) = %q, mong đợi %q", tc.in, got, tc.want)
		}
	}
}

func TestPortalForTheoCapVaBoPhan(t *testing.T) {
	cases := []struct {
		level int
		dept  string
		want  string
	}{
		{level: 1, dept: "EXECUTIVE", want: domain.PortalAdmin},
		{level: 4, dept: "HR", want: domain.PortalAdmin},
		{level: 3, dept: "SALES", want: domain.PortalCRM},
		{level: 6, dept: "OPERATIONS", want: domain.PortalCRM},
	}
	for _, tc := range cases {
		if got := PortalFor(tc.level, tc.dept); got != tc.want {
			t.Errorf("PortalFor(%d, %q) = %q, mong đợi %q", tc.level, tc.dept, got, tc.want)
		}
	}
}
