package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/apexfintech/crm/services/notify/internal/platform/ids"
)

const (
	// DigestScanWindow là cửa sổ tối thiểu để quét sự kiện chờ gom.
	//
	// Cửa sổ này phải LỚN hơn cửa sổ gom lớn nhất (1 giờ) để bắt được sự kiện
	// nằm ngoài cửa sổ gom của chính sách hiện tại. Nếu không, sự kiện đó sẽ
	// không bao giờ được gom và thông báo sẽ mất.
	DigestScanWindow = 2 * time.Hour
	// DigestInterval là chu kỳ chạy của bộ gom tin.
	DigestInterval = 60 * time.Second
)

// DigestWindow là cửa sổ gom tin của một chế độ giao, tính bằng giây.
//
// Trả về `false` khi chế độ giao không gom tin (REALTIME hoặc OFF).
func DigestWindow(mode domain.DeliveryMode) (time.Duration, bool) {
	switch mode {
	case domain.DeliveryDigest5M:
		return 5 * time.Minute, true
	case domain.DeliveryDigest15M:
		return 15 * time.Minute, true
	case domain.DeliveryDigestHourly:
		return time.Hour, true
	default:
		return 0, false
	}
}

// DigestSummary là tóm tắt một vòng gom tin.
type DigestSummary struct {
	// Groups là số nhóm sự kiện đã xử lý.
	Groups int `json:"groups"`
	// Notifications là số thông báo đã tạo.
	Notifications int `json:"notifications"`
	// Discarded là số nhóm bị bỏ qua vì chế độ giao là OFF.
	Discarded int `json:"discarded"`
}

// RunDigestAggregator chạy bộ gom tin liên tục, mỗi vòng cách nhau
// `DigestInterval`.
//
// Bộ gom tin chạy trong service Go thay cho crate Rust `apex-notify-rs`, vì một
// service nhỏ chỉ chạy cronjob gom tin mỗi 60 giây không đáng để duy trì hai
// hệ sinh thái song song.
func (s *Service) RunDigestAggregator(ctx context.Context, logger *slog.Logger) error {
	ticker := time.NewTicker(DigestInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			summary, err := s.RunDigestOnce(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				// Lỗi một vòng gom không được dừng bộ gom: vòng sau sẽ thử lại.
				logger.ErrorContext(ctx, "vòng gom tin thất bại", "error", err)
				continue
			}
			if summary.Groups > 0 {
				logger.InfoContext(ctx, "vòng gom tin hoàn tất",
					"nhom", summary.Groups,
					"thong_bao", summary.Notifications,
					"bo_qua", summary.Discarded)
			}
		}
	}
}

// RunDigestOnce chạy một vòng gom tin: quét nhóm sự kiện chờ gom, phân giải
// chính sách cho từng nhóm rồi gom thành thông báo.
//
// Hàm này được tách riêng để kiểm thử gọi trực tiếp, không cần chờ ticker.
func (s *Service) RunDigestOnce(ctx context.Context) (DigestSummary, error) {
	now := s.now()
	summary := DigestSummary{}

	var groups []DigestGroup
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		rows, err := tx.PendingDigestGroups(ctx, now.Add(-DigestScanWindow), "")
		if err != nil {
			return err
		}
		groups = rows
		return nil
	})
	if err != nil {
		return summary, err
	}

	for _, g := range groups {
		summary.Groups++
		created, err := s.aggregateGroup(ctx, g, now)
		if err != nil {
			// Lỗi một nhóm không được chặn các nhóm còn lại.
			continue
		}
		if created {
			summary.Notifications++
		} else {
			summary.Discarded++
		}
	}
	return summary, nil
}

