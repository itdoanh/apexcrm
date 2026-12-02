package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/apexfintech/crm/services/notify/internal/service"
)

// maxBodyBytes giới hạn body của mỗi request.
const maxBodyBytes = 1 << 20

// Handler gom các endpoint HTTP của Trung tâm Thông báo.
// Mọi quyết định quyền nằm trong service.
type Handler struct {
	svc    *service.Service
	tokens *TokenVerifier
	logger *slog.Logger
	// internalToken là credential dùng chung giữa IAM và service Thông báo, dùng
	// để xác thực các endpoint quản trị nội bộ (cấu hình thông báo theo cây cho
	// System Admin).
	//
	// Rỗng nghĩa là các endpoint nội bộ trả 401 cho mọi request: không cấu hình
	// credential thì không có đường nào vào được tầng quản trị.
	internalToken string
}

// NewHandler tạo Handler. Trả lỗi nếu thiếu phụ thuộc.
func NewHandler(svc *service.Service, tokens *TokenVerifier, logger *slog.Logger) (*Handler, error) {
	if svc == nil || tokens == nil || logger == nil {
		return nil, errors.New("thiếu phụ thuộc cho lớp HTTP thông báo")
	}
	return &Handler{svc: svc, tokens: tokens, logger: logger}, nil
}

// WithInternalToken gắn credential nội bộ dùng để xác thực endpoint quản trị.
//
// Hàm này tách riêng khỏi `NewHandler` vì credential là phụ thuộc tuỳ chọn:
// service Thông báo vẫn phục vụ đầy đủ nghiệp vụ thông báo khi chưa cấu hình,
// còn các endpoint quản trị nội bộ trả 401.
func (h *Handler) WithInternalToken(token string) *Handler {
	h.internalToken = strings.TrimSpace(token)
	return h
}

// decodeJSON đọc đúng một đối tượng JSON, từ chối trường lạ và body quá lớn.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return invalidInput("nội dung JSON không hợp lệ")
	}
	if dec.More() {
		return invalidInput("nội dung JSON có dữ liệu thừa")
	}
	return nil
}

// pathID đọc tham số {id} và kiểm tra định dạng UUID trước khi xuống tầng dữ liệu.
func pathID(r *http.Request) (string, error) {
	id := r.PathValue("id")
	if !domain.IsUUID(id) {
		return "", invalidInput("mã định danh không hợp lệ")
	}
	return id, nil
}

// actorOrFail lấy người gọi từ context. Thiếu thì coi là phiên không hợp lệ.
func actorOrFail(r *http.Request) (domain.Actor, error) {
	a, ok := actorFrom(r.Context())
	if !ok {
		return domain.Actor{}, ErrSessionInvalid
	}
	return a, nil
}

// ListNotifications xử lý GET /api/v1/notifications.
func (h *Handler) ListNotifications(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	q := r.URL.Query()
	limit := 0
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, h.logger, r, invalidInput("limit phải là số nguyên dương"))
			return
		}
		limit = n
	}
	onlyUnread := false
	if raw := q.Get("unread"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, h.logger, r, invalidInput("unread phải là true hoặc false"))
			return
		}
		onlyUnread = v
	}
	page, err := h.svc.ListNotifications(r.Context(), actor, limit,
		q.Get("cursor"), strings.TrimSpace(q.Get("category")), onlyUnread, q.Get("search"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items := make([]notificationDTO, 0, len(page.Items))
	for _, n := range page.Items {
		items = append(items, toNotificationDTO(n))
	}
	writeJSON(w, http.StatusOK, notificationPageDTO{Items: items, NextCursor: page.NextCursor})
}

// GetNotification xử lý GET /api/v1/notifications/{id}.
func (h *Handler) GetNotification(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	n, err := h.svc.GetNotification(r.Context(), actor, id)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toNotificationDTO(n))
}

// markReadRequest là nội dung yêu cầu đánh dấu đã đọc.
type markReadRequest struct {
	// IsRead là trạng thái muốn đặt. Mặc định true khi trường bị bỏ trống.
	IsRead *bool `json:"is_read"`
}

// MarkNotificationRead xử lý POST /api/v1/notifications/{id}/read.
func (h *Handler) MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req markReadRequest
	if r.ContentLength > 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeError(w, h.logger, r, err)
			return
		}
	}
	read := true
	if req.IsRead != nil {
		read = *req.IsRead
	}
	n, err := h.svc.MarkNotificationRead(r.Context(), actor, id, read)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toNotificationDTO(n))
}

