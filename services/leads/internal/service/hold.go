package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// Hành động nhật ký liên quan tới hộp thư chờ chia thủ công.
const (
	// actionHoldEnqueued là hành động hệ thống đưa data vào hộp thư.
	actionHoldEnqueued = "CHO_CHIA_THU_CONG"
	// actionHoldAssigned là hành động quản lý chia data cho một người nhận.
	actionHoldAssigned = "CHIA_DATA_THU_CONG"
)

// LeadHoldPage là một trang danh sách hộp thư.
type LeadHoldPage struct {
	Items []domain.LeadHold
	// NextCursor là con trỏ trang kế. Rỗng nghĩa là đã hết dữ liệu.
	NextCursor string
	// Total là tổng số mục trong hộp thư.
	Total int
}

// ListLeadHolds trả hộp thư chờ chia thủ công trong phạmvi của người gọi.
//
// `docs/03-data-distribution-engine.md` §3.3: data dừng lại hộp thư đến của
// cấp đó để quản lý tự tích chọn chia tay cho cấp dưới.
//
// Chỉ cấp quản lý (Level 1 đến 5) được xem hộp thư. Nhân viên cấp 6 không có
// hộp thư của riêng mình: hộp thư thuộc về cấp quyết định phân bổ, và nhân viên
// chỉ nhận data sau khi cấp trên đã chia.
func (s *Service) ListLeadHolds(ctx context.Context, actor domain.Actor, sourceID int64, limit int, rawCursor string) (LeadHoldPage, error) {
	if err := actor.Authorize(); err != nil {
		return LeadHoldPage{}, err
	}
	if actor.IsStaff() {
		return LeadHoldPage{}, fmt.Errorf("nhân viên không được xem hộp thư chờ chia: %w", domain.ErrForbidden)
	}
	if limit <= 0 {
		limit = defaultPageSize
	}
	if limit > maxPageSize {
		limit = maxPageSize
	}

	q := LeadHoldQuery{
		TreeID:   actor.TreeID,
		OrgPath:  actor.OrgPath,
		Status:   domain.LeadHoldPending,
		SourceID: sourceID,
		Limit:    limit + 1,
	}
	if rawCursor != "" {
		c, err := DecodeCursor(rawCursor)
		if err != nil {
			return LeadHoldPage{}, err
		}
		q.After = &c
	}

	var rows []domain.LeadHold
	var total int
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		r, err := tx.ListLeadHolds(ctx, q)
		if err != nil {
			return err
		}
		rows = r
		q.Limit = 0
		n, err := tx.CountLeadHolds(ctx, q)
		if err != nil {
			return err
		}
		total = n
		return nil
	})
	if err != nil {
		return LeadHoldPage{}, err
	}

	page := LeadHoldPage{Items: rows, Total: total}
	if len(rows) > limit {
		page.Items = rows[:limit]
		last := page.Items[limit-1]
		page.NextCursor = EncodeCursor(Cursor{CreatedAt: last.CreatedAt, ID: last.LeadID})
	}
	return page, nil
}

// AssignHoldInput là dữ liệu chia một mục hộp thư cho người nhận.
type AssignHoldInput struct {
	// LeadIDs là danh sách lead trong hộp thư cần chia.
	LeadIDs []string
	// ToUserID là người nhận.
	ToUserID string
	// ToOrgNodeID và ToOrgPath là vị trí của người nhận trong cây tổ chức.
	ToOrgNodeID int64
	ToOrgPath   string
	// Reason là lý do chia, ghi vào lịch sử.
	Reason string
}

// AssignHoldResult là kết quả chia dữ liệu từ hộp thư.
type AssignHoldResult struct {
	// Assigned là số data đã chia thành công.
	Assigned int `json:"assigned"`
	// LeadIDs là danh sách lead đã chia.
	LeadIDs []string `json:"lead_ids"`
	// ToUserID là người nhận.
	ToUserID string `json:"to_user_id"`
}

