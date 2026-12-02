package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

const (
	// actionSlaRuleCreate là hành động nhật ký khi quản trị viên tạo luật SLA.
	actionSlaRuleCreate = "TAO_LUAT_SLA"
	// actionSlaRuleUpdate là hành động nhật ký khi quản trị viên sửa luật SLA.
	actionSlaRuleUpdate = "SUA_LUAT_SLA"
)

// SlaRuleInput là dữ liệu quản trị viên gửi khi tạo hoặc sửa luật SLA.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị rỗng". Khi sửa, chỉ
// trường khác nil mới được áp dụng.
type SlaRuleInput struct {
	StatusCode        *string
	CounterStep       *int
	DurationMinutes   *int
	BusinessHoursOnly *bool
	Timezone          *string
	ActionType        *string
	ReturnPoolScope   *string
	HiddenScoreDelta  *int
	Priority          *int
	IsActive          *bool
}

// SlaRuleView là luật SLA trả về cho người gọi.
type SlaRuleView struct {
	ID                int64  `json:"id"`
	StatusCode        string `json:"status_code"`
	CounterStep       *int   `json:"counter_step"`
	DurationMinutes   int    `json:"duration_minutes"`
	BusinessHoursOnly bool   `json:"business_hours_only"`
	Timezone          string `json:"timezone"`
	ActionType        string `json:"action_type"`
	ReturnPoolScope   string `json:"return_pool_scope"`
	HiddenScoreDelta  *int   `json:"hidden_score_delta"`
	Priority          int    `json:"priority"`
	IsActive          bool   `json:"is_active"`
}

// ListSlaRules trả về danh sách luật SLA.
//
// Đọc thì mọi người dùng đã xác thực đều được, vì luật SLA có hiệu lực toàn hệ
// thống và màn hình cấu hình cần hiển thị cho người quản lý. `statusCode` rỗng
// nghĩa là trả tất cả.
func (s *Service) ListSlaRules(ctx context.Context, actor domain.Actor, statusCode string, includeInactive bool) ([]SlaRuleView, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if err := requireCapability(actor, domain.CapabilityStatusRead); err != nil {
		return nil, err
	}
	code := strings.TrimSpace(statusCode)
	if code != "" {
		if err := domain.ValidateStatusCode(code); err != nil {
			return nil, err
		}
	}
	var rules []domain.SlaRule
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		rules, e = tx.ListSlaRules(ctx, actor.TreeID, code, includeInactive)
		return e
	})
	if err != nil {
		return nil, err
	}
	views := make([]SlaRuleView, 0, len(rules))
	for _, r := range rules {
		views = append(views, slaRuleView(r))
	}
	return views, nil
}

// CreateSlaRule tạo luật SLA mới.
//
// Chỉ quản lý cấp 1 đến 5 được cấu hình luật SLA, vì luật tác động tới toàn hệ
// thống. Nhân viên cấp 6 không có quyền này.
func (s *Service) CreateSlaRule(ctx context.Context, actor domain.Actor, in SlaRuleInput) (SlaRuleView, error) {
	if err := actor.Authorize(); err != nil {
		return SlaRuleView{}, err
	}
	if err := requireCapability(actor, domain.CapabilitySLAConfigure); err != nil {
		return SlaRuleView{}, err
	}
	if actor.IsStaff() {
		return SlaRuleView{}, fmt.Errorf("nhân viên cấp 6 không được cấu hình luật SLA: %w", domain.ErrForbidden)
	}
	return s.createSlaRule(ctx, actor, in)
}

