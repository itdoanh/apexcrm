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

	return withRequestID(withAccessLog(logger, withRecovery(logger, mux)))
}
