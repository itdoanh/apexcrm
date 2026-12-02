package httpapi

import (
	"net"
	"net/http"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Ten cookie chua refresh token.
//
// `__Host-` la tien to chuan cua trinh duyet: cookie chi duoc gui khi
// domain dung, duong dan `/`, va co `Secure`. Rang buoc `__Host-` chan kien
// doc cookie qua cong trung gian khong co TLS.
//
// Hau qua: cookie chi gui tren HTTPS (va tren localhost, vi trinh duyet coi
// localhost la nguon tin cay). Neu trien khai tren IP noi bo khong TLS, can
// doi ten cookie qua `IAM_REFRESH_COOKIE_NAME`.
const (
	// defaultRefreshCookieName là tên cookie mặc định.
	//
	// `__Host-` là tiền tố chuẩn của trình duyệt: cookie chỉ được gửi khi
	// domain đúng, đường dẫn `/`, và có `Secure`. Ràng buộc `__Host-` chặn
	// kiến đọc cookie qua cổng trung gian không có TLS.
	//
	// Hậu quả: cookie chỉ gửi trên HTTPS (và trên localhost, vì trình duyệt coi
	// localhost là nguồn tin cậy). Nếu triển khai trên IP nội bộ không TLS, cần
	// đổi tên cookie qua `IAM_REFRESH_COOKIE_NAME` và tắt `Secure` qua
	// `IAM_REFRESH_COOKIE_INSECURE`.
	defaultRefreshCookieName = "__Host-apex_refresh"
	// deviceIDHeader la header client gui dinh danh thiet bi.
	//
	// Web: client sinh mot UUID va luu o localStorage, nen moi trinh duyet la
	// mot thiet bi rieng. Mobile: luu trong Keychain/Keystore.
	deviceIDHeader = "X-Device-Id"
)

// setRefreshCookie dat cookie HttpOnly chua refresh token.
//
// `yeucau.md` §5.4: "Refresh Token xoay vong (Rotation) gan device_id (luu
// HttpOnly Secure SameSite Cookie tren Web)".
//
// Cookie duoc dat lai moi lan cap, nen moi lan client xoay vong refresh token
// la duoc cookie moi. Secret cu hon duoc danh dau da dung trong DB, nen
// cookie cu khong con gia tri.
func (h *Handler) setRefreshCookie(w http.ResponseWriter, secret string, ttlSeconds int) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.refreshCookieName,
		Value:    secret,
		Path:     "/",
		MaxAge:   ttlSeconds,
		HttpOnly: true,
		Secure:   h.refreshCookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// clearRefreshCookie xoa cookie refresh token.
//
// Phai dung cung thuoc tinh voi luc dat (Path, Secure, SameSite), neu khong
// trinh duyet co the bo qua lenh xoa.
func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.refreshCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.refreshCookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// readRefreshToken lay secret refresh token tu cookie.
//
// Neu khong co cookie, thu doc header `X-Refresh-Token` — duy nhat cho client
// khong phai trinh duyet (mobile, script kiem chung).
func (h *Handler) readRefreshToken(r *http.Request) (string, bool) {
	if c, err := r.Cookie(h.refreshCookieName); err == nil {
		if v := strings.TrimSpace(c.Value); v != "" {
			return v, true
		}
	}
	if v := strings.TrimSpace(r.Header.Get("X-Refresh-Token")); v != "" {
		return v, true
	}
	return "", false
}

// readDeviceID lay dinh danh thiet bi tu header.
//
// Header thieu thi tra loi 400: khong co dinh danh thiet bi thi khong the
// gan refresh token vao thiet bi, va khong the phat hien token bi dung lai.
func readDeviceID(r *http.Request) (string, bool) {
	v := strings.TrimSpace(r.Header.Get(deviceIDHeader))
	if v == "" || len(v) > 128 {
		return "", false
	}
	for _, c := range v {
		if c < 0x20 || c == 0x7f {
			return "", false
		}
	}
	return v, true
}

// Logout xử lý POST /api/v1/session/logout.
//
// Thu hồi phiên hiện tại bằng cách tăng số thứ tự phiên, khiến mọi access
// token đang cầm trở nên không hợp lệ. Hành động này không đảo ngược được
// bằng cách dùng lại token cũ.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	if err := h.svc.Logout(r.Context(), domain.ActorFromUser(user)); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	// Xoa refresh token: sau khi so thu tu phien tang, refresh token dang
	// cầu khong con dung duoc.
	h.clearRefreshCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// RefreshSession xử lý POST /api/v1/session/refresh.
//
// Client gui refresh token (cookie HttpOnly), server xoay vong no va cap cap
// access token moi.
//
// `yeucau.md` §5.4: refresh token xoay vong, gan device_id. Khi refresh token
// da dung bi trinh lai, server thu hoi ca ho phien va tra loi 401.
func (h *Handler) RefreshSession(w http.ResponseWriter, r *http.Request) {
	secret, ok := h.readRefreshToken(r)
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

	newSecret, user, err := h.svc.XoayVongRefreshToken(
		r.Context(), secret, deviceID, r.UserAgent(), clientIP(r, h.trustedProxyHeader),
	)
	if err != nil {
		// Refresh token khong hop le: xoa cookie de trinh duyet bo qua no.
		h.clearRefreshCookie(w)
		writeError(w, h.logger, r, err)
		return
	}
	// Cấp lại access token kèm quyền hiệu lực mới nhất.
	//
	// Quyền có thể đã thay đổi kể từ lần đăng nhập (Admin tắt module cho
	// nhánh đó chẳng hạn), nên token mới phải mang quyền tính lại, không
	// dùng lại quyền cũ.
	caps, err := h.svc.EffectiveCapabilities(r.Context(), user.ID)
	if err != nil {
		h.logger.Warn("không tính được quyền hiệu lực lúc làm mới phiên",
			"user_id", user.ID, "error", err)
	}
	token, err := h.tokens.IssueWithCapabilities(user, caps.GrantedCapabilities())
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	// Cập nhật bản sao quyền trên Valkey để Gateway chặn API theo quyền mới.
	h.svc.SyncCapabilityForUser(r.Context(), user.ID)
	h.setRefreshCookie(w, newSecret, int(h.svc.StaffSessionTTL(r.Context()).Seconds()))
	writeJSON(w, http.StatusOK, loginResponse{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   accessTokenSecs,
		User:        toUserDTO(user),
	})
}

// clientIP lay dia chi IP cua nguoi goi.
//
// Khi `trustedProxyHeader` duoc cau hinh, lay tu header do (chi phan tu dau
// tien, tuc client that). Neu khong, lay tu RemoteAddr.
func clientIP(r *http.Request, trustedHeader string) string {
	if trustedHeader != "" {
		if v := r.Header.Get(trustedHeader); v != "" {
			parts := strings.Split(v, ",")
			if ip := strings.TrimSpace(parts[0]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
