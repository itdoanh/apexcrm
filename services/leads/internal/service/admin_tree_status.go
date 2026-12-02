package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// Quản trị trạng thái và luật SLA theo cây cho System Admin.
//
// Yêu cầu của PO (phiên 37 và 38): mỗi cây có bộ trạng thái và luật SLA riêng
// (migration `0015_status_theo_cay.sql`), và Admin phải "tùy chỉnh được mọi cây,
// mọi thông số như của tổng giám đốc".
//
// Khác với cấp quản lý:
//   - Admin không bị giới hạn nhánh: sửa được trạng thái của bất kỳ cây nào.
//   - `ceoUserID` là mã tài khoản **Tổng Giám Đốc của cây đích**, do IAM tra
//     cứu rồi truyền xuống. Lý do: các bảng nghiệp vụ lưu "người đặt cấu hình"
//     theo khoá ngoại tới bảng `users`, còn System Admin nằm ngoài cây tổ chức
//     và không có mã hồ sơ ở đó. Service Lead không tự tra cứu được CEO vì
//     bảng `users` thuộc sở hữu của IAM.
//   - Nhật ký kiểm toán ghi thêm `admin_id` là tài khoản quản trị thật, nên
//     người đọc nhật ký biết chính xác ai đã cấu hình.
//
// Việc ghi trạng thái và luật SLA **không** tác động tới lead đang chạy: lead
// giữ nguyên mã trạng thái của nó, và cây lọc danh mục theo `tree_id` nên mã
// trùng nhau giữa hai cây không gây lẫn.

// adminTreeActor dựng actor cấp 1 (CEO) của cây đích cho tầng quản trị.
//
// Actor này chỉ dùng để thỏa các quy tắc nghiệp vụ đã viết cho cấp quản lý:
// xem toàn cây, có quyền cấu hình SLA, không phải nhân viên cấp 6.
func adminTreeActor(treeID int64, ceoUserID string) domain.Actor {
	return domain.Actor{
		UserID:             ceoUserID,
		TreeID:             treeID,
		OrgPath:            "t1",
		Level:              1,
		DepartmentFunction: "",
	}
}

// AdminListTreeStatuses đọc danh mục trạng thái của một cây cho System Admin.
//
// `includeInactive` quyết định có trả cả trạng thái đã ẩn hay không.
func (s *Service) AdminListTreeStatuses(ctx context.Context, treeID int64, includeInactive bool) ([]StatusView, error) {
	if treeID <= 0 {
		return nil, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	var statuses []domain.Status
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var e error
		statuses, e = tx.ListStatuses(ctx, treeID, includeInactive)
		return e
	})
	if err != nil {
		return nil, fmt.Errorf("đọc danh mục trạng thái của cây: %w", err)
	}
	views := make([]StatusView, 0, len(statuses))
	for _, st := range statuses {
		views = append(views, statusView(st, 0))
	}
	return views, nil
}

// AdminCreateTreeStatus tạo trạng thái mới trong danh mục của một cây.
func (s *Service) AdminCreateTreeStatus(ctx context.Context, treeID int64, ceoUserID string, in StatusInput) (StatusView, error) {
	if treeID <= 0 {
		return StatusView{}, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if !domain.IsUUID(ceoUserID) {
		return StatusView{}, fmt.Errorf("mã Tổng Giám Đốc của cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	view, err := s.createStatus(ctx, adminTreeActor(treeID, ceoUserID), in)
	if err != nil {
		return StatusView{}, err
	}
	return view, nil
}

// AdminUpdateTreeStatus sửa một trạng thái trong danh mục của một cây.
func (s *Service) AdminUpdateTreeStatus(ctx context.Context, treeID int64, ceoUserID, code string, in StatusInput) (StatusView, error) {
	if treeID <= 0 {
		return StatusView{}, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if !domain.IsUUID(ceoUserID) {
		return StatusView{}, fmt.Errorf("mã Tổng Giám Đốc của cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	view, err := s.updateStatus(ctx, adminTreeActor(treeID, ceoUserID), code, in)
	if err != nil {
		return StatusView{}, err
	}
	return view, nil
}

// AdminListTreeSlaRules đọc danh sách luật SLA của một cây cho System Admin.
//
// `statusCode` rỗng nghĩa là trả tất cả.
func (s *Service) AdminListTreeSlaRules(ctx context.Context, treeID int64, statusCode string, includeInactive bool) ([]SlaRuleView, error) {
	if treeID <= 0 {
		return nil, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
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
		rules, e = tx.ListSlaRules(ctx, treeID, code, includeInactive)
		return e
	})
	if err != nil {
		return nil, fmt.Errorf("đọc luật SLA của cây: %w", err)
	}
	views := make([]SlaRuleView, 0, len(rules))
	for _, r := range rules {
		views = append(views, slaRuleView(r))
	}
	return views, nil
}

// AdminCreateTreeSlaRule tạo luật SLA mới trong một cây.
func (s *Service) AdminCreateTreeSlaRule(ctx context.Context, treeID int64, ceoUserID string, in SlaRuleInput) (SlaRuleView, error) {
	if treeID <= 0 {
		return SlaRuleView{}, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if !domain.IsUUID(ceoUserID) {
		return SlaRuleView{}, fmt.Errorf("mã Tổng Giám Đốc của cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	view, err := s.createSlaRule(ctx, adminTreeActor(treeID, ceoUserID), in)
	if err != nil {
		return SlaRuleView{}, err
	}
	return view, nil
}

// AdminUpdateTreeSlaRule sửa một luật SLA trong một cây.
func (s *Service) AdminUpdateTreeSlaRule(ctx context.Context, treeID int64, ceoUserID string, id int64, in SlaRuleInput) (SlaRuleView, error) {
	if treeID <= 0 {
		return SlaRuleView{}, fmt.Errorf("mã cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if !domain.IsUUID(ceoUserID) {
		return SlaRuleView{}, fmt.Errorf("mã Tổng Giám Đốc của cây không hợp lệ: %w", domain.ErrInvalidInput)
	}
	view, err := s.updateSlaRule(ctx, adminTreeActor(treeID, ceoUserID), id, in)
	if err != nil {
		return SlaRuleView{}, err
	}
	return view, nil
}
