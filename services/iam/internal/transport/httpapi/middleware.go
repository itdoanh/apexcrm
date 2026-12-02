package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/platform/metrics"
)

type ctxKey int

const (
	ctxKeyRequestID ctxKey = iota
	ctxKeyUser
)

const requestIDHeader = "X-Request-Id"

// requestIDFrom trả mã yêu cầu đã gán ở middleware, rỗng nếu không có.
func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(ctxKeyRequestID).(string)
	return id
}

// userFrom trả người dùng đã xác thực trong context.
func userFrom(ctx context.Context) (domain.User, bool) {
	u, ok := ctx.Value(ctxKeyUser).(domain.User)
	return u, ok
}

// statusRecorder ghi lại mã trạng thái để nhật ký truy cập.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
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

func newRequestID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		// Mã yêu cầu chỉ dùng để truy vết. Khi không đọc được bộ sinh ngẫu nhiên, dùng mã cố định để không chặn request.
		return "khong-sinh-duoc-ma"
	}
	return hex.EncodeToString(b)
}

// withAccessLog ghi nhật ký JSON cho mọi request. Không ghi header, body hay token.
//
// Khi `m` khác nil, middleware này cung cap them so do Prometheus cho
// phuong thuc, duong dan chuan hoa, ma trang thai va do tre.
func withAccessLog(logger *slog.Logger, next http.Handler, m *metrics.Metrics) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		if m != nil {
			m.IncInFlight()
			defer m.DecInFlight()
		}
		next.ServeHTTP(rec, r)
		if m != nil {
			m.ObserveRequest(r.Method, normalizePath(r.URL.Path), rec.status, time.Since(start))
		}
		logger.InfoContext(r.Context(), "yêu cầu HTTP",
			"request_id", requestIDFrom(r.Context()),
			"method", r.Method,
			"path", r.URL.Path,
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
				writeProblem(w, http.StatusInternalServerError, "LOI_NOI_BO", "Lỗi nội bộ", internalDetail)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// requireAuth xác thực Bearer token rồi tải lại hồ sơ từ CSDL. Hồ sơ không còn ACTIVE thì từ chối ngay.
func (h *Handler) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := bearerToken(r)
		if !ok {
			writeError(w, h.logger, r, fmt.Errorf("thiếu token: %w", ErrSessionInvalid))
			return
		}
		claims, err := h.tokens.ParseClaims(raw)
		if err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		user, err := h.svc.AuthenticateUser(r.Context(), claims.Subject)
		if err != nil {
			// Hồ sơ không tồn tại hoặc không còn ACTIVE đều coi là phiên không hợp lệ.
			if errors.Is(err, domain.ErrNotFound) || errors.Is(err, domain.ErrForbidden) {
				writeError(w, h.logger, r, fmt.Errorf("hồ sơ không còn hoạt động: %w", ErrSessionInvalid))
				return
			}
			writeError(w, h.logger, r, err)
			return
		}
		// Số thứ tự phiên trong token phải khớp với giá trị đang hiệu lực
		// trong CSDL. Nếu lệch thì token đã bị thu hồi: nhân sự nghỉ việc,
		// bị khoá tài khoản, đăng xuất, hoặc quản lý đổi mật khẩu.
		//
		// PostgreSQL là nguồn sự thật nên kiểm tra ở đây giúp phiên bị thu hồi
		// ngay cả khi gọi thẳng IAM, không phụ thuộc bộ đệm Valkey của
		// Gateway.
		if claims.TokenVersion != user.TokenVersion {
			writeError(w, h.logger, r, fmt.Errorf("phiên đã bị thu hồi: %w", ErrSessionInvalid))
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyUser, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerToken(r *http.Request) (string, bool) {
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, prefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	return token, token != ""
}

// Middleware chỉ xác thực danh tính. Quyền theo nhánh cây và cấp bậc do từng use case trong service kiểm tra,
// để không có hai nơi cùng quyết định quyền.
