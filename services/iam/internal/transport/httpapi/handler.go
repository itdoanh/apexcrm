package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

const (
	maxBodyBytes      = 1 << 20
	maxInviteTTLHours = 90 * 24
	accessTokenSecs   = int(15 * 60)
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// isUUID cho biết chuỗi có đúng định dạng UUID. Chặn trước khi truyền xuống PostgreSQL để tránh lỗi ép kiểu.
func isUUID(s string) bool {
	return uuidPattern.MatchString(s)
}

// Handler gom các endpoint HTTP của IAM.
type Handler struct {
	svc      *service.Service
	verifier GoogleVerifier
	tokens   *TokenIssuer
	// adminTokens phát hành và xác minh access token của System Admin.
	//
	// Token quản trị có issuer riêng (`apex-admin-system`) nên tách bạch
	// hoàn toàn với token của tài khoản nghiệp vụ (`apex-iam`).
	adminTokens *AdminTokenIssuer
	logger      *slog.Logger
	// devLogin cho biết có mở endpoint đăng nhập phát triển hay không.
	//
	// Chỉ mở khi `IAM_DEV_LOGIN_ENABLED=true`. Xem `internal/platform/devauth`.
	devLogin bool
	// trustedProxyHeader là header chứa IP client thật khi IAM nằm sau
	// reverse proxy tin cậy. Rỗng thì lấy từ RemoteAddr.
	trustedProxyHeader string
	// refreshTTL là thời gian sống của refresh token, dùng để đặt cookie.
	refreshTTL time.Duration
	// refreshCookieName là tên cookie chứa refresh token.
	//
	// Mặc định `__Host-apex_refresh`. Môi trường phát triển chạy HTTP đổi
	// tên để bỏ ràng buộc `__Host-` (bắt buộc có `Secure`).
	refreshCookieName string
	// adminRefreshCookieName là tên cookie chứa refresh token của System
	// Admin.
	//
	// Tách riêng cookie của tài khoản nghiệp vụ: hai cổng dùng hai cơ chế
	// phiên khác nhau, trộn lẫn sẽ khiến một cổng đăng xuất nhầm cổng kia.
	adminRefreshCookieName string
	// refreshCookieSecure cho biết cookie có thuộc tính `Secure` hay không.
	refreshCookieSecure bool
	// clk cung cấp thời gian cho các thao tác của System Admin.
	clk service.Clock
}

// NewHandler tạo Handler. Trả lỗi nếu thiếu phụ thuộc.
func NewHandler(svc *service.Service, verifier GoogleVerifier, tokens *TokenIssuer, logger *slog.Logger) (*Handler, error) {
	if svc == nil || verifier == nil || tokens == nil || logger == nil {
		return nil, errors.New("thiếu phụ thuộc cho lớp HTTP IAM")
	}
	return &Handler{
		svc:                    svc,
		verifier:               verifier,
		tokens:                 tokens,
		logger:                 logger,
		refreshTTL:             svc.RefreshTokenTTL(),
		refreshCookieName:      defaultRefreshCookieName,
		adminRefreshCookieName: defaultAdminRefreshCookieName,
		refreshCookieSecure:    true,
	}, nil
}

// NewHandlerWithDevLogin tạo Handler có thể mở endpoint đăng nhập phát triển.
//
// Dùng trong môi trường phát triển, nơi không có Google OAuth client id thật.
func NewHandlerWithDevLogin(svc *service.Service, verifier GoogleVerifier, tokens *TokenIssuer, logger *slog.Logger, devLogin bool) (*Handler, error) {
	h, err := NewHandler(svc, verifier, tokens, logger)
	if err != nil {
		return nil, err
	}
	h.devLogin = devLogin
	return h, nil
}

// NewHandlerWithSession tạo Handler đầy đủ cho môi trường thật.
//
// trustedProxyHeader là header chứa IP client thật khi IAM nằm sau reverse
// proxy tin cậy (Nginx). Rỗng thì lấy IP từ RemoteAddr.
//
// refreshCookieName là tên cookie chứa refresh token. Rỗng thì dùng
// `__Host-apex_refresh`. refreshCookieSecure tắt thuộc tính `Secure` của
// cookie — chỉ dùng ở môi trường phát triển chạy HTTP.
func NewHandlerWithSession(
	svc *service.Service,
	verifier GoogleVerifier,
	tokens *TokenIssuer,
	logger *slog.Logger,
	devLogin bool,
	trustedProxyHeader string,
	refreshCookieName string,
	refreshCookieSecure bool,
) (*Handler, error) {
	h, err := NewHandlerWithDevLogin(svc, verifier, tokens, logger, devLogin)
	if err != nil {
		return nil, err
	}
	h.trustedProxyHeader = trustedProxyHeader
	if refreshCookieName != "" {
		h.refreshCookieName = refreshCookieName
	}
	h.refreshCookieSecure = refreshCookieSecure
	return h, nil
}

// NewHandlerWithAdmin tạo Handler có thêm phần xác thực System Admin.
//
// adminTokens phát hành và xác minh access token riêng cho System Admin
// (issuer `apex-admin-system`). clk là đồng hồ dùng cho thao tác 2FA.
//
// Hàm này là cách duy nhất để mở endpoint quản trị: nếu không có
// adminTokens, các route quản trị trả 404.
func NewHandlerWithAdmin(
	svc *service.Service,
	verifier GoogleVerifier,
	tokens *TokenIssuer,
	adminTokens *AdminTokenIssuer,
	clk service.Clock,
	logger *slog.Logger,
) (*Handler, error) {
	h, err := NewHandler(svc, verifier, tokens, logger)
	if err != nil {
		return nil, err
	}
	if adminTokens == nil {
		return nil, errors.New("thiếu bộ phát token quản trị")
	}
	if clk == nil {
		return nil, errors.New("thiếu đồng hồ cho lớp HTTP quản trị")
	}
	h.adminTokens = adminTokens
	h.clk = clk
	return h, nil
}

// EnableAdmin bật luồng xác thực System Admin cho Handler.
//
// Phải gọi trước khi phục vụ request, nếu không các endpoint quản trị trả
// 404. Hàm này cũng gắn bộ xác thực (băm mật khẩu, mã hóa TOTP) vào
// service.
func (h *Handler) EnableAdmin(adminTokens *AdminTokenIssuer, clk service.Clock) error {
	if adminTokens == nil {
		return errors.New("thiếu bộ phát token quản trị")
	}
	if clk == nil {
		return errors.New("thiếu đồng hồ cho lớp HTTP quản trị")
	}
	h.adminTokens = adminTokens
	h.clk = clk
	return nil
}

// SetAdminRefreshCookieName đổi tên cookie refresh token của System Admin.
//
// Môi trường phát triển chạy HTTP cần đổi tên cookie để bỏ ràng buộc
// `__Host-` (bắt buộc có `Secure`).
func (h *Handler) SetAdminRefreshCookieName(name string) {
	if name != "" {
		h.adminRefreshCookieName = name
	}
}

// clock trả về đồng hồ của Handler, hoặc đồng hồ hệ thống nếu chưa gán.
func (h *Handler) clock() time.Time {
	if h.clk == nil {
		return time.Now()
	}
	return h.clk.Now()
}

// refreshTokenTTL tra thời gian sống của refresh token.
func (h *Handler) refreshTokenTTL() time.Duration {
	if h.refreshTTL <= 0 {
		return 7 * 24 * time.Hour
	}
	return h.refreshTTL
}

// UserDTO là hồ sơ trả về cho client. Không chứa google_sub hay thông tin nội bộ khác.
type UserDTO struct {
	ID                 string `json:"id"`
	Email              string `json:"email"`
	FullName           string `json:"full_name"`
	EmployeeCode       string `json:"employee_code,omitempty"`
	TreeID             int64  `json:"tree_id"`
	OrgNodeID          int64  `json:"org_node_id"`
	OrgPath            string `json:"org_path"`
	Level              int    `json:"level"`
	LevelCode          string `json:"level_code"`
	DepartmentFunction string `json:"department_function"`
	Status             string `json:"status"`
}

func toUserDTO(u domain.User) UserDTO {
	return UserDTO{
		ID:                 u.ID,
		Email:              u.Email,
		FullName:           u.FullName,
		EmployeeCode:       u.EmployeeCode,
		TreeID:             u.TreeID,
		OrgNodeID:          u.OrgNodeID,
		OrgPath:            u.OrgPath,
		Level:              u.Level,
		LevelCode:          u.LevelCode,
		DepartmentFunction: u.DepartmentFunction,
		Status:             string(u.Status),
	}
}

// decodeJSON đọc đúng một đối tượng JSON, từ chối trường lạ và body quá lớn.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return invalidInput("thiếu nội dung yêu cầu")
		}
		return invalidInput("nội dung JSON không hợp lệ")
	}
	if dec.More() {
		return invalidInput("nội dung JSON có dữ liệu thừa")
	}
	return nil
}

