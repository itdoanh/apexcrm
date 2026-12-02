package leadclient

import (
	"context"

	"github.com/apexfintech/crm/services/iam/internal/service"
)

// Adapter là hiện thực của cổng `service.LeadDataReader` dựa trên cầu nối HTTP.
//
// Tách lớp này ra khỏi `Client` để tầng service không phụ thuộc vào cấu trúc
// HTTP: use case chỉ biết cổng, còn bản dịch DTO nằm ở đây.
type Adapter struct {
	client *Client
}

// NewAdapter bọc cầu nối thành cổng cho tầng service.
func NewAdapter(c *Client) *Adapter {
	return &Adapter{client: c}
}

// ListLeads đọc một trang lead của một cây.
func (a *Adapter) ListLeads(ctx context.Context, treeID int64, status string, sourceID int64, cursor string, limit int) ([]service.LeadRow, string, error) {
	page, err := a.client.ListLeads(ctx, treeID, status, sourceID, cursor, limit)
	if err != nil {
		return nil, "", err
	}
	rows := make([]service.LeadRow, 0, len(page.Leads))
	for _, l := range page.Leads {
		rows = append(rows, service.LeadRow{
			ID:                  l.ID,
			TreeID:              l.TreeID,
			PhoneMasked:         l.PhoneMasked,
			AliasName:           l.AliasName,
			SourceCode:          l.SourceCode,
			SourceID:            l.SourceID,
			Status:              l.Status,
			OwnerUserID:         l.OwnerUserID,
			OwnerOrgPath:        l.OwnerOrgPath,
			IsInPool:            l.IsInPool,
			PoolOrgPath:         l.PoolOrgPath,
			IsConvertedCustomer: l.IsConvertedCustomer,
			IsOrphanHold:        l.IsOrphanHold,
			OrphanHoldUserID:    l.OrphanHoldUserID,
			CreatedAt:           l.CreatedAt,
			UpdatedAt:           l.UpdatedAt,
		})
	}
	return rows, page.NextCursor, nil
}

// CountLeads đếm số lead của một cây theo bộ lọc trạng thái và nguồn.
func (a *Adapter) CountLeads(ctx context.Context, treeID int64, status string, sourceID int64) (int, error) {
	return a.client.CountLeads(ctx, treeID, status, sourceID)
}

// ListCommissions đọc sổ cái hoa hồng của một cây.
func (a *Adapter) ListCommissions(ctx context.Context, treeID int64, userID, stream, period string) ([]service.CommissionRow, error) {
	entries, err := a.client.ListCommissions(ctx, treeID, userID, stream, period)
	if err != nil {
		return nil, err
	}
	rows := make([]service.CommissionRow, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, service.CommissionRow{
			ID:          e.ID,
			TreeID:      e.TreeID,
			UserID:      e.UserID,
			Stream:      e.Stream,
			Reference:   e.Reference,
			Description: e.Description,
			Amount:      e.Amount,
			Currency:    e.Currency,
			Formula:     e.Formula,
			Status:      e.Status,
			Period:      e.Period,
			OccurredAt:  e.OccurredAt,
			CreatedAt:   e.CreatedAt,
		})
	}
	return rows, nil
}

// Funnel tính số liệu phễu chuyển đổi của một cây.
func (a *Adapter) Funnel(ctx context.Context, treeID int64, sourceID int64, from, to string) (service.FunnelRow, error) {
	f, err := a.client.Funnel(ctx, treeID, sourceID, from, to)
	if err != nil {
		return service.FunnelRow{}, err
	}
	return service.FunnelRow{
		TreeID:        f.TreeID,
		TotalLeads:    f.TotalLeads,
		ReachedOut:    f.ReachedOut,
		Learned:       f.Learned,
		Deposited:     f.Deposited,
		Converted:     f.Converted,
		OpenedAccount: f.OpenedAccount,
		Traded:        f.Traded,
		TotalSpend:    f.TotalSpend,
		TotalRevenue:  f.TotalRevenue,
	}, nil
}

// ListStatuses đọc danh mục trạng thái của một cây.
func (a *Adapter) ListStatuses(ctx context.Context, treeID int64, includeInactive bool) ([]service.StatusRow, error) {
	list, err := a.client.ListStatuses(ctx, treeID, includeInactive)
	if err != nil {
		return nil, err
	}
	rows := make([]service.StatusRow, 0, len(list))
	for _, s := range list {
		rows = append(rows, toStatusRow(s))
	}
	return rows, nil
}

// CreateStatus tạo trạng thái mới trong danh mục của một cây.
func (a *Adapter) CreateStatus(ctx context.Context, treeID int64, ceoUserID string, in service.StatusInput) (service.StatusRow, error) {
	out, err := a.client.CreateStatus(ctx, treeID, ceoUserID, statusInputPayload(in))
	if err != nil {
		return service.StatusRow{}, err
	}
	return toStatusRow(out), nil
}

// UpdateStatus sửa một trạng thái trong danh mục của một cây.
func (a *Adapter) UpdateStatus(ctx context.Context, treeID int64, ceoUserID, code string, in service.StatusInput) (service.StatusRow, error) {
	out, err := a.client.UpdateStatus(ctx, treeID, ceoUserID, code, statusInputPayload(in))
	if err != nil {
		return service.StatusRow{}, err
	}
	return toStatusRow(out), nil
}

