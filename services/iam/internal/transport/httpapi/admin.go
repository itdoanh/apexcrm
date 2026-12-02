package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// ctxKeyAdmin là khoá context chứa hồ sơ System Admin đã xác thực.
const ctxKeyAdmin ctxKey = iota + 100

// adminFrom trả hồ sơ System Admin đã xác thực trong context.
func adminFrom(ctx context.Context) (domain.SystemAdmin, bool) {
	a, ok := ctx.Value(ctxKeyAdmin).(domain.SystemAdmin)
	return a, ok
}

// Ten cookie chua refresh token quản trị.
//
// Tách riêng cookie của tài khoản nghiệp vụ: hai cổng dùng hai cơ chế phiên
// khác nhau, trộn lẫn sẽ khiến một cổng đăng xuất nhầm cổng kia.
const (
	// defaultAdminRefreshCookieName là tên cookie mặc định.
	//
	// `__Host-` là tiền tố chuẩn của trình duyệt: cookie chỉ được gửi khi
	// domain đúng, đường dẫn `/`, và có `Secure`. Ràng buộc `__Host-` chặn
	// kiến đọc cookie qua cổng trung gian không có TLS.
	//
	// Hậu quả: cookie chỉ gửi trên HTTPS (và trên localhost, vì trình duyệt coi
	// localhost là nguồn tin cậy). Nếu triển khai trên IP nội bộ không TLS, cần
	// đổi tên cookie qua `IAM_ADMIN_REFRESH_COOKIE_NAME` và tắt `Secure` qua
	// `IAM_REFRESH_COOKIE_INSECURE`.
	defaultAdminRefreshCookieName = "__Host-apex_admin_refresh"
)

// setAdminRefreshCookie đặt cookie HttpOnly chứa refresh token quản trị.
func (h *Handler) setAdminRefreshCookie(w http.ResponseWriter, secret string, ttlSeconds int) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.adminRefreshCookieName,
		Value:    secret,
		Path:     "/",
		MaxAge:   ttlSeconds,
		HttpOnly: true,
		Secure:   h.refreshCookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// clearAdminRefreshCookie xoá cookie refresh token quản trị.
//
// Phải dùng cùng thuộc tính với lúc đặt (Path, Secure, SameSite), nếu không
// trình duyệt có thể bỏ qua lệnh xoá.
func (h *Handler) clearAdminRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.adminRefreshCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.refreshCookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// readAdminRefreshToken lấy secret refresh token quản trị từ cookie.
//
// Nếu không có cookie, thử đọc header `X-Refresh-Token` — dành cho client
// không phải trình duyệt.
func (h *Handler) readAdminRefreshToken(r *http.Request) (string, bool) {
	if c, err := r.Cookie(h.adminRefreshCookieName); err == nil {
		if v := strings.TrimSpace(c.Value); v != "" {
			return v, true
		}
	}
	if v := strings.TrimSpace(r.Header.Get("X-Refresh-Token")); v != "" {
		return v, true
	}
	return "", false
}

// adminLoginRequest là dữ liệu đăng nhập System Admin bước một.
//
// TOTP rỗng ở bước một: server kiểm tra mật khẩu rồi yêu cầu mã 2FA.
type adminLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTPCode string `json:"totp_code"`
}

// adminLoginResponse là phản hồi đăng nhập System Admin.
//
// Khi `stage` là `PASSWORD_OK`, client phải nhập mã 2FA rồi gọi lại. Khi
// `stage` là `COMPLETE`, client dùng `access_token`.
type adminLoginResponse struct {
	Stage string `json:"stage"`
	// AccessToken có mặt khi đăng nhập hoàn tất.
	AccessToken string `json:"access_token,omitempty"`
	TokenType   string `json:"token_type,omitempty"`
	ExpiresIn   int    `json:"expires_in,omitempty"`
	// Admin là hồ sơ tài khoản quản trị.
	Admin AdminDTO `json:"admin"`
	// TOTPSecret và ProvisioningURI có mặt khi tài khoản chưa thiết lập 2FA.
	//
	// Đây là lần duy nhất bí mật TOTP được trả về dạng rõ, để người dùng
	// quét mã QR.
	TOTPSecret      string `json:"totp_secret,omitempty"`
	ProvisioningURI string `json:"totp_provisioning_uri,omitempty"`
}

// AdminDTO là hồ sơ tài khoản quản trị trả về cho client.
//
// Không chứa `password_hash` và không chứa bí mật TOTP đã mã hóa.
type AdminDTO struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	IsActive bool   `json:"is_active"`
	// TOTPEnabled cho biết 2FA đã bật.
	TOTPEnabled bool `json:"totp_enabled"`
	// TOTPConfirmed cho biết 2FA đã được xác nhận.
	TOTPConfirmed bool `json:"totp_confirmed"`
	// LastLoginAt là thời điểm đăng nhập thành công gần nhất.
	LastLoginAt string `json:"last_login_at,omitempty"`
}