// pinRequest là nội dung yêu cầu ghim thông báo.
type pinRequest struct {
	// IsPinned là trạng thái muốn đặt. Mặc định true khi trường bị bỏ trống.
	IsPinned *bool `json:"is_pinned"`
}

// PinNotification xử lý POST /api/v1/notifications/{id}/pin.
func (h *Handler) PinNotification(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req pinRequest
	if r.ContentLength > 0 {
		if err := decodeJSON(w, r, &req); err != nil {
			writeError(w, h.logger, r, err)
			return
		}
	}
	pinned := true
	if req.IsPinned != nil {
		pinned = *req.IsPinned
	}
	n, err := h.svc.SetNotificationPinned(r.Context(), actor, id, pinned)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toNotificationDTO(n))
}

// DeleteNotification xử lý DELETE /api/v1/notifications/{id}.
func (h *Handler) DeleteNotification(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := h.svc.DeleteNotification(r.Context(), actor, id); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// UnreadCount xử lý GET /api/v1/notifications/unread-count.
func (h *Handler) UnreadCount(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	counts, err := h.svc.UnreadCount(r.Context(), actor)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, unreadCountsDTO{
		Total:   counts.Total,
		Data:    counts.Data,
		Payroll: counts.Payroll,
		System:  counts.System,
		Company: counts.Company,
		HRSLA:   counts.HRSLA,
		Groups:  notificationGroupsDTO(counts),
	})
}

// notificationGroupsDTO dựng danh sách nhóm danh mục kèm số đếm và mã danh
// mục chuẩn thuộc mỗi nhóm.
//
// Nhóm không có thông báo chưa đọc vẫn được giữ lại (count = 0) để giao diện
// hiển thị đủ danh mục, không phải chờ có dữ liệu mới mới thấy.
func notificationGroupsDTO(counts domain.UnreadCounts) []notificationGroupDTO {
	groups := make([]notificationGroupDTO, 0, len(domain.CategoryGroups))
	for _, key := range domain.CategoryGroups {
		groups = append(groups, notificationGroupDTO{
			Key:        key,
			Label:      domain.CategoryGroupLabel(key),
			Count:      counts.CountForGroup(key),
			Categories: domain.CategoriesForGroup(key),
		})
	}
	return groups
}

// ListBroadcasts xử lý GET /api/v1/notifications/broadcasts.
func (h *Handler) ListBroadcasts(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items, err := h.svc.ListBroadcasts(r.Context(), actor)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]broadcastDTO, 0, len(items))
	for _, b := range items {
		out = append(out, toBroadcastDTO(b))
	}
	writeJSON(w, http.StatusOK, broadcastListDTO{Items: out})
}

// GetBroadcast xử lý GET /api/v1/notifications/broadcasts/{id}.
// Mở thông báo đánh dấu đã đọc.
func (h *Handler) GetBroadcast(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	b, err := h.svc.GetBroadcast(r.Context(), actor, id)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toBroadcastDTO(b))
}

// createBroadcastRequest là nội dung yêu cầu tạo thông báo broadcast.
type createBroadcastRequest struct {
	Category     string         `json:"category"`
	TargetScope  string         `json:"target_scope"`
	TargetPath   string         `json:"target_org_path"`
	TargetDept   string         `json:"target_department_function"`
	Title        string         `json:"title"`
	BodyMarkdown string         `json:"body_markdown"`
	Attachments  map[string]any `json:"attachments"`
	Priority     string         `json:"priority"`
	ExpiresAt    string         `json:"expires_at"`
}

// CreateBroadcast xử lý POST /api/v1/notifications/broadcasts.
func (h *Handler) CreateBroadcast(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req createBroadcastRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	in := service.CreateBroadcastInput{
		Category:     req.Category,
		TargetScope:  req.TargetScope,
		TargetPath:   req.TargetPath,
		TargetDept:   req.TargetDept,
		Title:        req.Title,
		BodyMarkdown: req.BodyMarkdown,
		Attachments:  req.Attachments,
		Priority:     req.Priority,
	}
	if raw := strings.TrimSpace(req.ExpiresAt); raw != "" {
		t, err := parseTimestamp(raw)
		if err != nil {
			writeError(w, h.logger, r, invalidInput("expires_at không đúng định dạng thời gian"))
			return
		}
		in.ExpiresAt = &t
	}
	b, err := h.svc.CreateBroadcast(r.Context(), actor, in)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toBroadcastDTO(b))
}

