// Package kafka cung cấp consumer Kafka cho Trung tâm Thông báo.
//
// Trước đây phần gom tin (digest aggregator) chạy bằng crate Rust
// `apex-notify-rs`. Theo quyết định kiến trúc mới, Phân hệ 7 gộp về 100% Go:
// một service nhỏ chỉ chạy cronjob gom tin mỗi 60 giây thì không đáng để duy
// trì hai hệ sinh thái song song (nhân đôi chi phí CI/CD và độ phức tạp build).
//
// Consumer nghe các topic sự kiện nguồn, phân giải chính sách 3 tầng rồi
// giao tức thời hoặc ghi vào bảng đệm cho bộ gom tin xử lý sau.
package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/twmb/franz-go/pkg/kgo"
)

// Topic của các sự kiện nguồn mà Trung tâm Thông báo lắng nghe.
const (
	// TopicLeadLifecycle chứa sự kiện lead được tạo và lead được chia.
	TopicLeadLifecycle = "crm.leads.lifecycle"
	// TopicSLATriggers chứa sự kiện cảnh báo SLA.
	TopicSLATriggers = "crm.sla.triggers"
	// TopicPoolEvents chứa sự kiện kho số.
	TopicPoolEvents = "crm.pool.events"
)

// ConsumerGroup là nhóm consumer của Trung tâm Thông báo.
const ConsumerGroup = "apex-notify"

// Loại sự kiện nguồn mà Trung tâm Thông báo quan tâm.
const (
	// EventDistributed là sự kiện data đã được tự động chia xuống nhánh dưới.
	EventDistributed = "crm.leads.distributed"
	// EventLeadCreated là sự kiện data mới tới hàng đợi.
	EventLeadCreated = "crm.leads.lead_created"
	// EventNotifyOwner là cảnh báo SLA tới chủ sở hữu.
	EventNotifyOwner = "crm.sla.notify_owner"
	// EventNotifyManager là cảnh báo SLA tới quản lý.
	EventNotifyManager = "crm.sla.notify_manager"
	// EventLeadReclaimed là sự kiện data bị thu hồi về kho.
	EventLeadReclaimed = "crm.sla.lead_reclaimed"
)

// Mã sự kiện thông báo tương ứng với sự kiện nguồn.
const (
	// EventCodeManualDataArrived là mã cho data mới chờ chia thủ công.
	EventCodeManualDataArrived = "MANUAL_DATA_ARRIVED"
	// EventCodeAutoDataDistributed là mã cho data được chia tự động.
	EventCodeAutoDataDistributed = "AUTO_DATA_DISTRIBUTED"
	// EventCodeSLAComplianceAlert là mã cho cảnh báo SLA.
	EventCodeSLAComplianceAlert = "SLA_COMPLIANCE_ALERT"
	// EventCodeLeadReclaimedToPool là mã cho data bị thu hồi về kho.
	EventCodeLeadReclaimedToPool = "LEAD_RECLAIMED_TO_POOL"
)

// ErrNoEvent là lỗi khi sự kiện không thuộc loại Trung tâm Thông báo quan tâm.
//
// Đây KHÔNG phải lỗi: sự kiện của service khác trên cùng topic chỉ được bỏ qua.
var ErrNoEvent = errors.New("sự kiện không thuộc Trung tâm Thông báo")

// envelope là phong bì sự kiện chuẩn của hệ thống.
type envelope struct {
	EventType string          `json:"event_type"`
	Payload   payloadEnvelope `json:"payload"`
}

// payloadEnvelope là phần payload của phong bì sự kiện.
type payloadEnvelope struct {
	LeadID              string `json:"lead_id"`
	TreeID              int64  `json:"tree_id"`
	OwnerUserID         string `json:"owner_user_id"`
	OwnerOrgPath        string `json:"owner_org_path"`
	RecipientUserID     string `json:"recipient_user_id"`
	SourceCode          string `json:"source_code"`
	Status              string `json:"status"`
	LeadCount           int64  `json:"lead_count"`
	StatusVersion       int32  `json:"status_version"`
	PoolOrgPath         string `json:"pool_org_path"`
	PreviousOwnerUserID string `json:"previous_owner_user_id"`
}

// SourceEvent là một sự kiện nguồn đã quy được thành thông báo.
type SourceEvent struct {
	// EventType là loại sự kiện gốc.
	EventType string
	// EventCode là mã sự kiện thông báo tương ứng.
	EventCode string
	// RecipientUserID là người nhận thông báo.
	RecipientUserID string
	// OrgPath là đường dẫn tổ chức của người nhận, dùng để phân giải chính sách tầng 2.
	OrgPath string
	// Data là dữ liệu chi tiết để dựng nội dung thông báo.
	Data map[string]any
}

