package service

import (
	"context"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/audit"
	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// Loại sự kiện kiểm toán tầng 2 của service Lead.
//
// Định dạng: `crm.leads.<hành động>`. Consumer Rust không cần biết trước danh
// sách loại sự kiện, nó chỉ ghi mọi thứ vào ClickHouse, nhưng dùng tiền tố
// chung giúp truy vấn theo nguồn dễ hơn.
const (
	// EventAuditLeadCreated là sự kiện tạo lead mới.
	EventAuditLeadCreated = "crm.leads.created"
	// EventAuditLeadUpdated là sự kiện sửa lead.
	EventAuditLeadUpdated = "crm.leads.updated"
	// EventAuditStatusChanged là sự kiện đổi trạng thái lead.
	EventAuditStatusChanged = "crm.leads.status_changed"
	// EventAuditOwnershipTransferred là sự kiện chuyển nhân sự sở hữu lead.
	EventAuditOwnershipTransferred = "crm.leads.ownership_transferred"
	// EventAuditLeadConverted là sự kiện chuyển đổi lead thành khách hàng.
	EventAuditLeadConverted = "crm.leads.converted_to_customer"
	// EventAuditStatusCreated là sự kiện Admin tạo trạng thái.
	EventAuditStatusCreated = "crm.statuses.created"
	// EventAuditStatusUpdated là sự kiện Admin sửa trạng thái.
	EventAuditStatusUpdated = "crm.statuses.updated"
	// EventAuditSlaRuleCreated là sự kiện Admin tạo luật SLA.
	EventAuditSlaRuleCreated = "crm.sla_rules.created"
	// EventAuditSlaRuleUpdated là sự kiện Admin sửa luật SLA.
	EventAuditSlaRuleUpdated = "crm.sla_rules.updated"
	// EventAuditOrphanHoldTransferred là sự kiện bàn giao data treo của nhân
	// sự nghỉ việc (thủ công cho một sale, hoặc hàng loạt về kho số).
	EventAuditOrphanHoldTransferred = "crm.orphan_hold.transferred"
	// EventAuditHoldEnqueued là sự kiện data được đưa vào hộp thư chờ chia thủ công.
	EventAuditHoldEnqueued = "crm.lead_hold.enqueued"
	// EventAuditHoldAssigned là sự kiện quản lý chia data trong hộp thư cho
	// một người nhận.
	EventAuditHoldAssigned = "crm.lead_hold.assigned"
)

// auditActor dựng thông tin người thực hiện cho nhật ký kiểm toán.
//
// `actor_type` phân biệt Admin hệ thống với nhân viên nghiệp vụ, đúng như
// `yeucau.md` §4 tầng 1 yêu cầu.
func auditActor(actor domain.Actor) (actorType, actorID, actorOrgPath string) {
	return domain.ActorTypeFor(actor.Level), actor.UserID, actor.OrgPath
}

// leadAuditState chụp lại trạng thái nghiệp vụ của lead để đưa vào nhật ký.
//
// Chỉ chụp những trường nghiệp vụ, không chụp SĐT mã hóa hay chỉ mục HMAC: nhật
// ký kiểm toán là kho lưu trữ dài hạn, không nên chứa dữ liệu PII có thể giải
// mã. SĐT chỉ xuất hiện ở dạng đã che.
func leadAuditState(lead domain.Lead) map[string]any {
	return map[string]any{
		"alias_name":        lead.AliasName,
		"source_code":       lead.SourceCode,
		"status":            lead.Status,
		"status_version":    lead.StatusVersion,
		"no_answer_count":   lead.NoAnswerCount,
		"owner_user_id":     lead.OwnerUserID,
		"owner_org_path":    lead.OwnerOrgPath,
		"owner_org_node_id": lead.OwnerOrgNodeID,
		"is_in_pool":        lead.IsInPool,
		"pool_org_path":     lead.PoolOrgPath,
		"pool_priority":     lead.PoolPriorityRank,
		"version":           lead.Version,
		"phone_masked":      lead.PhoneMasked,
	}
}

// emitAudit ghi một sự kiện kiểm toán tầng 2 vào outbox.
//
// Hàm này PHẢI được gọi bên trong transaction của nghiệp vụ, đúng như `emit`.
// Đó là điểm cốt lõi của nguyên tắc Zero-Omission: nghiệp vụ thành công là
// chắc chắn có nhật ký, và nghiệp vụ thất bại thì không có nhật ký (rollback).
//
// `before` và `after` là trạng thái trước và sau khi thay đổi. Cả hai có thể
// là nil khi sự kiện không thay đổi trạng thái nghiệp vụ (ví dụ tạo mới: trạng
// thái trước là rỗng).
func (s *Service) emitAudit(
	ctx context.Context,
	tx Tx,
	eventType string,
	actor domain.Actor,
	treeID int64,
	action string,
	resourceType string,
	resourceID string,
	before map[string]any,
	after map[string]any,
) error {
	actorType, actorID, actorOrgPath := auditActor(actor)
	changed := audit.StateDiff(before, after)
	ev := domain.AuditEvent{
		EventType:     eventType,
		ActorType:     actorType,
		ActorID:       actorID,
		ActorOrgPath:  actorOrgPath,
		TreeID:        treeID,
		Action:        action,
		ResourceType:  resourceType,
		ResourceID:    resourceID,
		BeforeState:   before,
		AfterState:    after,
		ChangedFields: changed,
		OccurredAt:    s.now(),
	}
	if err := audit.Emit(ctx, tx, ev); err != nil {
		return fmt.Errorf("ghi nhật ký kiểm toán %s: %w", eventType, err)
	}
	return nil
}