// pathUUID đọc tham số {id} và kiểm tra định dạng UUID.
func pathUUID(r *http.Request) (string, error) {
	id := r.PathValue("id")
	if !isUUID(id) {
		return "", invalidInput("mã hồ sơ phải là UUID")
	}
	return id, nil
}

type googleLoginRequest struct {
	IDToken string `json:"id_token"`
}

type loginResponse struct {
	AccessToken string  `json:"access_token"`
	TokenType   string  `json:"token_type"`
	ExpiresIn   int     `json:"expires_in"`
	User        UserDTO `json:"user"`
}

// LoginGoogle đăng nhập bằng Google ID token. Chỉ hồ sơ ACTIVE mới nhận access token.
//
// Cùng lúc đó server cấp refresh token xoay vòng gắn `device_id` và đặt vào
// cookie HttpOnly (`yeucau.md` §5.4).
func (h *Handler) LoginGoogle(w http.ResponseWriter, r *http.Request) {
	var req googleLoginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	profile, err := h.verifier.Verify(r.Context(), req.IDToken)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.LoginWithGoogle(r.Context(), profile)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	h.respondLogin(w, r, user)
}

// respondLogin cấp access token và refresh token, rồi ghi phản hồi.
//
// Hàm này dùng chung cho đăng nhập Google và đăng nhập phát triển, để hai
// luồng cấp token giống hệt nhau.
func (h *Handler) respondLogin(w http.ResponseWriter, r *http.Request, user domain.User) {
	// Tính quyền hiệu lực trước khi phát token.
	//
	// Tập quyền này dùng cho ba mục đích:
	//   - Ghi vào claim `caps` của access token, làm phương án dự phòng khi
	//     Gateway không đọc được bản sao trên Valkey.
	//   - Ghi bản sao trên Valkey để Gateway chặn API theo quyền.
	//   - Lần gọi manifest sau đó sẽ dùng cùng nguồn sự thật.
	caps, err := h.svc.EffectiveCapabilities(r.Context(), user.ID)
	if err != nil {
		// Không chặn đăng nhập: quyền tính lỗi không phải lý do để từ chối
		// người dùng hợp lệ. Token sẽ không có claim `caps`, và Gateway sẽ
		// dựa vào bản sao Valkey.
		h.logger.Warn("không tính được quyền hiệu lực lúc đăng nhập",
			"user_id", user.ID, "error", err)
	}
	granted := caps.GrantedCapabilities()

	token, err := h.tokens.IssueWithCapabilities(user, granted)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	// Ghi bản sao quyền lên Valkey để Gateway chặn API theo quyền ngay từ
	// phiên đầu tiên.
	h.svc.SyncCapabilityForUser(r.Context(), user.ID)
	// `device_id` bat buoc: refresh token phai gan vao mot thiet bi cu the.
	//
	// Client web sinh UUID va luu o localStorage. Neu client khong gui header
	// nay, dang nhap van thanh cong (access token van dung duoc) nhung khong co
	// refresh token — phien se het han sau 15 phut va nguoi dung phai dang nhap
	// lai. Day la hanh vi dung cho client cu hon, khong chan dang nhap.
	deviceID, coDevice := readDeviceID(r)
	if coDevice {
		secret, err := h.svc.CapRefreshToken(
			r.Context(), user, deviceID, r.UserAgent(), clientIP(r, h.trustedProxyHeader),
		)
		if err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		// `Max-Age` của cookie phải bằng hạn lưu trong database, nếu không
		// client tưởng còn phiên trong khi server đã xoá token (hoặc ngược
		// lại, phiên bị đứt oan). Hạn lấy từ cấu hình phiên hiện tại.
		h.setRefreshCookie(w, secret, int(h.svc.StaffSessionTTL(r.Context()).Seconds()))
	}
	writeJSON(w, http.StatusOK, loginResponse{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   accessTokenSecs,
		User:        toUserDTO(user),
	})
}

