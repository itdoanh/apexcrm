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
	// Lịch sử chăm sóc của lead, render thành dòng thời gian ở slide-over.
	mux.Handle("GET /api/v1/leads/{id}/activities", auth(http.HandlerFunc(h.ListLeadActivities)))
	// Ghi chú chăm sóc. Append-only: chỉ có đường tạo, không có đường sửa/xoá.
	mux.Handle("POST /api/v1/leads/{id}/notes", auth(http.HandlerFunc(h.AddNote)))
	// Danh sách khách hàng đã chuyển đổi. SĐT luôn ở dạng đã che.
	mux.Handle("GET /api/v1/customers", auth(http.HandlerFunc(h.ListCustomers)))
	// Trình khám phá nhật ký kiểm toán: đọc nhật ký đã ghi trong ClickHouse.
	mux.Handle("GET /api/v1/audit-logs", auth(http.HandlerFunc(h.ListAuditLogs)))
	mux.Handle("POST /api/v1/leads/sources", auth(http.HandlerFunc(h.CreateSource)))
	// Danh sách nguồn data trong phạm vi người gọi, để màn hình Marketing
	// chọn được nguồn mà không phải nhớ mã nguồn.
	mux.Handle("GET /api/v1/lead-sources", auth(http.HandlerFunc(h.ListLeadSources)))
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

	// Trạng thái treo ORPHAN_HOLD: data của nhân sự nghỉ việc.
	//
	// Cấp trên trực tiếp (Trưởng nhóm, Trưởng phòng, Quản lý Ban) xem danh sách
	// data treo và chọn: chuyển thủ công từng data cho một sale, hoặc chuyển
	// hàng loạt về kho số của Nhóm/Phòng (`yeucau.md` §2.4.4).
	mux.Handle("GET /api/v1/orphan-holds", auth(http.HandlerFunc(h.ListOrphanHolds)))
	mux.Handle("POST /api/v1/orphan-holds/{id}/transfer", auth(http.HandlerFunc(h.TransferOrphanLead)))
	mux.Handle("POST /api/v1/orphan-holds/batch-transfer", auth(http.HandlerFunc(h.BatchTransferOrphanHolds)))
	mux.Handle("GET /api/v1/orphan-holds/{user_id}/transfers", auth(http.HandlerFunc(h.ListOrphanTransfers)))

	// Hộp thư chờ chia thủ công (MANUAL Holding Queue).
	//
	// Khi chính sách phân bổ của một nút ở chế độ `MANUAL`, data dừng lại hộp
	// thư đến của cấp đó để quản lý tự chọn người nhận
	// (`docs/03-data-distribution-engine.md` §3.3).
	mux.Handle("GET /api/v1/holds", auth(http.HandlerFunc(h.ListLeadHolds)))
	mux.Handle("POST /api/v1/holds/assign", auth(http.HandlerFunc(h.AssignLeadHolds)))

	// Kho số. Service Lead là cầu nối HTTP tới động cơ kho số Rust: luật
	// zero-leakage và luật nhận nguyên tử nằm ở Rust, không nhân bản sang Go.
	mux.Handle("GET /api/v1/pool", auth(http.HandlerFunc(h.ListPool)))
	mux.Handle("GET /api/v1/pool/quota", auth(http.HandlerFunc(h.GetPoolQuota)))
	mux.Handle("POST /api/v1/pool/claim", auth(http.HandlerFunc(h.ClaimPool)))
	mux.Handle("POST /api/v1/pool/return", auth(http.HandlerFunc(h.ReturnPool)))

	// Webhook không dùng Bearer token: xác thực bằng token đường dẫn và chữ ký HMAC trên body.
	mux.HandleFunc("POST /api/v1/webhooks/leads/{token}", h.ReceiveWebhook)

	// Module Marketing: chiến dịch, chi phí quảng cáo, sổ cái hoa hồng 3 nguồn.
	mux.Handle("GET /api/v1/marketing/campaigns", auth(http.HandlerFunc(h.ListCampaigns)))
	mux.Handle("POST /api/v1/marketing/campaigns", auth(http.HandlerFunc(h.CreateCampaign)))
	mux.Handle("GET /api/v1/marketing/ad-spend", auth(http.HandlerFunc(h.ListAdSpend)))
	mux.Handle("POST /api/v1/marketing/ad-spend", auth(http.HandlerFunc(h.CreateAdSpend)))
	mux.Handle("GET /api/v1/marketing/commissions", auth(http.HandlerFunc(h.ListCommissionEntries)))
	mux.Handle("POST /api/v1/marketing/commissions", auth(http.HandlerFunc(h.CreateCommissionEntry)))
	mux.Handle("POST /api/v1/marketing/commissions/{id}/advance", auth(http.HandlerFunc(h.AdvanceCommission)))
	mux.Handle("GET /api/v1/marketing/funnel", auth(http.HandlerFunc(h.MarketingFunnel)))

	// --- Endpoint nội bộ phục vụ System Admin ---
	//
	// IAM gọi thẳng vào đây qua mạng nội bộ, xác thực bằng credential dùng
	// chung. Endpoint này KHÔNG được expose qua Gateway hay Nginx: nó cho phép
	// đọc dữ liệu lead xuyên cây, nên ranh giới cổng phải giữ ở tầng mạng.
	//
	// Lý do không dùng route nghiệp vụ `/api/v1/*`: token System Admin không mang
	// `tree_id` (tài khoản quản trị nằm ngoài cây tổ chức) và không có bản sao
	// quyền nghiệp vụ trên Valkey, nên không thể đi qua cơ chế
	// `RequiredCapabilities` mà không làm hỏng bảo mật.
	internalAuth := h.requireInternalAuth
	mux.Handle("GET /internal/v1/admin/trees/{tree_id}/leads", internalAuth(http.HandlerFunc(h.AdminListTreeLeads)))
	mux.Handle("GET /internal/v1/admin/trees/{tree_id}/leads/count", internalAuth(http.HandlerFunc(h.AdminCountTreeLeads)))
	mux.Handle("GET /internal/v1/admin/trees/{tree_id}/commissions", internalAuth(http.HandlerFunc(h.AdminListTreeCommissions)))
	mux.Handle("GET /internal/v1/admin/trees/{tree_id}/funnel", internalAuth(http.HandlerFunc(h.AdminTreeFunnel)))

	// Quản trị trạng thái và luật SLA theo cây.
	//
	// `ceo_user_id` nằm trong đường dẫn vì service Lead không tự tra cứu được
	// Tổng Giám Đốc của cây: bảng `users` thuộc sở hữu của IAM. IAM tra cứu rồi
	// truyền xuống, nhờ vậy cột "người đặt cấu hình" có khoá ngoại hợp lệ.
	mux.Handle("GET /internal/v1/admin/trees/{tree_id}/statuses", internalAuth(http.HandlerFunc(h.AdminListTreeStatuses)))
	mux.Handle("POST /internal/v1/admin/trees/{tree_id}/statuses/{ceo_user_id}", internalAuth(http.HandlerFunc(h.AdminCreateTreeStatus)))
	mux.Handle("PATCH /internal/v1/admin/trees/{tree_id}/statuses/{code}/{ceo_user_id}", internalAuth(http.HandlerFunc(h.AdminUpdateTreeStatus)))
	mux.Handle("GET /internal/v1/admin/trees/{tree_id}/sla-rules", internalAuth(http.HandlerFunc(h.AdminListTreeSlaRules)))
	mux.Handle("POST /internal/v1/admin/trees/{tree_id}/sla-rules/{ceo_user_id}", internalAuth(http.HandlerFunc(h.AdminCreateTreeSlaRule)))
	mux.Handle("PATCH /internal/v1/admin/trees/{tree_id}/sla-rules/{id}/{ceo_user_id}", internalAuth(http.HandlerFunc(h.AdminUpdateTreeSlaRule)))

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
