package httpapi

import (
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/platform/metrics"
)

// NewRouter gắn toàn bộ endpoint Lead. Mọi endpoint nghiệp vụ bắt buộc có Bearer token hợp lệ từ IAM.
//
// auditSink là nơi ghi nhật ký tầng 1 (telemetry truy cập). Truyền nil thì bỏ qua
// tầng 1, nhưng tầng 2 (ghi trong transaction nghiệp vụ) vẫn hoạt động.
//
// metrics là nơi phu co so do Prometheus. Truyền nil thì bo qua `/metrics`.
func NewRouter(h *Handler, ready http.HandlerFunc, logger *slog.Logger, auditSink AuditSink, m *metrics.Metrics) http.Handler {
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
	mux.Handle("POST /api/v1/leads", auth(http.HandlerFunc(h.CreateLead)))
	mux.Handle("GET /api/v1/leads", auth(http.HandlerFunc(h.ListLeads)))
	mux.Handle("GET /api/v1/leads/{id}", auth(http.HandlerFunc(h.GetLead)))
	mux.Handle("PATCH /api/v1/leads/{id}", auth(http.HandlerFunc(h.UpdateLead)))
	mux.Handle("POST /api/v1/leads/sources", auth(http.HandlerFunc(h.CreateSource)))
	mux.Handle("POST /api/v1/leads/import", auth(http.HandlerFunc(h.ImportFile)))

	// Danh mục trạng thái động. Đọc thì mọi người dùng đã xác thực đều được,
	// ghi thì quyền do use case kiểm tra theo cấp bậc.
	mux.Handle("GET /api/v1/statuses", auth(http.HandlerFunc(h.ListStatuses)))
	mux.Handle("POST /api/v1/statuses", auth(http.HandlerFunc(h.CreateStatus)))
	mux.Handle("GET /api/v1/statuses/{code}", auth(http.HandlerFunc(h.GetStatus)))
	mux.Handle("PATCH /api/v1/statuses/{code}", auth(http.HandlerFunc(h.UpdateStatus)))

	// Đổi trạng thái lead, kèm cơ chế đếm "Không nghe máy" 1/2/3.
	mux.Handle("PUT /api/v1/leads/{id}/status", auth(http.HandlerFunc(h.ChangeStatus)))

	// Chuyển nhân sự sở hữu lead. Chu kỳ sở hữu mới bắt đầu nên bộ đếm được đặt lại.
	mux.Handle("POST /api/v1/leads/{id}/transfer", auth(http.HandlerFunc(h.TransferLead)))
	mux.Handle("GET /api/v1/leads/{id}/ownership-history", auth(http.HandlerFunc(h.ListOwnershipHistory)))

	// Luật SLA cho từng trạng thái. Đọc thì mọi người dùng đã xác thực đều được,
	// ghi thì quyền do use case kiểm tra theo cấp bậc.
	mux.Handle("GET /api/v1/sla-rules", auth(http.HandlerFunc(h.ListSlaRules)))
	mux.Handle("POST /api/v1/sla-rules", auth(http.HandlerFunc(h.CreateSlaRule)))
	mux.Handle("PATCH /api/v1/sla-rules/{id}", auth(http.HandlerFunc(h.UpdateSlaRule)))

	// Chuyển đổi lead thành khách hàng, kèm giao dịch tài chính.
	mux.Handle("POST /api/v1/leads/{id}/convert", auth(http.HandlerFunc(h.ConvertLead)))

	// Webhook không dùng Bearer token: xác thực bằng token đường dẫn và chữ ký HMAC trên body.
	mux.HandleFunc("POST /api/v1/webhooks/leads/{token}", h.ReceiveWebhook)

	// Thứ tự lớp bọc (ngoài trong cùng): telemetry → mã yêu cầu → nhật ký truy cập
	// → phục hồi panic. Telemetry nằm ngoài nên nó thấy được mã trạng thái cuối
	// cùng của request, kể cả khi handler bị panic.
	return withTelemetry(auditSink, logger, withRequestID(withAccessLog(logger, withRecovery(logger, mux))), auditWriteTimeout, m)
}

// idPathSegment la mau UUID. Dung de chuan hoa duong dan trong so do.
var idPathSegment = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// normalizePath chuan hoa duong dan de so do khong phan manh theo gia tri tham so.
//
// `/api/v1/leads/01a22b72-...` va `/api/v1/leads/9f1a4f2c-...` cung la mot
// duong dan trong y nghia cua so do, nen gom ve `{id}`. Cac tham so khac giu
// nguyen gia tri vi chung it va khong chua du lieu nhan ca nhan.
func normalizePath(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if idPathSegment.MatchString(p) {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}
