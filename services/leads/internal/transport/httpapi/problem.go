// Package httpapi chứa lớp HTTP của dịch vụ Lead: xác minh JWT từ IAM, middleware, DTO và endpoint nghiệp vụ.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

const (
	problemContentType = "application/problem+json; charset=utf-8"
	internalDetail     = "Hệ thống gặp lỗi nội bộ, vui lòng thử lại sau."
	notFoundDetail     = "Không tìm thấy lead hoặc bạn không có quyền truy cập."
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
	case errors.Is(err, ErrSessionInvalid):
		return http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE", "Chưa xác thực"
	case errors.Is(err, domain.ErrSignature):
		return http.StatusUnauthorized, "CHU_KY_KHONG_HOP_LE", "Chữ ký không hợp lệ"
	case errors.Is(err, domain.ErrInvalidInput):
		return http.StatusBadRequest, "DU_LIEU_KHONG_HOP_LE", "Dữ liệu không hợp lệ"
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, "KHONG_DU_QUYEN", "Không đủ quyền"
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "KHONG_TIM_THAY", "Không tìm thấy"
	case errors.Is(err, domain.ErrDuplicatePhone):
		return http.StatusConflict, "SDT_DA_TON_TAI", "Số điện thoại đã tồn tại"
	case errors.Is(err, domain.ErrStaleVersion):
		return http.StatusConflict, "PHIEN_BAN_CU", "Dữ liệu đã thay đổi"
	case errors.Is(err, domain.ErrCounterTooFast):
		// Bấm trạng thái đếm quá sớm so với khoảng cách tối thiểu Admin cấu hình.
		return http.StatusConflict, "DEM_QUA_NHANH", "Bấm quá nhanh"
	case errors.Is(err, domain.ErrCounterExhausted):
		// Đã đạt trần số lần của trạng thái đếm.
		return http.StatusConflict, "DEM_DAT_TRAN", "Đã đạt trần số lần"
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict, "XUNG_DOT_DU_LIEU", "Dữ liệu xung đột"
	default:
		return http.StatusInternalServerError, "LOI_NOI_BO", "Lỗi nội bộ"
	}
}

// writeError trả lỗi theo chuẩn problem. Lỗi nội bộ chỉ ghi vào nhật ký, không trả chi tiết cho client.
// Lỗi 404 dùng một thông điệp chung, để client không phân biệt được lead không tồn tại và lead ngoài phạm vi.
func writeError(w http.ResponseWriter, logger *slog.Logger, r *http.Request, err error) {
	status, code, title := classify(err)
	switch {
	case status == http.StatusInternalServerError:
		logger.ErrorContext(r.Context(), "xử lý yêu cầu thất bại",
			"request_id", requestIDFrom(r.Context()), "error", err)
		writeProblem(w, status, code, title, internalDetail)
	case errors.Is(err, ErrSessionInvalid):
		writeProblem(w, status, code, title, ErrSessionInvalid.Error())
	case errors.Is(err, domain.ErrNotFound):
		writeProblem(w, status, code, title, notFoundDetail)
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

// errForbidden tạo lỗi không đủ quyền với thông báo tiếng Việt.
func errForbidden(message string) error {
	return fmt.Errorf("%s: %w", message, domain.ErrForbidden)
}
