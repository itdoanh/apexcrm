// Package valkeycache cài bộ giới hạn tần suất và cơ chế thu hồi phiên trên Valkey.
//
// Theo `docs/06` §1.2 Phân hệ 1, Valkey giữ cho Gateway/BFF ba thứ:
// JWT blacklist, `token_version`, và các bucket rate limit.
//
// Vì sao cần `token_version`:
// `yeucau.md` §5.4 yêu cầu "khi HR chuyển nhân sự sang INACTIVE, tăng
// `token_version` trong Redis → lập tức đăng xuất đồng thời cả Web lẫn
// Mobile". Access token sống 15 phút nên chỉ kiểm tra chữ ký là chưa đủ: token
// đã phát vẫn còn hiệu lực sau khi nhân sự nghỉ việc. Gateway đọc `token_version`
// trong Valkey và so với claim trong token; lệch nhau thì từ chối.
package valkeycache

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Tiền tố key. Mọi key của Gateway đều bắt đầu bằng `gw:` để không đụng key
// của các service khác dùng chung Valkey ( ví dụ `notif:unread:` của Notify).
const (
	keyPrefixRateLimit = "gw:rl:"
	keyPrefixTokenVer  = "gw:tv:"
)

// Client là cổng truy cập Valkey của Gateway.
type Client struct {
	rdb *redis.Client
	// tokenVersionTTL là thời gian sống của bản ghi token_version.
	tokenVersionTTL time.Duration
}

// New tạo client đọc/ghi Valkey. addr là host:port.
func New(addr, password string, dbIndex int, tokenVersionTTL time.Duration) (*Client, error) {
	if addr == "" {
		return nil, errors.New("thiếu địa chỉ Valkey")
	}
	if tokenVersionTTL <= 0 {
		return nil, errors.New("thời gian sống token_version phải dương")
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       dbIndex,
	})
	return &Client{rdb: rdb, tokenVersionTTL: tokenVersionTTL}, nil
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

// Cho phép ghi token_version cho một người dùng.
//
// Hàm này được IAM gọi khi ngân sự được kích hoạt hoặc chuyển sang INACTIVE.
// Giá trị tăng dần theo thời gian, nên token cũ (mang giá trị nhỏ hơn) bị từ chối.
//
// Hợp đồng giữa hai service: IAM ghi vào đúng key này, Gateway đọc. Tiền tố key
// `gw:tv:` và chỉ số database phải giống nhau ở cả hai bên.
//
//	services/iam/internal/platform/valkeycache/cache.go        (bên ghi)
//	services/gateway-bff/internal/platform/valkeycache/cache.go (bên đọc)
//
// Không dùng package dùng chung giữa hai service vì chúng có `go.mod` riêng và
// phải triển khai độc lập.
func (c *Client) SetTokenVersion(ctx context.Context, userID string, version int64) error {
	if userID == "" {
		return errors.New("thiếu user_id để ghi token_version")
	}
	if version < 0 {
		return fmt.Errorf("token_version không được âm, nhận %d", version)
	}
	key := keyPrefixTokenVer + userID
	if err := c.rdb.Set(ctx, key, version, c.tokenVersionTTL).Err(); err != nil {
		return fmt.Errorf("ghi token_version: %w", err)
	}
	return nil
}

// DeleteTokenVersion xoá bản ghi `token_version` của một người dùng.
//
// Dùng khi dọn dữ liệu sau test, hoặc khi cần buộc Gateway đọc lại từ nguồn
// sự thật. Không dùng trong đường nghiệp vụ: mất bản ghi đồng nghĩa với việc
// phiên bị coi là chưa từng bị thu hồi.
func (c *Client) DeleteTokenVersion(ctx context.Context, userID string) error {
	if userID == "" {
		return errors.New("thiếu user_id để xoá token_version")
	}
	if err := c.rdb.Del(ctx, keyPrefixTokenVer+userID).Err(); err != nil {
		return fmt.Errorf("xoá token_version: %w", err)
	}
	return nil
}

// TokenVersion đọc token_version đang hiệu lực của một người dùng.
//
// Trả `found = false` khi chưa có bản ghi, tức là phiên chưa từng bị thu hồi.
// Trường hợp đó token vẫn hợp lệ, vì token_version bằng 0 là mặc định.
func (c *Client) TokenVersion(ctx context.Context, userID string) (version int64, found bool, err error) {
	val, err := c.rdb.Get(ctx, keyPrefixTokenVer+userID).Result()
	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("đọc token_version: %w", err)
	}
	n, convErr := strconv.ParseInt(val, 10, 64)
	if convErr != nil {
		// Bản ghi hỏng thì coi như không tìm thấy, nhưng vẫn báo lỗi để
		// vận hành biết có dữ liệu lỗi trong Valkey.
		return 0, false, fmt.Errorf("token_version không phải số: %w", convErr)
	}
	return n, true, nil
}

