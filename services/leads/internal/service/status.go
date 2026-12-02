package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

const (
	// actionStatusChange là hành động nhật ký khi đổi trạng thái lead.
	actionStatusChange = "DOI_TRANG_THAI"
	// actionStatusCreate là hành động nhật ký khi Admin tạo trạng thái.
	actionStatusCreate = "TAO_TRANG_THAI"
	// actionStatusUpdate là hành động nhật ký khi Admin sửa trạng thái.
	actionStatusUpdate = "SUA_TRANG_THAI"
)

// StatusInput là dữ liệu Admin gửi khi tạo hoặc sửa một trạng thái.
//
// Các trường con trỏ phân biệt "không gửi" với "gửi giá trị rỗng". Vì vậy khi sửa,
// chỉ trường khác nil mới được áp dụng.
type StatusInput struct {
	Code               *string
	Name               *string
	Group              *string
	DisplayOrder       *int
	DisplayColor       *string
	IsConversionStatus *bool
	IsCounterStatus    *bool
	MaxCounter         *int
	MinIntervalMinutes *int
	IsActive           *bool
}

// StatusView là trạng thái trả về cho người gọi.
//
// CounterStep là bậc đếm hiện tại của lead khi xem trạng thái cụ thể. Với danh sách
// trạng thái thì bậc đếm không gắn với lead nào nên luôn bằng 0.
type StatusView struct {
	ID                 int64  `json:"id"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	Group              string `json:"group"`
	DisplayOrder       int    `json:"display_order"`
	DisplayColor       string `json:"display_color"`
	IsConversionStatus bool   `json:"is_conversion_status"`
	IsCounterStatus    bool   `json:"is_counter_status"`
	MaxCounter         *int   `json:"max_counter"`
	MinIntervalMinutes int    `json:"min_interval_minutes"`
	IsActive           bool   `json:"is_active"`
	// CounterStep là bậc đếm hiện tại, dùng để hiển thị nhãn động "Lần N".
	CounterStep int `json:"counter_step"`
	// CounterLabel là nhãn đầy đủ, ví dụ "Không nghe máy - Lần 2".
	CounterLabel string `json:"counter_label"`
}

// ListStatuses trả về danh mục trạng thái của cây tổ chức của người gọi.
//
// Mỗi cây có bộ trạng thái riêng (migration 0015), nên danh mục đọc ra luôn
// thuộc cây của người gọi. `includeInactive` quyết định có trả cả trạng thái đã
// ẩn hay không; trạng thái ẩn chỉ dùng cho việc tra cứu lịch sử.
func (s *Service) ListStatuses(ctx context.Context, actor domain.Actor, includeInactive bool) ([]StatusView, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if err := requireCapability(actor, domain.CapabilityStatusRead); err != nil {
		return nil, err
	}
	var statuses []domain.Status
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		statuses, e = tx.ListStatuses(ctx, actor.TreeID, includeInactive)
		return e
	})
	if err != nil {
		return nil, err
	}
	views := make([]StatusView, 0, len(statuses))
	for _, st := range statuses {
		views = append(views, statusView(st, 0))
	}
	return views, nil
}

// CreateStatus tạo trạng thái mới trong danh mục.
//
// Chỉ quản lý cấp 1 đến 5 được tạo trạng thái. Nhân viên cấp 6 chỉ dùng trạng thái
// để ghi nhận công tác chăm sóc, không thay đổi danh mục toàn hệ thống.
func (s *Service) CreateStatus(ctx context.Context, actor domain.Actor, in StatusInput) (StatusView, error) {
	if err := actor.Authorize(); err != nil {
		return StatusView{}, err
	}
	if err := requireCapability(actor, domain.CapabilitySLAConfigure); err != nil {
		return StatusView{}, err
	}
	if actor.IsStaff() {
		return StatusView{}, fmt.Errorf("nhân viên cấp 6 không được tạo trạng thái: %w", domain.ErrForbidden)
	}
	return s.createStatus(ctx, actor, in)
}

// createStatus tạo trạng thái mới trong danh mục.
//
// Tách riêng khỏi `CreateStatus` để tầng quản trị dùng lại được: khác biệt giữa
// hai đường là kiểm tra "nhân viên cấp 6" và kiểm tra quyền theo actor, còn toàn
// bộ ràng buộc nghiệp vụ về mã trạng thái, tên, nhóm và cấu hình bộ đếm thì
// giống nhau.
func (s *Service) createStatus(ctx context.Context, actor domain.Actor, in StatusInput) (StatusView, error) {
	st := domain.Status{
		TreeID:             actor.TreeID,
		DisplayOrder:       0,
		DisplayColor:       "neutral",
		Group:              domain.StatusGroupContactAttempt,
		MinIntervalMinutes: 0,
		IsActive:           true,
		CreatedByAdminID:   actor.UserID,
	}
	if in.Code == nil || in.Name == nil {
		return StatusView{}, fmt.Errorf("cần có mã và tên trạng thái: %w", domain.ErrInvalidInput)
	}
	code := strings.TrimSpace(*in.Code)
	if err := domain.ValidateStatusCode(code); err != nil {
		return StatusView{}, err
	}
	st.Code = code
	name := strings.TrimSpace(*in.Name)
	if err := domain.ValidateStatusName(name); err != nil {
		return StatusView{}, err
	}
	st.Name = name
	if in.Group != nil {
		group := strings.TrimSpace(*in.Group)
		if err := domain.ValidateStatusGroup(group); err != nil {
			return StatusView{}, err
		}
		st.Group = group
	}
	if in.DisplayOrder != nil {
		st.DisplayOrder = *in.DisplayOrder
	}
	if in.DisplayColor != nil {
		st.DisplayColor = strings.TrimSpace(*in.DisplayColor)
	}
	if in.IsConversionStatus != nil {
		st.IsConversionStatus = *in.IsConversionStatus
	}
	if in.IsCounterStatus != nil {
		st.IsCounterStatus = *in.IsCounterStatus
	}
	if in.MaxCounter != nil {
		v := *in.MaxCounter
		st.MaxCounter = &v
	}
	if in.MinIntervalMinutes != nil {
		st.MinIntervalMinutes = *in.MinIntervalMinutes
	}
	if in.IsActive != nil {
		st.IsActive = *in.IsActive
	}
	if err := domain.ValidateCounterConfig(st.IsCounterStatus, st.MaxCounter, st.MinIntervalMinutes); err != nil {
		return StatusView{}, err
	}
	now := s.now()
	st.CreatedAt = now
	st.UpdatedAt = now

	var created domain.Status
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		created, e = tx.InsertStatus(ctx, st)
		if e != nil {
			return e
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      "",
			ActorUserID: actor.UserID,
			Action:      actionStatusCreate,
			Detail:      map[string]any{"status_code": created.Code, "status_name": created.Name},
			CreatedAt:   now,
		}); err != nil {
			return err
		}
		return s.emitAudit(ctx, tx, EventAuditStatusCreated, actor, 0,
			actionStatusCreate, domain.ResourceTypeStatus, created.Code, nil, statusAuditState(created))
	})
	if err != nil {
		return StatusView{}, err
	}
	return statusView(created, 0), nil
}

// UpdateStatus sửa một trạng thái. Chỉ trường khác nil mới được áp dụng.
func (s *Service) UpdateStatus(ctx context.Context, actor domain.Actor, code string, in StatusInput) (StatusView, error) {
	if err := actor.Authorize(); err != nil {
		return StatusView{}, err
	}
	if err := requireCapability(actor, domain.CapabilitySLAConfigure); err != nil {
		return StatusView{}, err
	}
	if actor.IsStaff() {
		return StatusView{}, fmt.Errorf("nhân viên cấp 6 không được sửa trạng thái: %w", domain.ErrForbidden)
	}
	return s.updateStatus(ctx, actor, code, in)
}

// updateStatus sửa một trạng thái theo mã.
//
// Tách riêng khỏi `UpdateStatus` để tầng quản trị dùng lại được. Toàn bộ ràng
// buộc nghiệp vụ về mã trạng thái, tên, nhóm và cấu hình bộ đếm nằm ở đây.
func (s *Service) updateStatus(ctx context.Context, actor domain.Actor, code string, in StatusInput) (StatusView, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return StatusView{}, fmt.Errorf("mã trạng thái không được để trống: %w", domain.ErrInvalidInput)
	}
	now := s.now()
	var updated domain.Status
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		st, err := tx.GetStatusByCode(ctx, actor.TreeID, code, true)
		if err != nil {
			return err
		}
		if in.Name != nil {
			name := strings.TrimSpace(*in.Name)
			if err := domain.ValidateStatusName(name); err != nil {
				return err
			}
			st.Name = name
		}
		if in.Group != nil {
			group := strings.TrimSpace(*in.Group)
			if err := domain.ValidateStatusGroup(group); err != nil {
				return err
			}
			st.Group = group
		}
		if in.DisplayOrder != nil {
			st.DisplayOrder = *in.DisplayOrder
		}
		if in.DisplayColor != nil {
			st.DisplayColor = strings.TrimSpace(*in.DisplayColor)
		}
		if in.IsConversionStatus != nil {
			st.IsConversionStatus = *in.IsConversionStatus
		}
		if in.IsCounterStatus != nil {
			st.IsCounterStatus = *in.IsCounterStatus
		}
		if in.MaxCounter != nil {
			v := *in.MaxCounter
			st.MaxCounter = &v
		}
		if in.MinIntervalMinutes != nil {
			st.MinIntervalMinutes = *in.MinIntervalMinutes
		}
		if in.IsActive != nil {
			st.IsActive = *in.IsActive
		}
		if err := domain.ValidateCounterConfig(st.IsCounterStatus, st.MaxCounter, st.MinIntervalMinutes); err != nil {
			return err
		}
		st.UpdatedAt = now
		before := statusAuditState(st)
		updated, err = tx.UpdateStatus(ctx, st)
		if err != nil {
			return err
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      "",
			ActorUserID: actor.UserID,
			Action:      actionStatusUpdate,
			Detail:      map[string]any{"status_code": st.Code, "status_name": st.Name},
			CreatedAt:   now,
		}); err != nil {
			return err
		}
		return s.emitAudit(ctx, tx, EventAuditStatusUpdated, actor, 0,
			actionStatusUpdate, domain.ResourceTypeStatus, updated.Code, before, statusAuditState(updated))
	})
	if err != nil {
		return StatusView{}, err
	}
	return statusView(updated, 0), nil
}

// ChangeStatus đổi trạng thái của một lead, kèm cơ chế đếm "Không nghe máy".
//
// Khi trạng thái đích là trạng thái đếm, hệ thống tự tính bậc đếm tiếp theo và
// trả về nhãn động "Không nghe máy - Lần N" (`yeucau.md` §3.4.B). Nếu người dùng
// bấm quá sớm so với khoảng cách tối thiểu Admin cấu hình thì bị từ chối, đây là
// cơ chế chống gian lận.
func (s *Service) ChangeStatus(ctx context.Context, actor domain.Actor, id string, statusCode string) (StatusChangeView, error) {
	if err := actor.Authorize(); err != nil {
		return StatusChangeView{}, err
	}
	if err := domain.ValidateID(id); err != nil {
		return StatusChangeView{}, err
	}
	statusCode = strings.TrimSpace(statusCode)
	if err := domain.ValidateStatusCode(statusCode); err != nil {
		return StatusChangeView{}, err
	}

	now := s.now()
	var view StatusChangeView
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		lead, err := tx.GetLead(ctx, actor.TreeID, id, true)
		if err != nil {
			return err
		}
		if !actor.CanAccess(lead) {
			return fmt.Errorf("lead không thuộc phạmvi: %w", domain.ErrNotFound)
		}
		status, err := tx.GetStatusByCode(ctx, actor.TreeID, statusCode, false)
		if err != nil {
			return err
		}
		if !status.IsActive {
			return fmt.Errorf("trạng thái %s đã bị ẩn: %w", status.Code, domain.ErrConflict)
		}

		fromStatus := lead.Status
		beforeState := leadAuditState(lead)
		counterStep := 0
		if status.IsCounterStatus {
			state := domain.CounterState{
				Count:         lead.NoAnswerCount,
				LastCounterAt: lead.LastCounterAt,
			}
			step, err := domain.NextCounterStep(status, state, now)
			if err != nil {
				return err
			}
			counterStep = step
			lead.NoAnswerCount = step
			lead.LastCounterAt = &now
		} else {
			// Rời khỏi trạng thái đếm thì bộ đếm của chu kỳ sở hữu hiện tại kết thúc.
			// Chu kỳ mới bắt đầu khi lead đổi chủ sở hữu.
			lead.NoAnswerCount = 0
			lead.LastCounterAt = nil
		}

		lead.Status = status.Code
		// `status_version` tăng mỗi lần đổi trạng thái để worker SLA không bắn
		// nhầm cảnh báo cho trạng thái cũ (`yeucau.md` §3.4.A).
		lead.StatusVersion++
		expected := lead.Version
		lead.Version++
		lead.UpdatedAt = now
		if err := tx.UpdateLead(ctx, lead, expected); err != nil {
			return err
		}

		detail := map[string]any{
			"from_status": fromStatus,
			"to_status":   status.Code,
		}
		if counterStep > 0 {
			detail["counter_step"] = counterStep
			detail["counter_label"] = domain.CounterLabel(status.Name, counterStep)
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      lead.ID,
			ActorUserID: actor.UserID,
			Action:      actionStatusChange,
			Detail:      detail,
			CreatedAt:   now,
		}); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, EventLeadUpdated, lead, []string{"status"}); err != nil {
			return err
		}
		if err := s.emitAudit(ctx, tx, EventAuditStatusChanged, actor, lead.TreeID,
			actionStatusChange, domain.ResourceTypeLead, lead.ID, beforeState, leadAuditState(lead)); err != nil {
			return err
		}
		view = StatusChangeView{
			LeadID:        lead.ID,
			StatusCode:    status.Code,
			StatusName:    status.Name,
			CounterStep:   counterStep,
			CounterLabel:  domain.CounterLabel(status.Name, counterStep),
			StatusVersion: lead.StatusVersion,
		}
		return nil
	})
	if err != nil {
		return StatusChangeView{}, err
	}
	return view, nil
}

// StatusChangeView là kết quả đổi trạng thái của một lead.
type StatusChangeView struct {
	LeadID string `json:"lead_id"`
	// StatusCode là mã trạng thái sau khi đổi.
	StatusCode string `json:"status_code"`
	// StatusName là tên trạng thái sau khi đổi.
	StatusName string `json:"status_name"`
	// CounterStep là bậc đếm hiện tại, bằng 0 nếu trạng thái không đếm.
	CounterStep int `json:"counter_step"`
	// CounterLabel là nhãn động hiển thị, ví dụ "Không nghe máy - Lần 2".
	CounterLabel string `json:"counter_label"`
	// StatusVersion là phiên bản trạng thái sau khi đổi.
	StatusVersion int `json:"status_version"`
}

// GetStatus đọc một trạng thái theo mã.
func (s *Service) GetStatus(ctx context.Context, actor domain.Actor, code string) (StatusView, error) {
	if err := actor.Authorize(); err != nil {
		return StatusView{}, err
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return StatusView{}, fmt.Errorf("mã trạng thái không được để trống: %w", domain.ErrInvalidInput)
	}
	var st domain.Status
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		st, e = tx.GetStatusByCode(ctx, actor.TreeID, code, false)
		return e
	})
	if err != nil {
		return StatusView{}, err
	}
	return statusView(st, 0), nil
}

// statusAuditState chụp lại trạng thái của một trạng thái trong danh mục.
func statusAuditState(st domain.Status) map[string]any {
	maxCounter := any(nil)
	if st.MaxCounter != nil {
		maxCounter = *st.MaxCounter
	}
	return map[string]any{
		"code":                 st.Code,
		"name":                 st.Name,
		"group":                st.Group,
		"display_order":        st.DisplayOrder,
		"display_color":        st.DisplayColor,
		"is_conversion_status": st.IsConversionStatus,
		"is_counter_status":    st.IsCounterStatus,
		"max_counter":          maxCounter,
		"min_interval_minutes": st.MinIntervalMinutes,
		"is_active":            st.IsActive,
	}
}

// statusView chuyển trạng thái thành DTO trả về, kèm nhãn đếm động.
func statusView(st domain.Status, counterStep int) StatusView {
	return StatusView{
		ID:                 st.ID,
		Code:               st.Code,
		Name:               st.Name,
		Group:              st.Group,
		DisplayOrder:       st.DisplayOrder,
		DisplayColor:       st.DisplayColor,
		IsConversionStatus: st.IsConversionStatus,
		IsCounterStatus:    st.IsCounterStatus,
		MaxCounter:         st.MaxCounter,
		MinIntervalMinutes: st.MinIntervalMinutes,
		IsActive:           st.IsActive,
		CounterStep:        counterStep,
		CounterLabel:       domain.CounterLabel(st.Name, counterStep),
	}
}

// SeedDefaultStatuses chèn danh mục trạng thái mặc định vào cây của người gọi.
//
// Danh mục mặc định lấy từ `yeucau.md` §3.4.B. Hàm chạy khi khởi động dịch vụ và
// không ghi đè trạng thái đã có, nên Admin tùy chỉnh vẫn được giữ nguyên.
//
// Khi khởi động, người gọi là `SystemActor()` nên danh mục được chèn vào cây mẫu
// (cây 0). Mỗi cây thật nhận bản sao qua `SyncTreeCatalog`.
func (s *Service) SeedDefaultStatuses(ctx context.Context, actor domain.Actor) (int, error) {
	if err := actor.Authorize(); err != nil {
		return 0, err
	}
	now := s.now()
	created := 0
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		for _, st := range defaultStatuses(actor.UserID, now) {
			st.TreeID = actor.TreeID
			existing, err := tx.GetStatusByCode(ctx, actor.TreeID, st.Code, false)
			if err == nil && existing.ID != 0 {
				continue
			}
			if err != nil && !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			if _, err := tx.InsertStatus(ctx, st); err != nil {
				// Trạng thái đã tồn tại thì bỏ qua, không báo lỗi cả lô.
				if errors.Is(err, domain.ErrConflict) {
					continue
				}
				return err
			}
			created++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return created, nil
}

// SeedDefaultSlaRules chèn các luật SLA mặc định nếu chưa có luật nào cho trạng
// thái tương ứng.
//
// Danh mục luật mặc định lấy từ ví dụ thực tế trong `yeucau.md` §3.4.C:
//   - Luật 1: `Đang chăm sóc` > 7 ngày không cập nhật → cảnh báo Sales và Trưởng nhóm.
//   - Luật 2: `Không nghe máy` > 1 giờ không cập nhật → nhắc gọi lại;
//     > 24 giờ không cập nhật → tự động thu hồi đẩy về Kho Nhóm.
//
// Hàm chạy khi khởi động dịch vụ và không ghi đè luật đã có, nên cấu hình của
// Admin vẫn được giữ nguyên.
func (s *Service) SeedDefaultSlaRules(ctx context.Context, actor domain.Actor) (int, error) {
	if err := actor.Authorize(); err != nil {
		return 0, err
	}
	now := s.now()
	created := 0
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		for _, rule := range defaultSlaRules(actor.UserID, now) {
			rule.TreeID = actor.TreeID
			existing, err := tx.ListSlaRules(ctx, actor.TreeID, rule.StatusCode, true)
			if err != nil {
				return err
			}
			// Trạng thái đã có luật rồi thì không chèn thêm, để Admin toàn quyền
			// cấu hình một chỗ.
			if len(existing) > 0 {
				continue
			}
			if _, err := tx.InsertSlaRule(ctx, rule); err != nil {
				return err
			}
			created++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return created, nil
}

// defaultSlaRules là danh mục luật SLA mặc định theo `yeucau.md` §3.4.C.
func defaultSlaRules(adminID string, now time.Time) []domain.SlaRule {
	// 7 ngày = 7 * 24 * 60 phút.
	phut_7_ngay := 7 * 24 * 60
	return []domain.SlaRule{
		{
			// Luật 1a: `Đang chăm sóc` quá 7 ngày không cập nhật, cảnh báo Sales.
			StatusCode: "DANG_CHAM_SOC", DurationMinutes: phut_7_ngay,
			Timezone: domain.SLADefaultTimezone, ActionType: domain.SLAActionNotifyOwner,
			Priority: 100, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now,
		},
		{
			// Luật 1b: `Đang chăm sóc` quá 7 ngày không cập nhật, cảnh báo Trưởng nhóm.
			StatusCode: "DANG_CHAM_SOC", DurationMinutes: phut_7_ngay,
			Timezone: domain.SLADefaultTimezone, ActionType: domain.SLAActionNotifyManager,
			Priority: 110, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now,
		},
		{
			// Luật 2a: `Không nghe máy` quá 1 giờ không cập nhật, nhắc gọi lại.
			StatusCode: "KHONG_NGHE_MAY", DurationMinutes: 60,
			Timezone: domain.SLADefaultTimezone, ActionType: domain.SLAActionNotifyOwner,
			Priority: 100, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now,
		},
		{
			// Luật 2b: `Không nghe máy` quá 24 giờ không cập nhật, tự thu hồi về
			// Kho Nhóm.
			StatusCode: "KHONG_NGHE_MAY", DurationMinutes: 24 * 60,
			Timezone: domain.SLADefaultTimezone, ActionType: domain.SLAActionAutoReturnToPool,
			ReturnPoolScope: domain.SLAReturnScopeTeam,
			Priority:        110, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now,
		},
	}
}

// defaultStatuses là danh mục trạng thái mặc định theo `yeucau.md` §3.4.B.
//
// Trạng thái đếm "Không nghe máy" có trần 3 lần và khoảng cách tối thiểu 30 phút
// giữa hai lần bấm, đúng như ví dụ chống gian lận trong tài liệu.
func defaultStatuses(adminID string, now time.Time) []domain.Status {
	maxCounter := domain.CounterStatusMaxCounterMặcĐịnh
	minInterval := 30
	return []domain.Status{
		{Code: "MOI_TIEP_NHAN", Name: "Mới tiếp nhận", Group: domain.StatusGroupContactAttempt, DisplayOrder: 10, DisplayColor: "info", IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "DANG_LIEN_HE", Name: "Đang liên hệ", Group: domain.StatusGroupContactAttempt, DisplayOrder: 20, DisplayColor: "info", IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "DANG_CHAM_SOC", Name: "Đang chăm sóc", Group: domain.StatusGroupContactAttempt, DisplayOrder: 30, DisplayColor: "warning", IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "KHONG_NGHE_MAY", Name: "Không nghe máy", Group: domain.StatusGroupContactAttempt, DisplayOrder: 40, DisplayColor: "danger", IsCounterStatus: true, MaxCounter: &maxCounter, MinIntervalMinutes: minInterval, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "KHONG_QUAN_TAM", Name: "Không quan tâm", Group: domain.StatusGroupQualification, DisplayOrder: 50, DisplayColor: "neutral", IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "SO_SAI", Name: "Số sai", Group: domain.StatusGroupQualification, DisplayOrder: 60, DisplayColor: "neutral", IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		// Trạng thái data đang nằm trong hộp thư chờ chia thủ công.
		//
		// `docs/03-data-distribution-engine.md` §3.3: khi chính sách phân bổ
		// của một nút ở chế độ `MANUAL`, data dừng lại hộp thư đến của cấp đó và
		// chờ quản lý chọn người nhận. Trạng thái này cho giao diện biết data
		// đang chờ ai, đồng thời ngăn data đó bị tính như đang được chăm sóc.
		//
		// Thứ tự hiển thị đặt giữa "Mới tiếp nhận" và "Đang liên hệ": data
		// mới đến nhưng chưa có người nhận.
		{Code: domain.StatusPendingManualDistribution, Name: "Chờ chia thủ công", Group: domain.StatusGroupContactAttempt, DisplayOrder: 15, DisplayColor: "warning", IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now}, {Code: "DA_DANG_KY_BMDTHH", Name: "Đã đăng ký BMDTHH", Group: domain.StatusGroupQualification, DisplayOrder: 70, DisplayColor: "success", IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "DA_HOC_BMDTHH", Name: "Đã học BMDTHH", Group: domain.StatusGroupQualification, DisplayOrder: 80, DisplayColor: "success", IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "DA_COC_KHOA_CHUYEN_SAU", Name: "Đã cọc khóa học chuyên sâu", Group: domain.StatusGroupConversion, DisplayOrder: 90, DisplayColor: "success", IsConversionStatus: true, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "DA_MUA_KHOA_CHUYEN_SAU", Name: "Đã mua khóa học chuyên sâu", Group: domain.StatusGroupConversion, DisplayOrder: 100, DisplayColor: "success", IsConversionStatus: true, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "DA_NAP_TIEN", Name: "Đã nạp tiền", Group: domain.StatusGroupConversion, DisplayOrder: 110, DisplayColor: "success", IsConversionStatus: true, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		{Code: "DANG_GIAO_DICH", Name: "Đang giao dịch", Group: domain.StatusGroupConversion, DisplayOrder: 120, DisplayColor: "warning", IsConversionStatus: true, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
		// Trạng thái cuối của lead đã chuyển đổi thành khách hàng.
		//
		// Lead chuyển đổi rời khỏi Danh sách Data thô và sang Danh sách Khách
		// hàng (`yeucau.md` §3.4.D), nên phải có mã trạng thái riêng. Mã này
		// thuộc nhóm CONVERSION vì nó là trạng thái đã đạt được điều kiện tài
		// chính. Cần có trong danh mục để giao diện hiện tên và màu thay vì mã
		// thô, và để phễu chuyển đổi không rơi mất bước này.
		{Code: StatusConverted, Name: "Đã chuyển đổi khách hàng", Group: domain.StatusGroupConversion, DisplayOrder: 200, DisplayColor: "success", IsConversionStatus: true, IsActive: true, CreatedByAdminID: adminID, CreatedAt: now, UpdatedAt: now},
	}
}
