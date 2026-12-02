package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// Hành động nhật ký liên quan tới data treo của nhân sự nghỉ việc.
const (
	// actionOrphanHold là hành động hệ thống đánh dấu data treo.
	actionOrphanHold = "TREO_DATA_NGHI_VIEC"
	// actionOrphanTransfer là hành động bàn giao data treo cho nhân viên.
	actionOrphanTransfer = "BAN_GIAO_DATA_TREO"
	// actionOrphanBatchPool là hành động bàn giao hàng loạt data treo về kho.
	actionOrphanBatchPool = "BAN_GIAO_HANG_LOAT_VE_KHO"
)

// OrphanHoldPage là một trang danh sách data treo.
type OrphanHoldPage struct {
	Items []domain.OrphanHold
	// NextCursor là con trỏ trang kế. Rỗng nghĩa là đã hết dữ liệu.
	NextCursor string
	// Total là tổng số data treo trong phạm vi.
	Total int
}

// ListOrphanHolds trả danh sách data treo của nhân sự nghỉ việc trong phạmvi
// của người gọi.
//
// Chỉ cấp quản lý (Level 1 đến 5) được xem. Nhân viên cấp 6 không được xem
// danh sách này: data treo thuộc về quyết định bàn giao của cấp trên, nhân
// viên không có quyền đó.
//
// `orphan_user_id` lọc theo một nhân sự nghỉ việc cụ thể. Rỗng nghĩa là xem
// tất cả data treo trong nhánh.
func (s *Service) ListOrphanHolds(ctx context.Context, actor domain.Actor, orphanUserID string, limit int, rawCursor string) (OrphanHoldPage, error) {
	if err := actor.Authorize(); err != nil {
		return OrphanHoldPage{}, err
	}
	if actor.IsStaff() {
		return OrphanHoldPage{}, fmt.Errorf("nhân viên không được xem danh sách data treo: %w", domain.ErrForbidden)
	}
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	orphan := strings.TrimSpace(orphanUserID)
	if orphan != "" && !domain.IsUUID(orphan) {
		return OrphanHoldPage{}, fmt.Errorf("mã nhân sự không hợp lệ: %w", domain.ErrInvalidInput)
	}

	q := OrphanHoldQuery{
		TreeID:       actor.TreeID,
		OrgPath:      actor.OrgPath,
		OrphanUserID: orphan,
		Limit:        limit + 1,
	}
	if rawCursor != "" {
		c, err := DecodeCursor(rawCursor)
		if err != nil {
			return OrphanHoldPage{}, err
		}
		q.After = &c
	}

	var rows []domain.OrphanHold
	var total int
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		r, err := tx.ListOrphanHolds(ctx, q)
		if err != nil {
			return err
		}
		rows = r
		q.Limit = 0
		n, err := tx.CountOrphanHolds(ctx, q)
		if err != nil {
			return err
		}
		total = n
		return nil
	})
	if err != nil {
		return OrphanHoldPage{}, err
	}

	page := OrphanHoldPage{Items: rows, Total: total}
	if len(rows) > limit {
		page.Items = rows[:limit]
		last := page.Items[limit-1]
		page.NextCursor = EncodeCursor(Cursor{CreatedAt: last.OrphanHoldAt, ID: last.LeadID})
	}
	return page, nil
}

// TransferOrphanInput là dữ liệu bàn giao một data treo cho nhân viên cụ thể.
type TransferOrphanInput struct {
	// ToUserID là người nhận data.
	ToUserID string
	// ToOrgNodeID và ToOrgPath là vị trí của người nhận trong cây tổ chức.
	ToOrgNodeID int64
	ToOrgPath   string
	// Reason là lý do bàn giao, ghi vào lịch sử.
	Reason string
}