type createInviteRequest struct {
	NodeID             int64  `json:"node_id"`
	DepartmentFunction string `json:"department_function"`
	Level              int    `json:"level"`
	TTLHours           int    `json:"ttl_hours"`
	MaxUses            *int   `json:"max_uses"`
}

type inviteResponse struct {
	Token              string    `json:"token"`
	NodeID             int64     `json:"node_id"`
	DepartmentFunction string    `json:"department_function"`
	Level              int       `json:"level"`
	MaxUses            *int      `json:"max_uses"`
	ExpiresAt          time.Time `json:"expires_at"`
}

// CreateInvite tạo link mời cho nút trong nhánh của người gọi. Token chỉ trả một lần.
func (h *Handler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	var req createInviteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if req.TTLHours < 0 || req.TTLHours > maxInviteTTLHours {
		writeError(w, h.logger, r, invalidInput("ttl_hours phải trong khoảng 0 đến %d", maxInviteTTLHours))
		return
	}
	link, err := h.svc.CreateInviteLink(r.Context(), service.InviteInput{
		ActorID:            actor.ID,
		NodeID:             req.NodeID,
		DepartmentFunction: req.DepartmentFunction,
		Level:              req.Level,
		TTL:                time.Duration(req.TTLHours) * time.Hour,
		MaxUses:            req.MaxUses,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, inviteResponse{
		Token:              link.Token,
		NodeID:             link.TargetNodeID,
		DepartmentFunction: link.DepartmentFunction,
		Level:              link.DefaultLevel,
		MaxUses:            link.MaxUses,
		ExpiresAt:          link.ExpiresAt,
	})
}

type acceptInviteRequest struct {
	IDToken     string `json:"id_token"`
	InviteToken string `json:"invite_token"`
}

// AcceptInvite đăng ký bằng Google và link mời. Tài khoản tạo ra ở trạng thái chờ duyệt, chưa có quyền đăng nhập.
func (h *Handler) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	var req acceptInviteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if req.InviteToken == "" {
		writeError(w, h.logger, r, invalidInput("thiếu mã link mời"))
		return
	}
	profile, err := h.verifier.Verify(r.Context(), req.IDToken)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.SignupWithInvite(r.Context(), profile, req.InviteToken)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":    toUserDTO(user),
		"message": "Đã ghi nhận đăng ký, hồ sơ đang chờ duyệt bộ phận.",
	})
}

