package domain

import (
	"encoding/json"
	"fmt"
	"time"
)

// Loại người thực hiện hành động, theo `yeucau.md` §4 tầng 1.
//
// Hệ thống có hai cổng đăng nhập tách biệt, nên nhật ký phải phân biệt được
// Admin hệ thống với nhân viên nghiệp vụ.
const (
	// ActorTypeAdmin là quản trị viên hệ thống (cổng Admin).
	ActorTypeAdmin = "ADMIN"
	// ActorTypeBusinessUser là nhân viên nghiệp vụ (cổng CRM).
	ActorTypeBusinessUser = "BUSINESS_USER"
	// ActorTypeSystem là hành động do hệ thống tự thực hiện, không có người gọi.
	ActorTypeSystem = "SYSTEM"
)

// Cờ rủi ro của một sự kiện truy cập.
//
// Dùng bitmask nên nhiều cờ có thể cùng bật. Giá trị 1 tương ứng cột `risk_flag`
// kiểu UInt8 trong ClickHouse.
const (
	// RiskNone là truy cập bình thường.
	RiskNone uint8 = 0
	// RiskUnauthorized đánh dấu lỗi 401 (token thiếu hoặc sai).
	RiskUnauthorized uint8 = 1 << 0
	// RiskForbidden đánh dấu lỗi 403 (không đủ quyền).
	RiskForbidden uint8 = 1 << 1
	// RiskRateLimited đánh dấu lỗi 429 (vượt hạn mức).
	RiskRateLimited uint8 = 1 << 2
	// RiskBola đánh dấu truy cập vượt phạm vi dữ liệu của người gọi.
	RiskBola uint8 = 1 << 3
)

// Loại tài nguyên bị tác động trong nhật ký.
const (
	ResourceTypeLead     = "LEAD"
	ResourceTypeCustomer = "CUSTOMER"
	ResourceTypeStatus   = "STATUS"
	ResourceTypeSlaRule  = "SLA_RULE"
	ResourceTypeUser     = "USER"
	ResourceTypeSource   = "LEAD_SOURCE"
	ResourceTypeAPI      = "API"
	// ResourceTypeOrphanHold là data treo của nhân sự nghỉ việc.
	ResourceTypeOrphanHold = "ORPHAN_HOLD"
)

// AuditEvent là một dòng nhật ký kiểm toán bất biến.
//
// Cấu trúc này phục vụ cả hai tầng ghi nhận của `yeucau.md` §4:
//   - Tầng 1 (Telemetry): http_method, http_path, http_status, ip_address,
//     user_agent, device_id, latency_ms, risk_flag.
//   - Tầng 2 (Domain mutation): before_state, after_state, changed_fields.
//
// Trường rỗng nghĩa là "không có", không phải "giá trị rỗng có ý nghĩa".
type AuditEvent struct {
	// EventID là mã duy nhất của sự kiện, dùng để chống ghi trùng.
	EventID string
	// EventType là loại sự kiện, ví dụ `LEAD_STATUS_CHANGED`.
	EventType string
	// ActorType là một trong ActorTypeAdmin, ActorTypeBusinessUser, ActorTypeSystem.
	ActorType string
	// ActorID là mã người thực hiện. Rỗng khi ActorType là SYSTEM.
	ActorID string
	// ActorEmail là email của người thực hiện, để Admin tra cứu không cần tra bảng users.
	ActorEmail string
	// ActorOrgPath là nhánh tổ chức của người thực hiện.
	ActorOrgPath string
	// TreeID là cây tổ chức mà sự kiện thuộc về.
	TreeID int64
	// Action là hành động cụ thể, ví dụ `DOI_TRANG_THAI`.
	Action string
	// ResourceType là loại tài nguyên bị tác động.
	ResourceType string
	// ResourceID là mã tài nguyên bị tác động.
	ResourceID string
	// HTTPMethod là phương thức HTTP, chỉ có ở tầng 1.
	HTTPMethod string
	// HTTPPath là đường dẫn request, chỉ có ở tầng 1.
	HTTPPath string
	// HTTPStatus là mã trạng thái HTTP. 0 nghĩa là không phải lỗi.
	HTTPStatus int
	// IPAddress là địa chỉ IP của người gọi, chỉ có ở tầng 1.
	IPAddress string
	// UserAgent là chuỗi user agent, chỉ có ở tầng 1.
	UserAgent string
	// DeviceID là mã thiết bị do client gửi, chỉ có ở tầng 1.
	DeviceID string
	// BeforeState là trạng thái trước khi thay đổi. Nil nghĩa là không có.
	BeforeState map[string]any
	// AfterState là trạng thái sau khi thay đổi. Nil nghĩa là không có.
	AfterState map[string]any
	// ChangedFields là danh sách tên trường bị thay đổi.
	ChangedFields []string
	// RiskFlag là bitmask các cờ rủi ro.
	RiskFlag uint8
	// LatencyMS là thời gian xử lý request tính bằng mili giây.
	LatencyMS int
	// OccurredAt là thời điểm hành động xảy ra.
	OccurredAt time.Time
}

