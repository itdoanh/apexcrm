// Package httpapi chứa lớp HTTP của Gateway/BFF: xác thực token, định tuyến,
// chuyển tiếp request, giới hạn tần suất và ghi tầng 1 audit telemetry.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/gateway-bff/internal/domain"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/metrics"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/valkeycache"
)

// maxBodyBytes giới hạn kích thước body mà Gateway chuyển tiếp.
//
// Giá trị này lớn hơn giới hạn của service Lead (1 MiB) vì Gateway nhận cả
// file import Excel. Nhưng vẫn phải có trần để một request quá lớn không làm
// cạn bộ nhớ của tầng edge.
const maxBodyBytes = 32 << 20

// TokenVersionStore là nơi đọc số thứ tự phiên đang hiệu lực của người dùng.
//
// Interface này cho phép Gateway dùng Valkey thật, và cho phép test dùng bộ
// giả lập trong bộ nhớ mà không cần dựng hạ tầng.
type TokenVersionStore interface {
	// TokenVersion trả số thứ tự phiên đang hiệu lực.
	TokenVersion(ctx context.Context, userID string) (version int64, found bool, err error)
}

// CapabilityStore là nơi đọc tập quyền hiệu lực của người dùng.
//
// Bản sao quyền do IAM ghi vào Valkey (`gw:caps:<user_id>`) khi đăng nhập và
// khi quyền thay đổi. Gateway đọc bản sao này để chặn API theo quyền mà
// không phải gọi IAM ở mỗi request.
type CapabilityStore interface {
	// Capabilities trả danh sách mã quyền hiệu lực của người dùng.
	//
	// found = false nghĩa là chưa có bản sao: Gateway dùng claim `caps` trong
	// token làm phương án dự phòng.
	Capabilities(ctx context.Context, userID string) (caps []string, found bool, err error)
}

// RateLimiter là bộ giới hạn tần suất của Gateway.
//
// Interface cho phép test dùng bộ giả lập trong bộ nhớ, không cần dựng Valkey.
type RateLimiter interface {
	// Allow kiểm tra và ghi nhận một request của khoá `key`.
	Allow(ctx context.Context, key string) (valkeycache.RateLimitDecision, error)
}

// Handler là lớp HTTP của Gateway/BFF.
type Handler struct {
	router *domain.Router
	tokens *TokenVerifier
	limit  RateLimiter
	store  TokenVersionStore
	// caps là nơi đọc tập quyền hiệu lực của người gọi.
	//
	// Có thể nil: khi không cấu hình thì Gateway chỉ dựa vào claim `caps`
	// trong token.
	caps   CapabilityStore
	logger *slog.Logger
	m      *metrics.Metrics
	// requireTokenVersion bật kiểm tra token_version trong Valkey.
	requireTokenVersion bool
	// trustedProxyHeader là header chứa IP client thật khi Gateway nằm sau
	// reverse proxy tin cậy. Rỗng thì lấy từ RemoteAddr.
	trustedProxyHeader string
	// transport là pool HTTP dùng để chuyển tiếp request.
	transport http.RoundTripper
}

// callerHolder là nơi chia sẻ người gọi giữa lớp xác thực và lớp audit.
//
// Lớp audit nằm ngoài lớp xác thực, nên nó không thấy trực tiếp giá trị
// `ctxKeyCaller` mà lớp xác thực gắn vào context con. Holder giải quyết
// đúng vấn đề này: lớp xác thực điền vào holder, lớp audit đọc lại sau khi
// handler chạy xong.
type callerHolder struct {
	caller Caller
	found  bool
}

// NewHandler tạo Handler. Trả lỗi nếu thiếu phụ thuộc.
func NewHandler(
	router *domain.Router,
	tokens *TokenVerifier,
	limit RateLimiter,
	store TokenVersionStore,
	logger *slog.Logger,
	m *metrics.Metrics,
	requireTokenVersion bool,
	trustedProxyHeader string,
) (*Handler, error) {
	return NewHandlerWithCapabilities(router, tokens, limit, store, nil, logger, m,
		requireTokenVersion, trustedProxyHeader)
}