// ListSlaRules đọc danh sách luật SLA của một cây.
func (a *Adapter) ListSlaRules(ctx context.Context, treeID int64, statusCode string, includeInactive bool) ([]service.SlaRuleRow, error) {
	list, err := a.client.ListSlaRules(ctx, treeID, statusCode, includeInactive)
	if err != nil {
		return nil, err
	}
	rows := make([]service.SlaRuleRow, 0, len(list))
	for _, r := range list {
		rows = append(rows, toSlaRuleRow(r))
	}
	return rows, nil
}

// CreateSlaRule tạo luật SLA mới trong một cây.
func (a *Adapter) CreateSlaRule(ctx context.Context, treeID int64, ceoUserID string, in service.SlaRuleInput) (service.SlaRuleRow, error) {
	out, err := a.client.CreateSlaRule(ctx, treeID, ceoUserID, slaRuleInputPayload(in))
	if err != nil {
		return service.SlaRuleRow{}, err
	}
	return toSlaRuleRow(out), nil
}

// UpdateSlaRule sửa một luật SLA trong một cây.
func (a *Adapter) UpdateSlaRule(ctx context.Context, treeID int64, ceoUserID string, id int64, in service.SlaRuleInput) (service.SlaRuleRow, error) {
	out, err := a.client.UpdateSlaRule(ctx, treeID, ceoUserID, id, slaRuleInputPayload(in))
	if err != nil {
		return service.SlaRuleRow{}, err
	}
	return toSlaRuleRow(out), nil
}

// toStatusRow chuyển dữ liệu từ service Lead sang DTO của tầng service.
func toStatusRow(s Status) service.StatusRow {
	return service.StatusRow{
		ID:                 s.ID,
		Code:               s.Code,
		Name:               s.Name,
		Group:              s.Group,
		DisplayOrder:       s.DisplayOrder,
		DisplayColor:       s.DisplayColor,
		IsConversionStatus: s.IsConversionStatus,
		IsCounterStatus:    s.IsCounterStatus,
		MaxCounter:         s.MaxCounter,
		MinIntervalMinutes: s.MinIntervalMinutes,
		IsActive:           s.IsActive,
		CounterStep:        s.CounterStep,
		CounterLabel:       s.CounterLabel,
	}
}

// toSlaRuleRow chuyển dữ liệu từ service Lead sang DTO của tầng service.
func toSlaRuleRow(r SlaRule) service.SlaRuleRow {
	return service.SlaRuleRow{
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

// statusInputPayload đổi input của tầng service thành body gửi đi.
//
// Dùng bản ghi JSON với con trỏ để trường không gửi vẫn bị bỏ trống, không phải
// giá trị 0 hay chuỗi rỗng: tầng dưới phân biệt "không gửi" với "gửi giá trị".
func statusInputPayload(in service.StatusInput) map[string]any {
	out := map[string]any{}
	if in.Code != nil {
		out["code"] = *in.Code
	}
	if in.Name != nil {
		out["name"] = *in.Name
	}
	if in.Group != nil {
		out["group"] = *in.Group
	}
	if in.DisplayOrder != nil {
		out["display_order"] = *in.DisplayOrder
	}
	if in.DisplayColor != nil {
		out["display_color"] = *in.DisplayColor
	}
	if in.IsConversionStatus != nil {
		out["is_conversion_status"] = *in.IsConversionStatus
	}
	if in.IsCounterStatus != nil {
		out["is_counter_status"] = *in.IsCounterStatus
	}
	if in.MaxCounter != nil {
		out["max_counter"] = *in.MaxCounter
	}
	if in.MinIntervalMinutes != nil {
		out["min_interval_minutes"] = *in.MinIntervalMinutes
	}
	if in.IsActive != nil {
		out["is_active"] = *in.IsActive
	}
	return out
}

// slaRuleInputPayload đổi input của tầng service thành body gửi đi.
func slaRuleInputPayload(in service.SlaRuleInput) map[string]any {
	out := map[string]any{}
	if in.StatusCode != nil {
		out["status_code"] = *in.StatusCode
	}
	if in.CounterStep != nil {
		out["counter_step"] = *in.CounterStep
	}
	if in.DurationMinutes != nil {
		out["duration_minutes"] = *in.DurationMinutes
	}
	if in.BusinessHoursOnly != nil {
		out["business_hours_only"] = *in.BusinessHoursOnly
	}
	if in.Timezone != nil {
		out["timezone"] = *in.Timezone
	}
	if in.ActionType != nil {
		out["action_type"] = *in.ActionType
	}
	if in.ReturnPoolScope != nil {
		out["return_pool_scope"] = *in.ReturnPoolScope
	}
	if in.HiddenScoreDelta != nil {
		out["hidden_score_delta"] = *in.HiddenScoreDelta
	}
	if in.Priority != nil {
		out["priority"] = *in.Priority
	}
	if in.IsActive != nil {
		out["is_active"] = *in.IsActive
	}
	return out
}