// createSlaRule tạo luật SLA mới.
//
// Tách riêng khỏi `CreateSlaRule` để tầng quản trị dùng lại được: toàn bộ ràng
// buộc nghiệp vụ về mã trạng thái, loại hành động, thời lượng và tham số hành
// động nằm ở đây.
func (s *Service) createSlaRule(ctx context.Context, actor domain.Actor, in SlaRuleInput) (SlaRuleView, error) {
	if in.StatusCode == nil || in.ActionType == nil || in.DurationMinutes == nil {
		return SlaRuleView{}, fmt.Errorf("cần có mã trạng thái, loại hành động và thời lượng: %w", domain.ErrInvalidInput)
	}
	rule := domain.SlaRule{
		TreeID:           actor.TreeID,
		Timezone:         domain.SLADefaultTimezone,
		Priority:         100,
		IsActive:         true,
		CreatedByAdminID: actor.UserID,
	}
	code := strings.TrimSpace(*in.StatusCode)
	if err := domain.ValidateStatusCode(code); err != nil {
		return SlaRuleView{}, err
	}
	rule.StatusCode = code
	actionType := strings.TrimSpace(*in.ActionType)
	if err := domain.ValidateSLAActionType(actionType); err != nil {
		return SlaRuleView{}, err
	}
	rule.ActionType = actionType
	if *in.DurationMinutes <= 0 {
		return SlaRuleView{}, fmt.Errorf("thời lượng phải lớn hơn 0 phút: %w", domain.ErrInvalidInput)
	}
	rule.DurationMinutes = *in.DurationMinutes
	if in.CounterStep != nil {
		if *in.CounterStep <= 0 {
			return SlaRuleView{}, fmt.Errorf("bậc đếm phải lớn hơn 0: %w", domain.ErrInvalidInput)
		}
		v := *in.CounterStep
		rule.CounterStep = &v
	}
	if in.BusinessHoursOnly != nil {
		rule.BusinessHoursOnly = *in.BusinessHoursOnly
	}
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if err := domain.ValidateSLATimezone(tz); err != nil {
			return SlaRuleView{}, err
		}
		rule.Timezone = tz
	}
	if in.ReturnPoolScope != nil {
		scope := strings.TrimSpace(*in.ReturnPoolScope)
		if scope != "" {
			if err := domain.ValidateSLAReturnScope(scope); err != nil {
				return SlaRuleView{}, err
			}
		}
		rule.ReturnPoolScope = scope
	}
	if in.HiddenScoreDelta != nil {
		v := *in.HiddenScoreDelta
		rule.HiddenScoreDelta = &v
	}
	if in.Priority != nil {
		rule.Priority = *in.Priority
	}
	if in.IsActive != nil {
		rule.IsActive = *in.IsActive
	}
	if err := domain.ValidateSLAParams(rule.ActionType, rule.ReturnPoolScope, rule.HiddenScoreDelta); err != nil {
		return SlaRuleView{}, err
	}
	now := s.now()
	rule.CreatedAt = now
	rule.UpdatedAt = now

	var created domain.SlaRule
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		// Mã trạng thái phải tồn tại trong danh mục của cây này, nếu không thì
		// luật sẽ không bao giờ kích hoạt.
		if _, err := tx.GetStatusByCode(ctx, actor.TreeID, rule.StatusCode, false); err != nil {
			return err
		}
		var e error
		created, e = tx.InsertSlaRule(ctx, rule)
		if e != nil {
			return e
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      "",
			ActorUserID: actor.UserID,
			Action:      actionSlaRuleCreate,
			Detail: map[string]any{
				"rule_id":     created.ID,
				"status_code": created.StatusCode,
				"action_type": created.ActionType,
				"duration":    created.DurationMinutes,
			},
			CreatedAt: now,
		}); err != nil {
			return err
		}
		return s.emitAudit(ctx, tx, EventAuditSlaRuleCreated, actor, 0,
			actionSlaRuleCreate, domain.ResourceTypeSlaRule, strconv.FormatInt(created.ID, 10),
			nil, slaRuleAuditState(created))
	})
	if err != nil {
		return SlaRuleView{}, err
	}
	return slaRuleView(created), nil
}

// UpdateSlaRule sửa một luật SLA. Chỉ trường khác nil mới được áp dụng.
func (s *Service) UpdateSlaRule(ctx context.Context, actor domain.Actor, id int64, in SlaRuleInput) (SlaRuleView, error) {
	if err := actor.Authorize(); err != nil {
		return SlaRuleView{}, err
	}
	if err := requireCapability(actor, domain.CapabilitySLAConfigure); err != nil {
		return SlaRuleView{}, err
	}
	if actor.IsStaff() {
		return SlaRuleView{}, fmt.Errorf("nhân viên cấp 6 không được cấu hình luật SLA: %w", domain.ErrForbidden)
	}
	return s.updateSlaRule(ctx, actor, id, in)
}

