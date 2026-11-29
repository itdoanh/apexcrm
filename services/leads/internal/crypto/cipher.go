package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

// KeySize là độ dài khóa AES-256 tính bằng byte.
const KeySize = 32

// minHMACKeySize là độ dài tối thiểu của khóa HMAC (bằng đầu ra SHA-256).
const minHMACKeySize = 32

// ErrCiphertextInvalid báo dữ liệu mã hóa bị hỏng hoặc không giải mã được bằng khóa hiện tại.
var ErrCiphertextInvalid = errors.New("dữ liệu mã hóa không hợp lệ")

// Cipher mã hóa và giải mã SĐT bằng AES-256-GCM. Đầu ra là nonce (12 byte) nối với ciphertext.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher tạo bộ mã hóa từ khóa 32 byte. Khóa sai độ dài thì trả lỗi.
func NewCipher(key []byte) (*Cipher, error) {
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
	return &Cipher{aead: aead}, nil
}

// Encrypt mã hóa plaintext với nonce ngẫu nhiên mới cho mỗi lần gọi.
func (c *Cipher) Encrypt(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("sinh nonce: %w", err)
	}
	return c.aead.Seal(nonce, nonce, plaintext, nil), nil
}

// Decrypt giải mã dữ liệu do Encrypt tạo ra. Sai khóa hoặc bị sửa đổi thì trả ErrCiphertextInvalid.
func (c *Cipher) Decrypt(sealed []byte) ([]byte, error) {
	ns := c.aead.NonceSize()
	if len(sealed) < ns+c.aead.Overhead() {
		return nil, ErrCiphertextInvalid
	}
	plain, err := c.aead.Open(nil, sealed[:ns], sealed[ns:], nil)
	if err != nil {
		return nil, ErrCiphertextInvalid
	}
	return plain, nil
}

// BlindIndexer tính chỉ mục HMAC-SHA256 trên SĐT E.164 để so khớp trùng mà không lộ SĐT.
type BlindIndexer struct {
	key []byte
}

// NewBlindIndexer tạo bộ tính chỉ mục từ khóa HMAC. Khóa ngắn hơn 32 byte thì trả lỗi.
func NewBlindIndexer(key []byte) (*BlindIndexer, error) {
	if len(key) < minHMACKeySize {
		return nil, fmt.Errorf("khóa HMAC phải có ít nhất %d byte", minHMACKeySize)
	}
	k := make([]byte, len(key))
	copy(k, key)
	return &BlindIndexer{key: k}, nil
}

// Index trả chỉ mục 32 byte của SĐT E.164. Cùng SĐT và cùng khóa luôn cho cùng chỉ mục.
func (b *BlindIndexer) Index(phoneE164 string) []byte {
	mac := hmac.New(sha256.New, b.key)
	mac.Write([]byte(phoneE164))
	return mac.Sum(nil)
}
