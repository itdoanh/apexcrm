package httpapi

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// passwordLoginRequest là dữ liệu đăng nhập bằng email và mật khẩu.
//
// Yêu cầu người dùng: "Ở phần đăng nhập ngoài admin cũng phải hiện cả nhập
// email hoặc mật khẩu khi đăng nhập."
type passwordLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginPassword xử lý POST /api/v1/auth/login-password.
//
// Đăng nhập bằng email + mật khẩu, bổ sung cho đăng nhập bằng Google.
//
// Hàm này dùng chung `respondLogin` với đăng nhập Google, nên phản hồi và cơ
// chế refresh token giống hệt: client chỉ cần hiển thị một màn hình đăng
// nhập với hai lựa chọn.
func (h *Handler) LoginPassword(w http.ResponseWriter, r *http.Request) {
	var req passwordLoginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if strings.TrimSpace(req.Email) == "" || req.Password == "" {
		writeError(w, h.logger, r, invalidInput("thiếu email hoặc mật khẩu"))
		return
	}
	user, err := h.svc.LoginWithPassword(r.Context(), req.Email, req.Password)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	h.respondLogin(w, r, user)
}

// setupPasswordRequest là dữ liệu đặt mật khẩu.
type setupPasswordRequest struct {
	// Token là secret lấy từ link trong thông báo.
	Token string `json:"token"`
	// Password là mật khẩu mới.
	Password string `json:"password"`
}

// SetupPassword xử lý POST /api/v1/auth/setup-password.
//
// Người dùng bấm vào link trong thông báo "đặt mật khẩu", trang đặt mật khẩu
// gửi token cùng mật khẩu mới lên đây. Sau khi thành công, tài khoản đăng
// nhập được bằng cả Google lẫn email + mật khẩu.
//
// Endpoint công khai: người dùng chưa đăng nhập nên không có token Bearer.
// Chính token trong body là bằng chứng xác thực.
func (h *Handler) SetupPassword(w http.ResponseWriter, r *http.Request) {
	var req setupPasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if strings.TrimSpace(req.Token) == "" {
		writeError(w, h.logger, r, invalidInput("thiếu token đặt mật khẩu"))
		return
	}
	if req.Password == "" {
		writeError(w, h.logger, r, invalidInput("thiếu mật khẩu mới"))
		return
	}
	user, err := h.svc.DatMatKhau(r.Context(), req.Token, req.Password)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"user":    toUserDTO(user),
		"message": "Đã đặt mật khẩu. Từ nay bạn có thể đăng nhập bằng email và mật khẩu, hoặc bằng Google.",
	})
}

// sessionSettingsResponse là phản hồi cấu hình thời gian lưu trữ đăng nhập.
type sessionSettingsResponse struct {
	// StaffSessionDays là số ngày lưu trữ đăng nhập cho tài khoản nhân sự.
	StaffSessionDays int `json:"staff_session_days"`
	// AdminSessionDays là số ngày lưu trữ đăng nhập cho tài khoản quản trị.
	AdminSessionDays int `json:"admin_session_days"`
	// MinSessionDays và MaxSessionDays là khoảng hợp lệ, để giao diện
	// chặn giá trị ngoài khoảng trước khi gửi.
	MinSessionDays int `json:"min_session_days"`
	MaxSessionDays int `json:"max_session_days"`
	// UpdatedAt là thời điểm cấu hình được sửa lần cuối.
	UpdatedAt string `json:"updated_at,omitempty"`
}

// GetSessionSettings xử lý GET /api/v1/session-settings.
//
// Đọc cấu hình thời gian lưu trữ đăng nhập. Ai cũng đọc được: đây là thuộc
// tính hiển thị của toàn hệ thống, không phải dữ liệu nhạy cảm.
func (h *Handler) GetSessionSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.svc.SessionSettings(r.Context())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSessionSettingsResponse(settings))
}

