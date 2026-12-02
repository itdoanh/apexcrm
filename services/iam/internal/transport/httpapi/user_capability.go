package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// API quản trị ma trận quyền và tính năng.
//
// Ba phạm vi theo yêu cầu người dùng: toàn cây, theo nút tổ chức và theo
// tài khoản. Mọi thao tác đều ghi nhật ký kiểm toán.

// CapabilityCatalogDTO là danh mục quyền và module cho giao diện.
type CapabilityCatalogDTO struct {
	// Capabilities là danh mục mã quyền đầy đủ (hành động và module).
	Capabilities []string `json:"capabilities"`
	// Modules là danh mục module kèm các quyền hành động thuộc về nó.
	Modules []domain.CapabilityModule `json:"modules"`
}

// UserCapabilityDTO là một quyền gán trực tiếp cho một tài khoản.
type UserCapabilityDTO struct {
	Capability string `json:"capability"`
	Effect     string `json:"effect"`
}

// UserCapabilityViewDTO là trạng thái quyền của một tài khoản.
type UserCapabilityViewDTO struct {
	UserID       string              `json:"user_id"`
	FullName     string              `json:"full_name"`
	EmployeeCode string              `json:"employee_code"`
	OrgPath      string              `json:"org_path"`
	Direct       []UserCapabilityDTO `json:"direct"`
	Effective    map[string]bool     `json:"effective"`
	Sources      map[string]string   `json:"sources"`
	Available    []string            `json:"available"`
}

// applyCapabilityScopeRequest là yêu cầu gán quyền theo phạm vi.
type applyCapabilityScopeRequest struct {
	// Scope là "TREE", "NODE" hoặc "USERS".
	Scope string `json:"scope"`
	// OrgNodeIDs là danh sách nút tổ chức được chọn.
	OrgNodeIDs []int64 `json:"org_node_ids"`
	// UserIDs là danh sách tài khoản được chọn.
	UserIDs []string `json:"user_ids"`
	// Capability là mã quyền cần thay đổi.
	Capability string `json:"capability"`
	// Effect là "GRANT", "DENY" hoặc chuỗi rỗng (xoá cấu hình).
	Effect string `json:"effect"`
}

// ApplyCapabilityScopeResultDTO là kết quả gán quyền theo phạm vi.
type ApplyCapabilityScopeResultDTO struct {
	Scope           string   `json:"scope"`
	Capability      string   `json:"capability"`
	Effect          string   `json:"effect"`
	AffectedUserIDs []string `json:"affected_user_ids"`
	AffectedCount   int      `json:"affected_count"`
}

// setUserCapabilityRequest là yêu cầu bật/tắt một quyền cho một tài khoản.
type setUserCapabilityRequest struct {
	// Capability là mã quyền.
	Capability string `json:"capability"`
	// Effect là "GRANT", "DENY" hoặc chuỗi rỗng (xoá cấu hình).
	Effect string `json:"effect"`
}

func toUserCapabilityViewDTO(v domain.UserCapabilityView) UserCapabilityViewDTO {
	out := UserCapabilityViewDTO{
		UserID:       v.UserID,
		FullName:     v.FullName,
		EmployeeCode: v.EmployeeCode,
		OrgPath:      v.OrgPath,
		Direct:       make([]UserCapabilityDTO, 0, len(v.Direct)),
		Effective:    v.Effective,
		Sources:      v.Sources,
		Available:    v.Available,
	}
	for _, c := range v.Direct {
		out.Direct = append(out.Direct, UserCapabilityDTO{
			Capability: c.Capability,
			Effect:     c.Effect,
		})
	}
	return out
}

// GetCapabilityCatalog trả về danh mục quyền và module.
//
// Giao diện dùng danh mục này để dựng ma trận bật/tắt, không tự chế danh
// sách module.
func (h *Handler) GetCapabilityCatalog(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	actor := domain.ActorFromUser(user)
	if !actor.CanManagePolicy() {
		writeError(w, h.logger, r, domain.ErrForbidden)
		return
	}
	writeJSON(w, http.StatusOK, CapabilityCatalogDTO{
		Capabilities: domain.AllCapabilityCodes(),
		Modules:      domain.CapabilityModules(),
	})
}

// GetUserCapabilities trả về trạng thái quyền của một tài khoản, đã giải quyết
// đủ ba tầng: toàn cây, nút tổ chức và tài khoản.
func (h *Handler) GetUserCapabilities(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	view, err := h.svc.GetUserCapabilityView(
		r.Context(), domain.ActorFromUser(user), r.PathValue("id"),
	)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserCapabilityViewDTO(view))
}

// SetUserCapability bật, tắt hoặc xoá một quyền cho một tài khoản.
func (h *Handler) SetUserCapability(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	var req setUserCapabilityRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.SetUserCapability(
		r.Context(), domain.ActorFromUser(user), r.PathValue("id"),
		req.Capability, req.Effect,
	)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserCapabilityViewDTO(view))
}

// GetScopeCapabilities trả về trạng thái quyền gán trực tiếp của một phạm vi.
//
// Giao diện dùng để hiển thị công tắc bật/tắt đúng trạng thái hiện tại
// thay vì đoán.
//
// Tham số truyền bằng query string: `scope`, `org_node_ids`, `user_ids`.
func (h *Handler) GetScopeCapabilities(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	query := r.URL.Query()
	scope := query.Get("scope")
	nodeIDs, err := parseInt64List(query.Get("org_node_ids"))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	userIDs := parseStringList(query.Get("user_ids"))

	view, err := h.svc.GetScopeCapabilityView(
		r.Context(), domain.ActorFromUser(user), scope, nodeIDs, userIDs,
	)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

// parseInt64List đọc danh sách số nguyên phân tách bằng dấu phẩy.
func parseInt64List(raw string) ([]int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	ketQua := make([]int64, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("mã nút tổ chức không hợp lệ: %w", domain.ErrInvalidInput)
		}
		ketQua = append(ketQua, n)
	}
	return ketQua, nil
}

// parseStringList đọc danh sách chuỗi phân tách bằng dấu phẩy.
func parseStringList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	ketQua := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		ketQua = append(ketQua, p)
	}
	return ketQua
}

// ApplyCapabilityScope gán hoặc thu quyền cho một phạm vi: toàn cây, theo
// nút tổ chức hoặc theo danh sách tài khoản được chọn.
func (h *Handler) ApplyCapabilityScope(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	var req applyCapabilityScopeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	result, err := h.svc.ApplyCapabilityScope(
		r.Context(), domain.ActorFromUser(user),
		service.ApplyCapabilityScopeInput{
			Scope:      req.Scope,
			OrgNodeIDs: req.OrgNodeIDs,
			UserIDs:    req.UserIDs,
			Capability: req.Capability,
			Effect:     req.Effect,
		},
	)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, ApplyCapabilityScopeResultDTO{
		Scope:           result.Scope,
		Capability:      result.Capability,
		Effect:          result.Effect,
		AffectedUserIDs: result.AffectedUserIDs,
		AffectedCount:   result.AffectedCount,
	})
}