// AuditPayload là phong bì JSON của một sự kiện kiểm toán.
//
// Định dạng này là hợp đồng giữa Go (producer) và Rust (`apex-audit-rs`).
// Hai bên cùng đọc một định dạng, nên thay đổi ở đây phải sửa cả hai cùng lúc.
//
// Trường rỗng được bỏ khỏi JSON để bản ghi ClickHouse nhỏ gọn hơn.
type AuditPayload struct {
	EventID       string            `json:"event_id"`
	EventType     string            `json:"event_type"`
	OccurredAt    time.Time         `json:"occurred_at"`
	TreeID        int64             `json:"tree_id"`
	ActorType     string            `json:"actor_type"`
	ActorID       string            `json:"actor_id,omitempty"`
	ActorEmail    string            `json:"actor_email,omitempty"`
	ActorOrgPath  string            `json:"actor_org_path,omitempty"`
	Action        string            `json:"action"`
	ResourceType  string            `json:"resource_type"`
	ResourceID    string            `json:"resource_id,omitempty"`
	HTTPMethod    string            `json:"http_method,omitempty"`
	HTTPPath      string            `json:"http_path,omitempty"`
	HTTPStatus    int               `json:"http_status,omitempty"`
	IPAddress     string            `json:"ip_address,omitempty"`
	UserAgent     string            `json:"user_agent,omitempty"`
	DeviceID      string            `json:"device_id,omitempty"`
	BeforeState   map[string]any    `json:"before_state,omitempty"`
	AfterState    map[string]any    `json:"after_state,omitempty"`
	ChangedFields []string          `json:"changed_fields,omitempty"`
	RiskFlag      uint8             `json:"risk_flag"`
	LatencyMS     int               `json:"latency_ms,omitempty"`
	Extra         map[string]string `json:"extra,omitempty"`
}

// Payload chuyển sự kiện thành phong bì JSON.
//
// Phong bì này dùng cho việc trích xuất nhật ký ra ngoài (tra cứu, trích xuất
// báo cáo), không phải để truyền qua broker.
func (e AuditEvent) Payload() ([]byte, error) {
	body, err := json.Marshal(AuditPayload{
		EventID:       e.EventID,
		EventType:     e.EventType,
		OccurredAt:    e.OccurredAt.UTC(),
		TreeID:        e.TreeID,
		ActorType:     e.ActorType,
		ActorID:       e.ActorID,
		ActorEmail:    e.ActorEmail,
		ActorOrgPath:  e.ActorOrgPath,
		Action:        e.Action,
		ResourceType:  e.ResourceType,
		ResourceID:    e.ResourceID,
		HTTPMethod:    e.HTTPMethod,
		HTTPPath:      e.HTTPPath,
		HTTPStatus:    e.HTTPStatus,
		IPAddress:     e.IPAddress,
		UserAgent:     e.UserAgent,
		DeviceID:      e.DeviceID,
		BeforeState:   e.BeforeState,
		AfterState:    e.AfterState,
		ChangedFields: e.ChangedFields,
		RiskFlag:      e.RiskFlag,
		LatencyMS:     e.LatencyMS,
	})
	if err != nil {
		return nil, fmt.Errorf("mã hóa sự kiện nhật ký: %w", err)
	}
	return body, nil
}

// ActorTypeFor xác định loại người thực hiện từ cấp bậc và phòng ban.
//
// Cấp 1 là CEO, cấp 2-5 là quản lý, cấp 6 là nhân viên nghiệp vụ. Hệ thống không
// có cổng Admin riêng trong service Lead nên loại người thực hiện ở đây dựa trên
// cấp bậc trong claim của access token.
func ActorTypeFor(level int) string {
	if level >= 1 && level <= LevelStaff {
		return ActorTypeBusinessUser
	}
	return ActorTypeSystem
}

// RiskFlagForStatus quy đổi mã trạng thái HTTP thành cờ rủi ro.
//
// `yeucau.md` §4 yêu cầu đặc biệt theo dõi lỗi 401, 403 và 429 vì đây là dấu
// hiệu kẻ dò ID hoặc spam kho số.
func RiskFlagForStatus(status int) uint8 {
	switch status {
	case 401:
		return RiskUnauthorized
	case 403:
		return RiskForbidden
	case 429:
		return RiskRateLimited
	default:
		return RiskNone
	}
}
