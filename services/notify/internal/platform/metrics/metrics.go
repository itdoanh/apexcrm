// Package metrics cung cap cac so do Prometheus cho service Thong bao.
//
// Chi lay cac so do phuc vu muc tieu SLA (`yeucau.md` §11.2) va hanh dong
// van hanh. Khong thu thap gi ca nhan cua nguoi goi: khong ghi ten, email hay
// ma nhan dien trong nhan.
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics gom cac so do cua mot service.
type Metrics struct {
	// HTTPRequestsTotal dem so request theo phuong thuc, duong dan va ma trang thai.
	HTTPRequestsTotal *prometheus.CounterVec

	// HTTPRequestDurationSeconds do thoi gian xu ly request.
	HTTPRequestDurationSeconds *prometheus.HistogramVec

	// HTTPRequestsInFlight dem so request dang xu ly.
	HTTPRequestsInFlight prometheus.Gauge

	// WebSocketConnections dem so ket noi WebSocket dang mo.
	WebSocketConnections prometheus.Gauge

	// NotificationsSentTotal dem so thong bao da gui.
	NotificationsSentTotal prometheus.Counter

	// DigestRoundsTotal dem so vong gom tin da chay.
	DigestRoundsTotal prometheus.Counter

	// registry la registry rieng cua service, tach khoi registry mac dinh
	// de tranh truong hop dang ky trung ten khi test chay nhieu process.
	registry *prometheus.Registry
}

// New tao Metrics va dang ky cac collector vao registry rieng.
func New() *Metrics {
	m := &Metrics{
		HTTPRequestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "apex",
			Subsystem: "notify",
			Name:      "http_requests_total",
			Help:      "Tong so request HTTP nhan duoc, theo phuong thuc, duong dan va ma trang thai.",
		}, []string{"method", "path", "status"}),
		HTTPRequestDurationSeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "apex",
			Subsystem: "notify",
			Name:      "http_request_duration_seconds",
			Help:      "Thoi gian xu ly request HTTP, tinh theo giay.",
			// Bucket bo sung cho nhung nguong SLA: 10ms, 50ms, 100ms, 500ms, 1s, 5s.
			Buckets: []float64{0.005, 0.01, 0.05, 0.1, 0.5, 1, 5},
		}, []string{"method", "path"}),
		HTTPRequestsInFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "apex",
			Subsystem: "notify",
			Name:      "http_requests_in_flight",
			Help:      "So request HTTP dang duoc xu ly.",
		}),
		WebSocketConnections: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "apex",
			Subsystem: "notify",
			Name:      "websocket_connections",
			Help:      "So ket noi WebSocket dang mo.",
		}),
		NotificationsSentTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "apex",
			Subsystem: "notify",
			Name:      "notifications_sent_total",
			Help:      "Tong so thong bao da gui.",
		}),
		DigestRoundsTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "apex",
			Subsystem: "notify",
			Name:      "digest_rounds_total",
			Help:      "Tong so vong gom tin da chay.",
		}),
		registry: prometheus.NewRegistry(),
	}
	m.registry.MustRegister(
		m.HTTPRequestsTotal,
		m.HTTPRequestDurationSeconds,
		m.HTTPRequestsInFlight,
		m.WebSocketConnections,
		m.NotificationsSentTotal,
		m.DigestRoundsTotal,
	)
	return m
}

// Handler tra handler HTTP phuc vu `/metrics` theo dinh dang Prometheus.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{
		// Khong ghi loi ra stderr khi thu thap: chi ghi log.
		ErrorHandling: promhttp.ContinueOnError,
	})
}

// ObserveRequest ghi nhan mot request HTTP da xu ly xong.
func (m *Metrics) ObserveRequest(method, path string, status int, d time.Duration) {
	m.HTTPRequestsTotal.WithLabelValues(method, path, strconv.Itoa(status)).Inc()
	m.HTTPRequestDurationSeconds.WithLabelValues(method, path).Observe(d.Seconds())
}

// IncInFlight tang so request dang xu ly.
func (m *Metrics) IncInFlight() {
	m.HTTPRequestsInFlight.Inc()
}

// DecInFlight giam so request dang xu ly.
func (m *Metrics) DecInFlight() {
	m.HTTPRequestsInFlight.Dec()
}
