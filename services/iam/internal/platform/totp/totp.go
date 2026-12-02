// Package totp sinh và kiểm tra mã OTP theo chuẩn RFC 6238.
//
// Đây là lớp xác thực hai yếu tố (2FA) bắt buộc cho tài khoản System Admin
// (`yeucau.md` §2.1; `docs/02` §1.1; `docs/07` §System Admin Portal).
//
// Thông số chuẩn dùng trong hệ thống:
//
//   - Thuật toán: HMAC-SHA1 (RFC 4226 dùng SHA1, RFC 6238 cho phép SHA256/SHA512)
//   - Chu kỳ: 30 giây
//   - Độ dài mã: 6 chữ số
//   - Cửa sổ chấp nhận: 1 bước trước và 1 bước sau (chống lệch đồng hồ)
//
// Mã TOTP chỉ dùng để đăng nhập, không dùng để ký giao dịch hay xác thực
// chữ ký, nên HMAC-SHA1 vẫn đủ an toàn cho mục đích này.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	// Digits là độ dài mã OTP.
	Digits = 6
	// Period là chu kỳ sinh mã, tính bằng giây.
	Period = 30
	// SecretLength là độ dài bí mật ngẫu nhiên, tính bằng byte.
	//
	// 20 byte là kích thướt chuẩn của SHA1, tương đương 160 bit.
	SecretLength = 20
	// Window là số bước lệch chấp nhận được mỗi bên quanh mốc hiện tại.
	//
	// Bước trước chấp nhận mã của giây trước (trễ nhẹ), bước sau chấp nhận
	// mã của giây sau (đồng hồ nhanh hơn). Không mở rộng thêm vì mỗi bước
	// thêm là cơ hội dò mã tăng thêm.
	Window = 1
)

// encoding là bảng mã Base32 dùng cho bí mật TOTP, theo RFC 4648 không có
// đệm. Đây là bảng mã mà các ứng dụng Authenticator (Google Authenticator,
// Microsoft Authenticator, 1Password) dùng.
var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// ErrSecretInvalid báo bí mật TOTP không hợp lệ.
var ErrSecretInvalid = fmt.Errorf("bí mật TOTP không hợp lệ")

// GenerateSecret sinh bí mật TOTP ngẫu nhiên, mã hóa Base32 để hiển thị
// cho người dùng quét mã QR.
//
// Kết quả là chuỗi Base32 không đệm, ví dụ: `JBSWY3DPEHPK3PXP`.
func GenerateSecret() (string, error) {
	buf := make([]byte, SecretLength)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("sinh bí mật TOTP: %w", err)
	}
	return encoding.EncodeToString(buf), nil
}

// ProvisioningURI dựng URI `otpauth://` để đưa vào mã QR.
//
// Định dạng theo thông lệ Google Authenticator Key Uri Format:
//
//	otpauth://totp/<label>?secret=<secret>&issuer=<issuer>&algorithm=SHA1&digits=6&period=30
func ProvisioningURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprintf("%d", Digits))
	q.Set("period", fmt.Sprintf("%d", Period))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// Code tính mã OTP hiện tại tại thời điểm `now`.
//
// Hàm này thuần túy và không phụ thuộc đồng hồ hệ thống, nên kiểm thử được.
func Code(secret string, now time.Time) (string, error) {
	key, err := decodeSecret(secret)
	if err != nil {
		return "", err
	}
	return codeAtCounter(key, counter(now)), nil
}

// Verify kiểm tra mã OTP do người dùng nhập có hợp lệ không.
//
// Chấp nhận mã của bước hiện tại và các bước lân cận trong `Window`.
//
// So sánh dùng hàm hằng số của `crypto/hmac` để không rò rỉ thông tin qua
// thời gian thực hiện.
func Verify(secret, code string, now time.Time) (bool, error) {
	key, err := decodeSecret(secret)
	if err != nil {
		return false, err
	}
	code = strings.TrimSpace(code)
	if len(code) != Digits {
		return false, nil
	}
	current := counter(now)
	for offset := -Window; offset <= Window; offset++ {
		want := codeAtCounter(key, current+int64(offset))
		if hmac.Equal([]byte(want), []byte(code)) {
			return true, nil
		}
	}
	return false, nil
}

// counter tính số bước TOTP tại thời điểm `t`.
func counter(t time.Time) int64 {
	return t.Unix() / Period
}

// codeAtCounter tính mã OTP tại một số bước cụ thể.
func codeAtCounter(key []byte, c int64) string {
	var buf [8]byte
	// RFC 4226 dùng giá trị counter 64 bit lớn endian.
	binary.BigEndian.PutUint64(buf[:], uint64(c))
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	// Dynamic truncation theo RFC 4226 §5.3.
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 |
		uint32(sum[offset+1])<<16 |
		uint32(sum[offset+2])<<8 |
		uint32(sum[offset+3])

	mod := uint32(1)
	for i := 0; i < Digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", Digits, value%mod)
}

// decodeSecret giải mã bí mật TOTP Base32.
func decodeSecret(secret string) ([]byte, error) {
	secret = strings.ToUpper(strings.TrimSpace(secret))
	secret = strings.ReplaceAll(secret, " ", "")
	if secret == "" {
		return nil, ErrSecretInvalid
	}
	key, err := encoding.DecodeString(secret)
	if err != nil {
		return nil, fmt.Errorf("%w: không phải Base32", ErrSecretInvalid)
	}
	if len(key) == 0 {
		return nil, ErrSecretInvalid
	}
	return key, nil
}
