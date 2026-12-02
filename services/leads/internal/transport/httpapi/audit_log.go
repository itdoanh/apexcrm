package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/service"
)

// auditQueryParams là tham số tra cứu nhật ký.
//
// Mọi tham số đều tuỳ chọn. Giá trị rỗng nghĩa là không lọc theo chiều đó.
type auditQueryParams struct {
	From         time.Time
	To           time.Time
	ActorEmail   string
	EmployeeCode string
	TreeID       int64
	Action       string
	ResourceID   string
	IPAddress    string
	OnlySecurity bool
	Limit        int
}

// parseAuditParams đọc tham số tra cứu từ query string.
//
// Sai định dạng thì trả lỗi đầu vào, không âm thầm bỏ qua: một bộ lọc bị
// hiểu sai sẽ cho Admin kết luận sai về nhật ký hệ thống.
func parseAuditParams(r *http.Request) (auditQueryParams, error) {
	q := r.URL.Query()
	p := auditQueryParams{
		ActorEmail:   strings.TrimSpace(q.Get("actor_email")),
		EmployeeCode: strings.TrimSpace(q.Get("employee_code")),
		Action:       strings.TrimSpace(q.Get("action")),
		ResourceID:   strings.TrimSpace(q.Get("resource_id")),
		IPAddress:    strings.TrimSpace(q.Get("ip_address")),
		OnlySecurity: q.Get("only_security") == "true",
	}
	if raw := strings.TrimSpace(q.Get("tree_id")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return p, invalidInput("tree_id phải là số nguyên dương")
		}
		p.TreeID = n
	}
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return p, invalidInput("limit phải là số nguyên dương")
		}
		p.Limit = n
	}
	if p.Limit > maxAuditPageSize {
		p.Limit = maxAuditPageSize
	}
	var err error
	if p.From, err = parseAuditTime(q.Get("from")); err != nil {
		return p, err
	}
	if p.To, err = parseAuditTime(q.Get("to")); err != nil {
		return p, err
	}
	if !p.From.IsZero() && !p.To.IsZero() && p.To.Before(p.From) {
		return p, invalidInput("khoảng thời gian `to` phải sau `from`")
	}
	return p, nil
}

// maxAuditPageSize là số dòng tối đa mỗi trang nhật ký.
const maxAuditPageSize = 500

// parseAuditTime đọc mốc thời gian tra cứu.
//
// Chấp nhận RFC3339 (có múi giờ) và dạng ngày giờ không múi giờ, hiểu là giờ
// Việt Nam. Rỗng nghĩa là không lọc theo mốc thời gian đó.
func parseAuditTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04:05", raw, time.FixedZone("ICT", 7*3600)); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", raw, time.FixedZone("ICT", 7*3600)); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.ParseInLocation("2006-01-02", raw, time.FixedZone("ICT", 7*3600)); err == nil {
		return t.UTC(), nil
	}
	return time.Time{}, invalidInput("mốc thời gian không hợp lệ, cần định dạng RFC3339")
}

// ListAuditLogs xử lý GET /api/v1/audit-logs.
//
// Trình khám phá Nhật ký kiểm toán (`docs/07` §7.7 mục 2). Chỉ người có quyền
// `audit.inspect` mới đọc được: quyền này thuộc CEO, HR và bộ phận Vận hành.
func (h *Handler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if !actor.CanInspectAudit() {
		writeError(w, h.logger, r, errForbidden("bạn không có quyền tra cứu nhật ký kiểm toán"))
		return
	}
	params, err := parseAuditParams(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	query := service.AuditQuery{
		From:         params.From,
		To:           params.To,
		ActorEmail:   params.ActorEmail,
		EmployeeCode: params.EmployeeCode,
		TreeID:       params.TreeID,
		Action:       params.Action,
		ResourceID:   params.ResourceID,
		IPAddress:    params.IPAddress,
		OnlySecurity: params.OnlySecurity,
		Limit:        params.Limit,
	}
	page, err := h.svc.QueryAuditLogs(r.Context(), actor, query)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}
