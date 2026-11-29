package service

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/leads/internal/domain"
)

// Cursor là vị trí keyset của trang danh sách: dòng cuối của trang trước theo (created_at DESC, id DESC).
type Cursor struct {
	CreatedAt time.Time
	ID        string
}

type cursorBody struct {
	T string `json:"t"`
	I string `json:"i"`
}

// EncodeCursor mã hóa cursor thành chuỗi base64url không có dấu bằng, an toàn trong query string.
func EncodeCursor(c Cursor) string {
	// Cấu trúc cursorBody chỉ chứa chuỗi nên json.Marshal không thể lỗi.
	body, _ := json.Marshal(cursorBody{
		T: c.CreatedAt.UTC().Format(time.RFC3339Nano),
		I: c.ID,
	})
	return base64.RawURLEncoding.EncodeToString(body)
}

// DecodeCursor giải mã và kiểm tra cursor do client gửi lên. Sai định dạng thì trả ErrInvalidInput.
func DecodeCursor(raw string) (Cursor, error) {
	invalid := fmt.Errorf("con trỏ phân trang không hợp lệ: %w", domain.ErrInvalidInput)
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return Cursor{}, invalid
	}
	var body cursorBody
	if err := json.Unmarshal(data, &body); err != nil {
		return Cursor{}, invalid
	}
	t, err := time.Parse(time.RFC3339Nano, body.T)
	if err != nil || !domain.IsUUID(body.I) {
		return Cursor{}, invalid
	}
	return Cursor{CreatedAt: t, ID: body.I}, nil
}
