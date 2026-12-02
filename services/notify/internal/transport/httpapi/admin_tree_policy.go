package httpapi

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/apexfintech/crm/services/notify/internal/service"
)

// Endpoint nội bộ phục vụ System Admin.
//
// Yêu cầu của PO (phiên 38): Admin phải "tùy chỉnh được mọi cây, mọi thông số
// như của tổng giám đốc", kể cả cấu hình thông báo.
//
// Vì sao là endpoint nội bộ thay vì route nghiệp vụ:
//   - Token System Admin có issuer riêng (`apex-admin-system`) và **không** mang
//     `tree_id`, vì tài khoản quản trị nằm ngoài cây tổ chức (`yeucau.md` §2.1).
//   - Route nghiệp vụ của service Thông báo gắn `RequiredCapabilities` tra theo
//     `user_id` nghiệp vụ trên Valkey. Admin không có `user_id` nghiệp vụ, nên
//     không thể đi qua route nghiệp vụ mà vẫn giữ được ranh giới cổng.
//   - Vì vậy: IAM gọi thẳng vào service Thông báo qua mạng nội bộ, xác thực bằng
//     credential dùng chung. Endpoint này **không** được expose qua Gateway hay
//     Nginx.
//
// Ranh giới: tầng quản trị chỉ cấu hình chính sách. Không có endpoint nào cho
// phép Admin đọc hộp thư của nhân sự, hay phát thông báo hàng loạt.

// internalTokenHeader là header mang credential nội bộ giữa IAM và service Thông báo.
const internalTokenHeader = "X-Internal-Token"

// requireInternalAuth xác thực credential nội bộ rồi mới cho phép gọi endpoint quản trị.
//
// So sánh bằng `subtle.ConstantTimeCompare` để không rò rỉ thông tin qua thời
// gian phản hồi.
func (h *Handler) requireInternalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		given := strings.TrimSpace(r.Header.Get(internalTokenHeader))
		if given == "" || h.internalToken == "" {
			writeError(w, h.logger, r, ErrSessionInvalid)
			return
		}
		if subtle.ConstantTimeCompare([]byte(given), []byte(h.internalToken)) != 1 {
			writeError(w, h.logger, r, ErrSessionInvalid)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// adminTreeID đọc tham số `{tree_id}` trong đường dẫn.
func adminTreeID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.PathValue("tree_id"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, invalidInput("mã cây tổ chức phải là số nguyên dương")
	}
	return id, nil
}

// treePolicyDTO là dạng trả về của một dòng chính sách cấp cây.
type treePolicyDTO struct {
	ID         int64      `json:"id"`
	TreeID     int64      `json:"tree_id"`
	EventCode  string     `json:"event_code"`
	DefinedBy  string     `json:"defined_by_admin_id"`
	IsEnabled  bool       `json:"is_enabled"`
	Delivery   string     `json:"delivery_mode"`
	Channels   channelDTO `json:"channels"`
	LockSub    bool       `json:"lock_subordinate_override"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// toTreePolicyDTO chuyển kiểu domain sang dạng trả về cho client.
func toTreePolicyDTO(p domain.TreePolicy) treePolicyDTO {
	return treePolicyDTO{
		ID:        p.ID,
		TreeID:    p.TreeID,
		EventCode: p.EventCode,
		DefinedBy: p.DefinedByAdminID,
		IsEnabled: p.IsEnabled,
		Delivery:  string(p.Delivery),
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

// AdminListTreePolicies xử lý GET /internal/v1/admin/trees/{tree_id}/notification-policies.
//
// `event_code` lọc theo một mã sự kiện. Rỗng nghĩa là trả tất cả.
func (h *Handler) AdminListTreePolicies(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	items, err := h.svc.ListTreePolicies(r.Context(), treeID, r.URL.Query().Get("event_code"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]treePolicyDTO, 0, len(items))
	for _, p := range items {
		out = append(out, toTreePolicyDTO(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tree_id":  treeID,
		"policies": out,
	})
}

// setTreePolicyRequest là nội dung yêu cầu đặt chính sách thông báo cấp cây.
type setTreePolicyRequest struct {
	EventCode       string      `json:"event_code"`
	IsEnabled       *bool       `json:"is_enabled"`
	DeliveryMode    string      `json:"delivery_mode"`
	Channels        *channelDTO `json:"channels"`
	LockSubordinate bool        `json:"lock_subordinate_override"`
}

// AdminSetTreePolicy xử lý PUT /internal/v1/admin/trees/{tree_id}/notification-policies.
//
// Dùng `PUT` chứ không phải `POST` vì một cây chỉ có một dòng chính sách cho
// một mã sự kiện: đặt lại là cập nhật dòng đó.
func (h *Handler) AdminSetTreePolicy(w http.ResponseWriter, r *http.Request) {
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	adminID := strings.TrimSpace(r.PathValue("admin_id"))
	var req setTreePolicyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	mode, err := domain.ParseDeliveryMode(strings.ToUpper(strings.TrimSpace(req.DeliveryMode)))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	in := service.TreePolicyInput{
		EventCode:       req.EventCode,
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
	p, err := h.svc.SetTreePolicy(r.Context(), treeID, adminID, in)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTreePolicyDTO(p))
}

// AdminDeleteTreePolicy xử lý
// DELETE /internal/v1/admin/trees/{tree_id}/notification-policies/{id}.
func (h *Handler) AdminDeleteTreePolicy(w http.ResponseWriter, r *http.Request) {
	if _, err := adminTreeID(r); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, h.logger, r, invalidInput("mã chính sách phải là số nguyên dương"))
		return
	}
	if err := h.svc.DeleteTreePolicy(r.Context(), id); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
