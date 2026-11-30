package httpapi

import (
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/apexfintech/crm/services/gateway-bff/internal/domain"
	"github.com/apexfintech/crm/services/gateway-bff/internal/platform/metrics"
)

// NewRouter gắn toàn bộ endpoint của Gateway/BFF.
//
// Gateway không có endpoint nghiệp vụ. Nó chỉ phục vụ ba endpoint của chính
// nó (`/healthz`, `/readyz`, `/metrics`) và chuyển tiếp mọi đường dẫn `/api/v1/`
// tới service phía sau theo bảng định tuyến.
//
// routes là bảng định tuyến. Đường dẫn không có trong bảng thì trả 404, không
// chuyển tiếp đi đâu cả, để một đường dẫn gõ nhầm không bị gửi tới service
// nào đó.
func NewRouter(
	h *Handler,
	routes *domain.Router,
	ready http.HandlerFunc,
	logger *slog.Logger,
	m *metrics.Metrics,
	trustedProxyHeader string,
) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", ready)

	// Số đo Prometheus. Không xác thực: chỉ scrape nội bộ mới được truy cập.
	if m != nil {
		mux.Handle("GET /metrics", m.Handler())
	}

	// Mọi đường dẫn API đi qua một handler duy nhất, vì việc xác thực, giới
	// hạn tần suất và định tuyến đều cần cùng một ngữ cảnh.
	mux.Handle("/api/", h)

	// Thứ tự lớp bọc (ngoài trong cùng): nhật ký tầng 1 → số đo → giới hạn
	// body → mã yêu cầu → nhật ký truy cập → phục hồi panic.
	//
	// Nhật ký tầng 1 và số đo nằm ngoài nên chúng thấy được mã trạng thái cuối
	// cùng của request, kể cả khi handler bị panic.
	return withAudit(&auditLogger{logger: logger, trustedProxyHeader: trustedProxyHeader},
		withMetrics(m,
			withBodyLimit(maxBodyBytes,
				withRequestID(
					withAccessLog(logger,
						withRecovery(logger, mux))))))
}

// idPathSegment là mẫu UUID. Dùng để chuẩn hoá đường dẫn trong số đo.
var idPathSegment = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// normalizePath chuẩn hoá đường dẫn để số đo không phân manh theo giá trị tham số.
//
// `/api/v1/leads/01a22b72-...` và `/api/v1/leads/9f1a4f2c-...` cùng là một
// đường dẫn trong ý nghĩa của số đo, nên gom về `{id}`.
func normalizePath(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if idPathSegment.MatchString(p) {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}
