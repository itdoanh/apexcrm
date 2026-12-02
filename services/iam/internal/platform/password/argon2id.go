// Package password băm và kiểm tra mật khẩu bằng argon2id.
//
// Quy tắc bắt buộc của hệ thống: dùng argon2id, KHÔNG dùng bcrypt, scrypt,
// PBKDF2 hay MD5/SHA cho mật khẩu (`.ai/skills/08-soat-loi-va-bao-mat.md`
// mục E; quyết định của người dùng ngày 29/11/2026).
//
// argon2id là biến thể lai của Argon2: chống được cả tấn công dựa trên GPU
// (như argon2i) và chống được tấn công side-channel (như argon2d). Đây là
// lựa chọn đúng cho mật khẩu người dùng.
//
// Tham số dùng trong hệ thống:
//
//	mem = 64 MiB, time = 3 vòng, parallelism = 4 luồng
//
// Căn cứ: OWASP Password Storage Cheat Sheet yêu cầu tối thiểu 19 MiB bộ
// nhớ, 2 vòng lặp, 4 luồng cho argon2id. Ta dùng mức cao hơn (64 MiB, 3
// vòng) vì hệ thống chỉ có vài chục tài khoản quản trị, nên chi phí băm
// không đáng kể, còn người dùng chịu chậm hơn một chút khi đăng nhập.
//
// Định dạng lưu trữ là chuỗi PHC chuẩn:
//
//	$argon2id$v=19$m=65536,t=3,p=4$<salt-b64>$<hash-b64>
//
// Nhờ định dạng PHC, tham số nằm ngay trong chuỗi hash: khi tăng tham số
// trong tương lai, mật khẩu cũ vẫn kiểm tra được bằng đúng tham số đã dùng
// khi băm.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Tham số băm mật khẩu dùng chung cho toàn hệ thống.
const (
	// MemoryKiB là số KiB bộ nhớ argon2id dùng cho mỗi lần băm.
	MemoryKiB = 64 * 1024
	// Iterations là số vòng lặp.
	Iterations = 3
	// Parallelism là số luồng tính toán song song.
	Parallelism = 4
	// SaltLength là độ dài salt ngẫu nhiên (byte).
	SaltLength = 16
	// KeyLength là độ dài khóa băm ra (byte).
	KeyLength = 32
	// MinPasswordLength là độ dài tối thiểu của mật khẩu.
	//
	// Ngưỡng này chặn mật khẩu quá yếu trước khi băm, vì argon2id chỉ làm
	// chậm việc dò mật khẩu chứ không làm mật khẩu yếu mạnh lên.
	MinPasswordLength = 12
	// MaxPasswordLength giới hạn độ dài mật khẩu được băm.
	//
	// Giới hạn trên chặn DoS: mỗi lần băm tốn 64 MiB bộ nhớ, nên một
	// mật khẩu dài 1 MiB sẽ tốn bộ nhớ tương ứng.
	MaxPasswordLength = 256
)

var (
	// ErrPasswordTooShort báo mật khẩu ngắn hơn ngưỡng tối thiểu.
	ErrPasswordTooShort = errors.New("mật khẩu quá ngắn")
	// ErrPasswordTooLong báo mật khẩu dài hơn ngưỡng tối đa.
	ErrPasswordTooLong = errors.New("mật khẩu quá dài")
	// ErrHashInvalid báo chuỗi hash không đúng định dạng PHC của argon2id.
	ErrHashInvalid = errors.New("chuỗi hash mật khẩu không hợp lệ")
	// ErrAlgorithmMismatch báo hash dùng thuật toán khác argon2id.
	ErrAlgorithmMismatch = errors.New("thuật toán băm mật khẩu không được hỗ trợ")
)

// Hash băm mật khẩu bằng argon2id và trả về chuỗi PHC.
//
// Mỗi lần gọi sinh salt ngẫu nhiên mới, nên hai lần băm cùng một mật khẩu
// cho hai chuỗi khác nhau. Điều này chống việc so sánh chéo hash giữa các
// tài khoản (kể cả khi hai người chọn cùng một mật khẩu).
func Hash(plaintext string) (string, error) {
	if err := validateLength(plaintext); err != nil {
		return "", err
	}
	salt := make([]byte, SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("sinh salt argon2id: %w", err)
	}
	return encodeHash(plaintext, salt, MemoryKiB, Iterations, Parallelism), nil
}

