package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/apexfintech/crm/services/gateway-bff/internal/domain"
)

// auditEntry là một dòng nhật ký tầng 1.
//
// `yeucau.md` §4 tầng 1 yêu cầu ghi: `actor_id`, `actor_type`, `actor_org_path`,
// `ip_address`, `user_agent`, `device_id`, `request_id`, `latency_ms`, cùng mọi
// lỗi 401/403/429 để phát hiện kẻ dò ID hoặc spam kho số.
type auditEntry struct {
	RequestID  string
	Method     string
	Path       string
	Status     int
	IPAddress  string
	UserAgent  string
	DeviceID   string
	LatencyMS  int64
	Caller     Caller
	HasCaller  bool
	OccurredAt time.Time
}

// auditLogger ghi nhật ký tầng 1 cho Gateway.
//
// Gateway không ghi vào `outbox_audit_events` của PostgreSQL vì bảng đó thuộc
// sở hữu của service Lead, và Gateway không được truy cập bảng của service
// khác (nguyên tắc ranh giới trong skill 03). Vì vậy tầng 1 của Gateway ghi
// vào nhật ký hệ thống ở dạng JSON, nơi Admin và kỹ sư đọc được.
//
// Tầng 2 (ghi trong transaction nghiệp vụ) vẫn do từng service nghiệp vụ chịu
// trách nhiệm, nên không có khoảng trống nào trong nhật ký.
type auditLogger struct {
	logger *slog.Logger
	// trustedProxyHeader là header chứa IP client thật khi Gateway nằm sau
	// reverse proxy tin cậy. Rỗng thì lấy từ RemoteAddr.
	trustedProxyHeader string
}

// withAudit ghi nhật ký tầng 1 cho mọi request.
//
// Lớp này nằm ngoài lớp xác thực nên không thấy trực tiếp người gọi trong
// context con. Holder giải quyết đúng vấn đề đó: lớp xác thực điền vào
// holder, lớp audit đọc lại sau khi handler chạy xong.
func withAudit(a *auditLogger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		holder := &callerHolder{}
		ctx := context.WithValue(r.Context(), ctxKeyCallerHolder, holder)
		next.ServeHTTP(rec, r.WithContext(ctx))

		entry := auditEntry{
			RequestID:  requestIDFrom(r.Context()),
			Method:     r.Method,
			Path:       r.URL.Path,
			Status:     rec.status,
			IPAddress:  clientIP(r, a.trustedProxyHeader),
			UserAgent:  r.UserAgent(),
			DeviceID:   r.Header.Get(deviceIDHeader),
			LatencyMS:  time.Since(start).Milliseconds(),
			OccurredAt: time.Now().UTC(),
		}
		if holder.found {
			entry.Caller = holder.caller
			entry.HasCaller = true
		}
		a.log(entry)
	})
}

// log ghi một dòng nhật ký tầng 1.
//
// Lỗi 401/403/429 được ghi ở mức cảnh báo để dễ lọc ra hành vi bất thường.
func (a auditLogger) log(e auditEntry) {
	attrs := []any{
		"request_id", e.RequestID,
		"method", e.Method,
		"path", e.Path,
		"status", e.Status,
		"ip_address", e.IPAddress,
		"user_agent", truncate(e.UserAgent, maxAuditFieldBytes),
		"device_id", truncate(e.DeviceID, maxAuditFieldBytes),
		"latency_ms", e.LatencyMS,
	}
	if e.HasCaller {
		attrs = append(attrs,
			"actor_id", e.Caller.UserID,
			"actor_type", actorTypeFor(e.Caller),
			"actor_org_path", e.Caller.OrgPath,
			"portal", e.Caller.Portal,
		)
	} else {
		attrs = append(attrs, "actor_type", "SYSTEM")
	}
	// Lỗi 401/403/429 được ghi ở mức cảnh báo để dễ lọc ra hành vi bất thường.
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests:
		a.logger.Warn("tầng 1 kiểm toán: yêu cầu bị từ chối", attrs...)
	default:
		a.logger.Info("tầng 1 kiểm toán: yêu cầu HTTP", attrs...)
	}
}

// actorTypeFor xác định loại người thực hiện theo quy tắc của `yeucau.md` §4.
//
// Cổng Admin là "ADMIN", cổng Business là "BUSINESS_USER".
func actorTypeFor(c Caller) string {
	if c.Portal == domain.PortalAdmin {
		return "ADMIN"
	}
	return "BUSINESS_USER"
}