// updateSlaRule sửa một luật SLA theo id.
//
// Tách riêng khỏi `UpdateSlaRule` để tầng quản trị dùng lại được.
func (s *Service) updateSlaRule(ctx context.Context, actor domain.Actor, id int64, in SlaRuleInput) (SlaRuleView, error) {
	if id <= 0 {
		return SlaRuleView{}, fmt.Errorf("mã luật SLA không hợp lệ: %w", domain.ErrInvalidInput)
	}
	now := s.now()
	var updated domain.SlaRule
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		rule, err := tx.GetSlaRule(ctx, id, true)
		if err != nil {
			return err
		}
		if in.StatusCode != nil {
			code := strings.TrimSpace(*in.StatusCode)
			if err := domain.ValidateStatusCode(code); err != nil {
				return err
			}
			rule.StatusCode = code
		}
		if in.ActionType != nil {
			actionType := strings.TrimSpace(*in.ActionType)
			if err := domain.ValidateSLAActionType(actionType); err != nil {
				return err
			}
			rule.ActionType = actionType
		}
		if in.DurationMinutes != nil {
			if *in.DurationMinutes <= 0 {
				return fmt.Errorf("thời lượng phải lớn hơn 0 phút: %w", domain.ErrInvalidInput)
			}
			rule.DurationMinutes = *in.DurationMinutes
		}
		if in.CounterStep != nil {
			if *in.CounterStep <= 0 {
				return fmt.Errorf("bậc đếm phải lớn hơn 0: %w", domain.ErrInvalidInput)
			}
			v := *in.CounterStep
			rule.CounterStep = &v
		}
		if in.BusinessHoursOnly != nil {
			rule.BusinessHoursOnly = *in.BusinessHoursOnly
		}
		if in.Timezone != nil {
			tz := strings.TrimSpace(*in.Timezone)
			if err := domain.ValidateSLATimezone(tz); err != nil {
				return err
			}
			rule.Timezone = tz
		}
		if in.ReturnPoolScope != nil {
			scope := strings.TrimSpace(*in.ReturnPoolScope)
			if scope != "" {
				if err := domain.ValidateSLAReturnScope(scope); err != nil {
					return err
				}
			}
			rule.ReturnPoolScope = scope
		}
		if in.HiddenScoreDelta != nil {
			v := *in.HiddenScoreDelta
			rule.HiddenScoreDelta = &v
		}
		if in.Priority != nil {
			rule.Priority = *in.Priority
		}
		if in.IsActive != nil {
			rule.IsActive = *in.IsActive
		}
		if err := domain.ValidateSLAParams(rule.ActionType, rule.ReturnPoolScope, rule.HiddenScoreDelta); err != nil {
			return err
		}
		rule.UpdatedAt = now
		before := slaRuleAuditState(rule)
		updated, err = tx.UpdateSlaRule(ctx, rule)
		if err != nil {
			return err
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      "",
			ActorUserID: actor.UserID,
			Action:      actionSlaRuleUpdate,
			Detail: map[string]any{
				"rule_id":     updated.ID,
				"status_code": updated.StatusCode,
				"action_type": updated.ActionType,
				"duration":    updated.DurationMinutes,
			},
			CreatedAt: now,
		}); err != nil {
			return err
		}
		return s.emitAudit(ctx, tx, EventAuditSlaRuleUpdated, actor, 0,
			actionSlaRuleUpdate, domain.ResourceTypeSlaRule, strconv.FormatInt(updated.ID, 10),
			before, slaRuleAuditState(updated))
	})
	if err != nil {
		return SlaRuleView{}, err
	}
	return slaRuleView(updated), nil
}

// slaRuleAuditState chụp lại trạng thái của một luật SLA.
func slaRuleAuditState(r domain.SlaRule) map[string]any {
	counterStep := any(nil)
	if r.CounterStep != nil {
		counterStep = *r.CounterStep
	}
	hiddenScoreDelta := any(nil)
	if r.HiddenScoreDelta != nil {
		hiddenScoreDelta = *r.HiddenScoreDelta
	}
	return map[string]any{
		"id":                  r.ID,
		"status_code":         r.StatusCode,
		"counter_step":        counterStep,
		"duration_minutes":    r.DurationMinutes,
		"business_hours_only": r.BusinessHoursOnly,
		"timezone":            r.Timezone,
		"action_type":         r.ActionType,
		"return_pool_scope":   r.ReturnPoolScope,
		"hidden_score_delta":  hiddenScoreDelta,
		"priority":            r.Priority,
		"is_active":           r.IsActive,
	}
}

// slaRuleView chuyển luật SLA thành DTO trả về.
func slaRuleView(r domain.SlaRule) SlaRuleView {
	return SlaRuleView{
		ID:                r.ID,
		StatusCode:        r.StatusCode,
		CounterStep:       r.CounterStep,
		DurationMinutes:   r.DurationMinutes,
		BusinessHoursOnly: r.BusinessHoursOnly,
		Timezone:          r.Timezone,
		ActionType:        r.ActionType,
		ReturnPoolScope:   r.ReturnPoolScope,
		HiddenScoreDelta:  r.HiddenScoreDelta,
		Priority:          r.Priority,
		IsActive:          r.IsActive,
	}
}