// Verify kiểm tra mật khẩu có khớp với chuỗi hash hay không.
//
// So sánh dùng `subtle.ConstantTimeCompare` để không rò rỉ thông tin qua
// thời gian thực hiện.
//
// Chuỗi hash sai định dạng trả lỗi, còn mật khẩu sai trả `false` kèm
// `nil`. Người gọi không được phân biệt hai trường hợp này ra ngoài, nếu
// không sẽ lộ việc tài khoản có tồn tại hay không.
func Verify(plaintext, encoded string) (bool, error) {
	params, salt, want, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(plaintext), salt, params.Iterations, params.MemoryKiB, params.Parallelism, KeyLength)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// NeedsRehash cho biết chuỗi hash có cần băm lại bằng tham số hiện tại hay
// không.
//
// Dùng khi đăng nhập thành công: nếu tham số trong hash cũ yếu hơn tham số
// đang dùng, hệ thống băm lại và ghi đè. Nhờ vậy nâng tham số argon2id sau
// này không cần bắt người dùng đổi mật khẩu.
func NeedsRehash(encoded string) (bool, error) {
	params, _, _, err := decodeHash(encoded)
	if err != nil {
		return false, err
	}
	return params.MemoryKiB != MemoryKiB ||
		params.Iterations != Iterations ||
		params.Parallelism != Parallelism, nil
}

// validateLength kiểm tra độ dài mật khẩu trong khoảng cho phép.
func validateLength(plaintext string) error {
	if len(plaintext) < MinPasswordLength {
		return fmt.Errorf("%w: tối thiểu %d ký tự", ErrPasswordTooShort, MinPasswordLength)
	}
	if len(plaintext) > MaxPasswordLength {
		return fmt.Errorf("%w: tối đa %d ký tự", ErrPasswordTooLong, MaxPasswordLength)
	}
	return nil
}

// argon2Params là bộ tham số argon2id đọc được từ chuỗi PHC.
type argon2Params struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
}

// encodeHash dựng chuỗi PHC từ mật khẩu và các tham số.
func encodeHash(plaintext string, salt []byte, mem uint32, iter uint32, par uint8) string {
	sum := argon2.IDKey([]byte(plaintext), salt, iter, mem, par, KeyLength)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		mem, iter, par,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(sum),
	)
}

// decodeHash phân tích chuỗi PHC thành tham số, salt và hash kỳ vọng.
func decodeHash(encoded string) (argon2Params, []byte, []byte, error) {
	var params argon2Params
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return params, nil, nil, ErrHashInvalid
	}
	parts := strings.Split(encoded, "$")
	// Truoc tien xac dinh thuat toan: hash cu dung bcrypt co it phan hon PHC.
	// Phai bao ErrAlgorithmMismatch de nguoi van hanh biet day la du lieu cu
	// can chuyen doi, chong khong phai chuoi hash hong ngau nhien.
	if len(parts) >= 2 && parts[1] != "argon2id" {
		return params, nil, nil, fmt.Errorf("%w: %s", ErrAlgorithmMismatch, parts[1])
	}
	// Chuoi PHC co dạng: "", "argon2id", "v=19", "m=..,t=..,p=..", salt, hash
	if len(parts) != 6 || parts[0] != "" {
		return params, nil, nil, ErrHashInvalid
	}
	if parts[2] != "v=19" {
		return params, nil, nil, ErrHashInvalid
	}
	for _, field := range strings.Split(parts[3], ",") {
		key, value, ok := strings.Cut(field, "=")
		if !ok {
			return params, nil, nil, ErrHashInvalid
		}
		n, err := parseUint32(value)
		if err != nil {
			return params, nil, nil, ErrHashInvalid
		}
		switch key {
		case "m":
			params.MemoryKiB = uint32(n)
		case "t":
			params.Iterations = uint32(n)
		case "p":
			params.Parallelism = uint8(n)
		default:
			return params, nil, nil, ErrHashInvalid
		}
	}
	if params.MemoryKiB == 0 || params.Iterations == 0 || params.Parallelism == 0 {
		return params, nil, nil, ErrHashInvalid
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return params, nil, nil, ErrHashInvalid
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return params, nil, nil, ErrHashInvalid
	}
	return params, salt, want, nil
}

// parseUint32 đọc số không dấu, trả lỗi nếu quá lớn cho uint32.
func parseUint32(s string) (uint64, error) {
	if s == "" {
		return 0, errors.New("giá trị rỗng")
	}
	var n uint64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("không phải số: %q", s)
		}
		n = n*10 + uint64(c-'0')
		if n > uint64(^uint32(0)) {
			return 0, fmt.Errorf("giá trị quá lớn: %q", s)
		}
	}
	return n, nil
}
