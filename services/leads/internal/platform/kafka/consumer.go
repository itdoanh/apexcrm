// Package kafka cung cấp consumer Kafka cho service Lead.
//
// Consumer nghe topic của IAM để biết khi nào một nhân sự nghỉ việc. Khi đó,
// data của nhân sự đó chuyển sang trạng thái treo ORPHAN_HOLD để cấp trên
// bàn giao (`yeucau.md` §2.4.4).
package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
)

// retryDelay là thời gian chờ trước khi thử lại khi Kafka báo lỗi tạm thời.
const retryDelay = 3 * time.Second

// Topic chứa sự kiện nhân sự nghỉ việc.
//
// IAM phát mỗi loại sự kiện trên một topic riêng, nên service Lead chỉ nghe
// đúng topic `crm.iam.user_deactivated`.
const TopicIAMUserDeactivated = "crm.iam.user_deactivated"

// ConsumerGroup là nhóm consumer của service Lead.
const ConsumerGroup = "apex-leads-orphan"

// Loại sự kiện IAM mà service Lead quan tâm.
//
// IAM phát mỗi sự kiện trên một topic riêng với `event_type` trùng tên topic.
// Service Lead chỉ nghe topic vòng đời nhân sự, nên `event_type` trong phong bì
// là `crm.iam.user_deactivated`.
const EventUserDeactivated = "crm.iam.user_deactivated"

// ErrNoEvent là lỗi khi sự kiện không thuộc loại service Lead quan tâm.
//
// Đây KHÔNG phải lỗi: sự kiện của service khác trên cùng topic chỉ được bỏ qua.
var ErrNoEvent = errors.New("sự kiện không thuộc service Lead")

// envelope là phong bì sự kiện chuẩn của hệ thống.
type envelope struct {
	EventType string          `json:"event_type"`
	Payload   payloadEnvelope `json:"payload"`
}

// payloadEnvelope là phần payload của phong bì sự kiện.
type payloadEnvelope struct {
	UserID    string `json:"user_id"`
	TreeID    int64  `json:"tree_id"`
	OrgPath   string `json:"org_path"`
	OrgNodeID int64  `json:"org_node_id"`
}

// DeactivationEvent là sự kiện một nhân sự nghỉ việc.
type DeactivationEvent struct {
	// UserID là nhân sự nghỉ việc.
	UserID string
	// TreeID là cây tổ chức sở hữu nhân sự.
	TreeID int64
	// OrgPath là nhánh tổ chức của nhân sự. Data của nhân sự nằm trong nhánh
	// này, nên đây là phạm vi cần đánh dấu treo.
	OrgPath string
	// OrgNodeID là nút tổ chức của nhân sự.
	OrgNodeID int64
}

// Decode chuyển byte thô từ Kafka thành sự kiện nghỉ việc.
//
// Trả `ErrNoEvent` khi sự kiện không phải `crm.iam.user_deactivated`.
func Decode(raw []byte) (*DeactivationEvent, error) {
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("giải mã phong bì sự kiện: %w", err)
	}
	if env.EventType != EventUserDeactivated {
		return nil, ErrNoEvent
	}
	p := env.Payload
	if strings.TrimSpace(p.UserID) == "" {
		return nil, fmt.Errorf("sự kiện nghỉ việc thiếu user_id")
	}
	if p.TreeID <= 0 {
		return nil, fmt.Errorf("sự kiện nghỉ việc thiếu tree_id")
	}
	if strings.TrimSpace(p.OrgPath) == "" {
		return nil, fmt.Errorf("sự kiện nghỉ việc thiếu org_path")
	}
	return &DeactivationEvent{
		UserID:    p.UserID,
		TreeID:    p.TreeID,
		OrgPath:   p.OrgPath,
		OrgNodeID: p.OrgNodeID,
	}, nil
}

// Consumer đọc sự kiện từ Kafka và chuyển cho hàm xử lý.
type Consumer struct {
	client *kgo.Client
	// Handler xử lý một sự kiện nghỉ việc. Trả lỗi thì sự kiện được ghi log và bỏ qua.
	Handler func(ctx context.Context, ev *DeactivationEvent) error
	// Logger ghi lại sự kiện lỗi.
	Logger Logger
}

// Logger là giao diện ghi log tối giản, để package này không phụ thuộc slog.
type Logger interface {
	ErrorContext(ctx context.Context, msg string, args ...any)
	InfoContext(ctx context.Context, msg string, args ...any)
}

// NewConsumer tạo consumer tham gia nhóm `apex-leads-orphan`.
func NewConsumer(brokers string, handler func(ctx context.Context, ev *DeactivationEvent) error, logger Logger) (*Consumer, error) {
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
		kgo.ConsumeTopics(TopicIAMUserDeactivated),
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
// Lỗi tạm thời của broker KHÔNG được làm chết consumer: xem `services/notify`
// để biết lý do và cách phân loại lỗi.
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
			if laiLoiTamThoi(err) {
				c.logError(ctx, "lỗi Kafka tạm thời, thử lại",
					"error", err, "cho_ms", retryDelay.Milliseconds())
				if !sleepCtx(ctx, retryDelay) {
					return nil
				}
				continue
			}
			return fmt.Errorf("đọc sự kiện Kafka: %w", err)
		}
		fetches.EachRecord(func(r *kgo.Record) {
			ev, err := Decode(r.Value)
			if err != nil {
				if !errors.Is(err, ErrNoEvent) {
					c.logError(ctx, "bỏ qua sự kiện không đọc được", "topic", r.Topic, "error", err)
				}
				return
			}
			if err := c.Handler(ctx, ev); err != nil {
				c.logError(ctx, "xử lý sự kiện nghỉ việc lỗi",
					"user_id", ev.UserID, "error", err)
			}
		})
		if err := c.client.CommitUncommittedOffsets(ctx); err != nil && ctx.Err() == nil {
			if laiLoiTamThoi(err) {
				c.logError(ctx, "commit offset Kafka lỗi tạm thời, thử lại",
					"error", err, "cho_ms", retryDelay.Milliseconds())
				if !sleepCtx(ctx, retryDelay) {
					return nil
				}
				continue
			}
			return fmt.Errorf("commit offset Kafka: %w", err)
		}
	}
}

// sleepCtx chờ trong khoảng thời gian đã cho, hoặc tới khi ctx bị hủy.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// laiLoiTamThoi cho biết lỗi Kafka có phải lỗi tạm thời hay không.
//
// Ranh giới này quan trọng: nếu coi mọi lỗi là tạm thời thì consumer quay vòng
// vô hạn với một lỗi cấu hình sai mà không bao giờ tự hết. Nếu coi mọi lỗi là
// chết được thì consumer dừng hẳn mỗi lần broker khởi động lại.
func laiLoiTamThoi(err error) bool {
	if kerr.IsRetriable(err) {
		return true
	}
	var kerrErr *kerr.Error
	if errors.As(err, &kerrErr) {
		switch kerrErr.Code {
		case 22, 25, 27:
			// ILLEGAL_GENERATION, UNKNOWN_MEMBER_ID, REBALANCE_IN_PROGRESS.
			return true
		}
	}
	var firstRead *kgo.ErrFirstReadEOF
	if errors.As(err, &firstRead) {
		return true
	}
	if errors.Is(err, net.ErrClosed) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	return false
}

// logError ghi log lỗi nếu logger có sẵn.
func (c *Consumer) logError(ctx context.Context, msg string, args ...any) {
	if c.Logger != nil {
		c.Logger.ErrorContext(ctx, msg, args...)
	}
}
