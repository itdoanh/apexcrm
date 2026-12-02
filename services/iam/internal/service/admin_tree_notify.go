package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Quản trị chính sách thông báo theo cây cho System Admin.
//
// Yêu cầu của PO (phiên 38): Admin phải "tùy chỉnh được mọi cây, mọi thông số
// như của tổng giám đốc", kể cả cấu hình thông báo.
//
// Nguyên tắc:
//   - IAM không đọc bảng của service Thông báo. Mọi thao tác đi qua cổng
//     `NotifyPolicyReader`, hiện thực bằng HTTP tới service Thông báo qua
//     credential nội bộ.
//   - `adminID` là tài khoản System Admin đang thao tác. Service Thông báo ghi
//     giá trị này vào dòng chính sách để biết ai đã cấu hình cây đó.
//   - Tầng quản trị chỉ cấu hình chính sách. Không có endpoint nào cho phép
//     Admin đọc hộp thư của nhân sự hay phát thông báo hàng loạt.

// AdminTreeNotifyPolicies đọc chính sách thông báo của một cây.
//
// `eventCode` rỗng nghĩa là đọc mọi mã sự kiện.
func (s *Service) AdminTreeNotifyPolicies(ctx context.Context, treeID int64, eventCode string) ([]NotifyPolicyRow, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return nil, err
	}
	if s.notifyPolicy == nil {
		return nil, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Thông báo: %w", domain.ErrForbidden)
	}
	rows, err := s.notifyPolicy.ListTreePolicies(ctx, treeID, strings.TrimSpace(eventCode))
	if err != nil {
		return nil, fmt.Errorf("đọc chính sách thông báo của cây: %w", err)
	}
	return rows, nil
}

// AdminSetTreeNotifyPolicy đặt chính sách thông báo cho một cây.
//
// `adminID` là tài khoản System Admin đang thao tác.
func (s *Service) AdminSetTreeNotifyPolicy(
	ctx context.Context, treeID int64, adminID string, in NotifyPolicyInput,
) (NotifyPolicyRow, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return NotifyPolicyRow{}, err
	}
	if adminID == "" {
		return NotifyPolicyRow{}, fmt.Errorf("mã tài khoản quản trị không hợp lệ: %w", domain.ErrForbidden)
	}
	if s.notifyPolicy == nil {
		return NotifyPolicyRow{}, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Thông báo: %w", domain.ErrForbidden)
	}
	row, err := s.notifyPolicy.SetTreePolicy(ctx, treeID, adminID, in)
	if err != nil {
		return NotifyPolicyRow{}, fmt.Errorf("đặt chính sách thông báo cho cây: %w", err)
	}
	return row, nil
}

// AdminDeleteTreeNotifyPolicy xoá một chính sách thông báo cấp cây.
//
// Xoá xong thì nhân sự trong cây trở về chính sách tầng cấp trên và cá nhân.
func (s *Service) AdminDeleteTreeNotifyPolicy(ctx context.Context, treeID int64, id int64) error {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return err
	}
	if id <= 0 {
		return fmt.Errorf("mã chính sách không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if s.notifyPolicy == nil {
		return fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Thông báo: %w", domain.ErrForbidden)
	}
	if err := s.notifyPolicy.DeleteTreePolicy(ctx, treeID, id); err != nil {
		return fmt.Errorf("xoá chính sách thông báo của cây: %w", err)
	}
	return nil
}
