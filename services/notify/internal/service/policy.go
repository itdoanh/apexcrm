package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
)

// PolicyInput là dữ liệu đặt chính sách thông báo.
type PolicyInput struct {
	// ScopeType là phạm vi của chính sách.
	ScopeType domain.ScopeType
	// EventCode là mã sự kiện.
	EventCode string
	// TargetPath là nhánh tổ chức áp dụng, dùng cho tầng `ORG_NODE_ANCESTOR`.
	TargetPath string
	// TargetUser là người dùng áp dụng, dùng cho tầng `USER_PERSONAL`.
	TargetUser string
	// IsEnabled cho biết chính sách có bật không.
	IsEnabled bool
	// Delivery là chế độ giao.
	Delivery domain.DeliveryMode
	// Channels là các kênh giao.
	Channels domain.Channels
	// LockSubordinate khóa cấp dưới không cho tự đổi.
	LockSubordinate bool
}

// ListPolicies trả danh sách chính sách theo bộ lọc.
//
// Người gọi chỉ thấy chính sách trong phạm vi quản lý của mình, cộng với
// chính sách cá nhân của chính mình và chính sách toàn hệ thống.
func (s *Service) ListPolicies(ctx context.Context, a domain.Actor, scope domain.ScopeType, eventCode string) ([]domain.Policy, error) {
	if err := a.Authorize(); err != nil {
		return nil, err
	}
	if scope != "" {
		if _, err := domain.ParseScopeType(string(scope)); err != nil {
			return nil, err
		}
	}
	if eventCode != "" {
		if err := domain.ValidateEventCode(eventCode); err != nil {
			return nil, err
		}
	}

	// Quyền đọc: quản lý đọc được chính sách toàn hệ thống và chính sách trong
	// nhánh của mình; nhân viên chỉ đọc được chính sách toàn hệ thống và của
	// chính mình.
	var targetPath, targetUser string
	if scope == domain.ScopeOrgNodeAncestor {
		if !a.IsManager() {
			return nil, fmt.Errorf("không đủ quyền xem chính sách của cấp dưới: %w", domain.ErrForbidden)
		}
		targetPath = a.OrgPath
	}
	if scope == domain.ScopeUserPersonal {
		targetUser = a.UserID
	}

	var items []domain.Policy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		rows, err := tx.ListPolicies(ctx, scope, domain.NormalizeEventCode(eventCode), targetPath, targetUser)
		if err != nil {
			return err
		}
		items = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// SetPolicy đặt chính sách thông báo theo phạm vi.
//
// Quyền theo phạm vi:
// - `GLOBAL_ADMIN`: chỉ cấp 1 (CEO / System Admin).
// - `ORG_NODE_ANCESTOR`: quản lý đặt cho nhánh con nằm trong nhánh của mình.
// - `USER_PERSONAL`: mỗi người đặt cho chính mình.
//
// Sự kiện bắt buộc không được tắt và không được gom tin.
func (s *Service) SetPolicy(ctx context.Context, a domain.Actor, in PolicyInput) (domain.Policy, error) {
	if err := a.Authorize(); err != nil {
		return domain.Policy{}, err
	}
	if err := requireCapability(a, domain.CapabilityNotificationPolicyConfigure); err != nil {
		return domain.Policy{}, err
	}
	if in.ScopeType == domain.ScopeOrgNodeAncestor {
		if err := requireCapability(a, domain.CapabilityNotificationPolicyManageSubordinates); err != nil {
			return domain.Policy{}, err
		}
	}
	if err := authorizePolicyScope(a, in.ScopeType, in.TargetPath, in.TargetUser); err != nil {
		return domain.Policy{}, err
	}
	if err := domain.ValidateEventCode(in.EventCode); err != nil {
		return domain.Policy{}, err
	}
	in.EventCode = domain.NormalizeEventCode(in.EventCode)
	if _, err := domain.ParseDeliveryMode(string(in.Delivery)); err != nil {
		return domain.Policy{}, err
	}

	// Sự kiện bắt buộc luôn bật. `LEAD_ASSIGNED_TO_ME` luôn giao tức thời.
	if domain.IsMandatoryEvent(in.EventCode) {
		in.IsEnabled = true
		if in.EventCode == domain.EventLeadAssignedToMe {
			in.Delivery = domain.DeliveryRealtime
			in.Channels.Sound = true
			in.Channels.InApp = true
		}
	}

	p := domain.Policy{
		ScopeType:       in.ScopeType,
		EventCode:       in.EventCode,
		DefinedByID:     a.UserID,
		DefinedBy:       a.Level,
		TargetPath:      in.TargetPath,
		TargetUser:      in.TargetUser,
		IsEnabled:       in.IsEnabled,
		Delivery:        in.Delivery,
		Channels:        in.Channels,
		LockSubordinate: in.LockSubordinate,
	}
	if err := domain.ValidatePolicy(&p); err != nil {
		return domain.Policy{}, err
	}

	now := s.now()
	var saved domain.Policy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		got, err := tx.UpsertPolicy(ctx, p, now)
		if err != nil {
			return err
		}
		saved = got
		return nil
	})
	if err != nil {
		return domain.Policy{}, err
	}
	return saved, nil
}

