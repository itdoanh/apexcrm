package service

import (
	"context"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// CustomerPage là một trang danh sách khách hàng.
//
// NextCursor rỗng nghĩa là đã hết dữ liệu.
type CustomerPage struct {
	Items      []domain.Customer
	NextCursor string
}

// ListCustomers trả một trang khách hàng trong phạm vi người gọi.
//
// Phạm vi đọc áp dụng BOLA guard giống lead:
//   - Nhân viên cấp 6 chỉ thấy khách hàng mình phục vụ hoặc mình giới thiệu.
//   - Cấp quản lý (L1..L5) thấy khách hàng có nhánh nằm trong nhánh của mình.
//
// Danh sách chỉ trả SĐT đã che, không bao giờ trả SĐT thô.
func (s *Service) ListCustomers(ctx context.Context, actor domain.Actor, limit int, rawCursor string) (CustomerPage, error) {
	if err := actor.Authorize(); err != nil {
		return CustomerPage{}, err
	}
	if err := requireCapability(actor, domain.CapabilityCustomerRead); err != nil {
		return CustomerPage{}, err
	}
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	q := CustomerQuery{
		TreeID:    actor.TreeID,
		StaffOnly: actor.IsStaff(),
		UserID:    actor.UserID,
		OrgPath:   actor.OrgPath,
		Limit:     limit + 1,
	}
	if rawCursor != "" {
		c, err := DecodeCursor(rawCursor)
		if err != nil {
			return CustomerPage{}, err
		}
		q.After = &c
	}

	var rows []domain.Customer
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		r, err := tx.ListCustomers(ctx, q)
		if err != nil {
			return err
		}
		rows = r
		return nil
	})
	if err != nil {
		return CustomerPage{}, err
	}

	page := CustomerPage{Items: rows}
	if len(rows) > limit {
		page.Items = rows[:limit]
		last := page.Items[limit-1]
		page.NextCursor = EncodeCursor(Cursor{CreatedAt: last.ConvertedAt, ID: last.ID})
	}
	return page, nil
}

// ListLeadActivities trả lịch sử thao tác của một lead.
//
// Chỉ người có quyền truy cập lead mới đọc được lịch sử của lead đó, đúng
// như quyền đọc chính bản ghi. Lịch sử là append-only nên không bao giờ bị
// sửa hay xoá.
func (s *Service) ListLeadActivities(ctx context.Context, actor domain.Actor, leadID string, limit int) ([]domain.Activity, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if err := domain.ValidateID(leadID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > maxPageSize*5 {
		limit = maxPageSize * 5
	}

	var items []domain.Activity
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		lead, err := tx.GetLead(ctx, actor.TreeID, leadID, false)
		if err != nil {
			return err
		}
		if !actor.CanAccess(lead) {
			return domain.ErrNotFound
		}
		rows, err := tx.ListActivities(ctx, leadID, limit)
		if err != nil {
			return err
		}
		items = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}
