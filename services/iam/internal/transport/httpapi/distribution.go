package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
	"github.com/apexfintech/crm/services/iam/internal/service"
)

// distributionPolicyDTO là một chính sách phân bổ trả về cho client.
type distributionPolicyDTO struct {
	ID                       int64                   `json:"id"`
	TreeID                   int64                   `json:"tree_id"`
	ScopeOrgNodeID           int64                   `json:"scope_org_node_id"`
	ScopeOrgPath             string                  `json:"scope_org_path"`
	SourceID                 int64                   `json:"source_id"`
	DefinedByUserID          string                  `json:"defined_by_user_id"`
	DefinedByLevel           int                     `json:"defined_by_level"`
	RoutingMode              string                  `json:"routing_mode"`
	TargetLevel              int                     `json:"target_level"`
	LockedLevels             []int                   `json:"locked_levels"`
	AllowSubordinateAutoMode bool                    `json:"allow_subordinate_auto_mode"`
	IsActive                 bool                    `json:"is_active"`
	Targets                  []distributionTargetDTO `json:"targets"`
}

// distributionTargetDTO là một nút đích kèm trọng số.
type distributionTargetDTO struct {
	NodeID int64 `json:"node_id"`
	Weight int   `json:"weight"`
}

// effectivePolicyDTO là kết quả tính chính sách hiệu lực.
type effectivePolicyDTO struct {
	Policy           *distributionPolicyDTO `json:"policy"`
	CanEdit          bool                   `json:"can_edit"`
	LockedByAncestor bool                   `json:"locked_by_ancestor"`
	LockedLevel      int                    `json:"locked_level"`
	Reason           string                 `json:"reason"`
}

func toDistributionPolicyDTO(p domain.DistributionPolicy) distributionPolicyDTO {
	targets := make([]distributionTargetDTO, 0, len(p.Targets))
	for _, t := range p.Targets {
		targets = append(targets, distributionTargetDTO{NodeID: t.NodeID, Weight: t.Weight})
	}
	locked := p.LockedLevels
	if locked == nil {
		locked = []int{}
	}
	return distributionPolicyDTO{
		ID:                       p.ID,
		TreeID:                   p.TreeID,
		ScopeOrgNodeID:           p.ScopeOrgNodeID,
		ScopeOrgPath:             p.ScopeOrgPath,
		SourceID:                 p.SourceID,
		DefinedByUserID:          p.DefinedByUserID,
		DefinedByLevel:           p.DefinedByLevel,
		RoutingMode:              string(p.RoutingMode),
		TargetLevel:              p.TargetLevel,
		LockedLevels:             locked,
		AllowSubordinateAutoMode: p.AllowSubordinateAutoMode,
		IsActive:                 p.IsActive,
		Targets:                  targets,
	}
}

// ListDistributionPolicies xử lý GET /api/v1/distribution/policies.
//
// Trả về toàn bộ chính sách trong phạm vi người gọi để frontend dựng bảng
// điều khiển. Quyền sửa từng chính sách được tính ở `EffectivePolicy`.
func (h *Handler) ListDistributionPolicies(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	policies, err := h.svc.ListDistributionPolicies(r.Context(), domain.ActorFromUser(user))
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := make([]distributionPolicyDTO, 0, len(policies))
	for _, p := range policies {
		out = append(out, toDistributionPolicyDTO(p))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

// EffectiveDistributionPolicy xử lý GET /api/v1/distribution/config?source_id=.
//
// Trả về chính sách đang hiệu lực cho người gọi với nguồn đã chọn, kèm cờ
// `can_edit` và lý do. Frontend dùng `can_edit` để ẩn nút cấu hình khi cấp
// bị khóa bởi cấp trên.
func (h *Handler) EffectiveDistributionPolicy(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	sourceID := int64(service.SourceAll)
	if raw := strings.TrimSpace(r.URL.Query().Get("source_id")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeError(w, h.logger, r, invalidInput("source_id phải là số nguyên không âm"))
			return
		}
		sourceID = n
	}
	effective, err := h.svc.EffectivePolicy(r.Context(), domain.ActorFromUser(user), sourceID)
	if err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	out := effectivePolicyDTO{
		CanEdit:          effective.CanEdit,
		LockedByAncestor: effective.LockedByAncestor,
		LockedLevel:      effective.LockedLevel,
		Reason:           effective.Reason,
	}
	if effective.Policy != nil {
		dto := toDistributionPolicyDTO(*effective.Policy)
		out.Policy = &dto
	}
	writeJSON(w, http.StatusOK, out)
}

// upsertDistributionPolicyRequest là body của POST/PUT chính sách phân bổ.
type upsertDistributionPolicyRequest struct {
	ScopeOrgNodeID           int64  `json:"scope_org_node_id"`
	SourceID                 int64  `json:"source_id"`
	RoutingMode              string `json:"routing_mode"`
	TargetLevel              int    `json:"target_level"`
	LockedLevels             []int  `json:"locked_levels"`
	AllowSubordinateAutoMode bool   `json:"allow_subordinate_auto_mode"`
	IsActive                 *bool  `json:"is_active"`
	Targets                  []struct {
		NodeID int64 `json:"node_id"`
		Weight int   `json:"weight"`
	} `json:"targets"`
}

// UpsertDistributionPolicy xử lý POST /api/v1/distribution/policies.
//
// Cùng một nút phạm vi và một nguồn chỉ có một chính sách: ghi lại sẽ cập
// nhật chính sách cũ thay vì tạo bản ghi trùng.
func (h *Handler) UpsertDistributionPolicy(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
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
	policy, err := h.svc.UpsertDistributionPolicy(r.Context(), domain.ActorFromUser(user),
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

// DeleteDistributionPolicy xử lý DELETE /api/v1/distribution/policies/{id}.
func (h *Handler) DeleteDistributionPolicy(w http.ResponseWriter, r *http.Request) {
	user, ok := userFrom(r.Context())
	if !ok {
		writeError(w, h.logger, r, ErrSessionInvalid)
		return
	}
	raw := strings.TrimSpace(r.PathValue("id"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		writeError(w, h.logger, r, invalidInput("mã chính sách phải là số nguyên dương"))
		return
	}
	if err := h.svc.DeleteDistributionPolicy(r.Context(), domain.ActorFromUser(user), id); err != nil {
		writeError(w, h.logger, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}
