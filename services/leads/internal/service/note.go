package service

import (
	"context"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// actionNote là hành động nhật ký khi nhân viên ghi chú chăm sóc.
//
// Ghi chú là append-only: sửa hay xoá ghi chú cũ không được phép, vì lịch sử
// chăm sóc là bằng chứng về việc đã gọi khách (`yeucau.md` §3.4.A).
const actionNote = "GHI_CHU"

// AddNoteInput là dữ liệu đầu vào khi ghi chú lên một lead.
type AddNoteInput struct {
	// Note là nội dung ghi chú.
	Note string `json:"note"`
}

// NoteView là kết quả ghi chú.
type NoteView struct {
	LeadID    string `json:"lead_id"`
	Action    string `json:"action"`
	Note      string `json:"note"`
	CreatedAt string `json:"created_at"`
}

// AddNote ghi một ghi chú chăm sóc lên lead.
//
// Ai được ghi chú: bất kỳ ai có quyền xem lead đó. Nhân viên cấp 6 chỉ xem
// được lead của chính mình (BOLA guard), nên chỉ ghi được lên lead của mình;
// cấp quản lý ghi được lên lead trong nhánh cây của mình.
//
// Ghi chú không đổi trạng thái lead, nên `status_version` không tăng — chỉ
// `lead_activities` có thêm một dòng. Điều này giữ cho worker SLA không bị
// nhiễu bởi việc nhân viên ghi chú thường xuyên.
func (s *Service) AddNote(ctx context.Context, actor domain.Actor, id string, in AddNoteInput) (NoteView, error) {
	if err := actor.Authorize(); err != nil {
		return NoteView{}, err
	}
	if err := requireAnyCapability(actor,
		domain.CapabilityLeadReadOwn,
		domain.CapabilityLeadReadBranch,
		domain.CapabilityLeadReadAll,
	); err != nil {
		return NoteView{}, err
	}
	if err := domain.ValidateID(id); err != nil {
		return NoteView{}, err
	}
	note, err := domain.NormalizeNote(in.Note)
	if err != nil {
		return NoteView{}, err
	}

	now := s.now()
	var view NoteView
	err = s.repo.WithTx(ctx, func(tx Tx) error {
		lead, err := tx.GetLead(ctx, actor.TreeID, id, true)
		if err != nil {
			return err
		}
		if !actor.CanAccess(lead) {
			return fmt.Errorf("lead không thuộc phạm vi: %w", domain.ErrNotFound)
		}
		if err := tx.InsertActivity(ctx, domain.Activity{
			LeadID:      lead.ID,
			ActorUserID: actor.UserID,
			Action:      actionNote,
			Detail:      map[string]any{"note": note},
			CreatedAt:   now,
		}); err != nil {
			return err
		}
		view = NoteView{
			LeadID:    lead.ID,
			Action:    actionNote,
			Note:      note,
			CreatedAt: now.UTC().Format("2006-01-02T15:04:05.000Z"),
		}
		return nil
	})
	if err != nil {
		return NoteView{}, err
	}
	return view, nil
}
