// Package secretbox mã hóa bí mật đối xứng bằng AES-256-GCM.
//
// Dùng để mã hóa bí mật TOTP của tài khoản System Admin khi lưu trong
// PostgreSQL. Nếu database bị lấy cắp, kẻ tấn công không được bí mật TOTP
// dạng rõ để tạo mã đăng nhập giả.
//
// Định dạng dữ liệu mã hóa: nonce (12 byte) nối với ciphertext.
//
// Lưu ý: khóa phải được suy ra từ biến môi trường, không lưu trong mã.
// Xem `config.go` của IAM.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

// KeySize là độ dài khóa AES-256 tính bằng byte.
const KeySize = 32

// ErrInvalidCiphertext báo dữ liệu mã hóa bị hỏng hoặc không giải mã được
// bằng khóa hiện tại.
var ErrInvalidCiphertext = errors.New("dữ liệu mã hóa không hợp lệ")

// Box mã hóa và giải mã bằng AES-256-GCM.
type Box struct {
	aead cipher.AEAD
}

// New tạo hộp mã hóa từ khóa 32 byte. Khóa sai độ dài thì trả lỗi.
func New(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("khóa AES-256 phải dài đúng %d byte", KeySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("khởi tạo AES: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("khởi tạo GCM: %w", err)
	}
	return &Box{aead: aead}, nil
}

// Encrypt mã hóa plaintext với nonce ngẫu nhiên mới cho mỗi lần gọi.
//
// Nonce ngẫu nhiên là bắt buộc với GCM: dùng lại nonce với cùng khóa sẽ làm
// lộ khóa. GCM 96-bit nonce có xác suất trùng cực nhỏ khi sinh ngẫu nhiên.
func (b *Box) Encrypt(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("sinh nonce: %w", err)
	}
	return b.aead.Seal(nonce, nonce, plaintext, nil), nil
}

// Decrypt giải mã dữ liệu do Encrypt tạo ra.
//
// Sai khóa hoặc dữ liệu bị sửa đổi thì trả ErrInvalidCiphertext.
func (b *Box) Decrypt(sealed []byte) ([]byte, error) {
	ns := b.aead.NonceSize()
	if len(sealed) < ns+b.aead.Overhead() {
		return nil, ErrInvalidCiphertext
	}
	plain, err := b.aead.Open(nil, sealed[:ns], sealed[ns:], nil)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	return plain, nil
}
