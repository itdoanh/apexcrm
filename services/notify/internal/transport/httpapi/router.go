package httpapi

import (
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/apexfintech/crm/services/notify/internal/platform/metrics"
	"github.com/apexfintech/crm/services/notify/internal/platform/wshub"
)

// NewRouter gắn toàn bộ endpoint của Trung tâm Thông báo.
//
// Mọi endpoint nghiệp vụ bắt buộc có Bearer token hợp lệ từ IAM. Kênh
// WebSocket nằm trong namespace `notify` theo `docs/07` §5.
//
// metrics là nơi phu co so do Prometheus. Truyền nil thì bo qua `/metrics`.
func NewRouter(h *Handler, ready http.HandlerFunc, logger *slog.Logger, hub *wshub.Hub, m *metrics.Metrics) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", ready)

	// So do Prometheus. Khong xac thuc: chi scrape noi bo moi duoc truy cap.
	if m != nil {
		mux.Handle("GET /metrics", m.Handler())
	}

	auth := h.requireAuth
	mux.Handle("GET /api/v1/notifications", auth(http.HandlerFunc(h.ListNotifications)))
	mux.Handle("GET /api/v1/notifications/unread-count", auth(http.HandlerFunc(h.UnreadCount)))
	mux.Handle("GET /api/v1/notifications/broadcasts", auth(http.HandlerFunc(h.ListBroadcasts)))
	mux.Handle("POST /api/v1/notifications/broadcasts", auth(http.HandlerFunc(h.CreateBroadcast)))
	mux.Handle("GET /api/v1/notifications/policies", auth(http.HandlerFunc(h.ListPolicies)))
	mux.Handle("POST /api/v1/notifications/policies", auth(http.HandlerFunc(h.SetPolicy)))
	mux.Handle("GET /api/v1/notifications/policies/effective", auth(http.HandlerFunc(h.EffectivePolicy)))
	mux.Handle("DELETE /api/v1/notifications/policies/{id}", auth(http.HandlerFunc(h.DeletePolicy)))
	mux.Handle("GET /api/v1/notifications/{id}", auth(http.HandlerFunc(h.GetNotification)))
	mux.Handle("POST /api/v1/notifications/{id}/read", auth(http.HandlerFunc(h.MarkNotificationRead)))
	mux.Handle("POST /api/v1/notifications/{id}/pin", auth(http.HandlerFunc(h.PinNotification)))
	mux.Handle("DELETE /api/v1/notifications/{id}", auth(http.HandlerFunc(h.DeleteNotification)))
	mux.Handle("GET /api/v1/notifications/broadcasts/{id}", auth(http.HandlerFunc(h.GetBroadcast)))
	mux.Handle("DELETE /api/v1/notifications/broadcasts/{id}", auth(http.HandlerFunc(h.DeleteBroadcast)))

	// Kênh WebSocket thời gian thực. Xác thực bằng Bearer token ở query string
	// vì trình duyệt không cho gửi header tùy biến trong WebSocket.
	if hub != nil {
		mux.Handle("GET /api/v1/ws/notify", auth(http.HandlerFunc(h.WebSocket(hub))))
	}

	// Thứ tự lớp bọc (ngoài trong cùng): mã yêu cầu → nhật ký truy cập
	// → phục hồi panic.
	return withRequestID(withAccessLog(logger, withRecovery(logger, mux), m))
}

// idPathSegment la mau UUID. Dung de chuan hoa duong dan trong so do.
var idPathSegment = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// normalizePath chuan hoa duong dan de so do khong phan manh theo gia tri tham so.
func normalizePath(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if idPathSegment.MatchString(p) {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}