// aggregateGroup gom các sự kiện của một nhóm thành một thông báo.
//
// Trả về `true` khi đã tạo thông báo, `false` khi nhóm bị bỏ qua vì chế độ
// giao là OFF hoặc không còn sự kiện nào để gom.
func (s *Service) aggregateGroup(ctx context.Context, group DigestGroup, now time.Time) (bool, error) {
	var policy domain.EffectivePolicy
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		candidates, err := tx.PolicyCandidates(ctx, group.EventCode, group.RecipientUserID, group.OrgPath)
		if err != nil {
			return err
		}
		var tree *domain.TreePolicyCandidate
		if group.TreeID > 0 {
			treeCandidates, err := tx.TreePolicyCandidates(ctx, group.EventCode, group.TreeID)
			if err == nil && len(treeCandidates) > 0 {
				tree = &treeCandidates[0]
			}
		}
		policy = domain.ResolvePolicyWithTree(group.EventCode, candidates, tree)
		return nil
	})
	if err != nil {
		return false, err
	}

	// Chế độ OFF: đánh dấu sự kiện là đã bỏ qua, để bộ quét không quét lại.
	if !policy.Enabled || policy.Delivery == domain.DeliveryOff {
		if err := s.markDiscarded(ctx, group); err != nil {
			return false, err
		}
		return false, nil
	}

	window, ok := DigestWindow(policy.Delivery)
	if !ok {
		// Chế độ REALTIME lọt vào bảng đệm thì không gom thêm, vì gom sẽ sinh
		// thông báo trùng nội dung.
		return false, nil
	}

	events, err := s.readDigestEvents(ctx, group, now.Add(-window))
	if err != nil {
		return false, err
	}
	// Sự kiện "mồ côi": sự kiện nằm ngoài cửa sổ gom của chính sách hiện tại,
	// ví dụ vì chính sách đổi sau khi sự kiện xảy ra. Quét lại theo cửa sổ tối
	// thiểu và gom ngay với số lượng thực tế.
	if len(events) == 0 {
		events, err = s.readDigestEvents(ctx, group, now.Add(-DigestScanWindow))
		if err != nil {
			return false, err
		}
	}
	if len(events) == 0 {
		return false, nil
	}

	datas := make([]map[string]any, 0, len(events))
	for _, e := range events {
		datas = append(datas, e.Data)
	}
	title, summaryText := domain.DigestContent(group.EventCode, datas)

	notificationID, err := ids.NewV7(now)
	if err != nil {
		return false, fmt.Errorf("sinh mã thông báo: %w", err)
	}
	n := domain.Notification{
		ID:              notificationID,
		RecipientUserID: group.RecipientUserID,
		Category:        domain.CategoryForEvent(group.EventCode),
		EventCode:       group.EventCode,
		Priority:        domain.PriorityForEvent(group.EventCode),
		Title:           title,
		Summary:         summaryText,
		Payload: map[string]any{
			"action_url":        domain.ActionURLForEvent(group.EventCode),
			"batch_count":       len(events),
			"individual_events": len(events),
		},
		CreatedAt: now,
	}

	err = s.repo.WithTx(ctx, func(tx Tx) error {
		if err := tx.InsertNotification(ctx, n, now); err != nil {
			return err
		}
		return tx.MarkDigestAggregated(ctx, group, n.ID)
	})
	if err != nil {
		return false, err
	}

	if s.push != nil {
		_ = s.push.PushToUser(group.RecipientUserID, n)
	}
	s.refreshBadge(ctx, group.RecipientUserID)
	return true, nil
}

// readDigestEvents đọc các sự kiện chờ gom của một nhóm trong khoảng thời gian.
func (s *Service) readDigestEvents(ctx context.Context, group DigestGroup, since time.Time) ([]DigestEvent, error) {
	var events []DigestEvent
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		rows, err := tx.DigestEvents(ctx, group, since)
		if err != nil {
			return err
		}
		events = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	return events, nil
}

// markDiscarded đánh dấu sự kiện của nhóm là đã bỏ qua.
func (s *Service) markDiscarded(ctx context.Context, group DigestGroup) error {
	return s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.MarkDigestDiscarded(ctx, group)
	})
}
