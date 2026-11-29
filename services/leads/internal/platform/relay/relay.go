// Package relay chuyển sự kiện từ bảng outbox_events sang message broker (Kafka).
// Relay chạy vòng lặp: mỗi lô lấy các sự kiện chưa gửi, gửi lên broker, rồi đánh dấu đã gửi.
package relay

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Record là một sự kiện outbox cần gửi.
type Record struct {
	// ID là khóa nội bộ của outbox_events, dùng để đánh dấu đã gửi.
	ID           int64
	Topic        string
	PartitionKey string
	Payload      []byte
}

// PublishFunc gửi cả lô và trả về lỗi theo từng ID. ID không có trong map được coi là gửi thành công.
// Lỗi thứ hai là lỗi toàn lô (ví dụ mất kết nối), khi đó không bản ghi nào được đánh dấu.
type PublishFunc func(ctx context.Context, batch []Record) (failed map[int64]error, err error)

// Source là kho outbox. ProcessBatch phải khóa các dòng trong một transaction,
// gọi publish, rồi đánh dấu thành công hoặc thất bại trước khi commit.
type Source interface {
	ProcessBatch(ctx context.Context, limit int, publish PublishFunc) (int, error)
}

// Config là tham số vòng lặp relay.
type Config struct {
	BatchSize int
	Interval  time.Duration
}

// Run chạy relay cho đến khi ctx bị hủy. Lỗi lô được ghi log và thử lại ở vòng sau.
func Run(ctx context.Context, src Source, publish PublishFunc, cfg Config, logger *slog.Logger) error {
	if src == nil || publish == nil {
		return errors.New("relay: thiếu nguồn outbox hoặc hàm gửi")
	}
	if cfg.BatchSize <= 0 || cfg.Interval <= 0 {
		return errors.New("relay: kích thước lô và chu kỳ phải dương")
	}
	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()
	for {
		n, err := src.ProcessBatch(ctx, cfg.BatchSize, publish)
		if err != nil && ctx.Err() == nil {
			logger.Error("relay: xử lý lô outbox lỗi", "error", err)
		}
		if err == nil && n == cfg.BatchSize {
			// Còn nhiều sự kiện: xử lý tiếp ngay, không chờ chu kỳ.
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}
