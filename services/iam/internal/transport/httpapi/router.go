package httpapi

import (
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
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

	// Đăng nhập bằng email + mật khẩu: lựa chọn thứ hai bên cạnh Google.
	//
	// Endpoint công khai: người dùng chưa đăng nhập nên không có token
	// Bearer. Email và mật khẩu là bằng chứng xác thực.
	mux.HandleFunc("POST /api/v1/auth/login-password", h.LoginPassword)

	// Đặt mật khẩu qua link trong thông báo. Token trong body là bằng chứng
	// xác thực nên endpoint cũng công khai.
	mux.HandleFunc("POST /api/v1/auth/setup-password", h.SetupPassword)

	// Cấu hình thời gian lưu trữ đăng nhập: đọc công khai, sửa thì cần
	// cấp quản lý cấp cao (CEO/HR).
	mux.HandleFunc("GET /api/v1/session-settings", h.GetSessionSettings)

	// Đăng nhập phát triển: chỉ có hiệu lực khi `IAM_DEV_LOGIN_ENABLED=true`.
	// Khi tắt, route trả 404 như endpoint không tồn tại.
	mux.HandleFunc("POST /api/v1/auth/dev", h.DevLogin)

	// Đăng ký phát triển qua link mời: bản tương đương
	// `POST /api/v1/invitations/accept` nhưng không cần Google ID token.
	mux.HandleFunc("POST /api/v1/invitations/dev-accept", h.DevAcceptInvite)

	auth := h.requireAuth
	mux.Handle("GET /api/v1/me", auth(http.HandlerFunc(h.Me)))

	// Tài liệu quyền hiển thị cho phiên đang đăng nhập (docs/07 §4).
	mux.Handle("GET /api/v1/session/manifest", auth(http.HandlerFunc(h.Manifest)))

	// Quản lý phiên: đăng xuất và làm mới token.
	mux.Handle("POST /api/v1/session/logout", auth(http.HandlerFunc(h.Logout)))
	// Làm mới phiên bằng refresh token: client gui refresh token (cookie
	// HttpOnly), khong gui access token — access token cua lan truoc da het
	// han. Vì vay route nay cong khai, va chinh IAM xac thuc bang refresh
	// token trong cookie.
	mux.Handle("POST /api/v1/session/refresh", http.HandlerFunc(h.RefreshSession))

	// Tra cứu danh bạ nội bộ theo mã nhân viên (yeucau.md §9.2).
	mux.Handle("GET /api/v1/directory/lookup", auth(http.HandlerFunc(h.DirectoryLookup)))

	// Cây tổ chức và danh sách nhân sự cho màn hình Studio Cây Tổ chức
	// (docs/07 §7.2). Phạm vi đọc do service giới hạn theo cấp bậc và nhánh.
	mux.Handle("GET /api/v1/org-nodes", auth(http.HandlerFunc(h.ListOrgNodes)))
	mux.Handle("GET /api/v1/users", auth(http.HandlerFunc(h.ListUsers)))

	// Quản lý nhân sự: xem toàn bộ thông tin hồ sơ, sửa thông tin và đặt
	// lại mật khẩu của mọi tài khoản nhân sự trong nhánh quản lý.
	mux.Handle("GET /api/v1/personnel", auth(http.HandlerFunc(h.ListPersonnel)))
	mux.Handle("GET /api/v1/users/{id}", auth(http.HandlerFunc(h.GetPersonnel)))
	mux.Handle("PUT /api/v1/users/{id}/profile", auth(http.HandlerFunc(h.UpdatePersonnelProfile)))
	mux.Handle("PUT /api/v1/users/{id}/password", auth(http.HandlerFunc(h.SetPersonnelPassword)))

	// Cấu hình thời gian lưu trữ đăng nhập (tối đa 360 ngày).
	mux.Handle("PUT /api/v1/session-settings", auth(http.HandlerFunc(h.SetSessionSettings)))

	// Cờ tính năng: bật tắt kép giữa System Admin và cấp quản lý (yeucau.md §9.2).
	mux.Handle("PUT /api/v1/feature-flags/system/{key}", auth(http.HandlerFunc(h.SetSystemFeatureFlag)))
	mux.Handle("PUT /api/v1/org-nodes/{id}/feature-flags/{key}", auth(http.HandlerFunc(h.SetNodeFeatureFlag)))

	// Cấp quyền theo nút tổ chức: quyền được cấp tại từng nút và kế thừa
	// xuống cây. Cấp trên có thể tắt quyền của cấp dưới (migration 0011).
	mux.Handle("GET /api/v1/org-nodes/{id}/capabilities", auth(http.HandlerFunc(h.GetNodeCapabilities)))
	mux.Handle("PUT /api/v1/org-nodes/{id}/capabilities", auth(http.HandlerFunc(h.SetNodeCapability)))

	// Ma trận quyền & tính năng: ba phạm vi toàn cây, theo nút tổ chức và
	// theo tài khoản (migration 0013).
	//
	// Route cấp quyền theo tài khoản dùng tiền tố riêng
	// `/api/v1/user-capabilities/` thay vì `/api/v1/users/{id}/capabilities`,
	// vì `/api/v1/users` chỉ dành cho cổng Admin trong khi cấp quản lý ở
	// cổng CRM cũng cần quản trị trong nhánh của mình.
	mux.Handle("GET /api/v1/capabilities/catalog", auth(http.HandlerFunc(h.GetCapabilityCatalog)))
	mux.Handle("POST /api/v1/capabilities/scope", auth(http.HandlerFunc(h.ApplyCapabilityScope)))
	mux.Handle("GET /api/v1/capabilities/scope", auth(http.HandlerFunc(h.GetScopeCapabilities)))
	mux.Handle("GET /api/v1/user-capabilities/{id}", auth(http.HandlerFunc(h.GetUserCapabilities)))
	mux.Handle("PUT /api/v1/user-capabilities/{id}", auth(http.HandlerFunc(h.SetUserCapability)))

	// Chính sách phân bổ data và cơ chế khóa xuyên tầng (docs/03 mục 2 và 4).
	mux.Handle("GET /api/v1/distribution/policies", auth(http.HandlerFunc(h.ListDistributionPolicies)))
	mux.Handle("POST /api/v1/distribution/policies", auth(http.HandlerFunc(h.UpsertDistributionPolicy)))
	mux.Handle("DELETE /api/v1/distribution/policies/{id}", auth(http.HandlerFunc(h.DeleteDistributionPolicy)))
	mux.Handle("GET /api/v1/distribution/config", auth(http.HandlerFunc(h.EffectiveDistributionPolicy)))

	mux.Handle("POST /api/v1/invitations", auth(http.HandlerFunc(h.CreateInvite)))
	mux.Handle("POST /api/v1/users/{id}/approve-step1", auth(http.HandlerFunc(h.ApproveStep1)))
	mux.Handle("POST /api/v1/users/{id}/activate", auth(http.HandlerFunc(h.Activate)))
	mux.Handle("POST /api/v1/users/{id}/deactivate", auth(http.HandlerFunc(h.Deactivate)))
	mux.Handle("POST /api/v1/users/{id}/reactivate", auth(http.HandlerFunc(h.Reactivate)))
	mux.Handle("POST /api/v1/users/{id}/transfer", auth(http.HandlerFunc(h.TransferUser)))

	// --- System Admin: luồng đăng nhập riêng, tách hoàn toàn cổng ---
	//
	// `yeucau.md` §2.1: tài khoản quản trị nằm ngoài cây tổ chức, có cổng
	// riêng và JWT issuer riêng. Các endpoint này công khai ở bước đăng
	// nhập, nhưng bản thân service bắt buộc mật khẩu + 2FA TOTP.
	if h.adminTokens != nil {
		mux.HandleFunc("POST /api/v1/admin/auth/login", h.AdminLogin)

		adminAuth := h.requireAdminAuth
		mux.Handle("GET /api/v1/admin/me", adminAuth(http.HandlerFunc(h.AdminMe)))
		mux.Handle("POST /api/v1/admin/auth/logout", adminAuth(http.HandlerFunc(h.AdminLogout)))
		mux.Handle("POST /api/v1/admin/auth/password", adminAuth(http.HandlerFunc(h.AdminChangePassword)))
		mux.Handle("POST /api/v1/admin/auth/totp/reset", adminAuth(http.HandlerFunc(h.AdminResetTOTP)))
		mux.Handle("GET /api/v1/admin/admins", adminAuth(http.HandlerFunc(h.AdminListAdmins)))
		mux.Handle("PUT /api/v1/admin/admins/{id}/active", adminAuth(http.HandlerFunc(h.AdminSetActive)))
		// Tạo tài khoản System Admin mới (`yeucau.md` §2.1: "Quản lý các
		// tài khoản System Admin").
		mux.Handle("POST /api/v1/admin/admins", adminAuth(http.HandlerFunc(h.AdminCreateAdmin)))
		// Tổng quan hệ thống: số đo toàn hệ thống cho bảng điều khiển
		// System Admin.
		mux.Handle("GET /api/v1/admin/overview", adminAuth(http.HandlerFunc(h.AdminOverview)))
		// Quản lý công ty: xem danh sách cây tổ chức và tạo công ty mới kèm
		// tài khoản Tổng Giám Đốc (`yeucau.md` §2.1).
		mux.Handle("GET /api/v1/admin/trees", adminAuth(http.HandlerFunc(h.AdminListTrees)))
		mux.Handle("POST /api/v1/admin/trees", adminAuth(http.HandlerFunc(h.AdminCreateTree)))

		// Quản trị chi tiết từng cây tổ chức (phiên 37): Admin setup được
		// mọi chức năng như CEO nhưng đầy đủ hơn, và tùy chỉnh được mọi cây
		// và mọi thông số của cây.
		//
		// `tree_id` nằm trong đường dẫn vì token của System Admin không có
		// `tree_id` (tài khoản quản trị nằm ngoài cây tổ chức).
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/org-nodes", adminAuth(http.HandlerFunc(h.AdminListTreeNodes)))
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/users", adminAuth(http.HandlerFunc(h.AdminListTreeUsers)))
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities",
			adminAuth(http.HandlerFunc(h.AdminGetTreeNodeCapabilities)))
		mux.Handle("PUT /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities",
			adminAuth(http.HandlerFunc(h.AdminSetTreeNodeCapability)))
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}",
			adminAuth(http.HandlerFunc(h.AdminGetTreeUserCapabilities)))
		mux.Handle("PUT /api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}",
			adminAuth(http.HandlerFunc(h.AdminSetTreeUserCapability)))
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/distribution/policies",
			adminAuth(http.HandlerFunc(h.AdminListTreeDistributionPolicies)))
		mux.Handle("POST /api/v1/admin/trees/{tree_id}/distribution/policies",
			adminAuth(http.HandlerFunc(h.AdminUpsertTreeDistributionPolicy)))
		mux.Handle("DELETE /api/v1/admin/trees/{tree_id}/distribution/policies/{id}",
			adminAuth(http.HandlerFunc(h.AdminDeleteTreeDistributionPolicy)))
		mux.Handle("PUT /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/feature-flags/{key}",
			adminAuth(http.HandlerFunc(h.AdminSetTreeNodeFeatureFlag)))
		mux.Handle("PUT /api/v1/admin/trees/{tree_id}/bootstrap",
			adminAuth(http.HandlerFunc(h.AdminSetTreeBootstrap)))

		// Dữ liệu lead xuyên cây cho System Admin (phiên 38).
		//
		// PO yêu cầu Admin "xem được cả lead/data khách hàng và báo cáo hoa
		// hồng" của mọi cây. IAM làm cầu nối tới service Lead qua mạng nội bộ.
		//
		// Tầng quản trị **chỉ đọc**: không có route ghi dữ liệu khách hàng. SĐT
		// luôn ở dạng đã che.
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/leads",
			adminAuth(http.HandlerFunc(h.AdminListTreeLeads)))
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/commissions",
			adminAuth(http.HandlerFunc(h.AdminListTreeCommissions)))
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/funnel",
			adminAuth(http.HandlerFunc(h.AdminTreeFunnel)))

		// Quản trị trạng thái và luật SLA theo cây.
		//
		// PO yêu cầu Admin "tùy chỉnh được mọi cây, mọi thông số như của tổng
		// giám đốc". IAM làm cầu nối tới service Lead qua credential nội bộ.
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/statuses",
			adminAuth(http.HandlerFunc(h.AdminListTreeStatuses)))
		mux.Handle("POST /api/v1/admin/trees/{tree_id}/statuses",
			adminAuth(http.HandlerFunc(h.AdminCreateTreeStatus)))
		mux.Handle("PATCH /api/v1/admin/trees/{tree_id}/statuses/{code}",
			adminAuth(http.HandlerFunc(h.AdminUpdateTreeStatus)))
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/sla-rules",
			adminAuth(http.HandlerFunc(h.AdminListTreeSlaRules)))
		mux.Handle("POST /api/v1/admin/trees/{tree_id}/sla-rules",
			adminAuth(http.HandlerFunc(h.AdminCreateTreeSlaRule)))
		mux.Handle("PATCH /api/v1/admin/trees/{tree_id}/sla-rules/{id}",
			adminAuth(http.HandlerFunc(h.AdminUpdateTreeSlaRule)))

		// Chính sách thông báo theo cây.
		//
		// PO yêu cầu Admin "tùy chỉnh được mọi cây, mọi thông số như của tổng
		// giám đốc", kể cả cấu hình thông báo. IAM làm cầu nối tới service Thông
		// báo qua credential nội bộ.
		mux.Handle("GET /api/v1/admin/trees/{tree_id}/notification-policies",
			adminAuth(http.HandlerFunc(h.AdminListTreeNotifyPolicies)))
		mux.Handle("PUT /api/v1/admin/trees/{tree_id}/notification-policies",
			adminAuth(http.HandlerFunc(h.AdminSetTreeNotifyPolicy)))
		mux.Handle("DELETE /api/v1/admin/trees/{tree_id}/notification-policies/{id}",
			adminAuth(http.HandlerFunc(h.AdminDeleteTreeNotifyPolicy)))

		// Làm mới phiên quản trị: route công khai vì chính refresh token
		// trong cookie là bằng chứng xác thực.
		mux.HandleFunc("POST /api/v1/admin/session/refresh", h.AdminRefreshSession)

		// Cấu hình thời gian lưu trữ đăng nhập: System Admin đổi được cả
		// hạn của tài khoản nhân sự lẫn hạn của tài khoản quản trị.
		mux.Handle("GET /api/v1/admin/session-settings", adminAuth(http.HandlerFunc(h.AdminGetSessionSettings)))
		mux.Handle("PUT /api/v1/admin/session-settings", adminAuth(http.HandlerFunc(h.AdminSetSessionSettings)))
	} else {
		mux.HandleFunc("POST /api/v1/admin/auth/login", func(w http.ResponseWriter, r *http.Request) {
			writeError(w, h.logger, r, domain.ErrNotFound)
		})
	}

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