// TransferOrphanResult là kết quả bàn giao một data treo.
type TransferOrphanResult struct {
	LeadID string `json:"lead_id"`
	// FromUserID là nhân sự nghỉ việc trước đó đang giữ data.
	FromUserID string `json:"from_user_id"`
	// ToUserID là người nhận mới.
	ToUserID string `json:"to_user_id"`
	// OrphanHoldReleased là true khi data đã ra khỏi trạng thái treo.
	OrphanHoldReleased bool `json:"orphan_hold_released"`
}

// TransferOrphanLead bàn giao một data treo cho một nhân viên cụ thể.
//
// Đây là nhánh (a) của `yeucau.md` §2.4.4: "Chuyển thủ công từng data cho từng
// sale cụ thể".
//
// Chỉ cấp quản lý (Level 1 đến 5) được thực hiện, và người nhận phải nằm trong
// nhánh cây của người chuyển — nếu không thì một người có thể đẩy data ra khỏi
// nhánh của mình.
//
// Sau khi bàn giao, lead ra khỏi trạng thái treo và bắt đầu chu kỳ sở hữu mới
// với người nhận, nên bộ đếm "Không nghe máy" được đặt lại về 0.
func (s *Service) TransferOrphanLead(ctx context.Context, actor domain.Actor, leadID string, in TransferOrphanInput) (TransferOrphanResult, error) {
	if err := actor.Authorize(); err != nil {
		return TransferOrphanResult{}, err
	}
	if actor.IsStaff() {
		return TransferOrphanResult{}, fmt.Errorf("nhân viên không được bàn giao data treo: %w", domain.ErrForbidden)
	}
	if err := domain.ValidateID(leadID); err != nil {
		return TransferOrphanResult{}, err
	}
	toUser := strings.TrimSpace(in.ToUserID)
	if !domain.IsUUID(toUser) {
		return TransferOrphanResult{}, fmt.Errorf("mã người nhận không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if in.ToOrgPath != actor.OrgPath && !strings.HasPrefix(in.ToOrgPath, actor.OrgPath+".") {
		return TransferOrphanResult{}, fmt.Errorf("người nhận nằm ngoài phạm vi cây của người chuyển: %w", domain.ErrForbidden)
	}

	now := s.now()
	var result TransferOrphanResult
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		lead, err := tx.GetLead(ctx, actor.TreeID, leadID, true)
		if err != nil {
			return err
		}
		if !lead.IsOrphanHold {
			return fmt.Errorf("data không ở trạng thái treo: %w", domain.ErrConflict)
		}
		// Data treo neo tại nhánh của nhân sự nghỉ việc. Cấp trên nhìn thấy
		// data treo trong phạm vi cây của mình, nên kiểm tra phạm vi ở đây.
		if lead.OwnerOrgPath != actor.OrgPath && !strings.HasPrefix(lead.OwnerOrgPath, actor.OrgPath+".") {
			return fmt.Errorf("data treo không thuộc phạm vi: %w", domain.ErrNotFound)
		}

		fromUser := lead.OwnerUserID
		orphanUser := lead.OrphanHoldUserID
		before := leadAuditState(lead)

		// Bàn giao xong thì data ra khỏi trạng thái treo.
		lead.IsOrphanHold = false
		lead.OrphanHoldUserID = ""
		lead.OrphanHoldAt = nil
		// Chu kỳ sở hữu mới bắt đầu nên bộ đếm về 0.
		lead.NoAnswerCount = 0
		lead.LastCounterAt = nil
		lead.OwnerUserID = toUser
		lead.OwnerOrgNodeID = in.ToOrgNodeID
		lead.OwnerOrgPath = in.ToOrgPath
		// Lead có chủ thì không nằm kho.
		lead.IsInPool = false
		lead.PoolOrgPath = ""
		lead.EnteredPoolAt = nil
		lead.StatusVersion++

		expected := lead.Version
		lead.Version++
		lead.UpdatedAt = now
		if err := tx.UpdateLead(ctx, lead, expected); err != nil {
			return err
		}

		detail := map[string]any{
			"from_user_id":        fromUser,
			"to_user_id":          toUser,
			"orphan_hold_user_id": orphanUser,
			"transfer_type":       domain.OrphanTransferManual,
		}
		if reason := strings.TrimSpace(in.Reason); reason != "" {
			detail["reason"] = reason
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      lead.ID,
			ActorUserID: actor.UserID,
			Action:      actionOrphanTransfer,
			Detail:      detail,
			CreatedAt:   now,
		}); err != nil {
			return err
		}
		if err := tx.InsertOwnershipHistory(ctx, domain.OwnershipHistory{
			LeadID:          lead.ID,
			FromUserID:      fromUser,
			ToUserID:        toUser,
			ToOrgNodeID:     in.ToOrgNodeID,
			ToOrgPath:       in.ToOrgPath,
			ChangeType:      domain.OwnershipTransferred,
			CounterAtChange: 0,
			ActorUserID:     actor.UserID,
			Detail:          detail,
			OccurredAt:      now,
		}); err != nil {
			return err
		}
		if err := tx.InsertOrphanTransfer(ctx, domain.OrphanTransfer{
			TreeID:       actor.TreeID,
			OrphanUserID: fromUser,
			LeadID:       lead.ID,
			TransferType: domain.OrphanTransferManual,
			ToUserID:     toUser,
			ToOrgNodeID:  in.ToOrgNodeID,
			ToOrgPath:    in.ToOrgPath,
			ActorUserID:  actor.UserID,
			Detail:       detail,
			CreatedAt:    now,
		}); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, EventLeadUpdated, lead, []string{"owner_user_id"}); err != nil {
			return err
		}
		if err := s.emitAudit(ctx, tx, EventAuditOrphanHoldTransferred, actor, lead.TreeID,
			actionOrphanTransfer, domain.ResourceTypeOrphanHold, lead.ID, before, leadAuditState(lead)); err != nil {
			return err
		}
		result = TransferOrphanResult{
			LeadID:             lead.ID,
			FromUserID:         fromUser,
			ToUserID:           toUser,
			OrphanHoldReleased: true,
		}
		return nil
	})
	if err != nil {
		return TransferOrphanResult{}, err
	}
	return result, nil
}

