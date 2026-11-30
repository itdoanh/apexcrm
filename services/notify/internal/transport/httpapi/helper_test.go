package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/platform/clock"
	"github.com/apexfintech/crm/services/notify/internal/platform/testdb"
	"github.com/apexfintech/crm/services/notify/internal/repository"
	"github.com/apexfintech/crm/services/notify/internal/service"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// jwtSecret là khóa dùng trong test. Chỉ dùng trong môi trường kiểm thử.
const jwtSecret = "khoa-bi-mat-kiem-thu-thong-bao-toi-thieu-32-ky-tu" // gitleaks:allow khóa giả dùng cho test

// now là thời điểm cố định dùng cho token, để token không bị hết hạn giữa chừng.
var now = time.Now()

// tokenIssuer và tokenAudience khớp với IAM, xem token.go.

// testLogger trả logger im lặng, để test không in log ra stdout.
// Đặt NOTIFY_TEST_VERBOSE=1 để in log khi cần truy vết lỗi.
func testLogger() *slog.Logger {
	out := io.Discard
	if os.Getenv("NOTIFY_TEST_VERBOSE") != "" {
		out = os.Stdout
	}
	return slog.New(slog.NewTextHandler(out, nil))
}

// sinhToken tạo access token hợp lệ cho một người dùng.
func sinhToken(t *testing.T, userID string, level int, orgPath string, dept string) string {
	t.Helper()
	claims := TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    tokenIssuer,
			Audience:  jwt.ClaimStrings{tokenAudience},
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
		TreeID:             1,
		OrgNodeID:          10,
		OrgPath:            orgPath,
		Level:              level,
		DepartmentFunction: dept,
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString([]byte(jwtSecret))
	if err != nil {
		t.Fatalf("ký token: %v", err)
	}
	return signed
}

// thiếtLập dựng handler HTTP với database thật.
func thiếtLập(t *testing.T) (*Handler, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.New(t)
	store := repository.NewStore(pool)
	svc, err := service.New(store, clock.System{}, nil)
	if err != nil {
		t.Fatalf("khởi tạo use case: %v", err)
	}
	verifier, err := NewTokenVerifier(jwtSecret, clock.System{})
	if err != nil {
		t.Fatalf("khởi tạo bộ xác minh token: %v", err)
	}
	h, err := NewHandler(svc, verifier, testLogger())
	if err != nil {
		t.Fatalf("khởi tạo handler: %v", err)
	}
	return h, pool
}

// gọi làm một request HTTP với Bearer token.
func gọi(t *testing.T, h *Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("mã hóa body: %v", err)
		}
		req = httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	newRouter(h).ServeHTTP(rec, req)
	return rec
}

// newRouter dựng router tối thiểu cho test, bỏ qua middleware nhật ký.
func newRouter(h *Handler) http.Handler {
	mux := http.NewServeMux()
	auth := h.requireAuth
	mux.Handle("GET /api/v1/notifications", auth(http.HandlerFunc(h.ListNotifications)))
	mux.Handle("GET /api/v1/notifications/unread-count", auth(http.HandlerFunc(h.UnreadCount)))
	mux.Handle("GET /api/v1/notifications/broadcasts", auth(http.HandlerFunc(h.ListBroadcasts)))
	mux.Handle("POST /api/v1/notifications/broadcasts", auth(http.HandlerFunc(h.CreateBroadcast)))
	mux.Handle("GET /api/v1/notifications/policies", auth(http.HandlerFunc(h.ListPolicies)))
	mux.Handle("POST /api/v1/notifications/policies", auth(http.HandlerFunc(h.SetPolicy)))
	mux.Handle("GET /api/v1/notifications/policies/effective", auth(http.HandlerFunc(h.EffectivePolicy)))
	mux.Handle("GET /api/v1/notifications/{id}", auth(http.HandlerFunc(h.GetNotification)))
	mux.Handle("POST /api/v1/notifications/{id}/read", auth(http.HandlerFunc(h.MarkNotificationRead)))
	mux.Handle("POST /api/v1/notifications/{id}/pin", auth(http.HandlerFunc(h.PinNotification)))
	return mux
}

// chènThôngBáo chèn trực tiếp một thông báo vào database để kiểm thử.
func chènThôngBáo(t *testing.T, pool *pgxpool.Pool, userID, category, eventCode, title string) string {
	t.Helper()
	ctx := context.Background()
	var id string
	err := pool.QueryRow(ctx,
		`INSERT INTO user_notifications
		    (id, recipient_user_id, category, event_code, priority, title, summary,
		     payload_json, is_read, read_at, is_pinned, created_at)
		 VALUES (gen_random_uuid(), $1::uuid, $2, $3, 'NORMAL', $4, '', '{}'::jsonb,
		         FALSE, NULL, FALSE, NOW())
		 RETURNING id::text`,
		userID, category, eventCode, title).Scan(&id)
	if err != nil {
		t.Fatalf("chèn thông báo: %v", err)
	}
	return id
}

// rútGọn giữ cho compiler khỏi báo biến không dùng trong một số nhánh test.
var _ = os.Getenv