// AssignLeadHolds chia dữ liệu từ hộp thư cho một người nhận.
//
// Đây là bước 4 của quy trình trong `docs/03-data-distribution-engine.md` §3.3:
// "Trưởng phòng bấm [Chia Dữ liệu] → Chọn từng lead → Chọn người nhận →
// [Gửi]".
//
// Người nhận phải nằm trong nhánh cây của người chia: nếu không thì một người
// có thể đẩy data ra khỏi nhánh của mình.
//
// Sau khi chia, lead ra khỏi hộp thư, chuyển chủ sở hữu sang người nhận và
// trở lại trạng thái trước khi vào hộp thư. Bộ đếm "Không nghe máy" được đặt
// lại về 0 vì đây là chu kỳ sở hữu mới.
func (s *Service) AssignLeadHolds(ctx context.Context, actor domain.Actor, in AssignHoldInput) (AssignHoldResult, error) {
	if err := actor.Authorize(); err != nil {
		return AssignHoldResult{}, err
	}
	if actor.IsStaff() {
		return AssignHoldResult{}, fmt.Errorf("nhân viên không được chia dữ liệu trong hộp thư: %w", domain.ErrForbidden)
	}
	toUser := strings.TrimSpace(in.ToUserID)
	if !domain.IsUUID(toUser) {
		return AssignHoldResult{}, fmt.Errorf("mã người nhận không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if len(in.LeadIDs) == 0 {
		return AssignHoldResult{}, fmt.Errorf("chưa chọn data để chia: %w", domain.ErrInvalidInput)
	}
	if len(in.LeadIDs) > maxBatchHoldAssign {
		return AssignHoldResult{}, fmt.Errorf("tối đa chia %d data một lần: %w", maxBatchHoldAssign, domain.ErrInvalidInput)
	}
	for _, id := range in.LeadIDs {
		if err := domain.ValidateID(id); err != nil {
			return AssignHoldResult{}, err
		}
	}
	if in.ToOrgPath != actor.OrgPath && !strings.HasPrefix(in.ToOrgPath, actor.OrgPath+".") {
		return AssignHoldResult{}, fmt.Errorf("người nhận nằm ngoài phạm vi cây của người chia: %w", domain.ErrForbidden)
	}

	now := s.now()
	result := AssignHoldResult{ToUserID: toUser, LeadIDs: []string{}}
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		for _, leadID := range in.LeadIDs {
			hold, err := tx.GetLeadHold(ctx, leadID, true)
			if err != nil {
				return err
			}
			if hold.Status != domain.LeadHoldPending {
				return fmt.Errorf("data %s không còn ở hộp thư: %w", leadID, domain.ErrConflict)
			}
			// Hộp thư neo tại nhánh của cấp giữ data. Cấp trên nhìn thấy hộp
			// thư trong phạm vi cây của mình, nên kiểm tra phạmvi ở đây.
			if hold.HolderOrgPath != actor.OrgPath && !strings.HasPrefix(hold.HolderOrgPath, actor.OrgPath+".") {
				return fmt.Errorf("data %s không thuộc phạm vi: %w", leadID, domain.ErrNotFound)
			}

			lead, err := tx.GetLead(ctx, actor.TreeID, leadID, true)
			if err != nil {
				return err
			}
			before := leadAuditState(lead)

			// Ra khỏi hộp thư và sang người nhận.
			if err := tx.AssignLeadHold(ctx, leadID, toUser, in.ToOrgNodeID, in.ToOrgPath, actor.UserID, now); err != nil {
				return err
			}

			// Trở lại trạng thái trước khi vào hộp thư, không phải trạng thái
			// "chờ chia" — data đã có người nhận nên phải chăm sóc được ngay.
			lead.Status = hold.OriginalStatus
			lead.StatusVersion++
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

			expected := lead.Version
			lead.Version++
			lead.UpdatedAt = now
			if err := tx.UpdateLead(ctx, lead, expected); err != nil {
				return err
			}

			detail := map[string]any{
				"to_user_id":         toUser,
				"holder_org_node_id": hold.HolderOrgNodeID,
				"from_status":        domain.StatusPendingManualDistribution,
				"to_status":          hold.OriginalStatus,
			}
			if reason := strings.TrimSpace(in.Reason); reason != "" {
				detail["reason"] = reason
			}
			if err := tx.InsertActivity(ctx, domain.Activity{
				LeadID:      lead.ID,
				ActorUserID: actor.UserID,
				Action:      actionHoldAssigned,
				Detail:      detail,
				CreatedAt:   now,
			}); err != nil {
				return err
			}
			if err := tx.InsertOwnershipHistory(ctx, domain.OwnershipHistory{
				LeadID:          lead.ID,
				FromUserID:      lead.OwnerUserID,
				ToUserID:        toUser,
				ToOrgNodeID:     in.ToOrgNodeID,
				ToOrgPath:       in.ToOrgPath,
				ChangeType:      domain.OwnershipAssigned,
				CounterAtChange: 0,
				ActorUserID:     actor.UserID,
				Detail:          detail,
				OccurredAt:      now,
			}); err != nil {
				return err
			}
			if err := s.emit(ctx, tx, EventLeadUpdated, lead, []string{"owner_user_id"}); err != nil {
				return err
			}
			if err := s.emitAudit(ctx, tx, EventAuditHoldAssigned, actor, lead.TreeID,
				actionHoldAssigned, domain.ResourceTypeLead, lead.ID, before, leadAuditState(lead)); err != nil {
				return err
			}
			result.LeadIDs = append(result.LeadIDs, lead.ID)
		}
		result.Assigned = len(result.LeadIDs)
		return nil
	})
	if err != nil {
		return AssignHoldResult{}, err
	}
	return result, nil
}