// BatchTransferOrphanInput là dữ liệu bàn giao hàng loạt data treo về kho số.
type BatchTransferOrphanInput struct {
	// OrphanUserID là nhân sự nghỉ việc. Rỗng nghĩa là toàn bộ data treo trong
	// phạm vi của người gọi.
	OrphanUserID string
	// LeadIDs là danh sách lead treo cụ thể. Rỗng nghĩa là toàn bộ data treo
	// của nhân sự nghỉ việc trong phạm vi.
	LeadIDs []string
	// PoolOrgPath là kho số nhận data. Rỗng nghĩa là dùng kho của người gọi.
	PoolOrgPath string
}

// BatchTransferOrphanResult là kết quả bàn giao hàng loạt data treo về kho.
type BatchTransferOrphanResult struct {
	// Transferred là số data đã chuyển về kho.
	Transferred int `json:"transferred"`
	// PoolOrgPath là kho nhận data.
	PoolOrgPath string `json:"pool_org_path"`
	// LeadIDs là danh sách lead đã chuyển.
	LeadIDs []string `json:"lead_ids"`
}

// BatchTransferOrphanHolds chuyển hàng loạt data treo về kho số.
//
// Đây là nhánh (b) của `yeucau.md` §2.4.4: "Chuyển hàng loạt (Batch Transfer)
// về Kho số của Nhóm/Phòng".
//
// Kho nhận mặc định là kho của người gọi (`actor.OrgPath`), tức kho Nhóm/Phòng
// của cấp đang xử lý. Khi truyền `PoolOrgPath` thì kho đó phải nằm trong phạm
// vi cây của người gọi.
func (s *Service) BatchTransferOrphanHolds(ctx context.Context, actor domain.Actor, in BatchTransferOrphanInput) (BatchTransferOrphanResult, error) {
	if err := actor.Authorize(); err != nil {
		return BatchTransferOrphanResult{}, err
	}
	if actor.IsStaff() {
		return BatchTransferOrphanResult{}, fmt.Errorf("nhân viên không được bàn giao data treo: %w", domain.ErrForbidden)
	}
	orphan := strings.TrimSpace(in.OrphanUserID)
	if orphan != "" && !domain.IsUUID(orphan) {
		return BatchTransferOrphanResult{}, fmt.Errorf("mã nhân sự không hợp lệ: %w", domain.ErrInvalidInput)
	}
	poolPath := strings.TrimSpace(in.PoolOrgPath)
	if poolPath == "" {
		poolPath = actor.OrgPath
	}
	if poolPath != actor.OrgPath && !strings.HasPrefix(poolPath, actor.OrgPath+".") {
		return BatchTransferOrphanResult{}, fmt.Errorf("kho nhận nằm ngoài phạm vi cây của người chuyển: %w", domain.ErrForbidden)
	}
	for _, id := range in.LeadIDs {
		if err := domain.ValidateID(id); err != nil {
			return BatchTransferOrphanResult{}, err
		}
	}

	now := s.now()
	result := BatchTransferOrphanResult{PoolOrgPath: poolPath, LeadIDs: []string{}}
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		var leads []domain.Lead
		if len(in.LeadIDs) > 0 {
			for _, id := range in.LeadIDs {
				lead, err := tx.GetLead(ctx, actor.TreeID, id, true)
				if err != nil {
					return err
				}
				if !lead.IsOrphanHold {
					return fmt.Errorf("data %s không ở trạng thái treo: %w", id, domain.ErrConflict)
				}
				if lead.OwnerOrgPath != actor.OrgPath && !strings.HasPrefix(lead.OwnerOrgPath, actor.OrgPath+".") {
					return fmt.Errorf("data treo không thuộc phạm vi: %w", domain.ErrNotFound)
				}
				leads = append(leads, lead)
			}
		} else {
			holds, err := tx.ListOrphanHolds(ctx, OrphanHoldQuery{
				TreeID:       actor.TreeID,
				OrgPath:      actor.OrgPath,
				OrphanUserID: orphan,
				Limit:        maxBatchOrphanTransfer,
			})
			if err != nil {
				return err
			}
			for _, h := range holds {
				lead, err := tx.GetLead(ctx, actor.TreeID, h.LeadID, true)
				if err != nil {
					return err
				}
				leads = append(leads, lead)
			}
		}

		for _, lead := range leads {
			before := leadAuditState(lead)
			fromUser := lead.OwnerUserID
			orphanUser := lead.OrphanHoldUserID

			// Ra khỏi trạng thái treo.
			lead.IsOrphanHold = false
			lead.OrphanHoldUserID = ""
			lead.OrphanHoldAt = nil
			// Về kho số: không còn chủ sở hữu.
			lead.OwnerUserID = ""
			lead.OwnerOrgNodeID = 0
			lead.OwnerOrgPath = ""
			lead.IsInPool = true
			lead.PoolOrgPath = poolPath
			lead.EnteredPoolAt = &now
			lead.NoAnswerCount = 0
			lead.LastCounterAt = nil
			lead.StatusVersion++

			expected := lead.Version
			lead.Version++
			lead.UpdatedAt = now
			if err := tx.UpdateLead(ctx, lead, expected); err != nil {
				return err
			}

			detail := map[string]any{
				"from_user_id":        fromUser,
				"orphan_hold_user_id": orphanUser,
				"pool_org_path":       poolPath,
				"transfer_type":       domain.OrphanTransferBatchPool,
			}
			if err := tx.InsertActivity(ctx, domain.Activity{
				LeadID:      lead.ID,
				ActorUserID: actor.UserID,
				Action:      actionOrphanBatchPool,
				Detail:      detail,
				CreatedAt:   now,
			}); err != nil {
				return err
			}
			if err := tx.InsertOwnershipHistory(ctx, domain.OwnershipHistory{
				LeadID:          lead.ID,
				FromUserID:      fromUser,
				ToUserID:        "",
				ToOrgNodeID:     0,
				ToOrgPath:       poolPath,
				ChangeType:      domain.OwnershipReturnedToPool,
				CounterAtChange: 0,
				ActorUserID:     actor.UserID,
				Detail:          detail,
				OccurredAt:      now,
			}); err != nil {
				return err
			}
			if err := tx.InsertOrphanTransfer(ctx, domain.OrphanTransfer{
				TreeID:       actor.TreeID,
				OrphanUserID: fromUser,
				LeadID:       lead.ID,
				TransferType: domain.OrphanTransferBatchPool,
				PoolOrgPath:  poolPath,
				ActorUserID:  actor.UserID,
				Detail:       detail,
				CreatedAt:    now,
			}); err != nil {
				return err
			}
			if err := s.emit(ctx, tx, EventLeadUpdated, lead, []string{"owner_user_id"}); err != nil {
				return err
			}
			if err := s.emitAudit(ctx, tx, EventAuditOrphanHoldTransferred, actor, lead.TreeID,
				actionOrphanBatchPool, domain.ResourceTypeOrphanHold, lead.ID, before, leadAuditState(lead)); err != nil {
				return err
			}
			result.LeadIDs = append(result.LeadIDs, lead.ID)
		}
		result.Transferred = len(result.LeadIDs)
		return nil
	})
	if err != nil {
		return BatchTransferOrphanResult{}, err
	}
	return result, nil
}

