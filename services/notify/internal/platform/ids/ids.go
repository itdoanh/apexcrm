// Package ids sinh mã định danh UUIDv7 (sắp xếp theo thời gian) cho bản ghi thông báo.
package ids

import (
	"crypto/rand"
	"fmt"
	"time"
)

// NewV7 sinh UUIDv7 dạng chuỗi chuẩn 8-4-4-4-12.
// 48 bit đầu là mili giây Unix, phần còn lại là ngẫu nhiên.
func NewV7(now time.Time) (string, error) {
	var b [16]byte
	ms := uint64(now.UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	if _, err := rand.Read(b[6:]); err != nil {
		return "", fmt.Errorf("sinh ngẫu nhiên cho UUIDv7: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x70
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
