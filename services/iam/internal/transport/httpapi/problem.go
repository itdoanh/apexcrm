// Package httpapi chứa lớp HTTP của dịch vụ IAM: xác thực Google, phiên JWT, middleware và endpoint nghiệp vụ.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// ErrTokenInvalid báo Google ID token không hợp lệ hoặc không xác minh được. Không lộ nguyên nhân cho client.
var ErrTokenInvalid = errors.New("token Google không hợp lệ")

// ErrSessionInvalid báo phiên đăng nhập không còn hiệu lực (hết hạn, sai chữ ký, hồ sơ đã nghỉ việc).
var ErrSessionInvalid = errors.New("phiên đăng nhập không còn hiệu lực")

const (
	problemContentType = "application/problem+json; charset=utf-8"
	internalDetail     = "Hệ thống gặp lỗi nội bộ, vui lòng thử lại sau."
)

// problem theo RFC 9457. Trường code là mã có cấu trúc để client xử lý.
type problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

func writeProblem(w http.ResponseWriter, status int, code, title, detail string) {
	w.Header().Set("Content-Type", problemContentType)
	w.WriteHeader(status)
	// Lỗi ghi phản hồi xảy ra khi client đã ngắt kết nối, không còn cách xử lý nào khác.
	_ = json.NewEncoder(w).Encode(problem{
		Type:   "about:blank",
		Title:  title,
		Status: status,
		Code:   code,
		Detail: detail,
	})
}

// classify ánh xạ lỗi nghiệp vụ sang mã HTTP, mã có cấu trúc và tiêu đề.
func classify(err error) (status int, code, title string) {
	switch {
	case errors.Is(err, ErrTokenInvalid), errors.Is(err, ErrSessionInvalid),
		errors.Is(err, service.ErrRefreshTokenInvalid):
		return http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE", "Chưa xác thực"
	case errors.Is(err, domain.ErrInvalidInput):
		return http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE", "Dữ liệu không hợp lệ"
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, "KHONG_DU_QUYEN", "Không đủ quyền"
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "KHONG_TIM_THAY", "Không tìm thấy"
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict, "XUNG_DOT_DU_LIEU", "Dữ liệu xung đột"
	case errors.Is(err, domain.ErrInvalidTransition):
		return http.StatusConflict, "CHUYEN_TRANG_THAI_KHONG_HOP_LE", "Chuyển trạng thái không hợp lệ"
	case errors.Is(err, domain.ErrInviteUnusable):
		return http.StatusGone, "LINK_MOI_KHONG_HIEU_LUC", "Link mời không còn hiệu lực"
	case errors.Is(err, service.ErrPasswordSetupTokenInvalid):
		return http.StatusGone, "LINK_DAT_MAT_KHAU_KHONG_HIEU_LUC", "Link đặt mật khẩu không còn hiệu lực"
	case errors.Is(err, service.ErrPasswordNotSet):
		return http.StatusConflict, "CHUA_DAT_MAT_KHAU", "Tài khoản chưa đặt mật khẩu"
	case errors.Is(err, domain.ErrSessionDaysOutOfRange):
		return http.StatusBadRequest, "SO_NGAY_KHONG_HOP_LE", "Số ngày không hợp lệ"
	default:
		return http.StatusInternalServerError, "LOI_NOI_BO", "Lỗi nội bộ"
	}
}

// writeError trả lỗi theo chuẩn problem. Lỗi nội bộ chỉ ghi vào nhật ký, không trả chi tiết cho client.
func writeError(w http.ResponseWriter, logger *slog.Logger, r *http.Request, err error) {
	status, code, title := classify(err)
	reqID := requestIDFrom(r.Context())
	switch {
	case status == http.StatusInternalServerError:
		logger.ErrorContext(r.Context(), "xử lý yêu cầu thất bại",
			"request_id", reqID, "error", err)
		writeProblem(w, status, code, title, internalDetail)
	case errors.Is(err, ErrTokenInvalid):
		logger.WarnContext(r.Context(), "token Google bị từ chối",
			"request_id", reqID, "error", err)
		writeProblem(w, status, code, title, ErrTokenInvalid.Error())
	case errors.Is(err, ErrSessionInvalid):
		writeProblem(w, status, code, title, ErrSessionInvalid.Error())
	default:
		writeProblem(w, status, code, title, err.Error())
	}
}

// writeJSON ghi phản hồi JSON thành công.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// Lỗi ghi phản hồi xảy ra khi client đã ngắt kết nối, không còn cách xử lý nào khác.
	_ = json.NewEncoder(w).Encode(v)
}

// invalidInput tạo lỗi dữ liệu đầu vào với thông báo tiếng Việt.
func invalidInput(format string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), domain.ErrInvalidInput)
}
