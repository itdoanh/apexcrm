package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

// ListOrgNodes đọc cây tổ chức cho màn hình Studio Cây Tổ chức (`docs/07` §7.2).
//
// Quyền xem phạm vi:
//   - CEO (cấp 1) và HR thấy toàn bộ cây.
//   - Cấp quản lý khác chỉ thấy nhánh của mình.
//   - Nhân viên cấp 6 không có quyền quản lý cây, nên bị từ chối.
//
// Ràng buộc phạm vi nằm ở tầng SQL trong repository (toán tử `<@` của ltree),
// không phải kiểm tra ở tầng ứng dụng rồi mới lọc.
func (s *Service) ListOrgNodes(ctx context.Context, actor domain.Actor) ([]domain.NodeWithHeadcount, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if !actor.CanManageOrgTree() {
		return nil, fmt.Errorf("cấp bậc %d không được xem cây tổ chức: %w", actor.Level, domain.ErrForbidden)
	}

	scopePath := ""
	if !actor.CanSeeWholeTree() {
		scopePath = actor.OrgPath
	}

	var nodes []domain.NodeWithHeadcount
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		raw, err := tx.ListNodes(ctx, actor.TreeID, scopePath)
		if err != nil {
			return err
		}
		nodes = raw
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc cây tổ chức: %w", err)
	}
	return nodes, nil
}

// ListUsers đọc danh sách nhân sự cho màn hình quản trị nhân sự.
//
// Quyền xem phạm vi:
//   - CEO (cấp 1) và HR thấy toàn bộ cây.
//   - Cấp quản lý khác chỉ thấy nhánh của mình.
//
// `status` rỗng nghĩa là đọc mọi trạng thái.
func (s *Service) ListUsers(ctx context.Context, actor domain.Actor, status string) ([]domain.User, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if !actor.CanManageOrgTree() {
		return nil, fmt.Errorf("cấp bậc %d không được xem danh sách nhân sự: %w", actor.Level, domain.ErrForbidden)
	}
	status = strings.TrimSpace(status)
	if status != "" && !domain.IsValidStatus(status) {
		return nil, fmt.Errorf("trạng thái không hợp lệ: %w", domain.ErrInvalidInput)
	}

	scopePath := ""
	if !actor.CanSeeWholeTree() {
		scopePath = actor.OrgPath
	}

	var users []domain.User
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		raw, err := tx.ListUsers(ctx, actor.TreeID, scopePath, status)
		if err != nil {
			return err
		}
		users = raw
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách nhân sự: %w", err)
	}
	return users, nil
}