func toAdminDTO(a domain.SystemAdmin) AdminDTO {
	dto := AdminDTO{
		ID:            a.ID,
		Email:         a.Email,
		FullName:      a.FullName,
		IsActive:      a.IsActive,
		TOTPEnabled:   a.TOTPEnabled,
		TOTPConfirmed: !a.TOTPConfirmedAt.IsZero(),
	}
	if !a.LastLoginAt.IsZero() {
		dto.LastLoginAt = a.LastLoginAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return dto
}

// AdminLogin xử lý POST /api/v1/admin/auth/login.
//
// Đăng nhập hai bước:
//  1. `POST` với email và mật khẩu. Nếu mật khẩu đúng, server trả stage
//     `PASSWORD_OK`.
//  2. `POST` lại với email, mật khẩu và `totp_code`. Nếu mã 2FA đúng, server
//     trả stage `COMPLETE` kèm access token.
//
// Gửi lại mật khẩu ở bước hai là chủ ý: token hai bước chưa được cấp nên
// không có gì để giữ an toàn giữa hai request, và cách này đảm bảo bước
// hai không thể bị bỏ qua bằng cách giả lập request.
func (h *Handler) AdminLogin(w http.ResponseWriter, r *http.Request) {
	var req adminLoginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if strings.TrimSpace(req.Email) == "" || req.Password == "" {
		writeError(w, h.logger, r, invalidInput("thiếu email hoặc mật khẩu"))
		return
	}
	deviceID, _ := readDeviceID(r)

	result, err := h.svc.AdminLogin(r.Context(), service.AdminLoginInput{
		Email:     req.Email,
		Password:  req.Password,
		TOTPCode:  req.TOTPCode,
		DeviceID:  deviceID,
		UserAgent: r.UserAgent(),
		IP:        clientIP(r, h.trustedProxyHeader),
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}

	resp := adminLoginResponse{Stage: result.Stage}
	switch result.Stage {
	case domain.AdminLoginStageComplete:
		token, err := h.adminTokens.Issue(result.Admin)
		if err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		resp.AccessToken = token
		resp.TokenType = "Bearer"
		resp.ExpiresIn = int(adminAccessTokenTTL.Seconds())
		resp.Admin = toAdminDTO(result.Admin)
		// Cấp refresh token để System Admin không phải nhập lại mật khẩu và
		// mã 2FA sau mỗi 10 phút.
		//
		// Hạn lấy từ cấu hình phiên (`session_settings.admin_session_days`),
		// tối đa 360 ngày theo yêu cầu quản trị.
		if deviceID, ok := readDeviceID(r); ok {
			secret, err := h.svc.CapAdminRefreshToken(
				r.Context(), result.Admin, deviceID, r.UserAgent(), clientIP(r, h.trustedProxyHeader),
			)
			if err != nil {
				writeError(w, h.logger, r, err)
				return
			}
			h.setAdminRefreshCookie(w, secret, int(h.svc.AdminSessionTTL(r.Context()).Seconds()))
		}
	case domain.AdminLoginStagePassword:
		resp.Admin = toAdminDTO(result.Admin)
		// Chỉ trả bí mật TOTP khi tài khoản chưa thiết lập 2FA.
		if result.TOTPSecret != "" {
			resp.TOTPSecret = result.TOTPSecret
			resp.ProvisioningURI = result.ProvisioningURI
		}
	default:
		writeError(w, h.logger, r, errors.New("trạng thái đăng nhập không hợp lệ"))
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// AdminRefreshSession xử lý POST /api/v1/admin/session/refresh.
//
// Làm mới phiên System Admin bằng refresh token trong cookie. Hàm này công
// khai: người gọi không có access token (đã hết hạn), chính refresh token
// trong cookie là bằng chứng xác thực.
func (h *Handler) AdminRefreshSession(w http.ResponseWriter, r *http.Request) {
	secret, ok := h.readAdminRefreshToken(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE", "Chưa xác thực",
			ErrSessionInvalid.Error())
		return
	}
	deviceID, ok := readDeviceID(r)
	if !ok {
		writeError(w, h.logger, r, invalidInput("thiếu %s trong header %s", deviceIDHeader, deviceIDHeader))
		return
	}
	newSecret, admin, err := h.svc.XoayVongAdminRefreshToken(
		r.Context(), secret, deviceID, r.UserAgent(), clientIP(r, h.trustedProxyHeader),
	)
	if err != nil {
		h.clearAdminRefreshCookie(w)
		writeError(w, h.logger, r, err)
		return
	}
	token, err := h.adminTokens.Issue(admin)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	h.setAdminRefreshCookie(w, newSecret, int(h.svc.AdminSessionTTL(r.Context()).Seconds()))
	writeJSON(w, http.StatusOK, adminLoginResponse{
		Stage:       domain.AdminLoginStageComplete,
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int(adminAccessTokenTTL.Seconds()),
		Admin:       toAdminDTO(admin),
	})
}

// adminChangePasswordRequest là dữ liệu đổi mật khẩu.
type adminChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// AdminLogout xử lý POST /api/v1/admin/auth/logout.
//
// Thu hồi phiên hiện tại bằng cách tăng số thứ tự phiên, nên mọi access token
// đang cầm trở nên không hợp lệ ngay lập tức.
func (h *Handler) AdminLogout(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	if err := h.svc.AdminLogout(r.Context(), admin.ID); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	// Xoá cookie refresh token: sau khi số thứ tự phiên tăng, refresh token
	// đang cầu không còn dùng được.
	h.clearAdminRefreshCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// AdminChangePassword xử lý POST /api/v1/admin/auth/password.
//
// Mật khẩu mới được băm bằng argon2id. Sau khi đổi, mọi phiên đang mở của
// tài khoản bị thu hồi.
func (h *Handler) AdminChangePassword(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	var req adminChangePasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if req.NewPassword == "" {
		writeError(w, h.logger, r, invalidInput("thiếu mật khẩu mới"))
		return
	}
	if req.CurrentPassword != "" {
		ok, err := h.svc.AdminVerifyPassword(r.Context(), admin.ID, req.CurrentPassword)
		if err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		if !ok {
			writeError(w, h.logger, r, errors.New("mật khẩu hiện tại không đúng"))
			return
		}
	}
	if err := h.svc.AdminChangePassword(r.Context(), admin.ID, req.NewPassword); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// AdminMe xử lý GET /api/v1/admin/me.
//
// Trả hồ sơ tài khoản quản trị đang đăng nhập.
func (h *Handler) AdminMe(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	writeJSON(w, http.StatusOK, toAdminDTO(admin))
}

// AdminResetTOTP xử lý POST /api/v1/admin/auth/totp/reset.
//
// Sinh lại bí mật TOTP của chính tài khoản đang đăng nhập. Mọi phiên đang mở
// của tài khoản bị thu hồi ngay, và người dùng phải thiết lập lại 2FA ở lần
// đăng nhập kế tiếp.
//
// Dùng khi người dùng đổi điện thoại và mất ứng dụng Authenticator.
func (h *Handler) AdminResetTOTP(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	secret, uri, err := h.svc.AdminResetTOTP(r.Context(), admin.ID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"totp_secret":           secret,
		"totp_provisioning_uri": uri,
	})
}

// AdminListAdmins xử lý GET /api/v1/admin/admins.
//
// Danh sách tài khoản quản trị hệ thống, dùng cho màn hình quản lý tài
// khoản của System Admin cấp cao.
func (h *Handler) AdminListAdmins(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListSystemAdmins(r.Context())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]AdminDTO, 0, len(list))
	for _, a := range list {
		out = append(out, toAdminDTO(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{"admins": out})
}

// adminSetActiveRequest là dữ liệu bật hoặc khóa tài khoản.
type adminSetActiveRequest struct {
	IsActive bool `json:"is_active"`
}

// AdminSetActive xử lý PUT /api/v1/admin/admins/{id}/active.
//
// Khóa tài khoản thu hồi ngay mọi phiên đang mở của tài khoản đó.
func (h *Handler) AdminSetActive(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	target, err := pathUUID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req adminSetActiveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := h.svc.AdminSetActive(r.Context(), target, req.IsActive); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "is_active": req.IsActive})
}

// requireAdminAuth xác thực access token của System Admin.
//
// Token phải có issuer `apex-admin-system` và audience `apex-admin-api`, khác
// hoàn toàn với token của tài khoản nghiệp vụ. Nhờ vậy token cổng Business
// không thể dùng để gọi endpoint của cổng Admin.
func (h *Handler) requireAdminAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := bearerToken(r)
		if !ok {
			writeError(w, h.logger, r, fmt.Errorf("thiếu token: %w", ErrSessionInvalid))
			return
		}
		claims, err := h.adminTokens.ParseClaims(raw)
		if err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		admin, err := h.svc.AuthenticateAdmin(r.Context(), claims.Subject)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrForbidden) {
				writeError(w, h.logger, r, fmt.Errorf("tài khoản không còn hoạt động: %w", ErrSessionInvalid))
				return
			}
			writeError(w, h.logger, r, err)
			return
		}
		// Số thứ tự phiên trong token phải khớp với giá trị đang hiệu lực.
		// Nếu lệch thì token đã bị thu hồi (khóa tài khoản, đổi mật khẩu).
		if claims.TokenVersion != admin.TokenVersion {
			writeError(w, h.logger, r, fmt.Errorf("phiên đã bị thu hồi: %w", ErrSessionInvalid))
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyAdmin, admin)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
