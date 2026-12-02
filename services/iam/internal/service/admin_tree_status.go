package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// Quản trị trạng thái và luật SLA theo cây cho System Admin.
//
// Yêu cầu của PO (phiên 37 và 38): mỗi cây có bộ trạng thái và luật SLA riêng,
// và Admin phải "tùy chỉnh được mọi cây, mọi thông số như của tổng giám đốc".
//
// Nguyên tắc:
//   - IAM không đọc bảng của Lead. Mọi thao tác đi qua cổng `LeadDataReader`,
//     hiện thực bằng HTTP tới service Lead qua credential nội bộ.
//   - Cột "người đặt cấu hình" của Lead là khoá ngoại tới bảng `users` của IAM.
//     System Admin nằm ngoài cây tổ chức và không có mã hồ sơ ở đó, nên IAM tra
//     cứu mã Tổng Giám Đốc của cây đích rồi truyền xuống. Nhờ vậy dữ liệu vẫn
//     hợp lệ về ràng buộc, còn nhật ký kiểm toán của Lead vẫn ghi `admin_id`
//     là tài khoản quản trị thật.
//   - Sửa danh mục trạng thái **không** đổi trạng thái của lead đang chạy: lead
//     giữ nguyên mã trạng thái của nó.

// AdminTreeStatuses đọc danh mục trạng thái của một cây.
//
// `includeInactive` quyết định có trả cả trạng thái đã ẩn hay không.
func (s *Service) AdminTreeStatuses(ctx context.Context, treeID int64, includeInactive bool) ([]StatusRow, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return nil, err
	}
	if s.leadData == nil {
		return nil, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Lead: %w", domain.ErrForbidden)
	}
	rows, err := s.leadData.ListStatuses(ctx, treeID, includeInactive)
	if err != nil {
		return nil, fmt.Errorf("đọc danh mục trạng thái của cây: %w", err)
	}
	return rows, nil
}

// AdminCreateTreeStatus tạo trạng thái mới trong danh mục của một cây.
func (s *Service) AdminCreateTreeStatus(ctx context.Context, treeID int64, in StatusInput) (StatusRow, error) {
	ceo, err := s.treeRootCEO(ctx, treeID)
	if err != nil {
		return StatusRow{}, err
	}
	if s.leadData == nil {
		return StatusRow{}, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Lead: %w", domain.ErrForbidden)
	}
	row, err := s.leadData.CreateStatus(ctx, treeID, ceo.ID, in)
	if err != nil {
		return StatusRow{}, fmt.Errorf("tạo trạng thái cho cây: %w", err)
	}
	return row, nil
}

// AdminUpdateTreeStatus sửa một trạng thái trong danh mục của một cây.
func (s *Service) AdminUpdateTreeStatus(ctx context.Context, treeID int64, code string, in StatusInput) (StatusRow, error) {
	ceo, err := s.treeRootCEO(ctx, treeID)
	if err != nil {
		return StatusRow{}, err
	}
	if s.leadData == nil {
		return StatusRow{}, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Lead: %w", domain.ErrForbidden)
	}
	row, err := s.leadData.UpdateStatus(ctx, treeID, ceo.ID, code, in)
	if err != nil {
		return StatusRow{}, fmt.Errorf("sửa trạng thái của cây: %w", err)
	}
	return row, nil
}

// AdminTreeSlaRules đọc danh sách luật SLA của một cây.
//
// `statusCode` rỗng nghĩa là trả tất cả.
func (s *Service) AdminTreeSlaRules(ctx context.Context, treeID int64, statusCode string, includeInactive bool) ([]SlaRuleRow, error) {
	if _, err := s.requireTree(ctx, treeID); err != nil {
		return nil, err
	}
	if s.leadData == nil {
		return nil, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Lead: %w", domain.ErrForbidden)
	}
	rows, err := s.leadData.ListSlaRules(ctx, treeID, strings.TrimSpace(statusCode), includeInactive)
	if err != nil {
		return nil, fmt.Errorf("đọc luật SLA của cây: %w", err)
	}
	return rows, nil
}

// AdminCreateTreeSlaRule tạo luật SLA mới trong một cây.
func (s *Service) AdminCreateTreeSlaRule(ctx context.Context, treeID int64, in SlaRuleInput) (SlaRuleRow, error) {
	ceo, err := s.treeRootCEO(ctx, treeID)
	if err != nil {
		return SlaRuleRow{}, err
	}
	if s.leadData == nil {
		return SlaRuleRow{}, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Lead: %w", domain.ErrForbidden)
	}
	row, err := s.leadData.CreateSlaRule(ctx, treeID, ceo.ID, in)
	if err != nil {
		return SlaRuleRow{}, fmt.Errorf("tạo luật SLA cho cây: %w", err)
	}
	return row, nil
}

// AdminUpdateTreeSlaRule sửa một luật SLA trong một cây.
func (s *Service) AdminUpdateTreeSlaRule(ctx context.Context, treeID int64, id int64, in SlaRuleInput) (SlaRuleRow, error) {
	ceo, err := s.treeRootCEO(ctx, treeID)
	if err != nil {
		return SlaRuleRow{}, err
	}
	if s.leadData == nil {
		return SlaRuleRow{}, fmt.Errorf("chưa cấu hình cầu nối tới dịch vụ Lead: %w", domain.ErrForbidden)
	}
	row, err := s.leadData.UpdateSlaRule(ctx, treeID, ceo.ID, id, in)
	if err != nil {
		return SlaRuleRow{}, fmt.Errorf("sửa luật SLA của cây: %w", err)
	}
	return row, nil
}