// EnqueueLeadHold đưa một lead vào hộp thư chờ chia thủ công.
//
// Hàm này được gọi khi động cơ phân bổ Rust quyết định chế độ `MANUAL`
// (`docs/03-data-distribution-engine.md` §3.3): data dừng lại hộp thư của cấp
// đang xử lý thay vì được tự động chia.
//
// Lead được đổi sang trạng thái `PENDING_MANUAL_DISTRIBUTION` để giao diện
// hiển thị đúng, và trạng thái cũ được lưu lại để khôi phục khi chia xong.
//
// `holderOrgPath` là nhánh của nút giữ hộp thư. `holderOrgNodeID` là mã nút
// tương ứng, lấy từ cây tổ chức của IAM.
func (s *Service) EnqueueLeadHold(ctx context.Context, treeID int64, leadID string, holderOrgNodeID int64, holderOrgPath string) (bool, error) {
	if treeID <= 0 {
		return false, fmt.Errorf("cây tổ chức không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if err := domain.ValidateID(leadID); err != nil {
		return false, err
	}
	if holderOrgNodeID <= 0 {
		return false, fmt.Errorf("nút giữ hộp thư không hợp lệ: %w", domain.ErrInvalidInput)
	}
	if holderOrgPath == "" {
		return false, fmt.Errorf("nhánh giữ hộp thư không hợp lệ: %w", domain.ErrInvalidInput)
	}

	now := s.now()
	enqueued := false
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		lead, err := tx.GetLead(ctx, treeID, leadID, true)
		if err != nil {
			return err
		}
		// Lead đã vào hộp thư rồi thì không thêm lần nữa.
		if lead.Status == domain.StatusPendingManualDistribution {
			return nil
		}

		hold := domain.LeadHold{
			TreeID:          treeID,
			LeadID:          lead.ID,
			HolderOrgNodeID: holderOrgNodeID,
			HolderOrgPath:   holderOrgPath,
			SourceCode:      lead.SourceCode,
			Status:          domain.LeadHoldPending,
			OriginalStatus:  lead.Status,
			CreatedAt:       now,
		}
		if lead.SourceID != nil {
			hold.SourceID = lead.SourceID
		}
		if err := tx.InsertLeadHold(ctx, hold); err != nil {
			// Lead đang nằm trong một hộp thư khác thì không thêm lại.
			if errors.Is(err, domain.ErrConflict) {
				return nil
			}
			return err
		}

		before := leadAuditState(lead)
		lead.Status = domain.StatusPendingManualDistribution
		lead.StatusVersion++
		expected := lead.Version
		lead.Version++
		lead.UpdatedAt = now
		if err := tx.UpdateLead(ctx, lead, expected); err != nil {
			return err
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      lead.ID,
			ActorUserID: lead.OwnerUserID,
			Action:      actionHoldEnqueued,
			Detail: map[string]any{
				"holder_org_node_id": holderOrgNodeID,
				"holder_org_path":    holderOrgPath,
				"from_status":        hold.OriginalStatus,
				"to_status":          domain.StatusPendingManualDistribution,
			},
			CreatedAt: now,
		}); err != nil {
			return err
		}
		if err := s.emit(ctx, tx, EventLeadUpdated, lead, []string{"status"}); err != nil {
			return err
		}
		if err := s.emitAudit(ctx, tx, EventAuditHoldEnqueued, domain.Actor{
			UserID:             lead.OwnerUserID,
			TreeID:             treeID,
			OrgNodeID:          lead.OwnerOrgNodeID,
			OrgPath:            lead.OwnerOrgPath,
			Level:              domain.LevelStaff,
			DepartmentFunction: "SYSTEM",
		}, treeID, actionHoldEnqueued, domain.ResourceTypeLead, lead.ID, before, leadAuditState(lead)); err != nil {
			return err
		}
		enqueued = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return enqueued, nil
}
