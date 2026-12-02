package httpapi

import (
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
)

// notificationDTO là dạng trả về của một thông báo cá nhân.
type notificationDTO struct {
	ID        string         `json:"id"`
	Category  string         `json:"category"`
	EventCode string         `json:"event_code"`
	Priority  string         `json:"priority"`
	Title     string         `json:"title"`
	Summary   string         `json:"summary"`
	Payload   map[string]any `json:"payload"`
	IsRead    bool           `json:"is_read"`
	ReadAt    *time.Time     `json:"read_at,omitempty"`
	IsPinned  bool           `json:"is_pinned"`
	CreatedAt time.Time      `json:"created_at"`
}

// toNotificationDTO chuyển kiểu domain sang dạng trả về cho client.
func toNotificationDTO(n domain.Notification) notificationDTO {
	payload := n.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	return notificationDTO{
		ID:        n.ID,
		Category:  n.Category,
		EventCode: n.EventCode,
		Priority:  n.Priority,
		Title:     n.Title,
		Summary:   n.Summary,
		Payload:   payload,
		IsRead:    n.IsRead,
		ReadAt:    n.ReadAt,
		IsPinned:  n.IsPinned,
		CreatedAt: n.CreatedAt,
	}
}

// notificationPageDTO là một trang danh sách thông báo.
type notificationPageDTO struct {
	Items      []notificationDTO `json:"items"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

// broadcastDTO là dạng trả về của một thông báo broadcast.
type broadcastDTO struct {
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
	IsRead       bool           `json:"is_read"`
}

// toBroadcastDTO chuyển kiểu domain sang dạng trả về cho client.
func toBroadcastDTO(b domain.Broadcast) broadcastDTO {
	attachments := b.Attachments
	if attachments == nil {
		attachments = map[string]any{}
	}
	return broadcastDTO{
		ID:           b.ID,
		Category:     b.Category,
		TargetScope:  b.TargetScope,
		TargetPath:   b.TargetPath,
		TargetDept:   b.TargetDept,
		Title:        b.Title,
		BodyMarkdown: b.BodyMarkdown,
		Attachments:  attachments,
		Priority:     b.Priority,
		StartsAt:     b.StartsAt,
		ExpiresAt:    b.ExpiresAt,
		CreatedBy:    b.CreatedBy,
		CreatedAt:    b.CreatedAt,
		IsRead:       b.IsRead,
	}
}

// broadcastListDTO là danh sách thông báo broadcast.
type broadcastListDTO struct {
	Items []broadcastDTO `json:"items"`
}

// unreadCountsDTO là bộ đếm thông báo chưa đọc theo danh mục.
type unreadCountsDTO struct {
	Total   int `json:"total"`
	Data    int `json:"data"`
	Payroll int `json:"payroll"`
	System  int `json:"system"`
	Company int `json:"company"`
	HRSLA   int `json:"hr_sla"`
	// Groups mô tả các nhóm danh mục và mã danh mục chuẩn thuộc mỗi nhóm.
	//
	// Bộ đếm gom theo 5 nhóm, còn danh mục chuẩn có 7 mã. Giao diện cần biết
	// nhóm nào gồm những mã nào để lọc chính xác — nếu chỉ gửi khoá nhóm thì
	// giao diện phải tự đoán, và mỗi bên một cách thì lệch nhau.
	//
	// Trường này là nguồn sự thật duy nhất: frontend đọc để lọc, không hard-code.
	Groups []notificationGroupDTO `json:"groups"`
}

// notificationGroupDTO mô tả một nhóm danh mục thông báo.
type notificationGroupDTO struct {
	// Key là khoá nhóm, trùng với khoá trong bộ đếm (ví dụ `data`).
	Key string `json:"key"`
	// Label là tên hiển thị tiếng Việt có dấu.
	Label string `json:"label"`
	// Count là số thông báo chưa đọc trong nhóm.
	Count int `json:"count"`
	// Categories là các mã danh mục chuẩn thuộc nhóm.
	Categories []string `json:"categories"`
}

// channelDTO là dạng trả về của bộ kênh giao.
type channelDTO struct {
	InApp      bool `json:"in_app"`
	Sound      bool `json:"sound"`
	Vibration  bool `json:"vibration"`
	WebPush    bool `json:"web_push"`
	MobilePush bool `json:"mobile_push"`
}

// toDomain chuyển DTO kênh giao sang kiểu domain.
func (c channelDTO) toDomain() domain.Channels {
	return domain.Channels{
		InApp:      c.InApp,
		Sound:      c.Sound,
		Vibration:  c.Vibration,
		WebPush:    c.WebPush,
		MobilePush: c.MobilePush,
	}
}

// policyDTO là dạng trả về của một dòng chính sách.
type policyDTO struct {
	ID         int64      `json:"id"`
	ScopeType  string     `json:"scope_type"`
	EventCode  string     `json:"event_code"`
	DefinedBy  string     `json:"defined_by_actor_id"`
	DefinedLv  int        `json:"defined_by_level"`
	TargetPath string     `json:"target_org_path,omitempty"`
	TargetUser string     `json:"target_user_id,omitempty"`
	IsEnabled  bool       `json:"is_enabled"`
	Delivery   string     `json:"delivery_mode"`
	Channels   channelDTO `json:"channels"`
	LockSub    bool       `json:"lock_subordinate_override"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// toPolicyDTO chuyển kiểu domain sang dạng trả về cho client.
func toPolicyDTO(p domain.Policy) policyDTO {
	return policyDTO{
		ID:         p.ID,
		ScopeType:  string(p.ScopeType),
		EventCode:  p.EventCode,
		DefinedBy:  p.DefinedByID,
		DefinedLv:  p.DefinedBy,
		TargetPath: p.TargetPath,
		TargetUser: p.TargetUser,
		IsEnabled:  p.IsEnabled,
		Delivery:   string(p.Delivery),
		Channels: channelDTO{
			InApp:      p.Channels.InApp,
			Sound:      p.Channels.Sound,
			Vibration:  p.Channels.Vibration,
			WebPush:    p.Channels.WebPush,
			MobilePush: p.Channels.MobilePush,
		},
		LockSub:   p.LockSubordinate,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

// policyListDTO là danh sách chính sách.
type policyListDTO struct {
	Items []policyDTO `json:"items"`
}

// effectivePolicyDTO là dạng trả về của chính sách hiệu lực.
type effectivePolicyDTO struct {
	EventCode string     `json:"event_code"`
	Delivery  string     `json:"delivery_mode"`
	Channels  channelDTO `json:"channels"`
	DecidedBy string     `json:"decided_by"`
	Enabled   bool       `json:"enabled"`
	LockedBy  string     `json:"locked_by,omitempty"`
}

// policyOverviewDTO là bản tổng hợp chính sách cho tab cài đặt.
type policyOverviewDTO struct {
	EventCode  string             `json:"event_code"`
	Category   string             `json:"category"`
	Mandatory  bool               `json:"mandatory"`
	Effective  effectivePolicyDTO `json:"effective"`
	Candidates []policyDTO        `json:"candidates"`
}
