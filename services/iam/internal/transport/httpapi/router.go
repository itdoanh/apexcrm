package httpapi

import (
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/platform/metrics"
)

// NewRouter gắn toàn bộ endpoint IAM. Endpoint nghiệp vụ bắt buộc có Bearer token hợp lệ.
// Đăng nhập và đăng ký bằng link mời là hai endpoint công khai, nhưng vẫn phải kèm Google ID token đã xác minh.
//
// metrics là nơi phu co so do Prometheus. Truyền nil thì bo qua `/metrics`.
func NewRouter(h *Handler, ready http.HandlerFunc, logger *slog.Logger, m *metrics.Metrics) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", ready)

	// So do Prometheus. Khong xac thuc: chi scrape noi bo moi duoc truy cap.
	if m != nil {
		mux.Handle("GET /metrics", m.Handler())
	}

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

	return withRequestID(withAccessLog(logger, withRecovery(logger, mux), m))
}

// idPathSegment la mau UUID. Dung de chuan hoa duong dan trong so do.
var idPathSegment = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// normalizePath chuan hoa duong dan de so do khong phan manh theo gia tri tham so.
//
// `/api/v1/users/01a22b72-...` va `/api/v1/users/9f1a4f2c-...` cung la mot
// duong dan trong y nghia cua so do, nen gom ve `{id}`.
func normalizePath(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if idPathSegment.MatchString(p) {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}
