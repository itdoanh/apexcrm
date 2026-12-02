// Package valkeycache luu ban sao so thu tu phien cua nguoi dung tren Valkey.
//
// Vai tro trong he thong:
//
// PostgreSQL trong IAM la nguon su that cua `token_version`. Valkey chi luu ban
// sao de Gateway/BFF doc nhanh o moi request, khong phai goi IAM.
//
//	yeucau.md §5.4: "khi HR chuyen nhan su sang INACTIVE, tang `token_version`
//	trong Redis -> lap tuc dang xuat dong thoi ca Web lan Mobile".
//
// Hop dong giua hai service (IAM ghi, Gateway doc):
//
//	Tien to key:  gw:tv:<user_id>
//	Chi so DB:    phai trung voi `GATEWAY_VALKEY_DB` cua Gateway.
//
// Hai ben deu doc tu file mau nay, nen neu doi tien to key o day thi phai doi
// o ben kia cung luc. Khong dung package dung chung giua hai service vi chung
// se rang buoc phai trien khai dong thoi.
//
// Valkey chi la ban sao: mat Valkey thi mat ban sao, khong mat lich su thu hoi
// phien. Do do loi ghi chi duoc ghi log canh bao, khong lam hong nghiep vu.
package valkeycache

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// keyPrefixTokenVersion la tien to key luu so thu tu phien.
//
// Phai giong het voi `services/gateway-bff/internal/platform/valkeycache/cache.go`.
const keyPrefixTokenVersion = "gw:tv:"

// Client la cong truy cap Valkey cua IAM.
type Client struct {
	rdb *redis.Client
	// tokenVersionTTL la thoi gian song cua ban ghi so thu tu phien.
	tokenVersionTTL time.Duration
	// capabilityTTL la thoi gian song cua ban sao quyen.
	//
	// Ban sao phai song lau hon han cua access token (15 phut) de Gateway
	// khong doc trong. Khi ban sao het han, Gateway fallback sang claim `caps`
	// trong token, van dung cho den khi token moi duoc cap.
	capabilityTTL time.Duration
}

// New tao client ghi/valkey. addr la host:port.
//
// tokenVersionTTL phai duong. Ban ghi song lau hon han cua access token
// (15 phut) de ban sao khong bien mat giua chung, nhung ngan du de Valkey khong
// phinh to.
func New(addr, password string, dbIndex int, tokenVersionTTL time.Duration) (*Client, error) {
	if addr == "" {
		return nil, errors.New("thieu dia chi Valkey")
	}
	if tokenVersionTTL <= 0 {
		return nil, errors.New("thoi gian song token_version phai duong")
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       dbIndex,
	})
	return &Client{rdb: rdb, tokenVersionTTL: tokenVersionTTL, capabilityTTL: tokenVersionTTL}, nil
}

// Close dong ket noi toi Valkey.
func (c *Client) Close() error {
	return c.rdb.Close()
}

// Ping kiem tra ket noi toi Valkey.
func (c *Client) Ping(ctx context.Context) error {
	if err := c.rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping Valkey: %w", err)
	}
	return nil
}

// SetTokenVersion ghi so thu tu phien dang hieu luc cua mot nguoi dung.
//
// Gia tri tang dan theo thoi gian, nen token cu (mang gia tri nho hon) bi tu choi
// boi Gateway.
func (c *Client) SetTokenVersion(ctx context.Context, userID string, version int64) error {
	if userID == "" {
		return errors.New("thieu user_id de ghi token_version")
	}
	if version < 0 {
		return fmt.Errorf("token_version khong duoc am, nhan %d", version)
	}
	if err := c.rdb.Set(ctx, keyPrefixTokenVersion+userID, version, c.tokenVersionTTL).Err(); err != nil {
		return fmt.Errorf("ghi token_version: %w", err)
	}
	return nil
}

// TokenVersion doc so thu tu phien dang hieu luc cua mot nguoi dung.
//
// Tra `found = false` khi chua co ban ghi, tuc la phien chua tung bi thu hoi.
//
// Ham nay dung khi khoi dong: IAM doi soat ban sao tren Valkey voi PostgreSQL
// de biet nhung nguoi dung nao co ban ghi bi thieu.
func (c *Client) TokenVersion(ctx context.Context, userID string) (version int64, found bool, err error) {
	val, err := c.rdb.Get(ctx, keyPrefixTokenVersion+userID).Result()
	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("doc token_version: %w", err)
	}
	n, convErr := strconv.ParseInt(val, 10, 64)
	if convErr != nil {
		// Ban ghi hong thi coi nhu khong tim thay, nhung van bao loi de van hanh
		// biet co du lieu loi trong Valkey.
		return 0, false, fmt.Errorf("token_version khong phai so: %w", convErr)
	}
	return n, true, nil
}
