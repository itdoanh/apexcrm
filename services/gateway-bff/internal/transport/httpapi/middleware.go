package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/metrics"
)

type ctxKey int

const (
	ctxKeyRequestID ctxKey = iota
	// ctxKeyCallerHolder là nơi chia sẻ người gọi giữa lớp xác thực và lớp
	// audit. Lớp audit nằm ngoài lớp xác thực nên không thấy trực tiếp giá
	// trị trong context con.
	ctxKeyCallerHolder
)

// requestIDHeader là header trả mã yêu cầu cho client.
const requestIDHeader = "X-Request-Id"

// deviceIDHeader là header mà client gửi mã thiết bị.
//
// `yeucau.md` §4 tầng 1 yêu cầu nhật ký `device_id` để truy vết hành vi trên
// một thiết bị. Thiếu thì để rỗng.
const deviceIDHeader = "X-Device-Id"

// maxAuditFieldBytes giới hạn kích thước trường văn bản lưu vào nhật ký.
const maxAuditFieldBytes = 512

// requestIDFrom trả mã yêu cầu đã gán ở middleware, rỗng nếu không có.
func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(ctxKeyRequestID).(string)
	return id
}

// statusRecorder ghi lại mã trạng thái để nhật ký truy cập.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader ghi mã trạng thái vào recorder trước khi gửi đi.
func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap trả về ResponseWriter gốc, để ReverseProxy nhận biết các giao diện
// tuỳ chọn của http.ResponseWriter (ví dụ Flusher) và dùng đúng.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

// withRequestID gán mã yêu cầu duy nhất cho mỗi request và trả về cho client.
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		w.Header().Set(requestIDHeader, id)
		ctx := context.WithValue(r.Context(), ctxKeyRequestID, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// newRequestID sinh mã yêu cầu ngẫu nhiên 12 byte, mã hóa hex.
func newRequestID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		// Mã yêu cầu chỉ dùng để truy vết. Khi không đọc được bộ sinh ngẫu nhiên,
		// dùng mã cố định để không chặn request.
		return "khong-sinh-duoc-ma"
	}
	return hex.EncodeToString(b)
}

// withAccessLog ghi nhật ký JSON cho mọi request.
//
// Không ghi header, body, query hay token. Chỉ ghi phương thức, đường dẫn đã
// chuẩn hoá, mã trạng thái và độ trễ.
func withAccessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.InfoContext(r.Context(), "yêu cầu HTTP",
			"request_id", requestIDFrom(r.Context()),
			"method", r.Method,
			"path", normalizePath(r.URL.Path),
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

// withRecovery chuyển panic trong handler thành lỗi 500 và ghi nhật ký.
func withRecovery(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.ErrorContext(r.Context(), "panic trong xử lý yêu cầu",
					"request_id", requestIDFrom(r.Context()), "panic", fmt.Sprint(rec))
				writeProblem(w, http.StatusInternalServerError, "LOI_NOI_BO", "Lỗi nội bộ",
					"Hệ thống gặp lỗi nội bộ, vui lòng thử lại sau.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// withMetrics ghi số đo Prometheus cho mọi request.
func withMetrics(m *metrics.Metrics, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m == nil {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		m.IncInFlight()
		defer m.DecInFlight()
		next.ServeHTTP(rec, r)
		m.ObserveRequest(r.Method, normalizePath(r.URL.Path), rec.status, time.Since(start))
	})
}

// withBodyLimit giới hạn kích thước body của request.
func withBodyLimit(max int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > max {
			writeProblem(w, http.StatusRequestEntityTooLarge, "NOI_DUNG_QUA_LON", "Nội dung quá lớn",
				"Dung lượng gửi lên vượt quá giới hạn cho phép.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, max)
		next.ServeHTTP(w, r)
	})
}

// truncate cắt chuỗi cho vừa độ dài tối đa, không cắt giữa ký tự UTF-8.
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	// Cắt theo byte rồi lùi lại cho tới khi chuỗi là UTF-8 hợp lệ, để không
	// sinh ra ký tự hỏng trong nhật ký.
	cut := s[:max]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}
