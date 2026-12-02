package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// Quản trị cây tổ chức của System Admin.
//
// Yêu cầu của PO (phiên 37): "admin phải có phần setup tất cả mọi chức năng
// như tổng giám đốc nhưng còn cần phải đầy đủ, chi tiết, nhiều hơn. Admin cũng
// tùy chỉnh được mọi cây, thông số như của tổng giám đốc".
//
// Vì System Admin nằm ngoài cây tổ chức (`yeucau.md` §2.1) nên không có
// `tree_id` trong token. Mọi route dưới đây nhận `tree_id` trong đường dẫn:
//
//	GET    /api/v1/admin/trees/{tree_id}/org-nodes
//	GET    /api/v1/admin/trees/{tree_id}/users
//	GET    /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities
//	PUT    /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities
//	GET    /api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}
//	PUT    /api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}
//	GET    /api/v1/admin/trees/{tree_id}/distribution/policies
//	POST   /api/v1/admin/trees/{tree_id}/distribution/policies
//	DELETE /api/v1/admin/trees/{tree_id}/distribution/policies/{id}
//	PUT    /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/feature-flags/{key}
//	PUT    /api/v1/admin/trees/{tree_id}/bootstrap
//
// Tất cả đều đi qua `requireAdminAuth`, nên chỉ token có issuer
// `apex-admin-system` gọi được.

// adminTreeNodeDTO là một nút tổ chức trả về cho client System Admin.
type adminTreeNodeDTO struct {
	ID                 int64  `json:"id"`
	TreeID             int64  `json:"tree_id"`
	OrgPath            string `json:"org_path"`
	NodeName           string `json:"node_name"`
	DepartmentFunction string `json:"department_function"`
	// Headcount là số nhân sự ACTIVE thuộc nhánh này.
	Headcount int `json:"headcount"`
	// ManagerUserID là mã người quản lý nút. Rỗng khi nút chưa có quản lý.
	ManagerUserID       string `json:"manager_user_id,omitempty"`
	ManagerFullName     string `json:"manager_full_name,omitempty"`
	ManagerEmployeeCode string `json:"manager_employee_code,omitempty"`
}

// adminTreeUserDTO là một hồ sơ nhân sự trả về cho client System Admin.
//
// Không có `password_hash`, không có `google_sub`: System Admin không cần hai
// thứ đó để quản trị tổ chức.
type adminTreeUserDTO struct {
	ID                 string `json:"id"`
	Email              string `json:"email"`
	FullName           string `json:"full_name"`
	EmployeeCode       string `json:"employee_code,omitempty"`
	TreeID             int64  `json:"tree_id"`
	OrgNodeID          int64  `json:"org_node_id"`
	OrgPath            string `json:"org_path"`
	Level              int    `json:"level"`
	LevelCode          string `json:"level_code,omitempty"`
	DepartmentFunction string `json:"department_function,omitempty"`
	Status             string `json:"status"`
	// ActivatedAt là thời điểm hồ sơ được kích hoạt.
	ActivatedAt string `json:"activated_at,omitempty"`
}

func toAdminTreeNodeDTO(n domain.NodeWithHeadcount) adminTreeNodeDTO {
	return adminTreeNodeDTO{
		ID:                  n.ID,
		TreeID:              n.TreeID,
		OrgPath:             n.OrgPath,
		NodeName:            n.NodeName,
		DepartmentFunction:  n.DepartmentFunction,
		Headcount:           n.Headcount,
		ManagerUserID:       n.ManagerUserID,
		ManagerFullName:     n.ManagerFullName,
		ManagerEmployeeCode: n.ManagerEmployeeCode,
	}
}

func toAdminTreeUserDTO(u domain.User) adminTreeUserDTO {
	dto := adminTreeUserDTO{
		ID:                 u.ID,
		Email:              u.Email,
		FullName:           u.FullName,
		EmployeeCode:       u.EmployeeCode,
		TreeID:             u.TreeID,
		OrgNodeID:          u.OrgNodeID,
		OrgPath:            u.OrgPath,
		Level:              u.Level,
		LevelCode:          u.LevelCode,
		DepartmentFunction: u.DepartmentFunction,
		Status:             string(u.Status),
	}
	if !u.ActivatedAt.IsZero() {
		dto.ActivatedAt = u.ActivatedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
	}
	return dto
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

// adminNodeID đọc tham số `{node_id}` trong đường dẫn.
func adminNodeID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.PathValue("node_id"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, invalidInput("mã nút tổ chức phải là số nguyên dương")
	}
	return id, nil
}

