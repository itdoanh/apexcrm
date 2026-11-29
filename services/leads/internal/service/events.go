package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
	"github.com/apexfintech/crm/services/leads/internal/platform/ids"
)

// Tên topic Kafka và loại sự kiện của Lead. Mọi sự kiện Lead đi qua một topic lifecycle.
const (
	TopicLifecycle   = "crm.leads.lifecycle"
	EventLeadCreated = "crm.leads.lead_created"
	EventLeadUpdated = "crm.leads.lead_updated"
)

// EventTopics trả về mọi topic mà Lead phát ra, để khởi động tạo sẵn.
func EventTopics() []string {
	return []string{TopicLifecycle}
}

// OutboxEvent là sự kiện được ghi vào outbox trong cùng transaction với nghiệp vụ.
type OutboxEvent struct {
	EventID      string
	EventType    string
	Topic        string
	PartitionKey string
	Payload      []byte
}

// envelope là phong bì chuẩn của sự kiện Lead gửi lên Kafka.
type envelope struct {
	EventID    string         `json:"event_id"`
	EventType  string         `json:"event_type"`
	OccurredAt time.Time      `json:"occurred_at"`
	Payload    map[string]any `json:"payload"`
}

// emit ghi một sự kiện vào outbox. Phải gọi trong transaction của nghiệp vụ.
// Payload chỉ chứa SĐT đã che. Khóa phân vùng là lead_id để giữ thứ tự sự kiện của từng lead.
func (s *Service) emit(ctx context.Context, tx Tx, eventType string, lead domain.Lead, changed []string) error {
	now := s.clock.Now().UTC()
	id, err := ids.NewV7(now)
	if err != nil {
		return fmt.Errorf("sinh mã sự kiện: %w", err)
	}
	payload := map[string]any{
		"lead_id":        lead.ID,
		"tree_id":        lead.TreeID,
		"owner_user_id":  lead.OwnerUserID,
		"owner_org_path": lead.OwnerOrgPath,
		"source_code":    lead.SourceCode,
		"status":         lead.Status,
		"phone_masked":   lead.PhoneMasked,
		"version":        lead.Version,
	}
	// Chỉ có lead thuộc một nguồn cụ thể mới mang source_id. Động cơ phân bổ dùng
	// trường này để chọn chính sách theo nguồn; thiếu thì áp dụng chính sách chung.
	if lead.SourceID != nil {
		payload["source_id"] = *lead.SourceID
	}
	if changed != nil {
		payload["changed_fields"] = changed
	}
	body, err := json.Marshal(envelope{
		EventID:    id,
		EventType:  eventType,
		OccurredAt: now,
		Payload:    payload,
	})
	if err != nil {
		return fmt.Errorf("mã hóa sự kiện: %w", err)
	}
	ev := OutboxEvent{
		EventID:      id,
		EventType:    eventType,
		Topic:        TopicLifecycle,
		PartitionKey: lead.ID,
		Payload:      body,
	}
	if err := tx.InsertOutbox(ctx, ev); err != nil {
		return fmt.Errorf("ghi sự kiện outbox: %w", err)
	}
	return nil
}
