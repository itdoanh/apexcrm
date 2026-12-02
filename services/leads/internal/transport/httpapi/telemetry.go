package httpapi

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/ids"
	"github.com/apexfintech/crm/services/leads/internal/platform/metrics"
)

// deviceIDHeader là header mà client gửi mã thiết bị.
//
// `yeucau.md` §4 tầng 1 yêu cầu nhật ký `device_id` để truy vết hành vi trên
// một thiết bị. Client gửi header này ở mọi request; thiếu thì để rỗng.
const deviceIDHeader = "X-Device-Id"

// maxAuditBodyBytes giới hạn kích thước header user agent lưu vào nhật ký.
const maxAuditBodyBytes = 512

const (
	// eventHTTPRequest là loại sự kiện của tầng 1: mọi yêu cầu HTTP đều ghi.
	eventHTTPRequest = "API_REQUEST"
	// actionHTTPRequest là hành động ghi kèm loại sự kiện.
	actionHTTPRequest = "TRUY_CAP_API"
	// auditWriteTimeout giới hạn thời gian ghi nhật ký tầng 1.
	auditWriteTimeout = 2 * time.Second
)

// AuditSink là nơi nhận dòng nhật ký kiểm toán tầng 1.
//
// Tầng 1 được ghi sau khi request đã xử lý xong, nên nó không nằm trong
// transaction nghiệp vụ và dùng cổng riêng thay vì cổng `service.Tx`.
type AuditSink interface {
	InsertAuditEvent(ctx context.Context, ev domain.AuditEvent) error
}

// actorHolder là nơi chia sẻ người gọi giữa middleware xác thực và middleware
// telemetry.
//
// Middleware telemetry nằm ngoài `requireAuth`, nên nó không thấy trực tiếp giá
// trị `ctxKeyActor` mà `requireAuth` gắn vào context con. Holder giải quyết
// đúng vấn đề này: `requireAuth` điền vào holder, telemetry đọc lại sau khi
// handler chạy xong.
type actorHolder struct {
	actor domain.Actor
	found bool
}

// withTelemetry ghi nhật ký truy cập cho mọi request HTTP.
//
// Đây là tầng 1 của kiến trúc nhật ký hai tầng (`yeucau.md` §4): ghi lại
// phương thức, đường dẫn, mã trạng thái, người gọi, IP, user agent, mã thiết
// bị, mã yêu cầu, độ trễ và cờ rủi ro.
//
// Ghi nhật ký thất bại không làm hỏng request: người gọi vẫn nhận được phản
// hồi, lỗi chỉ được ghi log để Admin biết có khoảng trống telemetry.
func withTelemetry(sink AuditSink, logger *slog.Logger, next http.Handler, timeout time.Duration, m *metrics.Metrics) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		holder := &actorHolder{}
		ctx := context.WithValue(r.Context(), ctxKeyActorHolder, holder)
		if m != nil {
			m.IncInFlight()
			defer m.DecInFlight()
		}
		next.ServeHTTP(rec, r.WithContext(ctx))

		if m != nil {
			m.ObserveRequest(r.Method, normalizePath(r.URL.Path), rec.status, time.Since(start))
		}
		if sink == nil {
			return
		}
		latency := int(time.Since(start).Milliseconds())
		ev := domain.AuditEvent{
			EventType:    eventHTTPRequest,
			Action:       actionHTTPRequest,
			ResourceType: domain.ResourceTypeAPI,
			HTTPMethod:   r.Method,
			HTTPPath:     r.URL.Path,
			HTTPStatus:   rec.status,
			IPAddress:    clientIP(r),
			UserAgent:    truncate(r.UserAgent(), maxAuditBodyBytes),
			DeviceID:     truncate(r.Header.Get(deviceIDHeader), maxAuditBodyBytes),
			RiskFlag:     domain.RiskFlagForStatus(rec.status),
			LatencyMS:    latency,
			OccurredAt:   time.Now().UTC(),
		}
		if holder.found {
			ev.ActorType = domain.ActorTypeFor(holder.actor.Level)
			ev.ActorID = holder.actor.UserID
			ev.ActorEmail = holder.actor.Email
			ev.ActorOrgPath = holder.actor.OrgPath
			ev.TreeID = holder.actor.TreeID
		} else {
			// Không xác thực được (thiếu token, token sai, webhook) thì đây là
			// hoạt động không có người gọi xác định.
			ev.ActorType = domain.ActorTypeSystem
		}
		eventID, err := ids.NewV7(ev.OccurredAt)
		if err == nil {
			ev.EventID = eventID
		}
		// Timeout ngắn để một sự cố chậm của kho dữ liệu không kéo dài request.
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), timeout)
		defer cancel()
		if err := sink.InsertAuditEvent(writeCtx, ev); err != nil {
			logger.ErrorContext(r.Context(), "ghi nhật ký truy cập lỗi", "error", err)
		}
	})
}

// clientIP lấy địa chỉ IP của người gọi.
//
// Ưu tiên `X-Forwarded-For` vì dịch vụ chạy sau reverse proxy. Chỉ lấy phần tử
// đầu tiên, vì đó là client thật; các phần sau là proxy trung gian.
func clientIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		parts := strings.Split(fwd, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return truncate(ip, 45)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return truncate(r.RemoteAddr, 45)
	}
	return truncate(host, 45)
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