// Decode chuyển byte thô từ Kafka thành sự kiện nguồn.
//
// Trả `ErrNoEvent` khi sự kiện không thuộc loại Trung tâm Thông báo quan tâm.
// Trả lỗi khác khi JSON hỏng.
func Decode(raw []byte) (*SourceEvent, error) {
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("giải mã phong bì sự kiện: %w", err)
	}
	p := env.Payload

	var eventCode, recipient string
	switch env.EventType {
	case EventDistributed:
		recipient = p.OwnerUserID
		eventCode = EventCodeAutoDataDistributed
	case EventLeadCreated:
		// Sự kiện data mới không có người nhận cụ thể: người nhận là quản lý của
		// nút chứa data. Chế độ giao cho sự kiện này thuộc về cấp quản lý và
		// được phân giải theo chính sách 3 tầng của chính người đó.
		recipient = p.OwnerUserID
		eventCode = EventCodeManualDataArrived
	case EventNotifyOwner, EventNotifyManager:
		recipient = p.RecipientUserID
		eventCode = EventCodeSLAComplianceAlert
	case EventLeadReclaimed:
		// Người nhận là chủ sở hữu cũ, vì doanh nghiệp thu hồi data của người đó.
		recipient = p.PreviousOwnerUserID
		eventCode = EventCodeLeadReclaimedToPool
	default:
		return nil, ErrNoEvent
	}

	if strings.TrimSpace(recipient) == "" {
		// Sự kiện không có người nhận thì không có ai để gửi. Bỏ qua, không phải lỗi.
		return nil, ErrNoEvent
	}

	data := map[string]any{"lead_id": p.LeadID, "tree_id": p.TreeID}
	if p.SourceCode != "" {
		data["source_name"] = p.SourceCode
	}
	if p.Status != "" {
		data["status"] = p.Status
	}
	if p.LeadCount != 0 {
		data["lead_count"] = p.LeadCount
	}
	if p.StatusVersion != 0 {
		data["status_version"] = p.StatusVersion
	}
	if p.PoolOrgPath != "" {
		data["pool_org_path"] = p.PoolOrgPath
	}

	return &SourceEvent{
		EventType:       env.EventType,
		EventCode:       eventCode,
		RecipientUserID: recipient,
		OrgPath:         p.OwnerOrgPath,
		Data:            data,
	}, nil
}

// Consumer đọc sự kiện từ Kafka và chuyển cho hàm xử lý.
type Consumer struct {
	client *kgo.Client
	// Handler xử lý một sự kiện nguồn. Trả lỗi thì sự kiện được ghi log và bỏ qua.
	Handler func(ctx context.Context, ev *SourceEvent) error
	// Logger ghi lại sự kiện lỗi.
	Logger Logger
}

// Logger là giao diện ghi log tối giản, để package này không phụ thuộc slog.
type Logger interface {
	ErrorContext(ctx context.Context, msg string, args ...any)
	InfoContext(ctx context.Context, msg string, args ...any)
}

// NewConsumer tạo consumer tham gia nhóm `apex-notify` trên ba topic nguồn.
func NewConsumer(brokers string, handler func(ctx context.Context, ev *SourceEvent) error, logger Logger) (*Consumer, error) {
	seeds := splitBrokers(brokers)
	if len(seeds) == 0 {
		return nil, errors.New("thiếu danh sách broker Kafka")
	}
	if handler == nil {
		return nil, errors.New("thiếu hàm xử lý sự kiện")
	}
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(seeds...),
		kgo.ConsumerGroup(ConsumerGroup),
		kgo.ConsumeTopics(TopicLeadLifecycle, TopicSLATriggers, TopicPoolEvents),
		kgo.DisableAutoCommit(),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		return nil, fmt.Errorf("tạo client Kafka: %w", err)
	}
	return &Consumer{client: cl, Handler: handler, Logger: logger}, nil
}

// Close đóng consumer.
func (c *Consumer) Close() {
	c.client.Close()
}

// Ping kiểm tra kết nối tới broker.
func (c *Consumer) Ping(ctx context.Context) error {
	if err := c.client.Ping(ctx); err != nil {
		return fmt.Errorf("ping Kafka: %w", err)
	}
	return nil
}

// Run đọc và xử lý sự kiện liên tục cho tới khi ctx bị hủy.
//
// Offset được commit sau khi xử lý xong, nên sự kiện không bị mất khi tiến
// trình khởi động lại. Sự kiện không đọc được chỉ được ghi log rồi bỏ qua: nhật ký
// thông báo không được phép làm hỏng cả nhóm consumer.
func (c *Consumer) Run(ctx context.Context) error {
	for {
		fetches := c.client.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err := fetches.Err(); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("đọc sự kiện Kafka: %w", err)
		}
		fetches.EachRecord(func(r *kgo.Record) {
			ev, err := Decode(r.Value)
			if err != nil {
				if !errors.Is(err, ErrNoEvent) {
					// Bản ghi hỏng: bỏ qua, không dừng consumer.
					c.logError(ctx, "bỏ qua sự kiện không đọc được", "topic", r.Topic, "error", err)
				}
				return
			}
			if err := c.Handler(ctx, ev); err != nil {
				// Lỗi xử lý không được chặn consumer.
				c.logError(ctx, "xử lý sự kiện thông báo lỗi",
					"event_code", ev.EventCode, "recipient", ev.RecipientUserID, "error", err)
			}
		})
		if err := c.client.CommitUncommittedOffsets(ctx); err != nil && ctx.Err() == nil {
			return fmt.Errorf("commit offset Kafka: %w", err)
		}
	}
}

// logError ghi log lỗi nếu logger có sẵn.
func (c *Consumer) logError(ctx context.Context, msg string, args ...any) {
	if c.Logger != nil {
		c.Logger.ErrorContext(ctx, msg, args...)
	}
}
