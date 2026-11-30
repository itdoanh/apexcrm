package httpapi

import (
	"log/slog"
	"net/http"
)

// NewRouter gắn toàn bộ endpoint IAM. Endpoint nghiệp vụ bắt buộc có Bearer token hợp lệ.
// Đăng nhập và đăng ký bằng link mời là hai endpoint công khai, nhưng vẫn phải kèm Google ID token đã xác minh.
func NewRouter(h *Handler, ready http.HandlerFunc, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", ready)

	mux.HandleFunc("POST /api/v1/auth/google", h.LoginGoogle)
	mux.HandleFunc("POST /api/v1/invitations/accept", h.AcceptInvite)

	auth := h.requireAuth
	mux.Handle("GET /api/v1/me", auth(http.HandlerFunc(h.Me)))

	// Tài liệu quyền hiển thị cho phiên đang đăng nhập (docs/07 §4).
	mux.Handle("GET /api/v1/session/manifest", auth(http.HandlerFunc(h.Manifest)))

	// Tra cứu danh bạ nội bộ theo mã nhân viên (yeucau.md §9.2).
	mux.Handle("GET /api/v1/directory/lookup", auth(http.HandlerFunc(h.DirectoryLookup)))

	// Cờ tính năng: bật tắt kép giữa System Admin và cấp quản lý (yeucau.md §9.2).
	mux.Handle("PUT /api/v1/feature-flags/system/{key}", auth(http.HandlerFunc(h.SetSystemFeatureFlag)))
	mux.Handle("PUT /api/v1/org-nodes/{id}/feature-flags/{key}", auth(http.HandlerFunc(h.SetNodeFeatureFlag)))

	mux.Handle("POST /api/v1/invitations", auth(http.HandlerFunc(h.CreateInvite)))
	mux.Handle("POST /api/v1/users/{id}/approve-step1", auth(http.HandlerFunc(h.ApproveStep1)))
	mux.Handle("POST /api/v1/users/{id}/activate", auth(http.HandlerFunc(h.Activate)))
	mux.Handle("POST /api/v1/users/{id}/deactivate", auth(http.HandlerFunc(h.Deactivate)))
	mux.Handle("POST /api/v1/users/{id}/reactivate", auth(http.HandlerFunc(h.Reactivate)))
	mux.Handle("POST /api/v1/users/{id}/transfer", auth(http.HandlerFunc(h.TransferUser)))

	return withRequestID(withAccessLog(logger, withRecovery(logger, mux)))
}
