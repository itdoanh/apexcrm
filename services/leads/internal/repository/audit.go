package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/apexfintech/crm/services/leads/internal/audit"
	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// InsertAuditEvent ghi một dòng nhật ký kiểm toán vào bảng `outbox_audit_events`.
//
// Hàm này chạy trong transaction của nghiệp vụ, nên nghiệp vụ thành công là
// chắc chắn có dòng nhật ký (nguyên tắc Zero-Omission của `yeucau.md` §4).
func (t *txStore) InsertAuditEvent(ctx context.Context, ev domain.AuditEvent) error {
	before, err := marshalState(ev.BeforeState)
	if err != nil {
		return fmt.Errorf("mã hóa trạng thái trước: %w", err)
	}
	after, err := marshalState(ev.AfterState)
	if err != nil {
		return fmt.Errorf("mã hóa trạng thái sau: %w", err)
	}
	changed := ev.ChangedFields
	if changed == nil {
		changed = []string{}
	}
	_, err = t.tx.Exec(ctx,
		`INSERT INTO outbox_audit_events
		   (event_id, event_type, tree_id, actor_type, actor_id, actor_email, actor_org_path,
		    action, resource_type, resource_id,
		    http_method, http_path, http_status, ip_address, user_agent, device_id,
		    before_state, after_state, changed_fields, risk_flag, latency_ms, occurred_at)
		 VALUES ($1::uuid, $2, $3, $4, NULLIF($5, '')::uuid, $6, NULLIF($7, '')::text::ltree,
		         $8, $9, $10,
		         $11, $12, $13, $14, $15, $16,
		         $17::jsonb, $18::jsonb, $19, $20, $21, $22)`,
		ev.EventID, ev.EventType, ev.TreeID, ev.ActorType, ev.ActorID, ev.ActorEmail, ev.ActorOrgPath,
		ev.Action, ev.ResourceType, ev.ResourceID,
		ev.HTTPMethod, ev.HTTPPath, ev.HTTPStatus, ev.IPAddress, ev.UserAgent, ev.DeviceID,
		before, after, changed, ev.RiskFlag, ev.LatencyMS, ev.OccurredAt,
	)
	return mapErr("ghi nhật ký kiểm toán", err)
}

// marshalState chuyển trạng thái nghiệp vụ thành JSONB.
//
// Trạng thái rỗng được ghi là `NULL` thay vì `{}`, để phân biệt "sự kiện tầng 2
// không có trạng thái" với "sự kiện tầng 2 có trạng thái rỗng". Cột `before_state`
// và `after_state` của ClickHouse cũng dùng chuỗi rỗng cho trường hợp này.
//
// Giá trị `NULL` trả về khi không có trạng thái. Chuỗi rỗng không dùng được vì
// PostgreSQL ép kiểu `”::jsonb` sẽ báo lỗi cú pháp JSON.
func marshalState(state map[string]any) (any, error) {
	if state == nil {
		return nil, nil
	}
	body, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	return string(body), nil
}

// InsertAuditEvent ghi một dòng nhật ký kiểm toán ngoài transaction nghiệp vụ.
//
// Chỉ dùng cho tầng 1 (telemetry truy cập), vì tầng 2 bắt buộc nằm trong cùng
// transaction với nghiệp vụ.
func (s *Store) InsertAuditEvent(ctx context.Context, ev domain.AuditEvent) error {
	before, err := marshalState(ev.BeforeState)
	if err != nil {
		return fmt.Errorf("mã hóa trạng thái trước: %w", err)
	}
	after, err := marshalState(ev.AfterState)
	if err != nil {
		return fmt.Errorf("mã hóa trạng thái sau: %w", err)
	}
	changed := ev.ChangedFields
	if changed == nil {
		changed = []string{}
	}
	_, err = s.pool.Exec(ctx,
		`INSERT INTO outbox_audit_events
		   (event_id, event_type, tree_id, actor_type, actor_id, actor_email, actor_org_path,
		    action, resource_type, resource_id,
		    http_method, http_path, http_status, ip_address, user_agent, device_id,
		    before_state, after_state, changed_fields, risk_flag, latency_ms, occurred_at)
		 VALUES ($1::uuid, $2, $3, $4, NULLIF($5, '')::uuid, $6, NULLIF($7, '')::text::ltree,
		         $8, $9, $10,
		         $11, $12, $13, $14, $15, $16,
		         $17::jsonb, $18::jsonb, $19, $20, $21, $22)`,
		ev.EventID, ev.EventType, ev.TreeID, ev.ActorType, ev.ActorID, ev.ActorEmail, ev.ActorOrgPath,
		ev.Action, ev.ResourceType, ev.ResourceID,
		ev.HTTPMethod, ev.HTTPPath, ev.HTTPStatus, ev.IPAddress, ev.UserAgent, ev.DeviceID,
		before, after, changed, ev.RiskFlag, ev.LatencyMS, ev.OccurredAt,
	)
	return mapErr("ghi nhật ký kiểm toán", err)
}

// Compile-time kiểm tra Store cung cấp ghi nhật ký tầng 1.
var _ audit.Writer = (*Store)(nil)