// toSessionSettingsResponse dựng phản hồi cấu hình phiên.
func toSessionSettingsResponse(s domain.SessionSettings) sessionSettingsResponse {
	out := sessionSettingsResponse{
		StaffSessionDays: s.StaffSessionDays,
		AdminSessionDays: s.AdminSessionDays,
		MinSessionDays:   domain.MinSessionDays,
		MaxSessionDays:   domain.MaxSessionDays,
	}
	if !s.UpdatedAt.IsZero() {
		out.UpdatedAt = s.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return out
}

// updateSessionSettingsRequest là dữ liệu cập nhật cấu hình phiên.
//
// Dùng con trỏ cho hai trường số ngày để phân biệt "không gửi" với "gửi
// giá trị sai". Nếu dùng `int` thì giá trị 0 (giao diện gửi khi người dùng
// xoá ô nhập) bị hiểu là "bỏ trống" và âm thầm lấy giá trị mặc định, khiến
// admin tưởng đã đặt được hạn nhưng thực ra không.
//
// Dùng chung cho cả hai cổng: cấp quản lý trong cây (đọc và sửa được cấu
// hình của tài khoản nhân sự) và System Admin (sửa được cả hai).
type updateSessionSettingsRequest struct {
	StaffSessionDays *int `json:"staff_session_days"`
	AdminSessionDays *int `json:"admin_session_days"`
}

// validateSessionDays kiểm tra một số ngày lưu trữ đăng nhập có nằm trong
// khoảng hợp lệ hay không.
//
// Giá trị 0 hoặc âm bị từ chối: đó là lỗi nhập liệu, không phải yêu cầu bỏ
// trống. Lỗi trả về bọc `domain.ErrSessionDaysOutOfRange` nên tầng transport
// ánh xạ thành mã `SO_NGAY_KHONG_HOP_LE`.
func validateSessionDays(field string, days int) error {
	if days < domain.MinSessionDays || days > domain.MaxSessionDays {
		return fmt.Errorf("%s phải trong khoảng %d..%d, nhận %d: %w",
			field, domain.MinSessionDays, domain.MaxSessionDays, days,
			domain.ErrSessionDaysOutOfRange)
	}
	return nil
}

// SetSessionSettings xử lý PUT /api/v1/session-settings.
//
// Quyền sửa: System Admin, hoặc cấp quản lý (CEO/HR) trong cây.
//
// Cấp quản lý chỉ được đổi hạn của tài khoản nhân sự. Hạn của tài khoản
// quản trị là quyền hệ thống nên chỉ System Admin mới đổi được: nếu cấp
// quản lý tự hạn phiên quản trị, họ có thể khoá quyền của người kiểm soát
// hệ thống.
func (h *Handler) SetSessionSettings(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	var req updateSessionSettingsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	current, err := h.svc.SessionSettings(r.Context())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	scope := domain.ActorFromUser(actor)
	if !scope.CanSeeWholeTree() {
		writeError(w, h.logger, r,
			fmt.Errorf("chỉ CEO hoặc HR mới được đổi cấu hình phiên: %w", domain.ErrForbidden))
		return
	}

	// Hạn của tài khoản quản trị KHÔNG lấy từ request.
	//
	// Route này dành cho cấp quản lý trong cây. Nếu lấy từ request, một
	// request đơn giản (hoặc một lỗi giao diện) có thể vô tình đổi hạn phiên
	// của nhóm tài khoản quản trị hệ thống — nhóm nằm ngoài cây tổ chức và
	// chỉ System Admin mới được quyết định. Vì vậy luôn giữ nguyên giá trị
	// hiện tại.
	staffDays := current.StaffSessionDays
	if req.StaffSessionDays != nil {
		staffDays = *req.StaffSessionDays
	}
	if err := validateSessionDays("số ngày lưu trữ đăng nhập của tài khoản nhân sự", staffDays); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	settings := domain.SessionSettings{
		StaffSessionDays: staffDays,
		AdminSessionDays: current.AdminSessionDays,
	}
	saved, err := h.svc.CapNhatSessionSettings(r.Context(), settings, service.SessionSettingsActor{
		UserID: actor.ID,
		Email:  actor.Email,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSessionSettingsResponse(saved))
}

// AdminSetSessionSettings xử lý PUT /api/v1/admin/session-settings.
//
// System Admin đổi được cả hai hạn: của tài khoản nhân sự và của tài khoản
// quản trị.
func (h *Handler) AdminSetSessionSettings(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	var req updateSessionSettingsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	// Đọc cấu hình hiện tại để làm giá trị mặc định cho trường không được gửi.
	current, err := h.svc.SessionSettings(r.Context())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	settings := domain.SessionSettings{
		StaffSessionDays: current.StaffSessionDays,
		AdminSessionDays: current.AdminSessionDays,
	}
	if req.StaffSessionDays != nil {
		settings.StaffSessionDays = *req.StaffSessionDays
	}
	if req.AdminSessionDays != nil {
		settings.AdminSessionDays = *req.AdminSessionDays
	}
	if err := validateSessionDays("số ngày lưu trữ đăng nhập của tài khoản nhân sự", settings.StaffSessionDays); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := validateSessionDays("số ngày lưu trữ đăng nhập của tài khoản quản trị", settings.AdminSessionDays); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	saved, err := h.svc.CapNhatSessionSettings(r.Context(), settings, service.SessionSettingsActor{
		AdminID: admin.ID,
		Email:   admin.Email,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSessionSettingsResponse(saved))
}

// AdminGetSessionSettings xử lý GET /api/v1/admin/session-settings.
//
// System Admin đọc cấu hình phiên. Route này tách riêng route nghiệp vụ vì
// hai cổng dùng hai loại token khác nhau.
func (h *Handler) AdminGetSessionSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.svc.SessionSettings(r.Context())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toSessionSettingsResponse(settings))
}

// personnelProfileRequest là dữ liệu cập nhật hồ sơ nhân sự.
type personnelProfileRequest struct {
	FullName           string `json:"full_name"`
	Level              int    `json:"level"`
	LevelCode          string `json:"level_code"`
	DepartmentFunction string `json:"department_function"`
	OrgNodeID          int64  `json:"org_node_id"`
}

// GetPersonnel xử lý GET /api/v1/users/{id}.
//
// Trả thông tin đầy đủ của một tài khoản nhân sự cho cấp quản lý.
func (h *Handler) GetPersonnel(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	target, err := pathUUID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	detail, err := h.svc.PersonnelDetail(r.Context(), actor.ID, target)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// UpdatePersonnelProfile xử lý PUT /api/v1/users/{id}/profile.
//
// Cập nhật thông tin hồ sơ nhân sự.
func (h *Handler) UpdatePersonnelProfile(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	target, err := pathUUID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req personnelProfileRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	detail, err := h.svc.CapNhatHoSoNhanSu(r.Context(), actor.ID, target, service.PersonnelProfileInput{
		FullName:           req.FullName,
		Level:              req.Level,
		LevelCode:          req.LevelCode,
		DepartmentFunction: req.DepartmentFunction,
		OrgNodeID:          req.OrgNodeID,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

// personnelPasswordRequest là dữ liệu đặt lại mật khẩu nhân sự.
type personnelPasswordRequest struct {
	NewPassword string `json:"new_password"`
}

// SetPersonnelPassword xử lý PUT /api/v1/users/{id}/password.
//
// Cấp quản lý đặt lại mật khẩu cho tài khoản nhân sự. Mọi phiên đang mở
// của tài khoản đó bị thu hồi ngay.
func (h *Handler) SetPersonnelPassword(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	target, err := pathUUID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req personnelPasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if req.NewPassword == "" {
		writeError(w, h.logger, r, invalidInput("thiếu mật khẩu mới"))
		return
	}
	if err := h.svc.DoiMatKhauNhanSu(r.Context(), actor.ID, target, req.NewPassword); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// ListPersonnel xử lý GET /api/v1/personnel.
//
// Danh sách nhân sự kèm cờ "đã đặt mật khẩu", dùng cho màn hình Quản lý
// Tài khoản.
func (h *Handler) ListPersonnel(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	list, err := h.svc.PersonnelList(r.Context(), actor.ID, status)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"personnel": list})
}