// AdminListTreeNodes xử lý GET /api/v1/admin/trees/{tree_id}/org-nodes.
//
// Trả về toàn bộ cây tổ chức của một công ty. System Admin không bị giới hạn
// nhánh như CEO: xem được mọi nút của mọi cây.
func (h *Handler) AdminListTreeNodes(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	nodes, err := h.svc.AdminListTreeNodes(r.Context(), treeID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]adminTreeNodeDTO, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, toAdminTreeNodeDTO(n))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "org_nodes": out})
}

// AdminListTreeUsers xử lý GET /api/v1/admin/trees/{tree_id}/users.
//
// `status` truy vấn là tuỳ chọn: rỗng nghĩa là đọc mọi trạng thái.
func (h *Handler) AdminListTreeUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	users, err := h.svc.AdminListTreeUsers(r.Context(), treeID, status)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]adminTreeUserDTO, 0, len(users))
	for _, u := range users {
		out = append(out, toAdminTreeUserDTO(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "users": out})
}

// AdminGetTreeNodeCapabilities xử lý
// GET /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities.
//
// Trả về quyền đang có sau khi giải quyết kế thừa, quyền gán trực tiếp tại
// nút và danh mục quyền còn lại — giống hệt màn hình của cấp quản lý.
func (h *Handler) AdminGetTreeNodeCapabilities(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	nodeID, err := adminNodeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminGetNodeCapabilityView(r.Context(), treeID, nodeID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toNodeCapabilityViewDTO(view))
}

// adminSetCapabilityRequest là yêu cầu bật/tắt/xoá một quyền.
//
// Dùng chung cho tầng nút và tầng tài khoản: hai tầng có cùng ngữ nghĩa
// `capability` + `effect`.
type adminSetCapabilityRequest struct {
	// Capability là mã quyền.
	Capability string `json:"capability"`
	// Effect là "GRANT", "DENY" hoặc chuỗi rỗng (xoá cấu hình, quyền kế
	// thừa từ cấp trên).
	Effect string `json:"effect"`
}

// AdminSetTreeNodeCapability xử lý
// PUT /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/capabilities.
//
// `effect` rỗng nghĩa là xoá cấu hình tại nút, đưa nút về trạng thái kế
// thừa từ nút cha.
func (h *Handler) AdminSetTreeNodeCapability(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	nodeID, err := adminNodeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req adminSetCapabilityRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminSetNodeCapability(
		r.Context(), admin.ID, treeID, nodeID, req.Capability, req.Effect,
	)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toNodeCapabilityViewDTO(view))
}

// AdminGetTreeUserCapabilities xử lý
// GET /api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}.
func (h *Handler) AdminGetTreeUserCapabilities(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	userID := strings.TrimSpace(r.PathValue("user_id"))
	if !isUUID(userID) {
		writeError(w, h.logger, r, invalidInput("mã hồ sơ phải là UUID"))
		return
	}
	view, err := h.svc.AdminGetUserCapabilityView(r.Context(), treeID, userID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserCapabilityViewDTO(view))
}

// AdminSetTreeUserCapability xử lý
// PUT /api/v1/admin/trees/{tree_id}/user-capabilities/{user_id}.
func (h *Handler) AdminSetTreeUserCapability(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	userID := strings.TrimSpace(r.PathValue("user_id"))
	if !isUUID(userID) {
		writeError(w, h.logger, r, invalidInput("mã hồ sơ phải là UUID"))
		return
	}
	var req adminSetCapabilityRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	view, err := h.svc.AdminSetUserCapability(
		r.Context(), admin.ID, treeID, userID, req.Capability, req.Effect,
	)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserCapabilityViewDTO(view))
}

