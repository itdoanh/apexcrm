// Package domain chứa các kiểu dữ liệu nghiệp vụ của Trung tâm Thông báo.
//
// Mã định danh trong code dùng tiếng Anh ASCII; chú thích tiếng Việt có dấu.
package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	uuidPattern      = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	ltreePathPattern = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)
)

// Lỗi nghiệp vụ của Trung tâm Thông báo.
var (
	// ErrNotFound là lỗi khi không tìm thấy bản ghi.
	ErrNotFound = errors.New("không tìm thấy")
	// ErrForbidden là lỗi khi người gọi không đủ quyền.
	ErrForbidden = errors.New("không đủ quyền")
	// ErrInvalidInput là lỗi khi dữ liệu đầu vào không hợp lệ.
	ErrInvalidInput = errors.New("dữ liệu không hợp lệ")
	// ErrConflict là lỗi khi dữ liệu xung đột với trạng thái hiện tại.
	ErrConflict = errors.New("dữ liệu xung đột")
)

// IsUUID cho biết chuỗi có đúng định dạng UUID 8-4-4-4-12 hay không.
func IsUUID(s string) bool {
	return uuidPattern.MatchString(s)
}

// IsOrgPath cho biết chuỗi có đúng định dạng đường dẫn ltree hay không.
func IsOrgPath(s string) bool {
	return ltreePathPattern.MatchString(s)
}

// ScopeType là phạm vi của một chính sách thông báo.
type ScopeType string

// Ba phạm vi của chính sách thông báo, theo `yeucau.md` §8.2.
const (
	// ScopeGlobalAdmin là chính sách gốc của System Admin.
	ScopeGlobalAdmin ScopeType = "GLOBAL_ADMIN"
	// ScopeOrgNodeAncestor là chính sách của cấp trên cho nhánh dưới.
	ScopeOrgNodeAncestor ScopeType = "ORG_NODE_ANCESTOR"
	// ScopeUserPersonal là lựa chọn cá nhân của người dùng.
	ScopeUserPersonal ScopeType = "USER_PERSONAL"
)

// DeliveryMode là chế độ giao thông báo.
type DeliveryMode string

// Năm chế độ giao thông báo.
const (
	// DeliveryRealtime giao ngay, không gom.
	DeliveryRealtime DeliveryMode = "REALTIME"
	// DeliveryDigest5M gom trong 5 phút.
	DeliveryDigest5M DeliveryMode = "DIGEST_5M"
	// DeliveryDigest15M gom trong 15 phút.
	DeliveryDigest15M DeliveryMode = "DIGEST_15M"
	// DeliveryDigestHourly gom trong 1 giờ.
	DeliveryDigestHourly DeliveryMode = "DIGEST_HOURLY"
	// DeliveryOff tắt, không tạo thông báo.
	DeliveryOff DeliveryMode = "OFF"
)

// ParseDeliveryMode đổi chuỗi sang chế độ giao hợp lệ.
func ParseDeliveryMode(s string) (DeliveryMode, error) {
	switch DeliveryMode(s) {
	case DeliveryRealtime, DeliveryDigest5M, DeliveryDigest15M, DeliveryDigestHourly, DeliveryOff:
		return DeliveryMode(s), nil
	}
	return "", fmt.Errorf("chế độ giao không hợp lệ: %s: %w", s, ErrInvalidInput)
}

// ParseScopeType đổi chuỗi sang phạm vi hợp lệ.
func ParseScopeType(s string) (ScopeType, error) {
	switch ScopeType(s) {
	case ScopeGlobalAdmin, ScopeOrgNodeAncestor, ScopeUserPersonal:
		return ScopeType(s), nil
	}
	return "", fmt.Errorf("phạm vi chính sách không hợp lệ: %s: %w", s, ErrInvalidInput)
}

// Channels là các kênh giao thông báo của một chính sách.
type Channels struct {
	InApp      bool `json:"in_app"`
	Sound      bool `json:"sound"`
	Vibration  bool `json:"vibration"`
	WebPush    bool `json:"web_push"`
	MobilePush bool `json:"mobile_push"`
}

// DefaultChannels là bộ kênh mặc định khi chưa có cấu hình.
//
// Âm thanh và rung bật mặc định vì `yeucau.md` §8.2 yêu cầu sale nghe được
// chuông khi vừa nhận data. Web push và mobile push tắt vì mobile push thuộc
// giai đoạn 3 (quyết định Q5.2).
func DefaultChannels() Channels {
	return Channels{InApp: true, Sound: true, Vibration: true}
}