// Quyết định giới hạn tần suất cho một khoá.
type RateLimitDecision struct {
	// Allowed là true khi request được phép đi tiếp.
	Allowed bool
	// Remaining là số request còn lại trong cửa sổ hiện tại.
	Remaining int64
	// RetryAfter là số giây cần chờ trước khi thử lại.
	RetryAfter time.Duration
}

// RateLimiter giới hạn tần suất theo cửa sổ cố định, đếm bằng Valkey.
//
// Cửa sổ cố định (theo phút) thay vì cửa sổ trượt: HTTP không có sẵn ranh giới
// thời gian để tính cửa sổ trượt, và cửa sổ cố định dễ kiểm thử cũng như dễ
// vận hành. Đổi lại một người dùng có thể vượt ngưỡng đúng một lần tại ranh giới
// phút, chấp nhận được ở mức thông lượng này.
type RateLimiter struct {
	client *Client
	// limit là ngưỡng request mỗi cửa sổ.
	limit int64
	// burst là số request cho phép dồn lại.
	burst int64
	// window là độ dài cửa sổ.
	window time.Duration
}

// NewRateLimiter tạo bộ giới hạn tần suất. limit và window phải dương.
func NewRateLimiter(client *Client, limit, burst int64, window time.Duration) (*RateLimiter, error) {
	if client == nil {
		return nil, errors.New("thiếu client Valkey")
	}
	if limit <= 0 {
		return nil, errors.New("ngưỡng giới hạn phải dương")
	}
	if burst <= 0 {
		return nil, errors.New("ngưỡng dồn lại phải dương")
	}
	if window <= 0 {
		return nil, errors.New("độ dài cửa sổ phải dương")
	}
	return &RateLimiter{client: client, limit: limit, burst: burst, window: window}, nil
}

// Allow kiểm tra và ghi nhận một request của khoá `key`.
//
// Dùng script Lua để tăng bộ đếm và đặt hạn trong một thao tác nguyên tử,
// tránh trường hợp hai request cùng lúc đều thấy bộ đếm cũ.
func (rl *RateLimiter) Allow(ctx context.Context, key string) (RateLimitDecision, error) {
	windowSeconds := int64(rl.window / time.Second)
	if windowSeconds < 1 {
		windowSeconds = 1
	}
	// `burst` là số request dồn lại được phép vượt quá ngưỡng cửa sổ.
	// Mô hình token bucket rút gọn: mỗi cửa sổ có `limit` lượt, nhưng cho phép
	// dồn thêm tối đa `burst` lượt nếu chưa dùng hết.
	capacity := rl.limit + rl.burst
	res, err := rl.client.rdb.Eval(ctx, luaRateLimit, []string{keyPrefixRateLimit + key},
		capacity, windowSeconds).Slice()
	if err != nil {
		return RateLimitDecision{}, fmt.Errorf("kiểm tra giới hạn tần suất: %w", err)
	}
	if len(res) != 3 {
		return RateLimitDecision{}, fmt.Errorf("kết quả giới hạn tần suất không đúng hình dạng: %v", res)
	}
	allowed, ok := res[0].(int64)
	if !ok {
		return RateLimitDecision{}, fmt.Errorf("kết quả giới hạn tần suất sai kiểu: %T", res[0])
	}
	remaining, ok := res[1].(int64)
	if !ok {
		return RateLimitDecision{}, fmt.Errorf("kết quả giới hạn tần suất sai kiểu: %T", res[1])
	}
	retryAfter, ok := res[2].(int64)
	if !ok {
		return RateLimitDecision{}, fmt.Errorf("kết quả giới hạn tần suất sai kiểu: %T", res[2])
	}
	return RateLimitDecision{
		Allowed:    allowed == 1,
		Remaining:  remaining,
		RetryAfter: time.Duration(retryAfter) * time.Second,
	}, nil
}

// luaRateLimit đếm request trong cửa sổ cố định và trả về quyết định.
//
// Tham số KEYS[1] là key bộ đếm. ARGV[1] là sức chứa tối đa, ARGV[2] là độ dài
// cửa sổ tính bằng giây.
//
// Trả về ba số: 1 nếu được phép (0 nếu bị chặn), số lượt còn lại, số giây cần
// chờ trước khi thử lại.
const luaRateLimit = `
local key = KEYS[1]
local capacity = tonumber(ARGV[1])
local window = tonumber(ARGV[2])

local count = redis.call('INCR', key)
if count == 1 then
    redis.call('EXPIRE', key, window)
end

if count > capacity then
    local ttl = redis.call('TTL', key)
    if ttl < 0 then
        ttl = window
    end
    return {0, 0, ttl}
end

local ttl = redis.call('TTL', key)
if ttl < 0 then
    ttl = window
end
return {1, capacity - count, ttl}
`
