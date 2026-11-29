package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

type ctxKey int

const (
	ctxKeyRequestID ctxKey = iota
	ctxKeyActor
	ctxKeyActorHolder
)

const requestIDHeader = "X-Request-Id"

// requestIDFrom trả mã yêu cầu đã gán ở middleware, rỗng nếu không có.
func requestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(ctxKeyRequestID).(string)
	return id
}

// actorFrom trả người gọi đã xác thực trong context.
func actorFrom(ctx context.Context) (domain.Actor, bool) {
	a, ok := ctx.Value(ctxKeyActor).(domain.Actor)
	return a, ok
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

// withAccessLog ghi nhật ký JSON cho mọi request. Không ghi header, body, query hay token.
func withAccessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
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

// requireAuth xác minh Bearer token từ IAM rồi đưa người gọi vào context.
// Quyền theo nhánh cây và cấp bậc do use case trong service kiểm tra, không kiểm tra ở middleware.
func (h *Handler) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := bearerToken(r)
		if !ok {
			writeError(w, h.logger, r, fmt.Errorf("thiếu token: %w", ErrSessionInvalid))
			return
		}
		actor, err := h.tokens.ParseActor(raw)
		if err != nil {
			writeError(w, h.logger, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyActor, actor)
		// Chia sẻ người gọi cho middleware telemetry, vì telemetry nằm ngoài
		// `requireAuth` và không thấy được giá trị trong context con.
		if holder, ok := r.Context().Value(ctxKeyActorHolder).(*actorHolder); ok {
			holder.actor = actor
			holder.found = true
		}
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
