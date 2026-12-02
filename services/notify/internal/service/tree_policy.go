package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/notify/internal/domain"
)

// Quản trị chính sách thông báo cấp cây cho System Admin.
//
// Yêu cầu của PO (phiên 38): mỗi cây có bộ cấu hình thông báo riêng, và Admin
// phải "tùy chỉnh được mọi cây, mọi thông số như của tổng giám đốc".
//
// Ranh giới:
//   - System Admin nằm ngoài cây tổ chức, nên `tree_id` được truyền tường minh.
//   - Tầng quản trị **chỉ cấu hình chính sách**, không gửi thông báo hàng loạt
//     và không đọc hộp thư của ai.
//   - Chính sách cấp cây là **tầng bổ sung** trong chuỗi phân giải 3 tầng, không
//     thay thế tầng nào. Thứ tự ưu tiên:
//     `GLOBAL_ADMIN` → `TREE` → `ORG_NODE_ANCESTOR` → `USER_PERSONAL`.
//
// Lý do cấu hình cây đứng trên cấu trên: chủ doanh nghiệp có quyền quyết định
// chính sách thông báo trong công ty mình. Nhưng cấu hình toàn hệ thống của
// System Admin vẫn thắng, vì đó là quy định chung của cả hệ thống.

// TreePolicyInput là dữ liệu đặt chính sách thông báo cấp cây.
type TreePolicyInput struct {
	// EventCode là mã sự kiện.
	EventCode string
	// IsEnabled cho biết chính sách có bật không.
	IsEnabled bool
	// Delivery là chế độ giao.
	Delivery domain.DeliveryMode
	// Channels là các kênh giao.
	Channels domain.Channels
	// LockSubordinate khóa cấp dưới trong cây không cho tự đổi.
	LockSubordinate bool
}

// ListTreePolicies đọc danh sách chính sách cấp cây.
//
// `treeID` bằng 0 nghĩa là đọc mọi cây. `eventCode` rỗng nghĩa là đọc mọi mã
// sự kiện.
func (s *Service) ListTreePolicies(ctx context.Context, treeID int64, eventCode string) ([]domain.TreePolicy, error) {
	if treeID < 0 {
		return nil, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	code := strings.TrimSpace(eventCode)
	if code != "" {
		if err := domain.ValidateEventCode(code); err != nil {
			return nil, err
		}
		code = domain.NormalizeEventCode(code)
	}
	var items []domain.TreePolicy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		items, e = tx.ListTreePolicies(ctx, treeID, code)
		return e
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// SetTreePolicy đặt chính sách thông báo cho một cây.
//
// `adminID` là tài khoản System Admin đang thao tác. Giá trị này được ghi vào
// dòng chính sách để biết ai đã cấu hình.
//
// Sự kiện bắt buộc không được tắt và không được gom tin, đúng như tầng cá nhân.
func (s *Service) SetTreePolicy(
	ctx context.Context, treeID int64, adminID string, in TreePolicyInput,
) (domain.TreePolicy, error) {
	if treeID <= 0 {
		return domain.TreePolicy{}, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if !domain.IsUUID(adminID) {
		return domain.TreePolicy{}, fmt.Errorf("mã tài khoản quản trị không hợp lệ: %w", domain.ErrForbidden)
	}
	if err := domain.ValidateEventCode(in.EventCode); err != nil {
		return domain.TreePolicy{}, err
	}
	in.EventCode = domain.NormalizeEventCode(in.EventCode)
	if _, err := domain.ParseDeliveryMode(string(in.Delivery)); err != nil {
		return domain.TreePolicy{}, err
	}

	// Sự kiện bắt buộc luôn bật và luôn giao tức thời.
	if domain.IsMandatoryEvent(in.EventCode) {
		in.IsEnabled = true
		if in.EventCode == domain.EventLeadAssignedToMe {
			in.Delivery = domain.DeliveryRealtime
			in.Channels.Sound = true
			in.Channels.InApp = true
		}
	}

	p := domain.TreePolicy{
		TreeID:           treeID,
		EventCode:        in.EventCode,
		DefinedByAdminID: adminID,
		IsEnabled:        in.IsEnabled,
		Delivery:         in.Delivery,
		Channels:         in.Channels,
		LockSubordinate:  in.LockSubordinate,
	}
	if err := domain.ValidateTreePolicy(&p); err != nil {
		return domain.TreePolicy{}, err
	}

	now := s.now()
	var saved domain.TreePolicy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		got, err := tx.UpsertTreePolicy(ctx, p, now)
		if err != nil {
			return err
		}
		saved = got
		return nil
	})
	if err != nil {
		return domain.TreePolicy{}, err
	}
	return saved, nil
}

// DeleteTreePolicy xoá một chính sách cấp cây.
//
// Xoá xong thì chính sách đó không còn hiệu lực: nhân sự trong cây trở về chính
// sách tầng cấp trên và cá nhân.
func (s *Service) DeleteTreePolicy(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("mã chính sách không hợp lệ: %w", domain.ErrInvalidInput)
	}
	return s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.DeleteTreePolicy(ctx, id)
	})
}
