package httpapi

import (
	"log/slog"
	"net/http"
)

// NewRouter gắn toàn bộ endpoint Lead. Mọi endpoint nghiệp vụ bắt buộc có Bearer token hợp lệ từ IAM.
func NewRouter(h *Handler, ready http.HandlerFunc, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", ready)

	auth := h.requireAuth
	mux.Handle("POST /api/v1/leads", auth(http.HandlerFunc(h.CreateLead)))
	mux.Handle("GET /api/v1/leads", auth(http.HandlerFunc(h.ListLeads)))
	mux.Handle("GET /api/v1/leads/{id}", auth(http.HandlerFunc(h.GetLead)))
	mux.Handle("PATCH /api/v1/leads/{id}", auth(http.HandlerFunc(h.UpdateLead)))
	mux.Handle("POST /api/v1/leads/sources", auth(http.HandlerFunc(h.CreateSource)))
	mux.Handle("POST /api/v1/leads/import", auth(http.HandlerFunc(h.ImportFile)))

	// Webhook không dùng Bearer token: xác thực bằng token đường dẫn và chữ ký HMAC trên body.
	mux.HandleFunc("POST /api/v1/webhooks/leads/{token}", h.ReceiveWebhook)

	return withRequestID(withAccessLog(logger, withRecovery(logger, mux)))
}
