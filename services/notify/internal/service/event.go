package service

import (
	"context"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/apexfintech/crm/services/notify/internal/platform/ids"
)

// SourceEvent là một sự kiện nguồn đã được quy thành thông báo.
//
// Sự kiện nguồn đến từ Kafka: data mới tới hàng đợi, data được tự động chia,
// cảnh báo SLA và data bị thu hồi về kho.
type SourceEvent struct {
	// EventType là loại sự kiện gốc.
	EventType string
	// EventCode là mã sự kiện thông báo tương ứng.
	EventCode string
	// RecipientUserID là người nhận.
	RecipientUserID string
	// OrgPath là đường dẫn tổ chức của người nhận, dùng để phân giải chính sách tầng 2.
	OrgPath string
	// TreeID là cây tổ chức của người nhận, dùng để phân giải chính sách tầng cây.
	//
	// Giá trị 0 nghĩa là không xác định được cây: khi đó tầng cấu hình theo cây
	// không áp dụng, và chính sách phân giải như cũ.
	TreeID int64
	// Data là dữ liệu chi tiết của sự kiện.
	Data map[string]any
	// ActionURL là đường dẫn hành động do nguồn sự kiện chỉ định.
	//
	// Rỗng thì dùng đường dẫn mặc định theo mã sự kiện.
	ActionURL string
}

// HandleSourceEvent xử lý một sự kiện nguồn theo chế độ giao hiệu lực.
//
// Ba nhánh xử lý, theo `docs/05` §3:
//   - Chế độ `REALTIME`: ghi thẳng vào `user_notifications`, phát sự kiện
//     `crm.notifications.created` ra outbox và đẩy qua WebSocket.
//   - Chế độ gom tin (`DIGEST_*`): ghi vào bảng đệm `notification_events`, bộ gom
//     tin xử lý sau.
//   - Chế độ `OFF`: bỏ qua hoàn toàn.
//
// Hàm trả về `true` khi sự kiện đã được giao tức thời cho người dùng.
func (s *Service) HandleSourceEvent(ctx context.Context, ev SourceEvent) (bool, error) {
	if ev.EventCode == "" || ev.RecipientUserID == "" {
		return false, fmt.Errorf("sự kiện nguồn thiếu mã sự kiện hoặc người nhận: %w", domain.ErrInvalidInput)
	}

	now := s.now()

	var policy domain.EffectivePolicy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		candidates, err := tx.PolicyCandidates(ctx, ev.EventCode, ev.RecipientUserID, ev.OrgPath)
		if err != nil {
			return err
		}
		policy = domain.ResolvePolicyWithTree(ev.EventCode, candidates, s.treeCandidate(ctx, tx, ev))
		return nil
	})
	if err != nil {
		return false, err
	}

	if !policy.Enabled || policy.Delivery == domain.DeliveryOff {
		return false, nil
	}

	if policy.Delivery == domain.DeliveryRealtime {
		if err := s.deliverRealtime(ctx, ev, policy, now); err != nil {
			return false, err
		}
		return true, nil
	}

	if err := s.bufferDigestEvent(ctx, ev, now); err != nil {
		return false, err
	}
	return false, nil
}

// treeCandidate đọc dòng chính sách cấp cây áp dụng cho sự kiện.
//
// Trả về nil khi không xác định được cây, hoặc cây đó chưa có cấu hình. Khi đó
// chính sách phân giải y hệt trước khi có tầng cây.
func (s *Service) treeCandidate(ctx context.Context, tx Tx, ev SourceEvent) *domain.TreePolicyCandidate {
	if ev.TreeID <= 0 {
		return nil
	}
	candidates, err := tx.TreePolicyCandidates(ctx, ev.EventCode, ev.TreeID)
	if err != nil || len(candidates) == 0 {
		// Lỗi đọc cấu hình cây không được làm hỏng việc giao thông báo: thông báo
		// vẫn được giao theo các tầng còn lại.
		return nil
	}
	return &candidates[0]
}

// deliverRealtime ghi thông báo tức thời, phát sự kiện outbox và đẩy WebSocket.
func (s *Service) deliverRealtime(ctx context.Context, ev SourceEvent, policy domain.EffectivePolicy, now time.Time) error {
	title, summary := domain.RealtimeContent(ev.EventCode, ev.Data)
	payload := map[string]any{
		"action_url":        domain.ResolveActionURL(ev.EventCode, ev.ActionURL),
		"batch_count":       1,
		"individual_events": 1,
		"event_data":        ev.Data,
	}

	n, err := s.buildNotification(ev, title, summary, payload, now)
	if err != nil {
		return err
	}

	eventID, err := ids.NewV7(now)
	if err != nil {
		return fmt.Errorf("sinh mã sự kiện: %w", err)
	}

	err = s.repo.WithTx(ctx, func(tx Tx) error {
		if err := tx.InsertNotification(ctx, n, now); err != nil {
			return err
		}
		body, err := marshalEnvelope(eventID, EventNotificationCreated, now, map[string]any{
			"notification_id": n.ID,
			"user_id":         ev.RecipientUserID,
			"event_code":      ev.EventCode,
			"category":        n.Category,
			"priority":        n.Priority,
			"delivery_mode":   string(policy.Delivery),
			"channels":        policy.Channels,
			"created_at":      now,
		})
		if err != nil {
			return err
		}
		return tx.InsertOutbox(ctx, OutboxEvent{
			EventID:      eventID,
			EventType:    EventNotificationCreated,
			Topic:        TopicNotifications,
			PartitionKey: ev.RecipientUserID,
			Payload:      body,
		})
	})
	if err != nil {
		return err
	}

	// Đẩy tới các phiên WebSocket đang mở. Lỗi đẩy không được làm hỏng việc
	// ghi thông báo: người dùng vẫn thấy thông báo khi mở hộp thư.
	if s.push != nil {
		_ = s.push.PushToUser(ev.RecipientUserID, n)
	}
	s.refreshBadge(ctx, ev.RecipientUserID)
	return nil
}

// bufferDigestEvent ghi sự kiện vào bảng đệm cho bộ gom tin xử lý sau.
//
// Sự kiện REALTIME không ghi vào bảng đệm, vì bộ gom sẽ tạo thêm một thông báo
// trùng nội dung.
func (s *Service) bufferDigestEvent(ctx context.Context, ev SourceEvent, now time.Time) error {
	return s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.InsertDigestEvent(ctx, ev.EventCode, ev.RecipientUserID, ev.OrgPath, ev.TreeID, ev.Data, now)
	})
}

// buildNotification dựng một thông báo cá nhân chưa lưu.
func (s *Service) buildNotification(ev SourceEvent, title, summary string, payload map[string]any, now time.Time) (domain.Notification, error) {
	id, err := ids.NewV7(now)
	if err != nil {
		return domain.Notification{}, fmt.Errorf("sinh mã thông báo: %w", err)
	}
	return domain.Notification{
		ID:              id,
		RecipientUserID: ev.RecipientUserID,
		Category:        domain.CategoryForEvent(ev.EventCode),
		EventCode:       ev.EventCode,
		Priority:        domain.PriorityForEvent(ev.EventCode),
		Title:           title,
		Summary:         summary,
		Payload:         payload,
		CreatedAt:       now,
	}, nil
}