// ListOrphanTransfers trả lịch sử bàn giao data treo của một nhân sự nghỉ việc.
func (s *Service) ListOrphanTransfers(ctx context.Context, actor domain.Actor, orphanUserID string, limit int) ([]domain.OrphanTransfer, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if actor.IsStaff() {
		return nil, fmt.Errorf("nhân viên không được xem lịch sử bàn giao data treo: %w", domain.ErrForbidden)
	}
	if !domain.IsUUID(orphanUserID) {
		return nil, fmt.Errorf("mã nhân sự không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}
	var out []domain.OrphanTransfer
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		r, err := tx.ListOrphanTransfers(ctx, actor.TreeID, orphanUserID, limit)
		out = r
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// MarkOrphanHold đánh dấu data của một nhân sự nghỉ việc là đang treo.
//
// Hàm này được gọi khi IAM phát sự kiện `crm.iam.user_deactivated`. Nhân sự
// nghỉ việc không thể truy cập data nữa (token đã bị thu hồi), nhưng data vẫn
// phải được giữ nguyên với lịch sử chăm sóc, và cấp trên phải có quyền quyết
// định bàn giao.
//
// Data treo vẫn giữ nguyên chủ sở hữu cũ và không nằm kho số, vì `yeucau.md`
// §2.4.4 yêu cầu "vẫn neo tại nhánh của nhân sự đó".
func (s *Service) MarkOrphanHold(ctx context.Context, treeID int64, orphanUserID, orgPath string) (int, error) {
	if treeID <= 0 {
		return 0, fmt.Errorf("cây tổ chức không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if !domain.IsUUID(orphanUserID) {
		return 0, fmt.Errorf("mã nhân sự không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if orgPath == "" {
		return 0, fmt.Errorf("nhánh tổ chức không hợp lệ: %w", domain.ErrInvalidInput)
	}

	now := s.now()
	var marked []string
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		ids, err := tx.MarkLeadsOrphanHold(ctx, treeID, orphanUserID, orgPath, now)
		if err != nil {
			return err
		}
		marked = ids
		for _, leadID := range ids {
			if err := tx.InsertActivity(ctx, domain.Activity{
				LeadID:      leadID,
				ActorUserID: orphanUserID,
				Action:      actionOrphanHold,
				Detail: map[string]any{
					"orphan_hold_user_id": orphanUserID,
					"label":               domain.OrphanHoldLabel,
				},
				CreatedAt: now,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(marked), nil
}
