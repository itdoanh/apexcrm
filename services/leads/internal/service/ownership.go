package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// actionTransfer là hành động nhật ký khi chuyển nhân sự sở hữu lead.
const actionTransfer = "CHUYEN_NHAN_SU"

// TransferInput là dữ liệu chuyển nhân sự sở hữu một lead.
type TransferInput struct {
	// ToUserID là người nhận sở hữu. Rỗng nghĩa là trả lead về kho (không có chủ).
	ToUserID string
	// ToOrgNodeID và ToOrgPath là vị trí của người nhận trong cây tổ chức.
	// Bắt buộc khi ToUserID khác rỗng.
	ToOrgNodeID int64
	ToOrgPath   string
	// Reason là lý do chuyển, ghi vào lịch sử để tra cứu.
	Reason string
}

// TransferView là kết quả chuyển nhân sự.
type TransferView struct {
	LeadID string `json:"lead_id"`
	// FromUserID là chủ sở hữu trước đó.
	FromUserID string `json:"from_user_id"`
	// ToUserID là chủ sở hữu sau đó. Rỗng nghĩa là lead không còn chủ.
	ToUserID string `json:"to_user_id"`
	// CounterReset là true khi bộ đếm "Không nghe máy" được đặt lại về 0.
	//
	// `yeucau.md` §3.4.B quy định bộ đếm được theo dõi theo từng chu kỳ sở hữu của
	// từng sale, nên khi lead đổi chủ thì chu kỳ mới bắt đầu và bộ đếm về 0.
	CounterReset bool `json:"counter_reset"`
	// CounterAtChange là bộ đếm tính đến thời điểm chuyển, để audit.
	CounterAtChange int `json:"counter_at_change"`
}

