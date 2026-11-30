package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/apexfintech/crm/services/notify/internal/platform/wshub"
)

// NewRouter gắn toàn bộ endpoint của Trung tâm Thông báo.
//
// Mọi endpoint nghiệp vụ bắt buộc có Bearer token hợp lệ từ IAM. Kênh
// WebSocket nằm trong namespace `notify` theo `docs/07` §5.
func NewRouter(h *Handler, ready http.HandlerFunc, logger *slog.Logger, hub *wshub.Hub) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", ready)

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
	return withRequestID(withAccessLog(logger, withRecovery(logger, mux)))
}
