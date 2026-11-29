// Package crypto xử lý SĐT của lead: chuẩn hóa E.164, mã hóa AES-256-GCM, chỉ mục HMAC-SHA256 và che số.
package crypto

import (
	"errors"
	"regexp"
	"strings"
)

// ErrPhoneInvalid báo SĐT không đúng định dạng di động Việt Nam sau khi chuẩn hóa.
var ErrPhoneInvalid = errors.New("số điện thoại không hợp lệ")

// vnPhoneE164 khớp SĐT Việt Nam dạng E.164: +84 theo sau là 9 chữ số, chữ số đầu khác 0.
var vnPhoneE164 = regexp.MustCompile(`^\+84[1-9][0-9]{8}$`)

// separators là các ký tự người dùng hay gõ kèm trong SĐT, cần bỏ đi trước khi chuẩn hóa.
var separators = strings.NewReplacer(" ", "", ".", "", "-", "", "(", "", ")", "", "\t", "", "\n", "", "\r", "")

// NormalizePhone chuyển SĐT nhập tay hoặc từ file về dạng E.164 (+84...).
// Chấp nhận các dạng 0912345678, 84912345678, +84912345678, kể cả có khoảng trắng, dấu chấm hoặc gạch ngang.
func NormalizePhone(raw string) (string, error) {
	s := separators.Replace(strings.TrimSpace(raw))
	switch {
	case strings.HasPrefix(s, "+84"):
		// Giữ nguyên, kiểm tra ở bước regex bên dưới.
	case strings.HasPrefix(s, "84"):
		s = "+" + s
	case strings.HasPrefix(s, "0"):
		s = "+84" + s[1:]
	default:
		return "", ErrPhoneInvalid
	}
	if !vnPhoneE164.MatchString(s) {
		return "", ErrPhoneInvalid
	}
	return s, nil
}
