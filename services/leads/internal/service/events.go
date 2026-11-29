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
	TopicLifecycle = "crm.leads.lifecycle"
	// TopicPool là topic sự kiện kho số. Động cơ kho số (`apex-pool-rs`) và động cơ
	// SLA (`apex-sla-rs`) ghi sự kiện vào cùng bảng `outbox_events` của service Lead,
	// nên relay của service Lead là nơi duy nhất đẩy các topic này lên broker.
	TopicPool = "crm.pool.events"
	// TopicSLA là topic sự kiện của động cơ SLA (thông báo chủ sở hữu, thông báo
	// quản lý, thu hồi kho, điều chỉnh điểm ẩn).
	TopicSLA = "crm.sla.triggers"
	// TopicRevenue là topic sự kiện doanh thu khách hàng. Động cơ hoa hồng 3
	// nguồn nghe topic này để tính Hoa hồng Nguồn 2 và Hoa hồng Nguồn 3.
	TopicRevenue = "crm.revenue.events"
	// TopicAudit là topic sự kiện kiểm toán. Đường ống nhật ký bất biến của
	// `yeucau.md` §4: relay đẩy sự kiện vào đây, consumer Rust `apex-audit-rs`
	// gom lô rồi ghi vào ClickHouse.
	TopicAudit = "crm.audit.events"

	EventLeadCreated = "crm.leads.lead_created"
	EventLeadUpdated = "crm.leads.lead_updated"
	// EventCustomerRevenueRecorded là sự kiện ghi nhận doanh thu từ khách hàng.
	//
	// Theo `yeucau.md` §3.4.D, sự kiện này kích hoạt tính Hoa hồng Nguồn 2
	// (Khách đạt chuẩn - CPA) và chuẩn bị dữ liệu cho Hoa hồng Nguồn 3 (Doanh số).
	EventCustomerRevenueRecorded = "crm.customers.revenue_recorded"
)

// EventTopics trả về mọi topic mà Lead phát ra, để khởi động tạo sẵn.
//
// Broker tắt tự tạo topic (`KAFKA_AUTO_CREATE_TOPICS_ENABLE=false`), nên mọi topic
// có sự kiện ghi vào `outbox_events` đều phải được khai báo ở đây. Thiếu một topic
// thì sự kiện nằm lại trong outbox mà không bao giờ tới broker.
func EventTopics() []string {
	return []string{TopicLifecycle, TopicPool, TopicSLA, TopicRevenue, TopicAudit}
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
