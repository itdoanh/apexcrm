// Package metrics cung cấp các số đo Prometheus cho Gateway/BFF.
//
// Số đo phục vụ mục tiêu vận hành của tầng edge: biết request đi đâu, còn bao
// nhiêu request bị chặn vì giới hạn tần suất, và độ trễ khi chuyển tiếp.
//
// Không thu thập gì cả nhân: không tên, email, số điện thoại, mã nhân viên hay
// giá trị token. Nhãn chỉ gồm phương thức, đường dẫn đã chuẩn hoá, tên upstream,
// mã trạng thái và loại quyết định.
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics gom các số đo của Gateway/BFF.
type Metrics struct {
	// HTTPRequestsTotal đếm số request theo phương thức, đường dẫn và mã trạng thái.
	HTTPRequestsTotal *prometheus.CounterVec

	// HTTPRequestDurationSeconds đo thời gian xử lý request.
	HTTPRequestDurationSeconds *prometheus.HistogramVec

	// HTTPRequestsInFlight đếm số request đang được xử lý.
	HTTPRequestsInFlight prometheus.Gauge

	// RateLimitDecisionsTotal đếm số quyết định của bộ giới hạn tần suất.
	//
	// Nhãn `decision` có hai giá trị: `allowed` và `rejected`.
	RateLimitDecisionsTotal *prometheus.CounterVec

	// UpstreamErrorsTotal đếm số lỗi khi chuyển tiếp tới service phía sau.
	//
	// Nhãn `upstream` là tên service, `reason` là mã ngắn gồm `timeout`,
	// `unreachable`, `status`.
	UpstreamErrorsTotal *prometheus.CounterVec

	// AuthDecisionsTotal đếm số quyết định xác thực.
	//
	// Nhãn `result` có các giá trị: `ok`, `missing_token`, `invalid_token`,
	// `revoked`, `portal_mismatch`.
	AuthDecisionsTotal *prometheus.CounterVec

	// registry là registry riêng của service, tách khỏi registry mặc định
	// để tránh trường hợp đăng ký trùng tên khi test chạy nhiều process.
	registry *prometheus.Registry
}

// New tạo Metrics và đăng ký các collector vào registry riêng.
func New() *Metrics {
	m := &Metrics{
		HTTPRequestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "apex",
			Subsystem: "gateway",
			Name:      "http_requests_total",
			Help:      "Tổng số request HTTP nhận được, theo phương thức, đường dẫn và mã trạng thái.",
		}, []string{"method", "path", "status"}),
		HTTPRequestDurationSeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "apex",
			Subsystem: "gateway",
			Name:      "http_request_duration_seconds",
			Help:      "Thời gian xử lý request HTTP, tính theo giây.",
			// Bucket bám theo mục tiêu độ trễ của tầng edge: proxy thêm một
			// chặng, nên ngưỡng quan sát được cao hơn service nghiệp vụ.
			Buckets: []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 5},
		}, []string{"method", "path"}),
		HTTPRequestsInFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "apex",
			Subsystem: "gateway",
			Name:      "http_requests_in_flight",
			Help:      "Số request HTTP đang được xử lý.",
		}),
		RateLimitDecisionsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "apex",
			Subsystem: "gateway",
			Name:      "rate_limit_decisions_total",
			Help:      "Tổng số quyết định của bộ giới hạn tần suất, theo kết quả.",
		}, []string{"decision"}),
		UpstreamErrorsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "apex",
			Subsystem: "gateway",
			Name:      "upstream_errors_total",
			Help:      "Tổng số lỗi khi chuyển tiếp tới service phía sau.",
		}, []string{"upstream", "reason"}),
		AuthDecisionsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "apex",
			Subsystem: "gateway",
			Name:      "auth_decisions_total",
			Help:      "Tổng số quyết định xác thực token, theo kết quả.",
		}, []string{"result"}),
		registry: prometheus.NewRegistry(),
	}
	m.registry.MustRegister(
		m.HTTPRequestsTotal,
		m.HTTPRequestDurationSeconds,
		m.HTTPRequestsInFlight,
		m.RateLimitDecisionsTotal,
		m.UpstreamErrorsTotal,
		m.AuthDecisionsTotal,
	)
	return m
}

// Handler trả handler HTTP phục vụ `/metrics` theo định dạng Prometheus.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{
		// Không ghi lỗi ra stderr khi thu thập: chỉ ghi log.
		ErrorHandling: promhttp.ContinueOnError,
	})
}

// ObserveRequest ghi nhận một request HTTP đã xử lý xong.
func (m *Metrics) ObserveRequest(method, path string, status int, d time.Duration) {
	m.HTTPRequestsTotal.WithLabelValues(method, path, strconv.Itoa(status)).Inc()
	m.HTTPRequestDurationSeconds.WithLabelValues(method, path).Observe(d.Seconds())
}

// IncInFlight tăng số request đang xử lý.
func (m *Metrics) IncInFlight() {
	m.HTTPRequestsInFlight.Inc()
}

// DecInFlight giảm số request đang xử lý.
func (m *Metrics) DecInFlight() {
	m.HTTPRequestsInFlight.Dec()
}

// ObserveRateLimit ghi nhận một quyết định của bộ giới hạn tần suất.
func (m *Metrics) ObserveRateLimit(allowed bool) {
	decision := "rejected"
	if allowed {
		decision = "allowed"
	}
	m.RateLimitDecisionsTotal.WithLabelValues(decision).Inc()
}

// ObserveUpstreamError ghi nhận một lỗi chuyển tiếp.
func (m *Metrics) ObserveUpstreamError(upstream, reason string) {
	m.UpstreamErrorsTotal.WithLabelValues(upstream, reason).Inc()
}

// ObserveAuth ghi nhận một quyết định xác thực.
func (m *Metrics) ObserveAuth(result string) {
	m.AuthDecisionsTotal.WithLabelValues(result).Inc()
}
