package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Đọc dữ liệu lead xuyên cây cho System Admin.
//
// Yêu cầu của PO (phiên 38): System Admin phải "xem được cả lead/data khách
// hàng và báo cáo hoa hồng" của mọi cây (quyết định #4 ở phiên 37).
//
// Nguyên tắc:
//   - System Admin nằm ngoài cây tổ chức, nên `tree_id` được truyền tường minh
//     từ đường dẫn, không lấy từ token.
//   - Admin **chỉ đọc**. Không có route nào cho Admin ghi dữ liệu khách hàng.
//   - SĐT luôn ở dạng đã che: service Lead chỉ trả cột `phone_masked`.
//   - IAM không đọc bảng của Lead. Mọi truy vấn đi qua cổng `LeadDataReader`,
//     hiện thực bằng HTTP tới service Lead.

// adminLeadPage là một trang lead kèm con trỏ trang sau.
type adminLeadPage struct {
	Leads      []LeadRow
	NextCursor string
	// Total là tổng số lead khớp bộ lọc, không phải số dòng trong trang.
	Total int
}

// AdminTreeLeads đọc một trang lead của một cây cho System Admin.
//
// `status` rỗng nghĩa là tất cả trạng thái. `sourceID` bằng 0 nghĩa là tất cả
// nguồn. `cursor` rỗng nghĩa là trang đầu.
func (s *Service) AdminTreeLeads(
	ctx context.Context, treeID int64, status string, sourceID int64, cursor string, limit int,
) (adminLeadPage, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return adminLeadPage{}, err
	}
	if s.leadData == nil {
		return adminLeadPage{}, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Lead: %w", domain.ErrForbidden)
	}
	rows, next, err := s.leadData.ListLeads(ctx, treeID, strings.TrimSpace(status), sourceID, cursor, limit)
	if err != nil {
		return adminLeadPage{}, fmt.Errorf("đọc danh sách lead của cây: %w", err)
	}
	total, err := s.leadData.CountLeads(ctx, treeID, strings.TrimSpace(status), sourceID)
	if err != nil {
		return adminLeadPage{}, fmt.Errorf("đếm lead của cây: %w", err)
	}
	return adminLeadPage{Leads: rows, NextCursor: next, Total: total}, nil
}

// AdminTreeCommissions đọc sổ cái hoa hồng của một cây cho System Admin.
func (s *Service) AdminTreeCommissions(
	ctx context.Context, treeID int64, userID, stream, period string,
) ([]CommissionRow, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return nil, err
	}
	if s.leadData == nil {
		return nil, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Lead: %w", domain.ErrForbidden)
	}
	rows, err := s.leadData.ListCommissions(ctx, treeID, strings.TrimSpace(userID), strings.TrimSpace(stream), strings.TrimSpace(period))
	if err != nil {
		return nil, fmt.Errorf("đọc sổ cái hoa hồng của cây: %w", err)
	}
	return rows, nil
}

// AdminTreeFunnel tính số liệu phễu chuyển đổi của một cây cho System Admin.
//
// `from` và `to` là mốc thời gian ISO-8601. Rỗng nghĩa là không lọc.
func (s *Service) AdminTreeFunnel(ctx context.Context, treeID int64, sourceID int64, from, to string) (FunnelRow, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return FunnelRow{}, err
	}
	if s.leadData == nil {
		return FunnelRow{}, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Lead: %w", domain.ErrForbidden)
	}
	row, err := s.leadData.Funnel(ctx, treeID, sourceID, strings.TrimSpace(from), strings.TrimSpace(to))
	if err != nil {
		return FunnelRow{}, fmt.Errorf("tính phễu chuyển đổi của cây: %w", err)
	}
	return row, nil
}