// DeletePolicy xoá chính sách.
//
// Người đặt chính sách xoá được chính sách của mình. System Admin xoá được mọi
// chính sách. Cấp trên xoá được chính sách của cấp dưới trong nhánh của mình.
func (s *Service) DeletePolicy(ctx context.Context, a domain.Actor, id int64) error {
	if err := a.Authorize(); err != nil {
		return err
	}
	if id <= 0 {
		return fmt.Errorf("mã chính sách không hợp lệ: %w", domain.ErrInvalidInput)
	}

	return s.repo.WithTx(ctx, func(tx Tx) error {
		p, err := tx.GetPolicy(ctx, id)
		if err != nil {
			return err
		}
		if !canManagePolicy(a, p) {
			return fmt.Errorf("không đủ quyền xoá chính sách: %w", domain.ErrForbidden)
		}
		return tx.DeletePolicy(ctx, id)
	})
}

// EffectivePolicy trả chính sách hiệu lực của người gọi cho một mã sự kiện.
//
// Hàm này là phía server của luồng phân giải 3 tầng, dùng cho tab "Cài đặt
// Thông báo" trong Trung tâm Thông báo để biết mục nào đang bị khoá và bởi ai.
func (s *Service) EffectivePolicy(ctx context.Context, a domain.Actor, eventCode string) (domain.EffectivePolicy, error) {
	if err := a.Authorize(); err != nil {
		return domain.EffectivePolicy{}, err
	}
	if err := domain.ValidateEventCode(eventCode); err != nil {
		return domain.EffectivePolicy{}, err
	}
	code := domain.NormalizeEventCode(eventCode)

	var candidates []domain.PolicyCandidate
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		rows, err := tx.PolicyCandidates(ctx, code, a.UserID, a.OrgPath)
		if err != nil {
			return err
		}
		candidates = rows
		return nil
	})
	if err != nil {
		return domain.EffectivePolicy{}, err
	}
	return domain.ResolvePolicy(code, candidates), nil
}

// PolicyOverview là bản tổng hợp chính sách cho tab cài đặt.
type PolicyOverview struct {
	// EventCode là mã sự kiện.
	EventCode string `json:"event_code"`
	// Category là danh mục của mã sự kiện.
	Category string `json:"category"`
	// Mandatory cho biết sự kiện có bắt buộc không.
	Mandatory bool `json:"mandatory"`
	// Effective là chính sách hiệu lực.
	Effective domain.EffectivePolicy `json:"effective"`
	// Candidates là các dòng chính sách áp dụng, theo thứ tự ưu tiên.
	Candidates []domain.Policy `json:"candidates"`
}

// Overview trả bản tổng hợp chính sách cho một mã sự kiện của người gọi.
func (s *Service) Overview(ctx context.Context, a domain.Actor, eventCode string) (PolicyOverview, error) {
	if err := a.Authorize(); err != nil {
		return PolicyOverview{}, err
	}
	if err := domain.ValidateEventCode(eventCode); err != nil {
		return PolicyOverview{}, err
	}
	code := domain.NormalizeEventCode(eventCode)

	var out PolicyOverview
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		candidates, err := tx.PolicyCandidates(ctx, code, a.UserID, a.OrgPath)
		if err != nil {
			return err
		}
		domain.SortPolicyCandidates(candidates)
		out = PolicyOverview{
			EventCode:  code,
			Category:   domain.CategoryForEvent(code),
			Mandatory:  domain.IsMandatoryEvent(code),
			Effective:  domain.ResolvePolicy(code, candidates),
			Candidates: make([]domain.Policy, 0, len(candidates)),
		}
		for _, c := range candidates {
			out.Candidates = append(out.Candidates, c.Policy)
		}
		return nil
	})
	if err != nil {
		return PolicyOverview{}, err
	}
	return out, nil
}

// authorizePolicyScope kiểm tra quyền đặt chính sách theo phạm vi.
func authorizePolicyScope(a domain.Actor, scope domain.ScopeType, targetPath, targetUser string) error {
	switch scope {
	case domain.ScopeGlobalAdmin:
		if a.Level != 1 {
			return fmt.Errorf("chỉ System Admin mới đặt được chính sách toàn hệ thống: %w", domain.ErrForbidden)
		}
		return nil
	case domain.ScopeOrgNodeAncestor:
		if !a.IsManager() {
			return fmt.Errorf("chỉ cấp quản lý mới đặt được chính sách cho cấp dưới: %w", domain.ErrForbidden)
		}
		if !a.CanManagePath(targetPath) {
			return fmt.Errorf("không quản lý được nhánh đó: %w", domain.ErrForbidden)
		}
		return nil
	case domain.ScopeUserPersonal:
		if targetUser != a.UserID {
			return fmt.Errorf("chỉ đặt được chính sách cá nhân của chính mình: %w", domain.ErrForbidden)
		}
		return nil
	default:
		return fmt.Errorf("phạm vi chính sách không hợp lệ: %w", domain.ErrInvalidInput)
	}
}