// TransferLead chuyển nhân sự sở hữu một lead.
//
// Người gọi phải có quyền trên lead (BOLA guard). Khi chuyển cho người khác trong
// nhánh cây của mình thì bộ đếm "Không nghe máy" được đặt lại về 0 vì đây là chu kỳ
// sở hữu mới. Lịch sử chuyển đổi được ghi vào `lead_ownership_history` để không mất
// dấu vết (`yeucau.md` §3.4.A).
//
// Khi `ToUserID` rỗng thì lead được trả về kho số: chủ sở hữu được xoá và bộ đếm
// cũng đặt lại, vì chu kỳ sở hữu kết thúc.
func (s *Service) TransferLead(ctx context.Context, actor domain.Actor, id string, in TransferInput) (TransferView, error) {
	if err := actor.Authorize(); err != nil {
		return TransferView{}, err
	}
	if err := domain.ValidateID(id); err != nil {
		return TransferView{}, err
	}
	toUser := strings.TrimSpace(in.ToUserID)
	if toUser != "" && !domain.IsUUID(toUser) {
		return TransferView{}, fmt.Errorf("mã người nhận không hợp lệ: %w", domain.ErrInvalidInput)
	}
	// Người nhận phải nằm trong nhánh cây của người chuyển, nếu không thì một người
	// có thể đẩy lead ra khỏi nhánh của mình.
	if toUser != "" && in.ToOrgPath != actor.OrgPath && !strings.HasPrefix(in.ToOrgPath, actor.OrgPath+".") {
		return TransferView{}, fmt.Errorf("người nhận nằm ngoài phạm vi cây của người chuyển: %w", domain.ErrForbidden)
	}

	now := s.now()
	var view TransferView
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		lead, err := tx.GetLead(ctx, actor.TreeID, id, true)
		if err != nil {
			return err
		}
		if !actor.CanAccess(lead) {
			return fmt.Errorf("lead không thuộc phạmvi: %w", domain.ErrNotFound)
		}
		if lead.OwnerUserID == toUser {
			return fmt.Errorf("lead đã do người này sở hữu: %w", domain.ErrConflict)
		}

		fromUser := lead.OwnerUserID
		counterAtChange := lead.NoAnswerCount
		beforeState := leadAuditState(lead)

		// Chu kỳ sở hữu mới bắt đầu nên bộ đếm về 0.
		lead.NoAnswerCount = 0
		lead.LastCounterAt = nil
		lead.OwnerUserID = toUser
		if toUser != "" {
			lead.OwnerOrgNodeID = in.ToOrgNodeID
			lead.OwnerOrgPath = in.ToOrgPath
			// Lead có chủ thì không nằm kho.
			lead.IsInPool = false
			lead.PoolOrgPath = ""
			lead.EnteredPoolAt = nil
		} else {
			// Trả về kho: lead vào kho của người trả và không còn chủ sở hữu.
			//
			// Cả ba cột chủ sở hữu phải rỗng, vì lead nằm kho thì chưa ai nhận
			// (migration 0008 cho phép NULL ở ba cột này). Ràng buộc
			// `chk_leads_pool_path` của migration 0004 bắt buộc lead nằm kho thì
			// phải có `pool_org_path`, nên hai phần được ghi đồng thời.
			//
			// Trước đây chỉ xoá `owner_user_id` nên lead rơi vào trạng thái mồ
			// côi: không ai sở hữu mà cũng không nằm trong kho nào, biến mất
			// khỏi cả danh sách nhân viên lẫn danh sách kho.
			lead.OwnerOrgNodeID = 0
			lead.OwnerOrgPath = ""
			lead.IsInPool = true
			lead.PoolOrgPath = actor.OrgPath
			lead.EnteredPoolAt = &now
		}
		// `status_version` tăng để worker SLA không bắn nhầm cho trạng thái cũ.
		lead.StatusVersion++
		expected := lead.Version
		lead.Version++
		lead.UpdatedAt = now
		if err := tx.UpdateLead(ctx, lead, expected); err != nil {
			return err
		}

		detail := map[string]any{
			"from_user_id":      fromUser,
			"to_user_id":        toUser,
			"counter_at_change": counterAtChange,
		}
		if reason := strings.TrimSpace(in.Reason); reason != "" {
			detail["reason"] = reason
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      lead.ID,
			ActorUserID: actor.UserID,
			Action:      actionTransfer,
			Detail:      detail,
			CreatedAt:   now,
		}); err != nil {
			return err
		}

		changeType := domain.OwnershipTransferred
		if toUser == "" {
			changeType = domain.OwnershipReturnedToPool
		}
		if err := tx.InsertOwnershipHistory(ctx, domain.OwnershipHistory{
			LeadID:          lead.ID,
			FromUserID:      fromUser,
			ToUserID:        toUser,
			ToOrgNodeID:     in.ToOrgNodeID,
			ToOrgPath:       in.ToOrgPath,
			ChangeType:      changeType,
			CounterAtChange: counterAtChange,
			ActorUserID:     actor.UserID,
			Detail:          detail,
			OccurredAt:      now,
		}); err != nil {
			return err
		}

		if err := s.emit(ctx, tx, EventLeadUpdated, lead, []string{"owner_user_id"}); err != nil {
			return err
		}
		if err := s.emitAudit(ctx, tx, EventAuditOwnershipTransferred, actor, lead.TreeID,
			actionTransfer, domain.ResourceTypeLead, lead.ID, beforeState, leadAuditState(lead)); err != nil {
			return err
		}
		view = TransferView{
			LeadID:          lead.ID,
			FromUserID:      fromUser,
			ToUserID:        toUser,
			CounterReset:    counterAtChange > 0,
			CounterAtChange: counterAtChange,
		}
		return nil
	})
	if err != nil {
		return TransferView{}, err
	}
	return view, nil
}

// ListOwnershipHistory trả lịch sử sở hữu của một lead, mới nhất trước.
//
// Đây là lịch sử toàn phần mà `yeucau.md` §3.4.A yêu cầu: mọi lần gán, chuyển nhân
// sự, trả kho và nhận kho đều giữ lại.
func (s *Service) ListOwnershipHistory(ctx context.Context, actor domain.Actor, id string) ([]domain.OwnershipHistory, error) {
	if err := actor.Authorize(); err != nil {
		return nil, err
	}
	if err := domain.ValidateID(id); err != nil {
		return nil, err
	}
	var history []domain.OwnershipHistory
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		l, err := tx.GetLead(ctx, actor.TreeID, id, false)
		if err != nil {
			return err
		}
		if !actor.CanAccess(l) {
			return fmt.Errorf("lead không thuộc phạmvi: %w", domain.ErrNotFound)
		}
		history, err = tx.ListOwnershipHistory(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return history, nil
}
