package notifyclient

import (
	"context"

	"github.com/apexfintech/crm/services/iam/internal/service"
)

// Adapter là hiện thực của cổng `service.NotifyPolicyReader` dựa trên cầu nối HTTP.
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

// ListTreePolicies đọc chính sách thông báo của một cây.
func (a *Adapter) ListTreePolicies(ctx context.Context, treeID int64, eventCode string) ([]service.NotifyPolicyRow, error) {
	list, err := a.client.ListTreePolicies(ctx, treeID, eventCode)
	if err != nil {
		return nil, err
	}
	rows := make([]service.NotifyPolicyRow, 0, len(list))
	for _, p := range list {
		rows = append(rows, toPolicyRow(p))
	}
	return rows, nil
}

// SetTreePolicy đặt chính sách thông báo cho một cây.
func (a *Adapter) SetTreePolicy(ctx context.Context, treeID int64, adminID string, in service.NotifyPolicyInput) (service.NotifyPolicyRow, error) {
	out, err := a.client.SetTreePolicy(ctx, treeID, adminID, TreePolicyInput{
		EventCode:       in.EventCode,
		IsEnabled:       in.IsEnabled,
		DeliveryMode:    in.DeliveryMode,
		Channels:        in.Channels,
		LockSubordinate: in.LockSubordinate,
	})
	if err != nil {
		return service.NotifyPolicyRow{}, err
	}
	return toPolicyRow(out), nil
}

// DeleteTreePolicy xoá một chính sách thông báo cấp cây.
func (a *Adapter) DeleteTreePolicy(ctx context.Context, treeID int64, id int64) error {
	return a.client.DeleteTreePolicy(ctx, treeID, id)
}

// toPolicyRow chuyển dữ liệu từ service Thông báo sang DTO của tầng service.
func toPolicyRow(p TreePolicy) service.NotifyPolicyRow {
	return service.NotifyPolicyRow{
		ID:        p.ID,
		TreeID:    p.TreeID,
		EventCode: p.EventCode,
		DefinedBy: p.DefinedBy,
		IsEnabled: p.IsEnabled,
		Delivery:  p.Delivery,
		LockSub:   p.LockSub,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}