// AdminListTreeDistributionPolicies xử lý
// GET /api/v1/admin/trees/{tree_id}/distribution/policies.
func (h *Handler) AdminListTreeDistributionPolicies(w http.ResponseWriter, r *http.Request) {
	if _, ok := adminFrom(r.Context()); !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	policies, err := h.svc.AdminListDistributionPolicies(r.Context(), treeID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]distributionPolicyDTO, 0, len(policies))
	for _, p := range policies {
		out = append(out, toDistributionPolicyDTO(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree_id": treeID, "data": out})
}

// AdminUpsertTreeDistributionPolicy xử lý
// POST /api/v1/admin/trees/{tree_id}/distribution/policies.
//
// Ghi lại cùng một cặp (nút phạm vi, nguồn) sẽ cập nhật chính sách cũ thay
// vì tạo bản ghi trùng.
func (h *Handler) AdminUpsertTreeDistributionPolicy(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req upsertDistributionPolicyRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	targets := make([]domain.PolicyTarget, 0, len(req.Targets))
	for _, t := range req.Targets {
		targets = append(targets, domain.PolicyTarget{NodeID: t.NodeID, Weight: t.Weight})
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	policy, err := h.svc.AdminUpsertDistributionPolicy(r.Context(), admin.ID, treeID,
		service.UpsertDistributionPolicyInput{
			ScopeOrgNodeID:           req.ScopeOrgNodeID,
			SourceID:                 req.SourceID,
			RoutingMode:              domain.RoutingMode(req.RoutingMode),
			TargetLevel:              req.TargetLevel,
			LockedLevels:             req.LockedLevels,
			AllowSubordinateAutoMode: req.AllowSubordinateAutoMode,
			IsActive:                 active,
			Targets:                  targets,
		})
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toDistributionPolicyDTO(policy))
}

// AdminDeleteTreeDistributionPolicy xử lý
// DELETE /api/v1/admin/trees/{tree_id}/distribution/policies/{id}.
func (h *Handler) AdminDeleteTreeDistributionPolicy(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	raw := strings.TrimSpace(r.PathValue("id"))
	policyID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || policyID <= 0 {
		writeError(w, h.logger, r, invalidInput("mã chính sách phải là số nguyên dương"))
		return
	}
	if err := h.svc.AdminDeleteDistributionPolicy(r.Context(), admin.ID, treeID, policyID); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

// adminSetFeatureFlagRequest là yêu cầu bật/tắt một cờ tính năng.
type adminSetFeatureFlagRequest struct {
	// Enabled là trạng thái mong muốn của cờ.
	Enabled bool `json:"enabled"`
}

// AdminSetTreeNodeFeatureFlag xử lý
// PUT /api/v1/admin/trees/{tree_id}/org-nodes/{node_id}/feature-flags/{key}.
//
// Cờ tính năng là công cụ bật/tắt chức năng theo từng nhánh. System Admin
// bật/tắt được ở mọi cây, giống hệt CEO của cây đó.
func (h *Handler) AdminSetTreeNodeFeatureFlag(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	nodeID, err := adminNodeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	key := strings.TrimSpace(r.PathValue("key"))
	var req adminSetFeatureFlagRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := h.svc.AdminSetNodeFeatureFlag(r.Context(), admin.ID, treeID, nodeID, key, req.Enabled); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":     true,
		"org_node_id": nodeID,
		"key":         key,
		"enabled":     req.Enabled,
	})
}

// adminSetBootstrapRequest là yêu cầu bật/tắt chế độ khởi tạo của cây.
type adminSetBootstrapRequest struct {
	// Enabled là trạng thái mong muốn của chế độ khởi tạo.
	Enabled bool `json:"enabled"`
}

// AdminSetTreeBootstrap xử lý PUT /api/v1/admin/trees/{tree_id}/bootstrap.
//
// Chế độ khởi tạo cho phép CEO tự tạo và tự duyệt nhân sự cấp dưới khi
// nhánh còn trống (`yeucau.md` §2.4.B). Admin bật/tắt được chế độ này cho
// bất kỳ cây nào — cần thiết khi một cây bị kẹt ở chế độ khởi tạo sau khi tạo
// nhầm.
func (h *Handler) AdminSetTreeBootstrap(w http.ResponseWriter, r *http.Request) {
	admin, ok := adminFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	treeID, err := adminTreeID(r)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	var req adminSetBootstrapRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	if err := h.svc.AdminSetTreeBootstrap(r.Context(), admin.ID, treeID, req.Enabled); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"tree_id": treeID,
		"enabled": req.Enabled,
	})
}