// DeleteBroadcast xử lý DELETE /api/v1/notifications/broadcasts/{id}.
func (h *Handler) DeleteBroadcast(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := h.svc.DeleteBroadcast(r.Context(), actor, id); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListPolicies xử lý GET /api/v1/notifications/policies.
func (h *Handler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	scope := domain.ScopeType(strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("scope"))))
	items, err := h.svc.ListPolicies(r.Context(), actor, scope, r.URL.Query().Get("event_code"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]policyDTO, 0, len(items))
	for _, p := range items {
		out = append(out, toPolicyDTO(p))
	}
	writeJSON(w, http.StatusOK, policyListDTO{Items: out})
}

// setPolicyRequest là nội dung yêu cầu đặt chính sách.
type setPolicyRequest struct {
	ScopeType       string      `json:"scope_type"`
	EventCode       string      `json:"event_code"`
	TargetPath      string      `json:"target_org_path"`
	TargetUser      string      `json:"target_user_id"`
	IsEnabled       *bool       `json:"is_enabled"`
	DeliveryMode    string      `json:"delivery_mode"`
	Channels        *channelDTO `json:"channels"`
	LockSubordinate bool        `json:"lock_subordinate_override"`
}

// SetPolicy xử lý POST /api/v1/notifications/policies.
func (h *Handler) SetPolicy(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req setPolicyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	scope, err := domain.ParseScopeType(strings.ToUpper(strings.TrimSpace(req.ScopeType)))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	mode, err := domain.ParseDeliveryMode(strings.ToUpper(strings.TrimSpace(req.DeliveryMode)))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	in := service.PolicyInput{
		ScopeType:       scope,
		EventCode:       req.EventCode,
		TargetPath:      strings.TrimSpace(req.TargetPath),
		TargetUser:      strings.TrimSpace(req.TargetUser),
		IsEnabled:       true,
		Delivery:        mode,
		Channels:        domain.DefaultChannels(),
		LockSubordinate: req.LockSubordinate,
	}
	if req.IsEnabled != nil {
		in.IsEnabled = *req.IsEnabled
	}
	if req.Channels != nil {
		in.Channels = req.Channels.toDomain()
	}
	p, err := h.svc.SetPolicy(r.Context(), actor, in)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toPolicyDTO(p))
}

// DeletePolicy xử lý DELETE /api/v1/notifications/policies/{id}.
func (h *Handler) DeletePolicy(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, h.logger, r, invalidInput("mã chính sách không hợp lệ"))
		return
	}
	if err := h.svc.DeletePolicy(r.Context(), actor, id); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// EffectivePolicy xử lý GET /api/v1/notifications/policies/effective?event_code=.
//
// Route này phải được khai báo trước route {id} để không bị route {id} bắt mất.
func (h *Handler) EffectivePolicy(w http.ResponseWriter, r *http.Request) {
	actor, err := actorOrFail(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	eventCode := r.URL.Query().Get("event_code")
	if strings.TrimSpace(eventCode) == "" {
		writeError(w, h.logger, r, invalidInput("thiếu event_code"))
		return
	}
	overview, err := h.svc.Overview(r.Context(), actor, eventCode)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	candidates := make([]policyDTO, 0, len(overview.Candidates))
	for _, p := range overview.Candidates {
		candidates = append(candidates, toPolicyDTO(p))
	}
	writeJSON(w, http.StatusOK, policyOverviewDTO{
		EventCode: overview.EventCode,
		Category:  overview.Category,
		Mandatory: overview.Mandatory,
		Effective: effectivePolicyDTO{
			EventCode: overview.Effective.EventCode,
			Delivery:  string(overview.Effective.Delivery),
			Channels: channelDTO{
				InApp:      overview.Effective.Channels.InApp,
				Sound:      overview.Effective.Channels.Sound,
				Vibration:  overview.Effective.Channels.Vibration,
				WebPush:    overview.Effective.Channels.WebPush,
				MobilePush: overview.Effective.Channels.MobilePush,
			},
			DecidedBy: string(overview.Effective.DecidedBy),
			Enabled:   overview.Effective.Enabled,
			LockedBy:  string(overview.Effective.LockedBy),
		},
		Candidates: candidates,
	})
}

// parseTimestamp đọc thời điểm theo chuẩn RFC 3339.
func parseTimestamp(raw string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("thời điểm không hợp lệ: %w", err)
	}
	return t.UTC(), nil
}