// NewHandlerWithCapabilities tạo Handler có kèm nơi đọc quyền hiệu lực.
//
// `caps` có thể nil: khi không cấu hình thì Gateway chỉ dựa vào claim `caps`
// trong access token làm phương án dự phòng.
func NewHandlerWithCapabilities(
	router *domain.Router,
	tokens *TokenVerifier,
	limit RateLimiter,
	store TokenVersionStore,
	caps CapabilityStore,
	logger *slog.Logger,
	m *metrics.Metrics,
	requireTokenVersion bool,
	trustedProxyHeader string,
) (*Handler, error) {
	if router == nil || tokens == nil || logger == nil {
		return nil, errors.New("thiếu phụ thuộc cho lớp HTTP Gateway")
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &Handler{
		router:              router,
		tokens:              tokens,
		limit:               limit,
		store:               store,
		caps:                caps,
		logger:              logger,
		m:                   m,
		requireTokenVersion: requireTokenVersion,
		trustedProxyHeader:  trustedProxyHeader,
		transport:           transport,
	}, nil
}

// ServeHTTP là entry point của Gateway.
//
// Thứ tự kiểm tra là cố ý: định tuyến trước (để biết route nào cần xác thực),
// rồi xác thực, rồi giới hạn tần suất, rồi mới chuyển tiếp. Rate limit tính
// theo danh tính đã xác thực nên phải đứng sau xác thực.
//
// Route công khai (đăng nhập, webhook) không có danh tính để tính, nên
// giới hạn tần suất áp theo địa chỉ IP. Đây là lớp phòng ngừa quan trọng nhất
// với route công khai: đăng nhập Google là nơi dễ bị thử mật khẩu hàng loạt.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	route, err := h.router.Match(r.URL.Path, r.Method)
	if err != nil {
		writeProblem(w, http.StatusNotFound, "KHONG_TIM_THAY", "Không tìm thấy", "Đường dẫn không được hỗ trợ.")
		return
	}

	if !route.RequireAuth {
		h.applyRateLimit(w, r, Caller{}, route)
		return
	}

	raw, ok := requestToken(r, route)
	if !ok {
		h.observeAuth("missing_token")
		writeProblem(w, http.StatusUnauthorized, "CHUA_XAC_THUC", "Chưa xác thực", "Thiếu token đăng nhập.")
		return
	}

	caller, err := h.tokens.ParseCaller(raw)
	if err != nil {
		h.observeAuth("invalid_token")
		writeProblem(w, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE", "Chưa xác thực", ErrSessionInvalid.Error())
		return
	}

	// Chia sẻ người gọi cho lớp audit, vì lớp audit nằm ngoài và không thấy
	// được giá trị trong context con.
	if holder, ok := r.Context().Value(ctxKeyCallerHolder).(*callerHolder); ok {
		holder.caller = caller
		holder.found = true
	}

	if err := route.CheckPortal(caller.Portal); err != nil {
		h.observeAuth("portal_mismatch")
		writeProblem(w, http.StatusForbidden, "KHONG_DU_QUYEN", "Không đủ quyền",
			"Tài khoản của bạn không được phép dùng chức năng này.")
		return
	}

	// Route quản trị hệ thống chỉ nhận token của tài khoản System Admin, và
	// ngược lại token quản trị không được gọi route nghiệp vụ.
	//
	// Token System Admin có issuer riêng, nằm ngoài cây tổ chức nghiệp vụ.
	// Token của tài khoản nghiệp vụ bị từ chối ở đây, kể cả khi token đó
	// hợp lệ và thuộc cổng Admin.
	if err := route.CheckAdminToken(caller.Admin); err != nil {
		h.observeAuth("admin_mismatch")
		writeProblem(w, http.StatusForbidden, "KHONG_DU_QUYEN", "Không đủ quyền",
			"Tài khoản của bạn không được phép dùng chức năng này.")
		return
	}

	if h.requireTokenVersion && h.store != nil {
		revoked, err := h.isRevoked(r.Context(), caller)
		if err != nil {
			// Lỗi đọc Valkey không được biến thành chặn người dùng hợp lệ.
			// Gateway ghi cảnh báo và cho request đi tiếp: an toàn dữ liệu không
			// phụ thuộc vào Gateway, mà vào service phía sau.
			h.logger.Warn("không đọc được token_version, cho phép request đi tiếp",
				"request_id", requestIDFrom(r.Context()), "error", err)
		} else if revoked {
			h.observeAuth("revoked")
			writeProblem(w, http.StatusUnauthorized, "PHIEN_KHONG_HOP_LE", "Chưa xác thực", ErrSessionInvalid.Error())
			return
		}
	}

	// Kiểm tra quyền theo route.
	//
	// Đây là lớp phòng thủ thứ hai sau việc ẩn menu ở giao diện: người dùng
	// vẫn có thể gọi API bằng tay, nên Gateway phải tự chặn.
	//
	// Route quản trị hệ thống (RequireAdmin) không có quyền nghiệp vụ: tài
	// khoản System Admin nằm ngoài cây tổ chức nên không bị kiểm tra này.
	if len(route.RequiredCapabilities) > 0 && !caller.Admin {
		caps, err := h.resolveCapabilities(r.Context(), caller)
		if err != nil {
			// Không đọc được nguồn quyền nào đáng tin thì cho phép đi tiếp:
			// chặn nhầm người dùng hợp lệ tệ hơn là bỏ qua kiểm tra. An toàn
			// dữ liệu vẫn do service phía sau đảm bảo.
			h.logger.Warn("không xác định được quyền, cho phép request đi tiếp",
				"request_id", requestIDFrom(r.Context()), "error", err)
		} else if err := route.RequireCapability(caps); err != nil {
			h.observeAuth("capability_denied")
			h.logger.Info("từ chối request thiếu quyền",
				"request_id", requestIDFrom(r.Context()),
				"path", r.URL.Path,
				"user_id", caller.UserID,
				"required", route.RequiredCapabilities)
			writeProblem(w, http.StatusForbidden, "KHONG_DU_QUYEN", "Không đủ quyền",
				"Tài khoản của bạn không được phép dùng chức năng này.")
			return
		}
	}

	h.observeAuth("ok")
	h.applyRateLimit(w, r, caller, route)
}

// resolveCapabilities lấy tập quyền hiệu lực của người gọi.
//
// Thứ tự nguồn:
//  1. Bản sao trên Valkey (`gw:caps:<user_id>`) — nguồn chính, cập nhật
//     tức thì khi Admin thay đổi quyền.
//  2. Claim `caps` trong access token — phương án dự phòng khi bản sao
//     không có (Valkey lỗi hoặc bản ghi đã hết hạn).
//
// Trả lỗi khi không nguồn nào có dữ liệu: Gateway khi đó cho phép request đi
// tiếp thay vì chặn nhầm.
func (h *Handler) resolveCapabilities(ctx context.Context, caller Caller) (domain.CapabilitySet, error) {
	if h.caps != nil {
		codes, found, err := h.caps.Capabilities(ctx, caller.UserID)
		if err != nil {
			return nil, fmt.Errorf("đọc bản sao quyền trên Valkey: %w", err)
		}
		if found {
			return domain.NewCapabilitySet(codes), nil
		}
	}
	// Phương án dự phòng: claim `caps` trong token.
	if len(caller.Caps) > 0 {
		return domain.NewCapabilitySet(caller.Caps), nil
	}
	return nil, errors.New("không có nguồn quyền nào để kiểm tra")
}

// applyRateLimit kiểm tra giới hạn tần suất rồi chuyển tiếp.
func (h *Handler) applyRateLimit(w http.ResponseWriter, r *http.Request, caller Caller, route domain.Route) {
	if h.limit == nil {
		h.forward(w, r, route)
		return
	}
	decision, err := h.limit.Allow(r.Context(), rateLimitKey(caller, r, h.trustedProxyHeader))
	if err != nil {
		// Valkey lỗi thì không chặn người dùng hợp lệ. Rate limit là lớp phòng
		// ngừa, không phải lớp bảo mật; chặn nhầm còn tệ hơn là không chặn.
		h.logger.Warn("không kiểm tra được giới hạn tần suất, cho phép request đi tiếp",
			"request_id", requestIDFrom(r.Context()), "error", err)
		h.forward(w, r, route)
		return
	}
	h.observeRateLimit(decision.Allowed)
	if !decision.Allowed {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", int(decision.RetryAfter.Seconds())))
		writeProblem(w, http.StatusTooManyRequests, "QUA_GIOI_HAN", "Quá giới hạn",
			"Bạn đã gửi quá nhiều yêu cầu. Vui lòng thử lại sau.")
		return
	}
	h.forward(w, r, route)
}

// rateLimitKey tạo khoá đếm của bộ giới hạn tần suất.
//
// Khoá theo user_id khi đã xác thực, vì đó là đơn vị người dùng mà
// `docs/06` Phân hệ 1 nói tới. Với request không xác thực (route công khai),
// dùng IP để chặn kẻ spam đăng nhập.
func rateLimitKey(caller Caller, r *http.Request, trustedProxyHeader string) string {
	if caller.UserID != "" {
		return "u:" + caller.UserID
	}
	return "ip:" + clientIP(r, trustedProxyHeader)
}

// isRevoked kiểm tra token_version trong token có còn khớp với giá trị đang
// hiệu lực trong Valkey không.
func (h *Handler) isRevoked(ctx context.Context, caller Caller) (bool, error) {
	current, found, err := h.store.TokenVersion(ctx, caller.UserID)
	if err != nil {
		return false, err
	}
	if !found {
		// Chưa có bản ghi nghĩa là phiên chưa từng bị thu hồi.
		return false, nil
	}
	return caller.TokenVersion < current, nil
}

// forward chuyển tiếp request tới service phía sau.
func (h *Handler) forward(w http.ResponseWriter, r *http.Request, route domain.Route) {
	if route.Upstream.Address == "" {
		// Thiếu cấu hình địa chỉ của service. Trả lỗi rõ ràng thay vì
		// chuyển tiếp tới một địa chỉ rỗng.
		h.logger.Error("thiếu địa chỉ service phía sau",
			"request_id", requestIDFrom(r.Context()),
			"upstream", route.Upstream.Name)
		writeProblem(w, http.StatusServiceUnavailable, "DICH_VU_CHUA_CAU_HINH", "Dịch vụ chưa cấu hình",
			"Dịch vụ phía sau chưa được cấu hình. Vui lòng liên hệ quản trị viên.")
		return
	}
	target := &url.URL{
		Scheme:   "http",
		Host:     route.Upstream.Address,
		Path:     r.URL.Path,
		RawQuery: r.URL.RawQuery,
	}
	proxy := &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			req.URL = target
			req.Host = route.Upstream.Address
			// Giữ lại header xác thực để service phía sau tự kiểm tra lại.
			// BFF không thay thế được việc kiểm tra quyền của service nghiệp vụ.
			//
			// Với route WebSocket, token nằm trong header
			// `Sec-WebSocket-Protocol`. Header này nằm ngoài dòng yêu cầu nên
			// không bị ghi vào log của reverse proxy, và `ReverseProxy` giữ
			// nguyên header của request gốc, nên không cần làm gì thêm.
		},
		Transport: h.transport,
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, err error) {
			reason := "unreachable"
			if errors.Is(err, context.DeadlineExceeded) {
				reason = "timeout"
			}
			h.observeUpstreamError(route.Upstream.Name, reason)
			h.logger.Error("chuyển tiếp request thất bại",
				"request_id", requestIDFrom(req.Context()),
				"upstream", route.Upstream.Name,
				"error", err)
			writeProblem(rw, http.StatusBadGateway, "UPSTREAM_LOI", "Lỗi dịch vụ",
				"Dịch vụ phía sau không phản hồi. Vui lòng thử lại sau.")
		},
	}
	proxy.ServeHTTP(w, r)
}

// observeAuth ghi nhận quyết định xác thực vào số đo.
func (h *Handler) observeAuth(result string) {
	if h.m != nil {
		h.m.ObserveAuth(result)
	}
}

// observeRateLimit ghi nhận quyết định giới hạn tần suất vào số đo.
func (h *Handler) observeRateLimit(allowed bool) {
	if h.m != nil {
		h.m.ObserveRateLimit(allowed)
	}
}

// observeUpstreamError ghi nhận lỗi chuyển tiếp vào số đo.
func (h *Handler) observeUpstreamError(upstream, reason string) {
	if h.m != nil {
		h.m.ObserveUpstreamError(upstream, reason)
	}
}

// clientIP lấy địa chỉ IP của người gọi.
//
// Khi `trustedProxyHeader` được cấu hình, lấy từ header đó (chỉ phần tử đầu
// tiên, tức client thật). Nếu không, lấy từ RemoteAddr.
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