type approveStepRequest struct {
	Level            int  `json:"level"`
	ActivateDirectly bool `json:"activate_directly"`
}

// ApproveStep1 là bước 1: cấp quản lý trong nhánh duyệt hồ sơ và gán cấp bậc.
func (h *Handler) ApproveStep1(w http.ResponseWriter, r *http.Request) {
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
	var req approveStepRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.ApproveDeptStep(r.Context(), service.DeptApprovalInput{
		ActorID:          actor.ID,
		TargetID:         target,
		Level:            req.Level,
		ActivateDirectly: req.ActivateDirectly,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

// Activate là bước 2: HR kích hoạt hồ sơ và cấp mã nhân viên.
func (h *Handler) Activate(w http.ResponseWriter, r *http.Request) {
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
	user, err := h.svc.ActivateByHR(r.Context(), actor.ID, target)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

// Deactivate chuyển hồ sơ sang INACTIVE khi nhân viên nghỉ việc.
func (h *Handler) Deactivate(w http.ResponseWriter, r *http.Request) {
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
	user, err := h.svc.Deactivate(r.Context(), service.DeactivateInput{ActorID: actor.ID, TargetID: target})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

type reactivateRequest struct {
	Level              int    `json:"level"`
	DepartmentFunction string `json:"department_function"`
	NodeID             int64  `json:"node_id"`
}

// Reactivate tái tuyển dụng hồ sơ INACTIVE, giữ nguyên user_id và mã nhân viên.
func (h *Handler) Reactivate(w http.ResponseWriter, r *http.Request) {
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
	var req reactivateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.Reactivate(r.Context(), service.ReactivateInput{
		ActorID:            actor.ID,
		TargetID:           target,
		Level:              req.Level,
		DepartmentFunction: req.DepartmentFunction,
		NodeID:             req.NodeID,
	})
	if err != nil {
		writeError(w, h.logger, r, fmt.Errorf("tái kích hoạt: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}

// Me trả hồ sơ của người đang đăng nhập.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(actor))
}
