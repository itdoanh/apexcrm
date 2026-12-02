package service

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// AuditQuery là bộ lọc tra cứu nhật ký kiểm toán.
//
// Mọi trường đều tuỳ chọn. Trường rỗng nghĩa là không lọc theo chiều đó.
type AuditQuery struct {
	// From là mốc thời gian bắt đầu (bao gồm).
	From time.Time
	// To là mốc thời gian kết thúc (bao gồm).
	To time.Time
	// ActorEmail lọc theo email người thực hiện.
	ActorEmail string
	// EmployeeCode lọc theo mã nhân viên.
	EmployeeCode string
	// TreeID lọc theo cây tổ chức.
	TreeID int64
	// Action lọc theo hành động.
	Action string
	// ResourceID lọc theo mã bản ghi bị tác động.
	ResourceID string
	// IPAddress lọc theo địa chỉ IP.
	IPAddress string
	// OnlySecurity chỉ trả các dòng có mã trạng thái 403/429 hoặc tài nguyên ngoài
	// phạm vi. Đây là bộ lọc nhanh "Cảnh báo Bảo mật" của Trình khám phá.
	OnlySecurity bool
	// Limit là số dòng tối đa.
	Limit int
}

// AuditEntry là một dòng nhật ký trả về cho Admin.
type AuditEntry struct {
	OccurredAt    string   `json:"occurred_at"`
	EventID       string   `json:"event_id"`
	EventType     string   `json:"event_type"`
	TreeID        int64    `json:"tree_id"`
	ActorType     string   `json:"actor_type"`
	ActorID       string   `json:"actor_id"`
	ActorEmail    string   `json:"actor_email"`
	ActorOrgPath  string   `json:"actor_org_path"`
	Action        string   `json:"action"`
	ResourceType  string   `json:"resource_type"`
	ResourceID    string   `json:"resource_id"`
	HTTPMethod    string   `json:"http_method"`
	HTTPPath      string   `json:"http_path"`
	HTTPStatus    int      `json:"http_status"`
	IPAddress     string   `json:"ip_address"`
	UserAgent     string   `json:"user_agent"`
	DeviceID      string   `json:"device_id"`
	BeforeJSON    string   `json:"before_json"`
	AfterJSON     string   `json:"after_json"`
	ChangedFields []string `json:"changed_fields"`
	RiskFlag      int      `json:"risk_flag"`
	LatencyMS     int      `json:"latency_ms"`
}

// AuditPage là một trang kết quả tra cứu.
type AuditPage struct {
	Items []AuditEntry `json:"items"`
	Total int          `json:"total"`
}

// AuditReader đọc nhật ký đã ghi trong ClickHouse.
//
// Cổng này chỉ đọc. Tài khoản ClickHouse dùng cho nó không có quyền
// INSERT/UPDATE/DELETE, nên nhật ký là bất biến (`yeucau.md` §4).
type AuditReader interface {
	// QueryAudit chạy truy vấn nhật ký với bộ lọc cho trước.
	QueryAudit(ctx context.Context, q AuditQuery) ([]AuditEntry, error)
	// CountAudit đếm tổng số dòng khớp bộ lọc, không giới hạn theo Limit.
	CountAudit(ctx context.Context, q AuditQuery) (int, error)
}

// BuildAuditFilter dựng mệnh đề WHERE và danh sách tham số cho truy vấn nhật ký.
// Mọi giá trị lọc đều đi qua tham số `{ten:Type}` của ClickHouse, không nội
// suy trực tiếp vào SQL. Đây là điều kiện bắt buộc: bộ lọc do người dùng
// cung cấp, nội suy trực tiếp sẽ mở đường cho SQL injection.
func BuildAuditFilter(q AuditQuery) (string, map[string]string) {
	clauses := []string{}
	params := map[string]string{}

	if !q.From.IsZero() {
		clauses = append(clauses, "occurred_at >= {from:DateTime64(3)}")
		params["from"] = q.From.UTC().Format("2006-01-02 15:04:05.000")
	}
	if !q.To.IsZero() {
		clauses = append(clauses, "occurred_at <= {to:DateTime64(3)}")
		params["to"] = q.To.UTC().Format("2006-01-02 15:04:05.000")
	}
	if q.ActorEmail != "" {
		clauses = append(clauses, "actor_email = {actor_email:String}")
		params["actor_email"] = q.ActorEmail
	}
	if q.EmployeeCode != "" {
		clauses = append(clauses, "actor_email IN (SELECT email FROM users WHERE employee_code = {employee_code:String})")
		params["employee_code"] = q.EmployeeCode
	}
	if q.TreeID > 0 {
		clauses = append(clauses, "tree_id = {tree_id:Int64}")
		params["tree_id"] = fmt.Sprintf("%d", q.TreeID)
	}
	if q.Action != "" {
		clauses = append(clauses, "action = {action:String}")
		params["action"] = q.Action
	}
	if q.ResourceID != "" {
		clauses = append(clauses, "resource_id = {resource_id:String}")
		params["resource_id"] = q.ResourceID
	}
	if q.IPAddress != "" {
		clauses = append(clauses, "ip_address = {ip_address:String}")
		params["ip_address"] = q.IPAddress
	}
	if q.OnlySecurity {
		// Dòng có mã trạng thái 403 (không đủ quyền / ngoài phạm vi) hoặc 429
		// (vượt hạn mức) là nhóm cảnh báo bảo mật của Trình khám phá.
		clauses = append(clauses, "(http_status IN (403, 429) OR risk_flag > 0)")
	}
	if len(clauses) == 0 {
		return "", params
	}
	return " WHERE " + strings.Join(clauses, " AND "), params
}
