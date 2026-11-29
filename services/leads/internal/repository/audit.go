package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/audit"
	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/relay"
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

// AuditSource là nguồn outbox của nhật ký kiểm toán.
//
// Nó tách khỏi `Store` vì bảng `outbox_audit_events` có vòng đời riêng: nhật ký
// tầng 1 được ghi sau khi request đã xử lý xong, nên không gắn với transaction
// nghiệp vụ nào.
type AuditSource struct {
	store *Store
}

// NewAuditSource tạo nguồn outbox nhật ký kiểm toán từ kho dữ liệu.
func NewAuditSource(store *Store) *AuditSource {
	return &AuditSource{store: store}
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

// ProcessBatch lấy tối đa limit dòng nhật ký chưa gửi, gửi lên broker rồi đánh
// dấu đã gửi.
//
// Cơ chế khóa `FOR UPDATE SKIP LOCKED` giống relay của bảng `outbox_events`, nên
// nhiều tiến trình relay chạy song song không gửi trùng một dòng.
func (a *AuditSource) ProcessBatch(ctx context.Context, limit int, publish relay.PublishFunc) (int, error) {
	tx, err := a.store.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("mở transaction outbox kiểm toán: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		`SELECT id, event_id, event_type, tree_id, actor_type, COALESCE(actor_id::text, ''),
		        actor_email, COALESCE(actor_org_path::text, ''), action, resource_type, resource_id,
		        http_method, http_path, http_status, ip_address, user_agent, device_id,
		        COALESCE(before_state::text, ''), COALESCE(after_state::text, ''), changed_fields,
		        risk_flag, latency_ms, occurred_at
		 FROM outbox_audit_events
		 WHERE published_at IS NULL
		 ORDER BY id
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, fmt.Errorf("đọc outbox kiểm toán: %w", err)
	}
	var batch []relay.Record
	for rows.Next() {
		var (
			r           relay.Record
			ev          domain.AuditEvent
			beforeText  string
			afterText   string
			occurredAt  = new(time.Time)
			riskFlag    uint8
			latencyMS   int
			httpStatus  int
			changedList []string
		)
		if err := rows.Scan(&r.ID, &ev.EventID, &ev.EventType, &ev.TreeID, &ev.ActorType, &ev.ActorID,
			&ev.ActorEmail, &ev.ActorOrgPath, &ev.Action, &ev.ResourceType, &ev.ResourceID,
			&ev.HTTPMethod, &ev.HTTPPath, &httpStatus, &ev.IPAddress, &ev.UserAgent, &ev.DeviceID,
			&beforeText, &afterText, &changedList,
			&riskFlag, &latencyMS, occurredAt); err != nil {
			rows.Close()
			return 0, fmt.Errorf("quét dòng outbox kiểm toán: %w", err)
		}
		ev.HTTPStatus = httpStatus
		ev.RiskFlag = riskFlag
		ev.LatencyMS = latencyMS
		ev.ChangedFields = changedList
		ev.OccurredAt = occurredAt.UTC()
		if beforeText != "" {
			if err := json.Unmarshal([]byte(beforeText), &ev.BeforeState); err != nil {
				rows.Close()
				return 0, fmt.Errorf("giải mã trạng thái trước của sự kiện %s: %w", ev.EventID, err)
			}
		}
		if afterText != "" {
			if err := json.Unmarshal([]byte(afterText), &ev.AfterState); err != nil {
				rows.Close()
				return 0, fmt.Errorf("giải mã trạng thái sau của sự kiện %s: %w", ev.EventID, err)
			}
		}
		body, err := ev.Payload()
		if err != nil {
			rows.Close()
			return 0, fmt.Errorf("mã hóa phong bì sự kiện kiểm toán %s: %w", ev.EventID, err)
		}
		r.Topic = audit.Topic
		r.PartitionKey = ev.ActorID
		r.Payload = body
		batch = append(batch, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, fmt.Errorf("duyệt outbox kiểm toán: %w", err)
	}
	rows.Close()
	if len(batch) == 0 {
		return 0, nil
	}

	failed, err := publish(ctx, batch)
	if err != nil {
		return 0, fmt.Errorf("gửi lô nhật ký kiểm toán: %w", err)
	}
	for _, r := range batch {
		if perr, bad := failed[r.ID]; bad {
			_, err = tx.Exec(ctx,
				`UPDATE outbox_audit_events SET attempts = attempts + 1, last_error = $2 WHERE id = $1`,
				r.ID, perr.Error())
		} else {
			_, err = tx.Exec(ctx,
				`UPDATE outbox_audit_events SET published_at = NOW(), attempts = attempts + 1, last_error = '' WHERE id = $1`,
				r.ID)
		}
		if err != nil {
			return 0, fmt.Errorf("cập nhật trạng thái nhật ký kiểm toán %d: %w", r.ID, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit lô nhật ký kiểm toán: %w", err)
	}
	return len(batch), nil
}

// Compile-time kiểm tra AuditSource đáp ứng cổng relay.Source.
var _ relay.Source = (*AuditSource)(nil)

// Compile-time kiểm tra Store cung cấp ghi nhật ký tầng 1.
var _ audit.Writer = (*Store)(nil)
