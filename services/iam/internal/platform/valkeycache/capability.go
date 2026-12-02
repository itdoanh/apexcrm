package valkeycache

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/redis/go-redis/v9"
)

// keyPrefixCapability la tien to key luu ban sao quyen cua nguoi dung.
//
// Phai giong het voi `services/gateway-bff/internal/platform/valkeycache/cache.go`.
//
// Ban sao nay phuc vu hai muc tieu:
//
//   - Gateway/BFF kiem tra quyen theo route ma khong can goi IAM.
//   - Frontend nhan manifest da loc san, nen menu khong hien muc khong duoc phep.
//
// Gia tri luu la danh sach ma quyen cach nhau bang dau phay. Vi du:
// "lead.read.own,lead.create,module.sales".
const keyPrefixCapability = "gw:caps:"

// SetCapabilities ghi ban sao quyen hieu luc cua mot nguoi dung.
//
// Ghi danh sach ma quyen (khong phai danh sach "bi chan"), vi Gateway can
// kiem tra "co quyen nay khong" chung cho ca quyen hanh dong va quyen module.
func (c *Client) SetCapabilities(ctx context.Context, userID string, capabilities []string) error {
	if userID == "" {
		return errors.New("thieu user_id de ghi ban sao quyen")
	}
	value := strings.Join(capabilities, ",")
	if err := c.rdb.Set(ctx, keyPrefixCapability+userID, value, c.capabilityTTL).Err(); err != nil {
		return fmt.Errorf("ghi ban sao quyen: %w", err)
	}
	return nil
}

// Capabilities doc ban sao quyen hieu luc cua mot nguoi dung.
//
// Tra `found = false` khi chua co ban ghi, tuc la Gateway phai dung fallback
// sang claim `caps` trong token.
func (c *Client) Capabilities(ctx context.Context, userID string) (caps []string, found bool, err error) {
	val, err := c.rdb.Get(ctx, keyPrefixCapability+userID).Result()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("doc ban sao quyen: %w", err)
	}
	if strings.TrimSpace(val) == "" {
		// Ban ghi rong nghia la khong con quyen nao.
		return []string{}, true, nil
	}
	return strings.Split(val, ","), true, nil
}

// DeleteCapabilities xoa ban sao quyen cua mot nguoi dung.
//
// Dung khi lam sach du lieu sau test, hoac khi can buoc Gateway doc lai tu
// nguon su that. Khong dung trong duong nghiep vu.
func (c *Client) DeleteCapabilities(ctx context.Context, userID string) error {
	if userID == "" {
		return errors.New("thieu user_id de xoa ban sao quyen")
	}
	if err := c.rdb.Del(ctx, keyPrefixCapability+userID).Err(); err != nil {
		return fmt.Errorf("xoa ban sao quyen: %w", err)
	}
	return nil
}
