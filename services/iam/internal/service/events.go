package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"
)

// Tên topic Kafka của các sự kiện IAM. Mỗi sự kiện có event_type trùng tên topic.
const (
	TopicUserActivated   = "crm.iam.user_activated"
	TopicUserDeactivated = "crm.iam.user_deactivated"
	TopicOrgNodeCreated  = "crm.org.node_created"
	// TopicUserTransferred phát khi nhân sự chuyển nút tổ chức. Giai đoạn 3
	// dùng topic này để dựng lại kênh chat theo nhánh.
	TopicUserTransferred = "crm.iam.user_transferred"
	// TopicFeatureFlagUpdated phát khi cờ tính năng đổi trạng thái.
	TopicFeatureFlagUpdated = "crm.org.node_feature_flag_updated"
	// TopicPasswordSetupRequired phát khi hồ sơ nhân sự được kích hoạt và
	// cần đặt mật khẩu.
	//
	// Yêu cầu người dùng: "sau khi đăng ký được phê duyệt thành công thì tự
	// động có thông báo đặt mật khẩu mới bấm vào ra trang đặt mật khẩu".
	//
	// Payload mang `action_url` trỏ tới trang đặt mật khẩu kèm token. Token
	// là secret nên chỉ đi trong sự kiện nội bộ, không ghi ra log.
	TopicPasswordSetupRequired = "crm.iam.password_setup_required"
)

// EventTopics trả về mọi topic mà IAM phát ra, để khởi động tạo sẵn.
func EventTopics() []string {
	return []string{
		TopicUserActivated,
		TopicUserDeactivated,
		TopicOrgNodeCreated,
		TopicUserTransferred,
		TopicFeatureFlagUpdated,
		TopicPasswordSetupRequired,
	}
}

// OutboxEvent là sự kiện được ghi vào outbox trong cùng transaction với nghiệp vụ.
type OutboxEvent struct {
	EventID      string
	Topic        string
	PartitionKey string
	Payload      []byte
}

// envelope là phong bì chuẩn của mọi sự kiện IAM gửi lên Kafka.
type envelope struct {
	EventID    string         `json:"event_id"`
	EventType  string         `json:"event_type"`
	OccurredAt time.Time      `json:"occurred_at"`
	Payload    map[string]any `json:"payload"`
}

// emit ghi một sự kiện vào outbox. Phải gọi trong transaction của nghiệp vụ.
// Khóa phân vùng là tree_id để giữ thứ tự sự kiện trong cùng một cây.
func (s *Service) emit(ctx context.Context, tx Tx, topic string, treeID int64, payload map[string]any) error {
	id, err := newEventID()
	if err != nil {
		return fmt.Errorf("sinh mã sự kiện: %w", err)
	}
	body, err := json.Marshal(envelope{
		EventID:    id,
		EventType:  topic,
		OccurredAt: s.clock.Now().UTC(),
		Payload:    payload,
	})
	if err != nil {
		return fmt.Errorf("mã hóa sự kiện: %w", err)
	}
	ev := OutboxEvent{
		EventID:      id,
		Topic:        topic,
		PartitionKey: fmt.Sprintf("%d", treeID),
		Payload:      body,
	}
	if err := tx.InsertOutbox(ctx, ev); err != nil {
		return fmt.Errorf("ghi sự kiện outbox: %w", err)
	}
	return nil
}

// newEventID sinh UUIDv4 dạng chuỗi.
func newEventID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