// Policy là một dòng chính sách thông báo.
type Policy struct {
	ID          int64        `json:"id"`
	ScopeType   ScopeType    `json:"scope_type"`
	EventCode   string       `json:"event_code"`
	DefinedByID string       `json:"defined_by_actor_id"`
	DefinedBy   int          `json:"defined_by_level"`
	TargetPath  string       `json:"target_org_path,omitempty"`
	TargetUser  string       `json:"target_user_id,omitempty"`
	IsEnabled   bool         `json:"is_enabled"`
	Delivery    DeliveryMode `json:"delivery_mode"`
	Channels    Channels     `json:"channels"`
	// LockSubordinate có đúng là chính sách khóa cấp dưới không.
	LockSubordinate bool      `json:"lock_subordinate_override"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// EffectivePolicy là chính sách hiệu lực sau khi phân giải 3 tầng.
type EffectivePolicy struct {
	EventCode string       `json:"event_code"`
	Delivery  DeliveryMode `json:"delivery_mode"`
	Channels  Channels     `json:"channels"`
	// DecidedBy là tầng đã quyết định: GLOBAL_ADMIN, ORG_NODE_ANCESTOR hoặc USER_PERSONAL.
	DecidedBy ScopeType `json:"decided_by"`
	// Enabled là false khi chính sách tắt thông báo hoặc chế độ giao là OFF.
	Enabled bool `json:"enabled"`
	// LockedBy là tầng đã khóa, rỗng khi không có tầng nào khóa.
	LockedBy ScopeType `json:"locked_by,omitempty"`
}

// Notification là một thông báo cá nhân trong hộp thư.
type Notification struct {
	ID string `json:"id"`
	// RecipientUserID là người nhận. Trường này phục vụ kiểm tra quyền ở tầng
	// service, client không cần dùng.
	RecipientUserID string         `json:"recipient_user_id"`
	Category        string         `json:"category"`
	EventCode       string         `json:"event_code"`
	Priority        string         `json:"priority"`
	Title           string         `json:"title"`
	Summary         string         `json:"summary"`
	Payload         map[string]any `json:"payload"`
	IsRead          bool           `json:"is_read"`
	ReadAt          *time.Time     `json:"read_at,omitempty"`
	IsPinned        bool           `json:"is_pinned"`
	CreatedAt       time.Time      `json:"created_at"`
}

// Broadcast là một thông báo toàn hệ thống hoặc nội bộ công ty.
type Broadcast struct {
	ID           string         `json:"id"`
	Category     string         `json:"category"`
	TargetScope  string         `json:"target_scope"`
	TargetPath   string         `json:"target_org_path,omitempty"`
	TargetDept   string         `json:"target_department_function,omitempty"`
	Title        string         `json:"title"`
	BodyMarkdown string         `json:"body_markdown"`
	Attachments  map[string]any `json:"attachments"`
	Priority     string         `json:"priority"`
	StartsAt     time.Time      `json:"starts_at"`
	ExpiresAt    *time.Time     `json:"expires_at,omitempty"`
	CreatedBy    string         `json:"created_by_admin_id"`
	CreatedAt    time.Time      `json:"created_at"`
	// IsRead cho biết người gọi đã đọc thông báo broadcast này hay chưa.
	IsRead bool `json:"is_read"`
}

// UnreadCounts là số thông báo chưa đọc theo từng danh mục.
type UnreadCounts struct {
	Total   int `json:"total"`
	Data    int `json:"data"`
	Payroll int `json:"payroll"`
	System  int `json:"system"`
	Company int `json:"company"`
	HRSLA   int `json:"hr_sla"`
}

// CountForGroup trả về số thông báo chưa đọc của một nhóm danh mục.
func (c UnreadCounts) CountForGroup(group string) int {
	switch group {
	case CategoryGroupData:
		return c.Data
	case CategoryGroupPayroll:
		return c.Payroll
	case CategoryGroupSystem:
		return c.System
	case CategoryGroupCompany:
		return c.Company
	case CategoryGroupHRSLA:
		return c.HRSLA
	default:
		return 0
	}
}

// NormalizeEventCode chuẩn hóa mã sự kiện: viết hoa và bỏ khoảng trắng thừa.
func NormalizeEventCode(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

// ValidateEventCode kiểm tra mã sự kiện có dùng được hay không.
//
// Mã sự kiện là chuỗi chữ in hoa, số và gạch dưới, tối đa 100 ký tự.
func ValidateEventCode(s string) error {
	code := NormalizeEventCode(s)
	if code == "" {
		return fmt.Errorf("mã sự kiện không được rỗng: %w", ErrInvalidInput)
	}
	if len(code) > 100 {
		return fmt.Errorf("mã sự kiện tối đa 100 ký tự: %w", ErrInvalidInput)
	}
	for _, r := range code {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' {
			return fmt.Errorf("mã sự kiện chỉ chứa chữ in hoa, số và gạch dưới: %w", ErrInvalidInput)
		}
	}
	return nil
}
