// Package valkeycache cài bộ đếm thông báo chưa đọc trên Valkey.
//
// Theo `yeucau.md` §8.3, key `notif:unread:{user_id}` lưu hash đếm theo danh mục,
// để badge trên topbar mở trong dưới 1 mili giây mà không cần `COUNT(*)` trên
// PostgreSQL mỗi lần.
package valkeycache

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/apexfintech/crm/services/notify/internal/domain"
	"github.com/redis/go-redis/v9"
)

// Client là bộ đệm badge trên Valkey.
type Client struct {
	rdb *redis.Client
	ttl time.Duration
}

// New tạo client đọc/ghi Valkey. addr là host:port.
func New(addr, password string, dbIndex int, ttl time.Duration) (*Client, error) {
	if addr == "" {
		return nil, fmt.Errorf("thiếu địa chỉ Valkey")
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("thời gian sống cache phải dương")
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       dbIndex,
	})
	return &Client{rdb: rdb, ttl: ttl}, nil
}

// Close đóng kết nối tới Valkey.
func (c *Client) Close() error {
	return c.rdb.Close()
}

// Ping kiểm tra kết nối tới Valkey.
func (c *Client) Ping(ctx context.Context) error {
	if err := c.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping Valkey: %w", err)
	}
	return nil
}

// key trả về tên key cache của một người dùng.
func key(userID string) string {
	return "notif:unread:" + userID
}

// Get đọc bộ đếm chưa đọc đã lưu trong cache.
//
// Tham số thứ hai trả về false khi cache chưa có dữ liệu, để tầng service biết
// cần đọc PostgreSQL.
func (c *Client) Get(ctx context.Context, userID string) (domain.UnreadCounts, bool, error) {
	vals, err := c.rdb.HMGet(ctx, key(userID),
		"total", "data", "payroll", "system", "company", "hr_sla").Result()
	if err != nil {
		return domain.UnreadCounts{}, false, fmt.Errorf("đọc cache badge: %w", err)
	}
	if len(vals) == 0 || vals[0] == nil {
		return domain.UnreadCounts{}, false, nil
	}
	counts := domain.UnreadCounts{
		Total:   parseField(vals[0]),
		Data:    parseField(vals[1]),
		Payroll: parseField(vals[2]),
		System:  parseField(vals[3]),
		Company: parseField(vals[4]),
		HRSLA:   parseField(vals[5]),
	}
	return counts, true, nil
}

// Set ghi bộ đếm chưa đọc vào cache với thời gian sống cấu hình.
func (c *Client) Set(ctx context.Context, userID string, counts domain.UnreadCounts) error {
	pipe := c.rdb.TxPipeline()
	pipe.HSet(ctx, key(userID), map[string]any{
		"total":   counts.Total,
		"data":    counts.Data,
		"payroll": counts.Payroll,
		"system":  counts.System,
		"company": counts.Company,
		"hr_sla":  counts.HRSLA,
	})
	pipe.Expire(ctx, key(userID), c.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("ghi cache badge: %w", err)
	}
	return nil
}

// Invalidate xoá cache của một người dùng.
func (c *Client) Invalidate(ctx context.Context, userID string) error {
	if err := c.rdb.Del(ctx, key(userID)).Err(); err != nil {
		return fmt.Errorf("xoá cache badge: %w", err)
	}
	return nil
}

// parseField đọc một trường số trong hash. Giá trị không đọc được thì coi là 0,
// vì bộ đếm sai lệch một đơn vị không chặn được việc hiển thị badge.
func parseField(v any) int {
	switch raw := v.(type) {
	case string:
		n, err := strconv.Atoi(raw)
		if err != nil {
			return 0
		}
		return n
	case int64:
		return int(raw)
	case int:
		return raw
	default:
		return 0
	}
}
