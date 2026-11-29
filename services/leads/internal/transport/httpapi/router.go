package httpapi

import (
	"log/slog"
	"net/http"
)

// NewRouter gắn toàn bộ endpoint Lead. Mọi endpoint nghiệp vụ bắt buộc có Bearer token hợp lệ từ IAM.
//
// auditSink là nơi ghi nhật ký tầng 1 (telemetry truy cập). Truyền nil thì bỏ qua
// tầng 1, nhưng tầng 2 (ghi trong transaction nghiệp vụ) vẫn hoạt động.
func NewRouter(h *Handler, ready http.HandlerFunc, logger *slog.Logger, auditSink AuditSink) http.Handler {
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
	return withTelemetry(auditSink, logger, withRequestID(withAccessLog(logger, withRecovery(logger, mux))), auditWriteTimeout)
}
