package service

import (
	"context"
	"fmt"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Tổng quan hệ thống cho System Admin.
//
// System Admin nằm ngoài cây tổ chức kinh doanh (`yeucau.md` §2.1): quyền
// của nó là quyền hệ thống, không phụ thuộc vị trí trong cây. Vì vậy các
// hàm ở đây không nhận `Actor` của tài khoản nghiệp vụ — chúng chỉ được gọi
// từ tầng transport sau khi `requireAdminAuth` đã xác thực token quản trị.

// ListTreeOverviews đọc danh sách công ty (cây tổ chức) kèm Tổng Giám
// Đốc và số nhân sự.
//
// Đây là màn hình "quản lý mọi thứ" của System Admin: mỗi cây tổ chức là
// một công ty / khối kinh doanh độc lập do một Tổng Giám Đốc làm nút gốc.
func (s *Service) ListTreeOverviews(ctx context.Context) ([]domain.TreeOverview, error) {
	var result []domain.TreeOverview
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		list, err := tx.ListTreeOverviews(ctx)
		if err != nil {
			return err
		}
		result = list
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách công ty: %w", err)
	}
	return result, nil
}

// SystemOverviewCounts đếm số liệu toàn hệ thống.
//
// Dùng cho thẻ KPI trên bảng điều khiển System Admin.
func (s *Service) SystemOverviewCounts(ctx context.Context) (domain.SystemOverviewCounts, error) {
	var counts domain.SystemOverviewCounts
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		c, err := tx.SystemOverviewCounts(ctx)
		if err != nil {
			return err
		}
		counts = c
		return nil
	})
	if err != nil {
		return domain.SystemOverviewCounts{}, fmt.Errorf("đếm số liệu toàn hệ thống: %w", err)
	}
	return counts, nil
}