// canManagePolicy cho biết người gọi có xoá được dòng chính sách này không.
func canManagePolicy(a domain.Actor, p domain.Policy) bool {
	if a.Level == 1 {
		return true
	}
	if p.DefinedByID == a.UserID {
		return true
	}
	if p.ScopeType == domain.ScopeOrgNodeAncestor && a.IsManager() {
		return a.CanManagePath(p.TargetPath)
	}
	return false
}

// validateBroadcastInput kiểm tra dữ liệu tạo thông báo broadcast.
func validateBroadcastInput(in *CreateBroadcastInput) error {
	in.Category = strings.ToUpper(strings.TrimSpace(in.Category))
	if !domain.ValidCategory(in.Category) {
		return fmt.Errorf("danh mục thông báo không hợp lệ: %w", domain.ErrInvalidInput)
	}
	in.TargetScope = strings.ToUpper(strings.TrimSpace(in.TargetScope))
	if !domain.ValidTargetScope(in.TargetScope) {
		return fmt.Errorf("phạm vi nhận không hợp lệ: %w", domain.ErrInvalidInput)
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return fmt.Errorf("tiêu đề thông báo không được rỗng: %w", domain.ErrInvalidInput)
	}
	if len(in.Title) > 500 {
		return fmt.Errorf("tiêu đề thông báo tối đa 500 ký tự: %w", domain.ErrInvalidInput)
	}
	priority, err := domain.NormalizePriority(in.Priority)
	if err != nil {
		return err
	}
	in.Priority = priority

	switch in.TargetScope {
	case domain.TargetGlobal, domain.TargetTree:
		in.TargetPath = ""
		in.TargetDept = ""
	case domain.TargetOrgSubtree:
		if !domain.IsOrgPath(in.TargetPath) {
			return fmt.Errorf("nhánh tổ chức không hợp lệ: %w", domain.ErrInvalidInput)
		}
		in.TargetDept = ""
	case domain.TargetDeptFunction:
		in.TargetDept = strings.TrimSpace(in.TargetDept)
		if in.TargetDept == "" {
			return fmt.Errorf("chức năng phòng ban không được rỗng: %w", domain.ErrInvalidInput)
		}
		in.TargetPath = ""
	}
	if in.ExpiresAt != nil && in.StartsAt != nil && in.ExpiresAt.Before(*in.StartsAt) {
		return fmt.Errorf("thời điểm hết hạn phải sau thời điểm bắt đầu: %w", domain.ErrInvalidInput)
	}
	return nil
}

// authorizeBroadcastScope kiểm tra quyền phát thông báo theo phạm vi nhận.
func authorizeBroadcastScope(a domain.Actor, scope, targetPath, targetDept string) error {
	switch scope {
	case domain.TargetGlobal, domain.TargetTree:
		if a.Level != 1 {
			return fmt.Errorf("chỉ System Admin mới phát được thông báo toàn hệ thống: %w", domain.ErrForbidden)
		}
		return nil
	case domain.TargetOrgSubtree:
		if !a.IsManager() {
			return fmt.Errorf("chỉ cấp quản lý mới phát được thông báo cho nhánh con: %w", domain.ErrForbidden)
		}
		if !a.CanManagePath(targetPath) {
			return fmt.Errorf("không phát được thông báo cho nhánh đó: %w", domain.ErrForbidden)
		}
		return nil
	case domain.TargetDeptFunction:
		if !a.IsManager() {
			return fmt.Errorf("chỉ cấp quản lý mới phát được thông báo theo phòng ban: %w", domain.ErrForbidden)
		}
		if targetDept != a.DepartmentFunction {
			return fmt.Errorf("chỉ phát được thông báo cho phòng ban của mình: %w", domain.ErrForbidden)
		}
		return nil
	default:
		return fmt.Errorf("phạm vi nhận không hợp lệ: %w", domain.ErrInvalidInput)
	}
}

// marshalEnvelope bọc payload thành phong bì sự kiện chuẩn của hệ thống.
func marshalEnvelope(eventID, eventType string, occurredAt time.Time, payload map[string]any) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"event_id":    eventID,
		"event_type":  eventType,
		"occurred_at": occurredAt,
		"payload":     payload,
	})
	if err != nil {
		return nil, fmt.Errorf("mã hóa sự kiện: %w", err)
	}
	return body, nil
}
