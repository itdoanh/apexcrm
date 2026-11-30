package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// manifestResponse là phản hồi của GET /api/v1/session/manifest.
//
// Theo docs/07 §4, frontend đọc manifest để dựng menu, kiểm tra quyền và biết
// cờ tính năng. Không có endpoint riêng cho từng quyền.
type manifestResponse struct {
	Portal       string                  `json:"portal"`
	User         domain.ManifestUser     `json:"user"`
	Navigation   []domain.NavigationItem `json:"navigation"`
	Permissions  map[string]bool         `json:"permissions"`
	FeatureFlags map[string]bool         `json:"feature_flags"`
	Density      string                  `json:"density"`
}

// Manifest trả tài liệu quyền hiển thị của phiên đang đăng nhập.
//
// Endpoint này không lộ thông tin nào ngoài phạm vi người gọi: quyền và menu
// đều tính từ hồ sơ của chính người đang đăng nhập.
func (h *Handler) Manifest(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	m, err := h.svc.BuildManifest(r.Context(), actor.ID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, manifestResponse{
		Portal:       m.Portal,
		User:         m.User,
		Navigation:   m.Navigation,
		Permissions:  m.Permissions,
		FeatureFlags: m.FeatureFlags,
		Density:      m.Density,
	})
}

// directoryLookupResponse là phản hồi của GET /api/v1/directory/lookup.
//
// Theo yeucau.md §9.2, endpoint này chỉ trả thông tin công khai trong tổ chức:
// mã nhân viên, họ tên, chức danh và tên nút tổ chức. Không có SĐT, email
// hay thông tin nhạy cảm nào.
type directoryLookupResponse struct {
	UserID       string `json:"user_id"`
	EmployeeCode string `json:"employee_code"`
	FullName     string `json:"full_name"`
	Title        string `json:"title"`
	OrgNodeName  string `json:"org_node_name"`
}

// DirectoryLookup tra cứu nhân sự theo mã nhân viên.
//
// Đây là hook chuẩn bị cho Giai đoạn 3: Command Palette dùng nó để tìm người
// theo mã nhân viên mà không cần mở thêm kết nối socket thứ hai.
func (h *Handler) DirectoryLookup(w http.ResponseWriter, r *http.Request) {
	if _, ok := userFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("employee_code"))
	if code == "" {
		writeError(w, h.logger, r, invalidInput("thiếu tham số employee_code"))
		return
	}
	entry, err := h.svc.LookupDirectory(r.Context(), code)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, directoryLookupResponse{
		UserID:       entry.UserID,
		EmployeeCode: entry.EmployeeCode,
		FullName:     entry.FullName,
		Title:        entry.Title,
		OrgNodeName:  entry.OrgNodeName,
	})
}

type setFeatureFlagRequest struct {
	FeatureKey string `json:"feature_key"`
	Enabled    bool   `json:"enabled"`
	// ByAdmin phân biệt thao tác của System Admin với thao tác của cấp quản lý.
	// Mặc định false, tức là thao tác của cấp quản lý.
	ByAdmin bool `json:"by_admin"`
}

// SetSystemFeatureFlag bật hoặc tắt một cờ tính năng cấp hệ thống.
func (h *Handler) SetSystemFeatureFlag(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	key := strings.TrimSpace(r.PathValue("key"))
	if key == "" {
		writeError(w, h.logger, r, invalidInput("thiếu khoá cờ tính năng"))
		return
	}
	var req setFeatureFlagRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := h.svc.SetSystemFeatureFlag(r.Context(), actor.ID, key, req.Enabled); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"feature_key": key,
		"enabled":     req.Enabled,
	})
}

// SetNodeFeatureFlag bật hoặc tắt một cờ tính năng của nút tổ chức.
//
// Cơ chế bật tắt kép: System Admin bật quyền cho cấp/nhánh, cấp quản lý
// tương ứng mới kích hoạt. Cả hai phải bật thì tính năng mới mở.
func (h *Handler) SetNodeFeatureFlag(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	nodeID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || nodeID <= 0 {
		writeError(w, h.logger, r, invalidInput("mã nút tổ chức phải là số nguyên dương"))
		return
	}
	key := strings.TrimSpace(r.PathValue("key"))
	if key == "" {
		writeError(w, h.logger, r, invalidInput("thiếu khoá cờ tính năng"))
		return
	}
	var req setFeatureFlagRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := h.svc.SetNodeFeatureFlag(r.Context(), actor.ID, nodeID, key, req.ByAdmin, req.Enabled); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"feature_key": key,
		"org_node_id": nodeID,
		"enabled":     req.Enabled,
		"by_admin":    req.ByAdmin,
	})
}

type transferUserRequest struct {
	NodeID             int64  `json:"node_id"`
	Level              int    `json:"level"`
	DepartmentFunction string `json:"department_function"`
}

// TransferUser điều chuyển nhân sự sang nút tổ chức khác.
func (h *Handler) TransferUser(w http.ResponseWriter, r *http.Request) {
	actor, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	target, err := pathUUID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req transferUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	user, err := h.svc.TransferUser(r.Context(), service.TransferInput{
		ActorID:            actor.ID,
		TargetID:           target,
		NodeID:             req.NodeID,
		Level:              req.Level,
		DepartmentFunction: req.DepartmentFunction,
	})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(user))
}
