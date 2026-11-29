package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// RandomHex sinh n byte ngẫu nhiên từ crypto/rand và trả về chuỗi hex gồm 2n ký tự.
func RandomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("sinh số ngẫu nhiên: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// HMACSHA256Hex tính HMAC-SHA256 của msg bằng key và trả về chuỗi hex.
func HMACSHA256Hex(key, msg []byte) string {
	return hex.EncodeToString(hmacSHA256(key, msg))
}

// VerifyHMACSHA256Hex kiểm tra chữ ký hex của msg. So sánh theo hằng số thời gian.
// Chữ ký không phải hex hợp lệ thì trả false.
func VerifyHMACSHA256Hex(key, msg []byte, sigHex string) bool {
	got, err := hex.DecodeString(sigHex)
	if err != nil {
		return false
	}
	return hmac.Equal(got, hmacSHA256(key, msg))
}

func hmacSHA256(key, msg []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(msg)
	return mac.Sum(nil)
}
